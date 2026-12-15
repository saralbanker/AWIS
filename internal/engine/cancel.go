package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/awis/awis/internal/core"
)

// Cancellation FSM — Finalization B4 VERBATIM. Cancellation is a request flag on
// the projection (workflow_instances.cancellation_requested), never a status
// (CONTRA-6). The engine sets the flag, and the tick — after in-flight steps
// settle and BEFORE any activation — checks it: set ⇒ no next step activates
// regardless of conditions (B4 step 3); when current_steps drains, the instance
// goes to cancelled (default) or through the compensation plan (--compensate).
//
// The flag lives in a DB column exposed by additive *SQLiteStorage accessors
// (cancellation.go), reached through the cancellationStore interface below so the
// engine does not depend on the concrete adapter type (StoragePort's 12 methods
// stay frozen).

// cancellationStore is the additive slice of the SQLite adapter the engine needs
// for the cancellation flag. It is NOT part of the frozen StoragePort (Blueprint
// §20); the concrete adapter satisfies it (cancellation.go).
type cancellationStore interface {
	CancellationRequested(ctx context.Context, instanceID core.InstanceID) (bool, error)
	TrySetCancellationIntent(ctx context.Context, instanceID core.InstanceID, reason string, compensate bool) (bool, error)
	CancellationIntent(ctx context.Context, instanceID core.InstanceID) (reason string, compensate bool, requested bool, err error)
}

// waitDeleteByInstanceStore is the additive storage slice for bulk wait_record
// deletion per instance. Used by Cancel (Finalization B4 step 6).
type waitDeleteByInstanceStore interface {
	DeleteWaitRecordsByInstance(ctx context.Context, instanceID core.InstanceID) error
}

// Cancel records the B4 intent before removing waits or settling steps. The
// write arbitrates with the workflow decision in storage. A handler can call
// Cancel while the tick waits for that handler, so Cancel never waits for tickMu.
func (e *Engine) Cancel(ctx context.Context, instanceID core.InstanceID, reason string, compensate bool) error {
	inst, found, err := e.getInstance(ctx, instanceID)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("engine: Cancel: instance %s not found", instanceID)
	}
	if isTerminalStatus(inst.Status) {
		e.log().Warn(fmt.Sprintf("instance %s is already in terminal state %s; cancel is a no-op",
			instanceID, inst.Status))
		return nil
	}
	store, ok := e.storage.(cancellationStore)
	if !ok {
		return fmt.Errorf("engine: Cancel: storage does not support cancellation intent")
	}
	first, err := store.TrySetCancellationIntent(ctx, instanceID, reason, compensate)
	if err != nil {
		// The request may have committed. Recovery reads the intent before
		// deleting a wait, emitting an event or invoking an undo.
		e.queueCompensationRecovery(instanceID, err)
		return fmt.Errorf("engine: Cancel: set intent: %w", err)
	}
	if !first {
		return nil // repeat requests cannot replace intent or start another attempt
	}

	e.mu.Lock()
	e.parkedCancels[instanceID] = true
	e.mu.Unlock()
	if !e.tickMu.TryLock() {
		return nil
	}
	defer e.tickMu.Unlock()
	return e.finishQueuedCancellation(ctx, instanceID)
}

// finishQueuedCancellation and the tick drain share tickMu. Waiting is a
// projection status and may be set by one sibling while another runs.
func (e *Engine) finishQueuedCancellation(ctx context.Context, id core.InstanceID) error {
	e.mu.Lock()
	delete(e.parkedCancels, id)
	e.mu.Unlock()
	inst, found, err := e.getInstance(ctx, id)
	if err == nil && found && (inst.Status == core.InstanceStatusPending || inst.Status == core.InstanceStatusWaiting) {
		err = e.finishParkedCancellation(ctx, inst)
	}
	if err != nil {
		e.queueCompensationRecovery(id, err)
	}
	return err
}

