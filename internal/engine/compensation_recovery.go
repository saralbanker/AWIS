package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/storage"
)

type compensationRecoveryStore interface {
	storage.AuditAppender
	ListWorkflowRecoveryCandidates(context.Context) ([]core.InstanceID, error)
	ListRecoveryClaims(context.Context, core.InstanceID) ([]map[string]string, error)
	ListRecoveryUndoMarkers(context.Context, core.InstanceID) ([]map[string]string, error)
	UseWorkflowRecoveryAttempt(context.Context, core.InstanceID, string, time.Time) (bool, error)
}

func (e *Engine) reserveRecoveryAttempt(ctx context.Context, store compensationRecoveryStore, id core.InstanceID) (bool, error) {
	allowed, err := store.UseWorkflowRecoveryAttempt(ctx, id, e.cfg.WorkerID, e.now())
	if err == nil {
		return allowed, nil
	}
	// An uncertain acknowledgement cannot authorize work. If the first
	// reservation failed before writing, persist the spent budget when
	// possible. The conditional insert also handles an already durable row.
	_, fenceErr := store.UseWorkflowRecoveryAttempt(ctx, id, e.cfg.WorkerID, e.now())
	return false, errors.Join(err, fenceErr)
}

func bracketMarker(ev core.ExecutionEvent) core.IdempotencyKey {
	return core.IdempotencyKey("undo-tracking/" + ev.EventID)
}

func undoMarkers(ev core.ExecutionEvent, step string, ordinal int) (core.IdempotencyKey, core.IdempotencyKey) {
	key := fmt.Sprintf("%s/%s/%d/%d", ev.InstanceID, step, ev.SequenceNum, ordinal)
	return core.IdempotencyKey("undo-start/" + key), core.IdempotencyKey("undo-done/" + key)
}

func (e *Engine) writeUndoMarker(ctx context.Context, key core.IdempotencyKey) error {
	if err := e.storage.CacheResult(ctx, key, core.StepResult{}, idempotencyTTL); err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}
	return nil
}

func (e *Engine) completedUndo(ctx context.Context, step string, start, done core.IdempotencyKey) (bool, error) {
	_, finished, err := e.storage.GetCachedResult(ctx, done)
	if err != nil {
		return false, err
	}
	_, started, err := e.storage.GetCachedResult(ctx, start)
	if err != nil {
		return false, err
	}
	if finished && !started {
		return false, fmt.Errorf("completion evidence for undo %s has no start record", step)
	}
	if started && !finished {
		return false, fmt.Errorf("outcome of undo for %s is unknown", step)
	}
	return finished, nil
}

func (e *Engine) queueCompensationRecovery(id core.InstanceID, cause error) {
	if _, ok := e.storage.(compensationRecoveryStore); !ok {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.compensationRecovery == nil {
		e.compensationRecovery = make(map[core.InstanceID]error)
	}
	if _, queued := e.compensationRecovery[id]; !queued {
		e.compensationRecovery[id] = cause
	}
}

func (e *Engine) compensationRecoveryQueued(id core.InstanceID) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.compensationRecovery[id]
	return ok
}

// recoverCompensationBrackets runs with tickMu held. It inspects failed and
// compensating instances once on startup, then only instances with a fault.
func (e *Engine) recoverCompensationBrackets(ctx context.Context) []error {
	store, ok := e.storage.(compensationRecoveryStore)
	if !ok {
		return nil
	}
	var errs []error
	if !e.compensationScanDone {
		ids, err := store.ListWorkflowRecoveryCandidates(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("compensation startup scan: %w", err))
		} else {
			e.compensationScanDone = true
			for _, id := range ids {
				e.queueCompensationRecovery(id, nil)
			}
		}
	}
	e.mu.Lock()
	queued := e.compensationRecovery
	e.compensationRecovery = nil
	e.mu.Unlock()

	ids := make([]core.InstanceID, 0, len(queued))
	for id := range queued {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if err := e.recoverCompensation(ctx, store, id, queued[id]); err != nil {
			errs = append(errs, fmt.Errorf("compensation recovery %s: %w", id, err))
		}
	}
	return errs
}

