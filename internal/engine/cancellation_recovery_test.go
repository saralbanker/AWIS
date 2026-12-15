package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/storage"
)

type cancellationExitStore struct{ *storage.SQLiteStorage }

func (s *cancellationExitStore) DeleteWaitRecordsByInstance(ctx context.Context, id core.InstanceID) error {
	if err := s.SQLiteStorage.DeleteWaitRecordsByInstance(ctx, id); err != nil {
		return err
	}
	os.Exit(cutExit)
	return nil
}

func TestCancellationDeleteWaitExitWorker(t *testing.T) {
	dir := os.Getenv("AWIS_CANCEL_EXIT_DIR")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	clock := newManualClock(engineStart)
	_, store := openCrashDB(t, dir, clock.now)
	run := laEngine(&cancellationExitStore{store}, newFakeClock(engineStart, time.Millisecond), laIDs(), 1)
	if err := run.Cancel(t.Context(), core.InstanceID(os.Getenv("AWIS_CANCEL_EXIT_ID")), "process exit", false); err != nil {
		t.Fatal(err)
	}
	t.Fatal("wait deletion cut was not reached")
}

func TestCancellationProcessExitAfterWaitDeletion(t *testing.T) {
	dir := t.TempDir()
	clock := newManualClock(engineStart)
	_, store := openCrashDB(t, dir, clock.now)
	def := cancellationRecoveryDef()
	if err := store.RegisterWorkflow(t.Context(), def); err != nil {
		t.Fatal(err)
	}
	clk, ids := newFakeClock(engineStart, 10*time.Millisecond), laIDs()
	successor := &stepHandler{id: "la_z"}
	handlers := []core.StepHandler{&stepHandler{id: "la_root"}, successor}
	first := laEngine(store, clk, ids, 1, handlers...)
	id := laSubmit(t, first, def.ID)
	for i := 0; i < 4 && laInstance(t, store, id).Status != core.InstanceStatusWaiting; i++ {
		if err := first.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if laInstance(t, store, id).Status != core.InstanceStatusWaiting {
		t.Fatal("workflow did not park")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCancellationDeleteWaitExitWorker$")
	cmd.Env = append(os.Environ(), "AWIS_CANCEL_EXIT_DIR="+dir, "AWIS_CANCEL_EXIT_ID="+string(id))
	out, err := cmd.CombinedOutput()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != cutExit {
		t.Fatalf("worker exit=%v output=%s", err, out)
	}
	_, found, err := store.GetWaitRecord(t.Context(), id, "w")
	if err != nil || found {
		t.Fatalf("wait after exit found=%t err=%v", found, err)
	}
	for i := 0; i < 3; i++ {
		fresh := laEngine(store, clk, ids, 1, handlers...)
		_ = fresh.Tick(t.Context())
	}
	evs := laEvents(t, store, id)
	if got := laInstance(t, store, id).Status; got != core.InstanceStatusCancelled {
		t.Fatalf("status=%s events=%s", got, laSummary(t, evs))
	}
	if laCount(evs, core.EventTypeStepFailed) != 1 || laCount(evs, core.EventTypeWorkflowCancelled) != 1 || laCount(evs, core.EventTypeWorkflowFailed) != 0 || laCalls(successor) != 0 {
		t.Fatalf("unexpected events=%s successor=%d", laSummary(t, evs), laCalls(successor))
	}
	var p workflowCancelledPayload
	decodePayload(t, findEvent(t, evs, core.EventTypeWorkflowCancelled, ""), &p)
	if p.Reason != "process exit" {
		t.Fatalf("reason=%q", p.Reason)
	}
}

type cancellationRecoveryFault struct {
	*laFaultStorage
	intentAck, deleteAck, reservationAck bool
}

func (s *cancellationRecoveryFault) UseWorkflowRecoveryAttempt(ctx context.Context, id core.InstanceID, worker string, at time.Time) (bool, error) {
	ok, err := s.laFaultStorage.UseWorkflowRecoveryAttempt(ctx, id, worker, at)
	if err == nil && ok && s.reservationAck {
		s.reservationAck = false
		return false, errLAInjected
	}
	return ok, err
}

func (s *cancellationRecoveryFault) TrySetCancellationIntent(ctx context.Context, id core.InstanceID, reason string, compensate bool) (bool, error) {
	inserted, err := s.laFaultStorage.TrySetCancellationIntent(ctx, id, reason, compensate)
	if err == nil && s.intentAck {
		s.intentAck = false
		return false, errLAInjected
	}
	return inserted, err
}

func (s *cancellationRecoveryFault) DeleteWaitRecordsByInstance(ctx context.Context, id core.InstanceID) error {
	err := s.laFaultStorage.DeleteWaitRecordsByInstance(ctx, id)
	if err == nil && s.deleteAck {
		s.deleteAck = false
		return errLAInjected
	}
	return err
}

func cancellationRecoveryDef() core.WorkflowDefinition {
	return core.WorkflowDefinition{
		SchemaVersion: 1, ID: "recovery.cancel", Version: "1.0.0", Namespace: "recovery", Name: "cancel",
		Triggers:     []core.Trigger{{Type: core.TriggerTypeManual, Config: map[string]any{}}},
		Steps:        []core.Step{nativeStep("root", "la_root"), signalStep("w", "go"), nativeStep("z", "la_z")},
		Transitions:  []core.Transition{{From: "root", To: "w"}, {From: "w", To: "z"}},
		Compensation: &core.CompensationPlan{Steps: []core.CompensationStep{{StepID: "root", UndoHandler: "undo-root"}}},
		InitialStep:  "root", FinalSteps: []string{"z"}, Metadata: map[string]any{},
	}
}

func TestCancellationExternalRequestAfterStartup(t *testing.T) {
	dir := t.TempDir()
	clock := newManualClock(engineStart)
	_, dispatcherStore := openCrashDB(t, dir, clock.now)
	_, requestStore := openCrashDB(t, dir, clock.now)
	def := cancellationRecoveryDef()
	if err := dispatcherStore.RegisterWorkflow(t.Context(), def); err != nil {
		t.Fatal(err)
	}
	clk, ids := newFakeClock(engineStart, time.Millisecond), laIDs()
	var undo c5Undo
	successor := &stepHandler{id: "la_z"}
	run := laEngine(dispatcherStore, clk, ids, 1, &stepHandler{id: "la_root"}, successor, undo.handler("undo-root"))
	id := laSubmit(t, run, def.ID)
	for range 2 {
		if err := run.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	laCheck(t, dispatcherStore, id, "before external request", core.InstanceStatusWaiting)
	if first, err := requestStore.TrySetCancellationIntent(t.Context(), id, "external", true); err != nil || !first {
		t.Fatalf("first=%t, err=%v", first, err)
	}
	if err := run.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	laCheck(t, dispatcherStore, id, "after external request", core.InstanceStatusCompensated)
	if got := undo.calls(); got != "undo-root" || laCalls(successor) != 0 {
		t.Fatalf("undos=%q successor calls=%d", got, laCalls(successor))
	}
	audit, err := dispatcherStore.ListAudit(t.Context(), 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range audit {
		if row.EventType == "RecoveryAttempt" {
			t.Fatal("live request spent the recovery budget")
		}
	}
}

func TestCancellationWaitingRecoveryAfterLostAcknowledgement(t *testing.T) {
	for _, compensate := range []bool{false, true} {
		for _, site := range []string{"intent", "delete_wait", "step_failed", "opener"} {
			t.Run(fmt.Sprintf("compensate=%t/%s", compensate, site), func(t *testing.T) {
				def := cancellationRecoveryDef()
				store, base := laSetup(t, def)
				fault := &cancellationRecoveryFault{laFaultStorage: base}
				clk, ids := newFakeClock(engineStart, 10*time.Millisecond), laIDs()
				var undo c5Undo
				successor := &stepHandler{id: "la_z"}
				handlers := []core.StepHandler{&stepHandler{id: "la_root"}, successor, undo.handler("undo-root")}
				first := laEngine(fault, clk, ids, 1, handlers...)
				id := laSubmit(t, first, def.ID)
				for i := 0; i < 4 && laInstance(t, store, id).Status != core.InstanceStatusWaiting; i++ {
					if err := first.Tick(t.Context()); err != nil {
						t.Fatal(err)
					}
				}
				if inst := laInstance(t, store, id); inst.Status != core.InstanceStatusWaiting {
					t.Fatalf("precondition: status %s", inst.Status)
				}
				_, found, err := store.GetWaitRecord(t.Context(), id, "w")
				if err != nil || !found {
					t.Fatalf("precondition: wait found=%t err=%v", found, err)
				}
				switch site {
				case "intent":
					fault.intentAck = true
				case "delete_wait":
					fault.deleteAck = true
				case "step_failed":
					base.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeStepFailed, stepID: "w", model: laModelAckLost})
				case "opener":
					typ := core.EventTypeWorkflowCancelled
					if compensate {
						typ = core.EventTypeWorkflowCompensating
					}
					base.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: typ, model: laModelAckLost})
				}
				if err := first.Cancel(t.Context(), id, "first reason", compensate); err == nil {
					t.Fatal("expected lost acknowledgement")
				}
				for i := 0; i < 4; i++ {
					fresh := laEngine(fault, clk, ids, 1, handlers...)
					_ = fresh.Tick(t.Context())
				}
				status := core.InstanceStatusCancelled
				if compensate {
					status = core.InstanceStatusCompensated
				}
				if got := laInstance(t, store, id).Status; got != status {
					t.Fatalf("status=%s want %s; events=%s", got, status, laSummary(t, laEvents(t, store, id)))
				}
				_, found, err = store.GetWaitRecord(t.Context(), id, "w")
				if err != nil || found {
					t.Fatalf("wait found=%t err=%v", found, err)
				}
				evs := laEvents(t, store, id)
				wantCancel, wantComp := 1, 0
				if compensate {
					wantCancel, wantComp = 0, 1
				}
				if laCount(evs, core.EventTypeStepFailed) != 1 || laCount(evs, core.EventTypeWorkflowFailed) != 0 || laCount(evs, core.EventTypeWorkflowCancelled) != wantCancel || laCount(evs, core.EventTypeWorkflowCompensating) != wantComp || laCount(evs, core.EventTypeWorkflowCompensated) != wantComp {
					t.Fatalf("unexpected events: %s", laSummary(t, evs))
				}
				pairs, _ := eventPairs(t, store, id)
				want := []pair{{core.EventTypeWorkflowStarted, ""}, {core.EventTypeStepStarted, "root"}, {core.EventTypeStepCompleted, "root"}, {core.EventTypeStepStarted, "w"}, {core.EventTypeStepFailed, "w"}}
				if compensate {
					want = append(want, pair{core.EventTypeWorkflowCompensating, ""}, pair{core.EventTypeWorkflowCompensated, ""})
				} else {
					want = append(want, pair{core.EventTypeWorkflowCancelled, ""})
				}
				assertPairs(t, pairs, want)
				claims, err := store.ListRecoveryClaims(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				for _, claim := range claims {
					if claim["step"] == "z" {
						t.Fatal("successor claimed")
					}
				}
				markers, err := store.ListRecoveryUndoMarkers(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				if len(markers) != 2*wantComp {
					t.Fatalf("undo receipts=%v", markers)
				}
				sf := findEvent(t, evs, core.EventTypeStepFailed, "w")
				var p struct {
					Error    core.StepError `json:"error"`
					Retrying bool           `json:"retrying"`
				}
				decodePayload(t, sf, &p)
				if p.Error.Code != "cancelled" || p.Retrying {
					t.Fatalf("step failure=%+v", p)
				}
				if !compensate {
					var p workflowCancelledPayload
					decodePayload(t, findEvent(t, evs, core.EventTypeWorkflowCancelled, ""), &p)
					if p.Reason != "first reason" {
						t.Fatalf("reason=%q", p.Reason)
					}
				}
				wantUndo := ""
				if compensate {
					wantUndo = "undo-root"
				}
				if got := undo.calls(); got != wantUndo {
					t.Fatalf("undos=%q want %q", got, wantUndo)
				}
				if laCalls(successor) != 0 {
					t.Fatalf("successor invoked %d times", laCalls(successor))
				}
				for _, ev := range evs {
					if ev.StepID == "z" && ev.EventType == core.EventTypeStepStarted {
						t.Fatal("successor started")
					}
				}
				audit, err := store.ListAudit(t.Context(), 100)
				if err != nil {
					t.Fatal(err)
				}
				attempts := 0
				for _, a := range audit {
					if a.EventType == "RecoveryAttempt" {
						attempts++
					}
				}
				if attempts > 1 {
					t.Fatalf("recovery attempts=%d", attempts)
				}
			})
		}
	}
}

func TestCancellationAfterWorkflowFailureAcknowledgementLoss(t *testing.T) {
	def := c6SiblingDef(signalStep("w", "go"))
	store, fault := laSetup(t, def)
	clk, ids := newFakeClock(engineStart, 10*time.Millisecond), laIDs()
	var undo c5Undo
	handlers := []core.StepHandler{&stepHandler{id: "la_root"}, &stepHandler{id: "la_b1", err: errLAHandler}, undo.handler("undo-root"), undo.handler("undo-w"), undo.handler("undo-b1")}
	first := laEngine(fault, clk, ids, 2, handlers...)
	id := laSubmit(t, first, def.ID)
	ctx := t.Context()
	if err := first.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	inst := laInstance(t, store, id)
	dv, err := first.defViewFor(ctx, inst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.gatherDispatch(ctx, dv, inst); err != nil {
		t.Fatal(err)
	}
	inst = laInstance(t, store, id)
	cause := core.StepError{Code: "handler_error", Message: "committed failure"}
	if err = first.emitStepFailed(ctx, inst, "b1", 1, cause, false); err != nil {
		t.Fatal(err)
	}
	fault.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeWorkflowFailed, model: laModelAckLost})
	if err = first.emitWorkflowFailed(ctx, inst, "b1", cause); err == nil || fault.trippedCount() != 1 {
		t.Fatalf("failure ack loss not injected: %v", err)
	}
	if got := laInstance(t, store, id).Status; got != core.InstanceStatusWaiting {
		t.Fatalf("precondition status=%s", got)
	}
	_ = first.Cancel(ctx, id, "too late", false)
	for i := 0; i < 4; i++ {
		fresh := laEngine(fault, clk, ids, 2, handlers...)
		_ = fresh.Tick(ctx)
	}
	evs := laEvents(t, store, id)
	if got := laInstance(t, store, id).Status; got != core.InstanceStatusCompensated {
		t.Fatalf("status=%s events=%s", got, laSummary(t, evs))
	}
	if laCount(evs, core.EventTypeWorkflowFailed) != 1 || laCount(evs, core.EventTypeWorkflowCancelled) != 0 || laCount(evs, core.EventTypeWorkflowCompensating) != 1 || laCount(evs, core.EventTypeWorkflowCompensated) != 1 || undo.calls() != "undo-root" {
		t.Fatalf("events=%s undos=%q", laSummary(t, evs), undo.calls())
	}
}

func TestCancellationRecoveryReservationAcknowledgementLossFencesWork(t *testing.T) {
	for _, compensate := range []bool{false, true} {
		t.Run(fmt.Sprintf("compensate=%t", compensate), func(t *testing.T) {
			def := cancellationRecoveryDef()
			store, base := laSetup(t, def)
			fault := &cancellationRecoveryFault{laFaultStorage: base}
			clk, ids := newFakeClock(engineStart, 10*time.Millisecond), laIDs()
			var undo c5Undo
			successor := &stepHandler{id: "la_z"}
			handlers := []core.StepHandler{&stepHandler{id: "la_root"}, successor, undo.handler("undo-root")}
			first := laEngine(fault, clk, ids, 1, handlers...)
			id := laSubmit(t, first, def.ID)
			for i := 0; i < 4 && laInstance(t, store, id).Status != core.InstanceStatusWaiting; i++ {
				if err := first.Tick(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if laInstance(t, store, id).Status != core.InstanceStatusWaiting {
				t.Fatal("workflow did not park")
			}
			fault.intentAck = true
			if err := first.Cancel(t.Context(), id, "stop", compensate); err == nil {
				t.Fatal("expected intent acknowledgement loss")
			}
			before := laEvents(t, store, id)
			fault.reservationAck = true
			for i := 0; i < 4; i++ {
				fresh := laEngine(fault, clk, ids, 1, handlers...)
				if i == 1 {
					_ = fresh.Cancel(t.Context(), id, "later", !compensate)
				}
				_ = fresh.Tick(t.Context())
			}
			after := laEvents(t, store, id)
			if len(after) != len(before) {
				t.Fatalf("events added after uncertain reservation: before=%s after=%s", laSummary(t, before), laSummary(t, after))
			}
			if undo.calls() != "" || laCalls(successor) != 0 {
				t.Fatalf("effect after stop: undo=%q successor=%d", undo.calls(), laCalls(successor))
			}
			_, found, err := store.GetWaitRecord(t.Context(), id, "w")
			if err != nil || !found {
				t.Fatalf("wait found=%t err=%v", found, err)
			}
			audit, err := store.ListAudit(t.Context(), 100)
			if err != nil {
				t.Fatal(err)
			}
			attempts, evidence := 0, 0
			for _, row := range audit {
				if row.EventType == "RecoveryAttempt" {
					attempts++
				}
				if row.EventType == "RecoveryEvidence" {
					evidence++
				}
			}
			if attempts != 1 || evidence == 0 {
				t.Fatalf("audit attempts=%d evidence=%d", attempts, evidence)
			}
		})
	}
}
