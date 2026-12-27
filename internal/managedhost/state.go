package managedhost

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/engine"
	"github.com/awis/awis/internal/storage"
)

type retainedInstance struct {
	approved         *approvedVersion
	current, replay  core.WorkflowInstance
	sequence         int
	state            core.EventType
	failedStep       string
	cancelReason     string
	cancelRequested  bool
	cancelCompensate bool
	attempts         map[attemptKey]attemptEvidence
	brackets         map[int]core.ExecutionEvent
}

type attemptKey struct {
	step   string
	number int
}

type attemptEvidence struct {
	event   core.EventType
	outputs json.RawMessage
}

func verifyRetainedState(ctx context.Context, tx *sql.Tx, stored map[definitionKey]*approvedVersion) error {
	for _, table := range []string{"domain_events", "signal_inbox", "wait_records", "plugins", "plugin_capabilities", "execution_events_fts"} {
		var populated bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+")").Scan(&populated); err != nil {
			return err
		}
		if populated {
			return fmt.Errorf("%w: retained rows in %s", ErrOutsideScope, table)
		}
	}

	instances, err := readRetainedInstances(ctx, tx, stored)
	if err != nil {
		return err
	}
	if err := verifyInstanceBindings(ctx, tx, instances); err != nil {
		return err
	}
	brackets, err := verifyExecutionHistory(ctx, tx, instances)
	if err != nil {
		return err
	}
	if err := verifyClaims(ctx, tx, instances); err != nil {
		return err
	}
	if err := verifyCache(ctx, tx, instances, brackets); err != nil {
		return err
	}
	return verifyRecoveryAudit(ctx, tx, instances)
}

func readRetainedInstances(ctx context.Context, tx *sql.Tx, stored map[definitionKey]*approvedVersion) (map[core.InstanceID]*retainedInstance, error) {
	instances := make(map[core.InstanceID]*retainedInstance)
	err := readRows(ctx, tx, `
		SELECT instance_id, definition_id, definition_version, namespace, status,
			current_steps, variables, started_at, updated_at, completed_at, version,
			cancellation_requested, cancellation_reason, cancellation_compensate
		FROM workflow_instances ORDER BY instance_id`, func(row *sql.Rows) error {
		var instance core.WorkflowInstance
		var current, variables, started, updated string
		var completed, reason sql.NullString
		var version, cancel, compensate int
		err := row.Scan(&instance.InstanceID, &instance.DefinitionID, &instance.DefinitionVersion,
			&instance.Namespace, &instance.Status, &current, &variables, &started, &updated,
			&completed, &version, &cancel, &reason, &compensate)
		if err != nil {
			return err
		}
		id := instance.InstanceID
		key := definitionKey{id: instance.DefinitionID, version: instance.DefinitionVersion}
		entry := stored[key]
		if !identifier(string(id)) || entry == nil || instance.Namespace != entry.namespace {
			return fmt.Errorf("instance %q has an unresolved definition or namespace reference to %s", id, key)
		}
		switch instance.Status {
		case core.InstanceStatusRunning, core.InstanceStatusCompleted, core.InstanceStatusFailed,
			core.InstanceStatusCancelled, core.InstanceStatusCompensating, core.InstanceStatusCompensated,
			core.InstanceStatusCompensationFailed:
		default:
			return fmt.Errorf("%w: instance %q has status %q", ErrOutsideScope, id, instance.Status)
		}
		if version < 1 || (cancel != 0 && cancel != 1) || (compensate != 0 && compensate != 1) ||
			(cancel == 0 && (reason.Valid || compensate != 0)) || (cancel == 1 && !reason.Valid) {
			return fmt.Errorf("instance %q has invalid projection version or cancellation intent", id)
		}
		if err := json.Unmarshal([]byte(current), &instance.CurrentSteps); err != nil || instance.CurrentSteps == nil {
			return fmt.Errorf("instance %q has invalid current steps", id)
		}
		seen := make(map[string]bool)
		for _, step := range instance.CurrentSteps {
			if _, exists := entry.steps[step]; !exists || seen[step] {
				return fmt.Errorf("instance %q has invalid current step %q", id, step)
			}
			seen[step] = true
		}
		if err := verifyJSON([]byte(variables)); err != nil {
			return fmt.Errorf("instance %q has invalid variables JSON: %w", id, err)
		}
		if err := json.Unmarshal([]byte(variables), &instance.Variables); err != nil || instance.Variables == nil {
			return fmt.Errorf("instance %q has invalid variables", id)
		}
		if err := readInstanceTimes(&instance, started, updated, completed); err != nil {
			return fmt.Errorf("instance %q timestamps: %w", id, err)
		}
		instances[id] = &retainedInstance{
			approved: entry, current: instance, attempts: make(map[attemptKey]attemptEvidence),
			brackets:     make(map[int]core.ExecutionEvent),
			replay:       core.WorkflowInstance{InstanceID: id, DefinitionID: key.id, DefinitionVersion: key.version},
			cancelReason: reason.String, cancelRequested: cancel == 1, cancelCompensate: compensate == 1,
		}
		return nil
	})
	return instances, err
}

