package engine

import (
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
)

func TestLA_ParkedRecoveryStartupCompletesDurableDecision(t *testing.T) {
	for _, model := range []string{"before_terminal", "terminal_ack_lost"} {
		t.Run(model, func(t *testing.T) {
			def := c6SiblingDef(signalStep("w", "go"))
			store, fault := laSetup(t, def)
			clock := newFakeClock(engineStart, 10*time.Millisecond)
			ids := laIDs()
			var undo c5Undo
			handlers := []core.StepHandler{
				&stepHandler{id: "la_root"}, &stepHandler{id: "la_b1", err: errLAHandler},
				undo.handler("undo-root"), undo.handler("undo-w"), undo.handler("undo-b1"),
			}
			first := laEngine(fault, clock, ids, 2, handlers...)
			ctx := t.Context()
			id := laSubmit(t, first, def.ID)
			if err := first.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			inst := laInstance(t, store, id)
			dv, err := first.defViewFor(ctx, inst)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := first.gatherDispatch(ctx, dv, inst); err != nil {
				t.Fatal(err)
			}
			inst = laInstance(t, store, id)
			cause := core.StepError{Code: "handler_error", Message: "committed failure"}
			if err := first.emitStepFailed(ctx, inst, "b1", 1, cause, false); err != nil {
				t.Fatal(err)
			}
			if model == "terminal_ack_lost" {
				fault.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeWorkflowFailed, model: laModelAckLost})
				if err := first.emitWorkflowFailed(ctx, inst, "b1", cause); err == nil || fault.trippedCount() != 1 {
					t.Fatalf("failed to simulate lost acknowledgement: %v", err)
				}
			}
			if status := laInstance(t, store, id).Status; status != core.InstanceStatusWaiting {
				t.Fatalf("precondition: status=%s, want waiting", status)
			}
			fresh := laEngine(fault, clock, ids, 2, handlers...)
			if err := fresh.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			laCheck(t, store, id, model, core.InstanceStatusCompensated)
			events := laEvents(t, store, id)
			failed := laWorkflowFailedPayloads(t, events)
			if len(failed) != 1 || failed[0].StepID != "b1" || failed[0].Error.Code != "handler_error" || undo.calls() != "undo-root" {
				t.Fatalf("unexpected restart outcome: failures=%+v undos=%q", failed, undo.calls())
			}
		})
	}
}
