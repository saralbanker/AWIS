package engine

import (
	"context"
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
)

func TestLA_CompensationRestartUsesUndoEvidence(t *testing.T) {
	for _, mode := range []string{"resume", "ambiguous", "spent"} {
		t.Run(mode, func(t *testing.T) {
			run := newLACompRun()
			def := compDef()
			store, fault := laSetup(t, def)
			clk := newFakeClock(engineStart, 10*time.Millisecond)
			ids := laIDs()
			first := laEngine(fault, clk, ids, 1, run.handlers...)
			id := laSubmit(t, first, def.ID)
			ctx := t.Context()

			// Persist the opening decision but fail its projection. No undo has run.
			fault.arm(laFault{op: laOpUpsertInstance, nth: 1, status: core.InstanceStatusCompensating})
			laWantInjected(t, laTickUntilTripped(t, first, fault))
			events := laEvents(t, store, id)
			bracket, _ := terminalFenceState(events)
			if bracket == nil || bracket.EventType != core.EventTypeWorkflowCompensating || run.undoOrder() != "" {
				t.Fatalf("wanted a durable opener and zero undos, got %v %q", bracket, run.undoOrder())
			}
			inst := laInstance(t, store, id)
			if err := first.project(ctx, *bracket, inst.DefinitionID, inst.DefinitionVersion); err != nil {
				t.Fatal(err)
			}
			// Simulate interruption after one undo's side effect, with or without its receipt.
			for index, step := range def.Compensation.Steps {
				if step.StepID != "c" {
					continue
				}
				start, done := undoMarkers(*bracket, step.StepID, index)
				if err := first.writeUndoMarker(ctx, start); err != nil {
					t.Fatal(err)
				}
				if err := first.runUndo(ctx, inst, step, first.runners[core.StepTypeNative]); err != nil {
					t.Fatalf("undo c: %v", err)
				}
				if mode != "ambiguous" {
					if err := first.writeUndoMarker(ctx, done); err != nil {
						t.Fatal(err)
					}
				}
			}
			if mode == "spent" {
				if allowed, err := store.UseWorkflowRecoveryAttempt(ctx, id, "old-worker", clk.now()); err != nil || !allowed {
					t.Fatalf("reserve retry: %t %v", allowed, err)
				}
			}
			restarted := laEngine(fault, clk, ids, 1, run.handlers...)
			if err := restarted.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			wantStatus, wantOrder := core.InstanceStatusCompensationFailed, "undo-c"
			if mode == "resume" {
				wantStatus, wantOrder = core.InstanceStatusCompensated, "undo-c,undo-b,undo-a"
			}
			laCheck(t, store, id, mode, wantStatus)
			if got := run.undoOrder(); got != wantOrder {
				t.Fatalf("undos=%q, want %q", got, wantOrder)
			}
			events = laEvents(t, store, id)
			if laCount(events, core.EventTypeWorkflowCompensating) != 1 {
				t.Fatalf("duplicate opening event: %v", events)
			}
			if mode != "resume" {
				last, _ := terminalFenceState(events)
				var payload workflowCompensationFailedPayload
				decodePayload(t, *last, &payload)
				if payload.Error.Code != "recovery_stopped" || payload.Error.Details["crash_point"] != "compensation_interrupted" {
					t.Fatalf("missing recovery stop evidence: %+v", payload)
				}
				for _, key := range []string{"projection_version", "step_claims", "undo_markers", "events", "worker", "timestamp"} {
					if _, ok := payload.Error.Details[key]; !ok {
						t.Fatalf("missing recovery evidence %s: %+v", key, payload)
					}
				}
			}
		})
	}
}

func TestLA_CompensationRecoveryDurableClosure(t *testing.T) {
	for _, fault := range []laFault{
		{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeWorkflowCompensating, model: laModelAckLost},
		{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeWorkflowCompensated, model: laModelAckLost},
		{op: laOpUpsertInstance, nth: 1, status: core.InstanceStatusCompensating},
		{op: laOpUpsertInstance, nth: 1, status: core.InstanceStatusCompensated},
	} {
		t.Run(string(fault.op)+"/"+string(fault.eventType)+string(fault.status), func(t *testing.T) {
			run := newLACompRun()
			store, id, _, _ := laDrive(t, compDef(), &fault, true, run.handlers...)
			laCheck(t, store, id, "compensation", core.InstanceStatusCompensated)
			events := laEvents(t, store, id)
			if run.undoOrder() != "undo-c,undo-b,undo-a" ||
				laCount(events, core.EventTypeWorkflowCompensating) != 1 ||
				laCount(events, core.EventTypeWorkflowCompensated) != 1 {
				t.Fatalf("unexpected closure, undos=%q events=%v", run.undoOrder(), events)
			}
			audit, err := store.ListAudit(context.Background(), 20)
			if err != nil {
				t.Fatal(err)
			}
			var attempts int
			for _, row := range audit {
				if row.EventType == "RecoveryAttempt" {
					attempts++
				}
			}
			if attempts > 1 {
				t.Fatalf("recovery attempts=%d", attempts)
			}
		})
	}
}