func verifyInstanceBindings(ctx context.Context, tx *sql.Tx, instances map[core.InstanceID]*retainedInstance) error {
	bound := make(map[core.InstanceID]bool)
	err := readRows(ctx, tx, `
		SELECT instance_id, id, version, namespace FROM managed_host_instances ORDER BY instance_id`, func(row *sql.Rows) error {
		var id core.InstanceID
		var key definitionKey
		var namespace string
		if err := row.Scan(&id, &key.id, &key.version, &namespace); err != nil {
			return err
		}
		instance := instances[id]
		if instance == nil || instance.approved.key != key || instance.approved.namespace != namespace {
			return fmt.Errorf("instance %q has inconsistent managed version binding", id)
		}
		bound[id] = true
		return nil
	})
	if err != nil {
		return err
	}
	for id := range instances {
		if !bound[id] {
			return fmt.Errorf("instance %q has no managed version binding", id)
		}
	}
	return nil
}

func readInstanceTimes(instance *core.WorkflowInstance, started, updated string, completed sql.NullString) error {
	var err error
	if instance.StartedAt, err = parseTime(started); err != nil {
		return err
	}
	if instance.UpdatedAt, err = parseTime(updated); err != nil {
		return err
	}
	if completed.Valid {
		at, err := parseTime(completed.String)
		if err != nil {
			return err
		}
		instance.CompletedAt = &at
	}
	return nil
}

