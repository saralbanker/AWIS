package engine

import (
	"errors"
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
)

func TestLA_ParkedRecoveryReconcilesMissingStart(t *testing.T) {
	for _, restart := range []bool{false, true} {
		name := "live"
		if restart {
			name = "restart"
		}
		t.Run(name, func(t *testing.T) {
			wait := signalStep("w", "go")
			if restart {
				wait.WaitSignal.Timeout = "1ms"
			}
			def := c6SiblingDef(wait)
			store, fault := laSetup(t, def)
			clk, ids := newFakeClock(engineStart, time.Millisecond), laIDs()
			native := &stepHandler{id: "la_b1"}
			var undo c5Undo
			handlers := []core.StepHandler{&stepHandler{id: "la_root"}, native, undo.handler("undo-root")}
			run := laEngine(fault, clk, ids, 2, handlers...)
			id := laSubmit(t, run, def.ID)
			if err := run.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			fault.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeStepStarted, stepID: "b1", model: laModelAckLost})
			if restart {
				inst := laInstance(t, store, id)
				dv, err := run.defViewFor(t.Context(), inst)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := run.gatherDispatch(t.Context(), dv, inst); !errors.Is(err, errLAInjected) {
					t.Fatalf("start acknowledgement fault: %v", err)
				}
				laCheck(t, store, id, "crash prefix", core.InstanceStatusWaiting)
				run = laEngine(fault, clk, ids, 2, handlers...)
				if _, _, ok := run.Resolve(t.Context(), id, "go"); ok {
					t.Fatal("parked sibling was eligible before the missing start was reconciled")
				}
				if err := run.Signal(t.Context(), id, "go", nil); err != nil {
					t.Fatal(err)
				}
				due, err := store.ListDueWaitRecords(t.Context(), clk.now())
				if err != nil || len(due) != 1 {
					t.Fatalf("expected one due timeout at the cut, got %v, %v", due, err)
				}
				fault.arm(laFault{op: laOpUpsertInstance, nth: 1, status: core.InstanceStatusWaiting})
				if err := run.Tick(t.Context()); !errors.Is(err, errLAInjected) {
					t.Fatalf("start repair projection fault: %v", err)
				}
				if laCount(laEvents(t, store, id), core.EventTypeSignalReceived) != 0 {
					t.Fatal("signal advanced after a failed start repair")
				}
				if _, found, err := store.GetWaitRecord(t.Context(), id, "w"); err != nil || !found {
					t.Fatalf("timeout removed the wait after failed repair: found=%t, err=%v", found, err)
				}
			} else if err := run.Tick(t.Context()); !errors.Is(err, errLAInjected) {
				t.Fatalf("start acknowledgement fault: %v", err)
			}
			if err := run.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			laCheck(t, store, id, name, core.InstanceStatusCompensated)
			events := laEvents(t, store, id)
			var p workflowFailedPayload
			decodePayload(t, findEvent(t, events, core.EventTypeWorkflowFailed, ""), &p)
			if p.StepID != "b1" || p.Error.Code != "worker_crash" || laCalls(native) != 0 || undo.calls() != "undo-root" {
				t.Fatalf("failure=%+v native calls=%d undos=%q", p, laCalls(native), undo.calls())
			}
			wantFaults := 1
			if restart {
				wantFaults++
			}
			if fault.trippedCount() != wantFaults {
				t.Fatalf("faults=%d, want %d", fault.trippedCount(), wantFaults)
			}
		})
	}
}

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
