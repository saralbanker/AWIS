package managedhost

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/awis/awis/internal/core"
)

type undoEvidence struct {
	start, done time.Time
}

func verifyCache(ctx context.Context, tx *sql.Tx, instances map[core.InstanceID]*retainedInstance, brackets map[string]core.ExecutionEvent) error {
	tracked := make(map[string]time.Time)
	undo := make(map[string]undoEvidence)
	err := readRows(ctx, tx, `
		SELECT idempotency_key, result, cached_at, expires_at
		FROM step_results_cache ORDER BY idempotency_key`, func(row *sql.Rows) error {
		var key, result, cached, expires string
		if err := row.Scan(&key, &result, &cached, &expires); err != nil {
			return err
		}
		start, startErr := parseTime(cached)
		end, endErr := parseTime(expires)
		if startErr != nil || endErr != nil || !end.After(start) {
			return fmt.Errorf("cache entry %q has invalid retention timestamps", key)
		}
		if err := verifyJSON([]byte(result)); err != nil {
			return fmt.Errorf("cache entry %q has invalid result JSON: %w", key, err)
		}
		var payload eventPayload
		if err := json.Unmarshal([]byte(result), &payload); err != nil ||
			!payload.fields("Outputs") || !payload.object("Outputs", true) {
			return fmt.Errorf("cache entry %q has an invalid native result", key)
		}
		keys := strings.Split(key, "/")
		switch keys[0] {
		case "undo-tracking":
			if len(keys) != 2 || brackets[keys[1]].EventID == "" || string(payload["Outputs"]) != "null" {
				return fmt.Errorf("cache entry %q has unresolved compensation tracking", key)
			}
			tracked[keys[1]] = end
		case "undo-start", "undo-done":
			if len(keys) != 5 || string(payload["Outputs"]) != "null" || !hasUndoReference(keys, instances) {
				return fmt.Errorf("cache entry %q has unresolved undo reference", key)
			}
			ref := strings.Join(keys[1:], "/")
			markers := undo[ref]
			if keys[0] == "undo-start" {
				markers.start = end
			} else {
				markers.done = end
			}
			undo[ref] = markers
		default:
			if err := verifyResultReference(keys, payload["Outputs"], instances); err != nil {
				return fmt.Errorf("cache entry %q: %w", key, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	now := time.Now()
	for id, bracket := range brackets {
		expires := tracked[id]
		active := instances[bracket.InstanceID].state == core.EventTypeWorkflowCompensating
		if expires.IsZero() || (active && !now.Before(expires)) {
			return fmt.Errorf("compensation bracket %q has missing or expired tracking", id)
		}
	}
	for key, evidence := range undo {
		id, _, _ := strings.Cut(key, "/")
		active := instances[core.InstanceID(id)].state == core.EventTypeWorkflowCompensating
		if evidence.start.IsZero() || (active && (evidence.done.IsZero() ||
			!now.Before(evidence.start) || !now.Before(evidence.done))) {
			return fmt.Errorf("compensation cache %q has unresolved or expired undo evidence", key)
		}
	}
	return nil
}

func hasUndoReference(keys []string, instances map[core.InstanceID]*retainedInstance) bool {
	instance := instances[core.InstanceID(keys[1])]
	sequence, seqErr := strconv.Atoi(keys[3])
	ordinal, ordErr := strconv.Atoi(keys[4])
	if instance == nil || seqErr != nil || ordErr != nil ||
		strconv.Itoa(sequence) != keys[3] || strconv.Itoa(ordinal) != keys[4] ||
		instance.brackets[sequence].EventID == "" || ordinal < 0 || ordinal >= len(instance.approved.compensation) {
		return false
	}
	return instance.approved.compensation[ordinal].StepID == keys[2] &&
		instance.attempts[attemptKey{step: keys[2], number: 1}].event == core.EventTypeStepCompleted
}

func verifyResultReference(keys []string, outputs json.RawMessage, instances map[core.InstanceID]*retainedInstance) error {
	if len(keys) != 3 || keys[2] != "1" {
		return fmt.Errorf("%w: unsupported result cache key", ErrOutsideScope)
	}
	instance := instances[core.InstanceID(keys[0])]
	if instance == nil {
		return fmt.Errorf("result cache entry has unresolved instance %q", keys[0])
	}
	attempt := instance.attempts[attemptKey{step: keys[1], number: 1}]
	if attempt.event == "" {
		return fmt.Errorf("result cache entry has no durable attempt for step %q", keys[1])
	}
	if attempt.event != core.EventTypeStepCompleted {
		return fmt.Errorf("%w: result cache entry has no durable completion for step %q", ErrOutsideScope, keys[1])
	}
	cached, err := cachedOutputs(outputs)
	if err != nil {
		return err
	}
	completed, err := cachedOutputs(attempt.outputs)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(cached, completed) {
		return fmt.Errorf("result cache differs from durable completion for step %q", keys[1])
	}
	return nil
}

func cachedOutputs(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var outputs map[string]any
	err := decoder.Decode(&outputs)
	return outputs, err
}