func (e *Engine) recoverCompensation(ctx context.Context, store compensationRecoveryStore, id core.InstanceID, cause error) error {
	inst, found, err := e.getInstance(ctx, id)
	if err != nil {
		e.queueCompensationRecovery(id, cause)
	}
	if err != nil || !found {
		return err
	}
	events, err := e.storage.ReadEvents(ctx, id, 0)
	if err != nil {
		e.queueCompensationRecovery(id, cause)
		return err
	}
	last, _ := terminalFenceState(events)
	if last != nil && last.EventType == core.EventTypeWorkflowCancelled {
		if err := e.reprojectTerminal(ctx, inst, *last); err != nil {
			e.queueCompensationRecovery(id, cause)
			return err
		}
		return nil
	}
	if inst.Status == core.InstanceStatusWaiting || inst.Status == core.InstanceStatusPending {
		if last == nil {
			requested, err := e.cancellationRequested(ctx, id)
			if err != nil {
				e.queueCompensationRecovery(id, cause)
				return err
			}
			if requested {
				return e.recoverParkedCancellation(ctx, store, inst, events, cause)
			}
		}
		if last == nil || last.EventType == core.EventTypeWorkflowCompleted {
			// The parked route stage owns forward terminal projection and routing.
			e.setRouteRecovery(id, true)
			return nil
		}
	}
	if last == nil {
		return nil
	}
	if last.EventType == core.EventTypeWorkflowFailed {
		if err := e.reprojectTerminal(ctx, inst, *last); err != nil {
			e.queueCompensationRecovery(id, cause)
			return err
		}
	}
	dv, err := e.defViewFor(ctx, inst)
	if err != nil {
		e.queueCompensationRecovery(id, cause)
		return err
	}
	if dv.def.Compensation == nil {
		return nil
	}
	var from, crashPoint string
	switch last.EventType {
	case core.EventTypeWorkflowFailed:
		var payload workflowFailedPayload
		if err := json.Unmarshal(last.Payload, &payload); err != nil {
			return err
		}
		if payload.StepID == "" || len(completedSet(inst)) == 0 {
			return nil
		}
		from = payload.StepID
		crashPoint = "compensation_not_started"
	case core.EventTypeWorkflowCompensating:
		crashPoint = "compensation_interrupted"
	case core.EventTypeWorkflowCompensated, core.EventTypeWorkflowCompensationFailed:
		if err := e.projectCompensationTail(ctx, inst, *last); err != nil {
			e.queueCompensationRecovery(id, cause)
			return err
		}
		return nil
	default:
		return nil
	}

	e.recoveryEvidence(ctx, store, inst, events, crashPoint, cause)
	permitted, err := e.reserveRecoveryAttempt(ctx, store, id)
	if err == nil {
		switch {
		case !permitted:
			err = errors.New("compensation recovery attempt already used")
		case last.EventType == core.EventTypeWorkflowFailed:
			err = e.startCompensation(ctx, dv, inst, from)
		default:
			err = e.resumeCompensation(ctx, dv, inst, *last)
		}
	}
	if err == nil {
		return nil
	}

	// The attempt may have committed a closing event and lost acknowledgement.
	// Read the post-attempt log before trying to record a stop.
	fresh, readErr := e.storage.ReadEvents(ctx, id, 0)
	if readErr != nil {
		e.log().Error("compensation recovery stop: cannot read event log", "instance_id", id, "error", errors.Join(err, readErr))
		return errors.Join(err, readErr)
	}
	tail, _ := terminalFenceState(fresh)
	if tail != nil && (tail.EventType == core.EventTypeWorkflowCompensated || tail.EventType == core.EventTypeWorkflowCompensationFailed) {
		if err := e.projectCompensationTail(ctx, inst, *tail); err != nil {
			e.queueCompensationRecovery(id, cause)
			return err
		}
		return nil
	}
	details := e.recoveryEvidence(ctx, store, inst, fresh, crashPoint, err)
	return e.emitWorkflowCompensationFailed(ctx, inst, "", core.StepError{
		Code: "recovery_stopped", Message: "compensation recovery stopped", Details: details,
	})
}

