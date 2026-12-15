package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/storage"
)

func (e *Engine) recoverParkedFailure(ctx context.Context, store compensationRecoveryStore, dv *defView, inst core.WorkflowInstance, failure committedFailure) error {
	events, err := e.storage.ReadEvents(ctx, inst.InstanceID, 0)
	if err != nil {
		return err
	}
	if hasWorkflowTerminal(events, -1) {
		return e.applyLoggedTerminal(ctx, inst, events)
	}
	if e.parkedRecoveryStopped[inst.InstanceID] {
		return nil
	}
	point := "parked_route_unfinished"
	if failure.err.Code == "signal_timeout" {
		point = "timeout_route_lost"
	}
	e.recoveryEvidence(ctx, store, inst, events, point, nil)
	permitted, err := e.reserveRecoveryAttempt(ctx, store, inst.InstanceID)
	if err == nil && !permitted {
		err = errors.New("parked route recovery attempt already used")
	}
	if err != nil {
		return e.stopParkedRecovery(ctx, store, inst, point, err)
	}
	for _, event := range events {
		if event.SequenceNum == failure.seq && slices.Contains(inst.CurrentSteps, failure.stepID) {
			if err := e.project(ctx, event, inst.DefinitionID, inst.DefinitionVersion); err != nil {
				return e.stopParkedRecovery(ctx, store, inst, point, err)
			}
			break
		}
	}
	if err := e.emitWorkflowFailed(ctx, inst, failure.stepID, failure.err); err != nil {
		if errors.Is(err, storage.ErrExecutionDecided) {
			return nil
		}
		return e.stopParkedRecovery(ctx, store, inst, point, err)
	}
	if err := e.maybeCompensate(ctx, dv, inst, failure.stepID); err != nil {
		// Compensation recovery shares the same durable budget.
		return err
	}
	return nil
}

func (e *Engine) stopParkedRecovery(ctx context.Context, store compensationRecoveryStore, inst core.WorkflowInstance, point string, cause error) error {
	events, err := e.storage.ReadEvents(ctx, inst.InstanceID, 0)
	if err != nil {
		e.markParkedRecoveryStopped(inst.InstanceID)
		e.log().Error("parked recovery stop: cannot read event log", "instance_id", inst.InstanceID, "error", errors.Join(cause, err))
		return errors.Join(cause, err)
	}
	if hasWorkflowTerminal(events, -1) {
		// The outcome is already durable. The caller applies the terminal fence.
		return cause
	}
	details := e.recoveryEvidence(ctx, store, inst, events, point, cause)
	err = e.emitWorkflowFailed(ctx, inst, "", core.StepError{
		Code: "recovery_stopped", Message: fmt.Sprintf("workflow recovery stopped at %s", point), Details: details,
	})
	if err != nil {
		e.markParkedRecoveryStopped(inst.InstanceID)
	}
	return errors.Join(cause, err)
}

func (e *Engine) markParkedRecoveryStopped(id core.InstanceID) {
	if e.parkedRecoveryStopped == nil {
		e.parkedRecoveryStopped = make(map[core.InstanceID]bool)
	}
	e.parkedRecoveryStopped[id] = true
}