func verifyExecutionHistory(ctx context.Context, tx *sql.Tx, instances map[core.InstanceID]*retainedInstance) (map[string]core.ExecutionEvent, error) {
	brackets := make(map[string]core.ExecutionEvent)
	err := readRows(ctx, tx, `
		SELECT event_id, instance_id, namespace, event_type, step_id, payload,
			emitted_at, sequence_num, schema_version
		FROM execution_events ORDER BY instance_id, sequence_num`, func(row *sql.Rows) error {
		var event core.ExecutionEvent
		var step sql.NullString
		var emittedAt string
		var payload []byte
		if err := row.Scan(&event.EventID, &event.InstanceID, &event.Namespace, &event.EventType,
			&step, &payload, &emittedAt, &event.SequenceNum, &event.SchemaVersion); err != nil {
			return err
		}
		event.StepID = step.String
		event.Payload = payload
		at, err := parseTime(emittedAt)
		if err != nil {
			return fmt.Errorf("execution event %q timestamp: %w", event.EventID, err)
		}
		event.EmittedAt = at.UTC()
		instance := instances[event.InstanceID]
		if instance == nil || event.Namespace != instance.approved.namespace || !identifier(event.EventID) {
			return fmt.Errorf("execution event %q has unresolved instance or namespace identity", event.EventID)
		}
		if event.SchemaVersion != storage.MaxSupportedSchemaVersion || event.SequenceNum != instance.sequence+1 {
			return fmt.Errorf("execution event %q has unsupported schema or sequence", event.EventID)
		}
		if (instance.sequence == 0) != (event.EventType == core.EventTypeWorkflowStarted) ||
			(instance.sequence == 0 && event.SequenceNum != 1) {
			return fmt.Errorf("execution event %q violates the workflow start boundary", event.EventID)
		}
		if err := instance.verifyEvent(event); err != nil {
			return fmt.Errorf("execution event %q (%s): %w", event.EventID, event.EventType, err)
		}
		instance.sequence = event.SequenceNum
		if event.EventType == core.EventTypeWorkflowCompensating {
			brackets[event.EventID] = event
			instance.brackets[event.SequenceNum] = event
		}
		if err := engine.ProjectRetainedEvent(&instance.replay, event); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for id, instance := range instances {
		if !sameProjection(instance.current, instance.replay) {
			return nil, fmt.Errorf("instance %q projection does not match its complete execution history", id)
		}
		for key, attempt := range instance.attempts {
			if attempt.event == core.EventTypeStepStarted {
				return nil, fmt.Errorf("%w: instance %q has unresolved start for step %q", ErrOutsideScope, id, key.step)
			}
			if instance.state == "" && attempt.event == core.EventTypeStepFailed {
				return nil, fmt.Errorf("%w: running instance %q retains a failed step %q", ErrOutsideScope, id, key.step)
			}
		}
		if instance.state == "" && instance.cancelRequested {
			return nil, fmt.Errorf("%w: running instance %q has pending cancellation", ErrOutsideScope, id)
		}
		if instance.state == core.EventTypeWorkflowCompensating ||
			(instance.state == core.EventTypeWorkflowFailed && instance.failedStep != "" &&
				len(instance.approved.compensation) != 0 && len(instance.replay.Variables) > 1) {
			return nil, fmt.Errorf("%w: instance %q has unsettled compensation", ErrOutsideScope, id)
		}
	}
	return brackets, nil
}

func sameProjection(left, right core.WorkflowInstance) bool {
	return left.Status == right.Status && left.StartedAt.Equal(right.StartedAt) &&
		left.UpdatedAt.Equal(right.UpdatedAt) && equalOptionalTime(left.CompletedAt, right.CompletedAt) &&
		slices.Equal(left.CurrentSteps, right.CurrentSteps) && reflect.DeepEqual(left.Variables, right.Variables)
}

func equalOptionalTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Equal(*right)
}

func verifyClaims(ctx context.Context, tx *sql.Tx, instances map[core.InstanceID]*retainedInstance) error {
	claims := make(map[core.InstanceID]map[string]bool)
	err := readRows(ctx, tx, `
		SELECT instance_id, step_id, worker_id, claimed_at, expires_at
		FROM step_claims ORDER BY instance_id, step_id`, func(row *sql.Rows) error {
		var id core.InstanceID
		var step, worker, claimed string
		var expires sql.NullString
		if err := row.Scan(&id, &step, &worker, &claimed, &expires); err != nil {
			return err
		}
		instance := instances[id]
		if instance == nil || instance.approved.steps[step].ID == "" || worker == "" {
			return fmt.Errorf("claim has unresolved instance or step reference %s/%s", id, step)
		}
		if instance.current.Status != core.InstanceStatusRunning &&
			instance.current.Status != core.InstanceStatusCompensating {
			return fmt.Errorf("terminal instance %s retains claim for %q", id, step)
		}
		start, startErr := parseTime(claimed)
		end, endErr := parseTime(expires.String)
		if startErr != nil || !expires.Valid || endErr != nil || end.Sub(start) != 5*time.Minute {
			return fmt.Errorf("claim %s/%s has invalid or unsupported lease", id, step)
		}
		attempt := instance.attempts[attemptKey{step: step, number: 1}]
		if attempt.event == "" {
			// The claim-before-start crash cut is outside this experiment.
			return fmt.Errorf("%w: claim %s/%s has no durable start", ErrOutsideScope, id, step)
		}
		if claims[id] == nil {
			claims[id] = make(map[string]bool)
		}
		claims[id][step] = true
		return nil
	})
	if err != nil {
		return err
	}
	for id, instance := range instances {
		if instance.current.Status == core.InstanceStatusRunning {
			for key := range instance.attempts {
				if !claims[id][key.step] {
					return fmt.Errorf("running instance %s is missing durable claim for %q", id, key.step)
				}
			}
		}
	}
	return nil
}

func verifyRecoveryAudit(ctx context.Context, tx *sql.Tx, instances map[core.InstanceID]*retainedInstance) error {
	seen := make(map[core.InstanceID]bool)
	return readRows(ctx, tx, `
		SELECT timestamp, event_type, actor, payload_summary FROM audit_log ORDER BY id`, func(row *sql.Rows) error {
		var at, kind, actor, payload string
		if err := row.Scan(&at, &kind, &actor, &payload); err != nil {
			return err
		}
		if _, err := parseTime(at); err != nil || actor == "" {
			return errors.New("invalid recovery audit timestamp or actor")
		}
		switch kind {
		case "RecoveryAttempt":
			id := core.InstanceID(payload)
			instance := instances[id]
			if instance == nil || len(instance.approved.compensation) == 0 || seen[id] {
				return fmt.Errorf("invalid recovery attempt reference %q", id)
			}
			seen[id] = true
		case "RecoveryEvidence":
			var evidence struct {
				ID      core.InstanceID `json:"instance_id"`
				Version core.SemVer     `json:"definition_version"`
			}
			if err := verifyJSON([]byte(payload)); err != nil {
				return fmt.Errorf("invalid recovery evidence: %w", err)
			}
			if err := json.Unmarshal([]byte(payload), &evidence); err != nil {
				return fmt.Errorf("invalid recovery evidence: %w", err)
			}
			instance := instances[evidence.ID]
			if instance == nil || instance.current.DefinitionVersion != evidence.Version {
				return fmt.Errorf("unresolved recovery evidence reference %q", evidence.ID)
			}
		default:
			return fmt.Errorf("%w: audit event %q", ErrOutsideScope, kind)
		}
		return nil
	})
}