func (e *Engine) finishQueuedCancellations(ctx context.Context) []error {
	e.mu.Lock()
	pending := maps.Clone(e.parkedCancels)
	e.mu.Unlock()
	var errs []error
	if store, ok := e.storage.(interface {
		ListParkedCancellationRequests(context.Context) ([]core.InstanceID, error)
	}); ok && e.compensationScanDone {
		ids, err := store.ListParkedCancellationRequests(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("engine: list parked cancellations: %w", err))
		}
		for _, id := range ids {
			pending[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(pending)) {
		if err := e.finishQueuedCancellation(ctx, id); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (e *Engine) finishParkedCancellation(ctx context.Context, inst core.WorkflowInstance) error {
	if e.parkedRecoveryStopped[inst.InstanceID] || e.compensationRecoveryQueued(inst.InstanceID) {
		return nil
	}
	requested, err := e.cancellationRequested(ctx, inst.InstanceID)
	if err != nil || !requested {
		return err
	}
	if inst.Status == core.InstanceStatusPending {
		events, err := e.storage.ReadEvents(ctx, inst.InstanceID, 0)
		if err != nil {
			return err
		}
		if tail, _ := terminalFenceState(events); tail != nil {
			return e.reprojectTerminal(ctx, inst, *tail)
		}
		return e.finalizeCancellation(ctx, nil, inst)
	}
	dv, err := e.defViewFor(ctx, inst)
	if err != nil {
		return err
	}
	return e.drainCancellation(ctx, dv, inst)
}

func (e *Engine) recoverParkedCancellation(ctx context.Context, store compensationRecoveryStore, inst core.WorkflowInstance, events []core.ExecutionEvent, cause error) error {
	const point = "waiting_cancellation_interrupted"
	id := inst.InstanceID
	if e.parkedRecoveryStopped[id] {
		return nil
	}
	e.recoveryEvidence(ctx, store, inst, events, point, cause)
	permitted, err := e.reserveRecoveryAttempt(ctx, store, id)
	switch {
	case err != nil:
		// An uncertain reservation does not authorize a retry.
	case !permitted:
		err = errors.New("waiting cancellation recovery attempt already used")
	default:
		err = e.finishParkedCancellation(ctx, inst)
	}
	if err == nil {
		return nil
	}
	fresh, readErr := e.storage.ReadEvents(ctx, id, 0)
	if readErr == nil {
		last, _ := terminalFenceState(fresh)
		if last != nil {
			switch last.EventType {
			case core.EventTypeWorkflowCancelled:
				if err := e.reprojectTerminal(ctx, inst, *last); err != nil {
					e.queueCompensationRecovery(id, err)
					return err
				}
				return nil
			case core.EventTypeWorkflowCompensated, core.EventTypeWorkflowCompensationFailed:
				if err := e.projectCompensationTail(ctx, inst, *last); err != nil {
					e.queueCompensationRecovery(id, err)
					return err
				}
				return nil
			case core.EventTypeWorkflowCompensating:
				e.queueCompensationRecovery(id, err)
				return err
			}
		}
	}
	// Before a bracket opens, the frozen lifecycle has no stopped state
	// that preserves the requested cancellation mode. Retain intent and
	// evidence and fence further effectful recovery.
	e.markParkedRecoveryStopped(id)
	if readErr != nil {
		e.log().Error("waiting cancellation recovery stopped", "instance_id", id, "error", errors.Join(err, readErr))
		return errors.Join(err, readErr)
	}
	e.recoveryEvidence(ctx, store, inst, fresh, point, err)
	return err
}

// drainCancellation runs after dispatch has joined or before gathering. Replay
// reconciles durable starts, signal deliveries, cached results and settlements.
func (e *Engine) drainCancellation(ctx context.Context, dv *defView, inst core.WorkflowInstance) error {
	if ds, ok := e.storage.(waitDeleteByInstanceStore); ok {
		if err := ds.DeleteWaitRecordsByInstance(ctx, inst.InstanceID); err != nil {
			return fmt.Errorf("engine: cancel: delete wait records: %w", err)
		}
	}
	e.mu.Lock()
	delete(e.waits, inst.InstanceID)
	e.mu.Unlock()
	e.resetInstanceRecovery(inst.InstanceID)
	if err := e.hydrate(ctx, dv, inst); err != nil {
		return err
	}
	cur, found, err := e.getInstance(ctx, inst.InstanceID)
	if err != nil || !found || isTerminalStatus(cur.Status) || cur.Status == core.InstanceStatusCompensating ||
		e.compensationRecoveryQueued(inst.InstanceID) {
		return err
	}
	return e.handleCancellation(ctx, dv, cur)
}

// isTerminalStatus reports whether s is a terminal instance status (Finalization
// B4 idempotency set). Mirrors storage.isTerminalStatus and helpers_test.isTerminal.
func isTerminalStatus(s core.InstanceStatus) bool {
	switch s {
	case core.InstanceStatusCompleted, core.InstanceStatusFailed,
		core.InstanceStatusCancelled, core.InstanceStatusCompensated,
		core.InstanceStatusCompensationFailed:
		return true
	}
	return false
}

// cancellationRequested reads the instance's cancellation flag via the additive
// accessor. A storage that does not implement cancellationStore reports false
// (cancellation is a no-op for such adapters — none exist at M06).
func (e *Engine) cancellationRequested(ctx context.Context, instanceID core.InstanceID) (bool, error) {
	store, ok := e.storage.(cancellationStore)
	if !ok {
		return false, nil
	}
	flagged, err := store.CancellationRequested(ctx, instanceID)
	if err != nil {
		return false, fmt.Errorf("engine: read cancellation flag %s: %w", instanceID, err)
	}
	return flagged, nil
}

// handleCancellation is invoked once an instance's cancellation flag is observed
// set (either at the top of the tick, or after in-flight steps settle). It:
//
//   - terminally fails any retry-waiting steps (StepFailed{retrying:false},
//     removing them from current_steps, NO WorkflowFailed — a cancelled retry is
//     not a workflow failure, EDR-011 §8-adjacent reading);
//   - abandons all pending activations (no step activates, B4 step 3);
//   - when current_steps has drained, finalizes: WorkflowCancelled{reason}
//     (default) or the compensation plan (--compensate).
//
// The caller has joined dispatch and reconciled durable starts. Remaining
// current steps mean the evidence was insufficient to finalize cancellation.
func (e *Engine) handleCancellation(ctx context.Context, dv *defView, inst core.WorkflowInstance) error {
	// Terminally fail retry-waiting steps (they are in current_steps but will
	// never be re-dispatched under cancellation).
	for _, stepID := range e.scheduledRetrySteps(inst.InstanceID, inst.CurrentSteps) {
		attempt := e.retryAttempt(inst.InstanceID, stepID)
		e.clearRetry(inst.InstanceID, stepID)
		serr := core.StepError{Code: "cancelled", Message: "step cancelled while awaiting retry"}
		if err := e.emitStepFailed(ctx, inst, stepID, attempt, serr, false); err != nil {
			return err
		}
		e.markFailed(inst.InstanceID, stepID) // B-4: never re-activate a cancelled retry.
		e.log().Info("settle", "instance_id", string(inst.InstanceID), "step_id", stepID, "outcome", "cancelled")
	}
	e.dropAllPending(inst.InstanceID)

	cur, found, err := e.getInstance(ctx, inst.InstanceID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	if len(cur.CurrentSteps) != 0 {
		return fmt.Errorf("engine: cancellation cannot reconcile current steps %v for %s", cur.CurrentSteps, cur.InstanceID)
	}
	return e.finalizeCancellation(ctx, dv, cur)
}

// finalizeCancellation emits the terminal cancellation events once current_steps
// has drained (Finalization B4 steps 4/5). compensate=true reuses the
// compensation machinery WITHOUT a prior WorkflowFailed (B4 step 4).
func (e *Engine) finalizeCancellation(ctx context.Context, dv *defView, inst core.WorkflowInstance) error {
	store, ok := e.storage.(cancellationStore)
	if !ok {
		return errors.New("engine: cancel: cannot read durable intent")
	}
	reason, compensate, requested, err := store.CancellationIntent(ctx, inst.InstanceID)
	if err != nil || !requested {
		return err
	}
	if compensate && dv != nil && dv.def.Compensation != nil && len(completedSet(inst)) > 0 {
		return e.runCompensation(ctx, dv, inst, "")
	}
	return e.emitWorkflowCancelled(ctx, inst, reason)
}