func (e *Engine) projectCompensationTail(ctx context.Context, inst core.WorkflowInstance, tail core.ExecutionEvent) error {
	want := core.InstanceStatusCompensated
	if tail.EventType == core.EventTypeWorkflowCompensationFailed {
		want = core.InstanceStatusCompensationFailed
	}
	if inst.Status == want {
		return nil
	}
	return e.project(ctx, tail, inst.DefinitionID, inst.DefinitionVersion)
}

func (e *Engine) resumeCompensation(ctx context.Context, dv *defView, inst core.WorkflowInstance, bracket core.ExecutionEvent) error {
	if !e.now().Before(bracket.EmittedAt.Add(idempotencyTTL)) {
		return errors.New("compensation evidence expired")
	}
	_, tracked, err := e.storage.GetCachedResult(ctx, bracketMarker(bracket))
	if err != nil {
		return err
	}
	if !tracked {
		return errors.New("compensation bracket has no durable undo tracking")
	}
	if inst.Status != core.InstanceStatusCompensating {
		if err := e.project(ctx, bracket, inst.DefinitionID, inst.DefinitionVersion); err != nil {
			return err
		}
	}
	return e.finishCompensation(ctx, dv, inst, bracket, true)
}

func (e *Engine) recoveryEvidence(ctx context.Context, store compensationRecoveryStore, inst core.WorkflowInstance, events []core.ExecutionEvent, point string, cause error) map[string]any {
	var recent []map[string]any
	for _, ev := range events[max(0, len(events)-20):] {
		recent = append(recent, map[string]any{"type": ev.EventType, "step": ev.StepID, "sequence": ev.SequenceNum})
	}
	at := e.now()
	id := inst.InstanceID
	details := map[string]any{
		"instance_id": id, "crash_point": point,
		"status": inst.Status, "definition_version": inst.DefinitionVersion,
		"current_steps": inst.CurrentSteps[:min(20, len(inst.CurrentSteps))], "events": recent,
		"worker": e.cfg.WorkerID, "attempt": 1, "timestamp": at,
	}
	if versioned, ok := e.storage.(instanceVersionStore); ok {
		if version, err := versioned.InstanceVersion(ctx, id); err == nil {
			details["projection_version"] = version
		}
	}
	if waiting, ok := e.storage.(signalWaitListStore); ok {
		if rows, err := waiting.ListWaitRecordsByInstance(ctx, id); err == nil {
			var waits []map[string]any
			for _, row := range rows[:min(20, len(rows))] {
				waits = append(waits, map[string]any{"step": row.StepID,
					"created_at": row.CreatedAt, "timeout_at": row.TimeoutAt, "timeout_action": row.TimeoutAction})
			}
			details["waits"] = waits
		}
	}
	if claims, err := store.ListRecoveryClaims(ctx, id); err == nil {
		details["step_claims"] = claims
	}
	if markers, err := store.ListRecoveryUndoMarkers(ctx, id); err == nil {
		details["undo_markers"] = markers
	}
	if cause != nil {
		msg := cause.Error()
		details["error"] = msg[:min(1024, len(msg))]
	}
	data, _ := json.Marshal(details)
	e.log().Error("compensation recovery evidence", "evidence", string(data))
	if err := store.AppendAudit(ctx, storage.AuditEntry{
		Timestamp: at, EventType: "RecoveryEvidence", Actor: e.cfg.WorkerID, PayloadSummary: string(data),
	}); err != nil {
		e.log().Error("compensation recovery audit failed", "instance_id", inst.InstanceID, "error", err)
	}
	return details
}
