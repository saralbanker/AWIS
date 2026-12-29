package reservation_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/awis/awis/examples/reservation"
	workflow "github.com/awis/awis/examples/reservation/generated"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type observedAccount struct {
	reservation.Account
	failUnlock bool
	calls      []string
}

func (a *observedAccount) UndoHoldSeat(sc sdk.StepContext, out workflow.HoldSeatOutput) error {
	a.calls = append(a.calls, sc.StepID)
	if sc.Attempt != 1 || out.Seat != "A1/Lia" || !out.Held {
		return errors.New("wrong seat receipt")
	}
	return a.Account.UndoHoldSeat(sc, out)
}

func (a *observedAccount) UndoLockVoucher(sc sdk.StepContext, out workflow.LockVoucherOutput) error {
	a.calls = append(a.calls, sc.StepID)
	if sc.Attempt != 1 || out.Receipt != "A1/Lia/PASS" || a.failUnlock {
		return errors.New("failed voucher release")
	}
	return a.Account.UndoLockVoucher(sc, out)
}

// The workshop has one seat. A valid pass is locked until consent. A refusal
// or a cancellation with compensation must restore both resources. Plain
// cancellation and failed release require manual reconciliation.
func TestWorkshopReservation(t *testing.T) {
	const (
		success   = sdk.InstanceStatusCompleted
		failed    = sdk.InstanceStatusFailed
		cancelled = sdk.InstanceStatusCancelled
		undone    = sdk.InstanceStatusCompensated
		manual    = sdk.InstanceStatus("compensation_failed")
	)
	reverse := []string{"lock-voucher", "hold-seat"}
	for _, tc := range []struct {
		name, guest, voucher string
		status               sdk.InstanceStatus
		calls                []string
		retained             bool
	}{
		{"accept", "Lia", "PASS", success, nil, true},
		{"no-guest", "", "PASS", failed, nil, false},
		{"invalid", "Lia", "expired", undone, []string{"hold-seat"}, false},
		{"decline", "Lia", "PASS", undone, reverse, false},
		{"cancel-and-undo", "Lia", "PASS", undone, reverse, false},
		{"cancel-only", "Lia", "PASS", cancelled, nil, true},
		{"unlock-failure", "Lia", "PASS", manual, []string{"lock-voucher"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			a := &observedAccount{failUnlock: tc.status == manual}
			s, err := workflow.Open(ctx, a)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := s.Close(); err != nil {
					t.Error(err)
				}
			}()
			input := workflow.Inputs{Guest: tc.guest, Voucher: tc.voucher}
			id, err := s.Submit(ctx, "order", input)
			if err != nil {
				t.Fatal(err)
			}
			state, err := s.Drive(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.guest != "" && tc.voucher == "PASS" {
				if state.Status != sdk.InstanceStatusWaiting {
					t.Fatalf("before consent got %s", state.Status)
				}
				if seat, receipt := a.Holds(); seat != "A1/Lia" || receipt != "A1/Lia/PASS" {
					t.Fatalf("before consent got %q %q", seat, receipt)
				}
				switch tc.name {
				case "cancel-only":
					err = s.Cancel(ctx, id, "reschedule")
				case "cancel-and-undo":
					err = s.CancelAndCompensate(ctx, id, "reschedule")
				default:
					err = s.SignalConsent(ctx, id, workflow.ConsentOutput{Approved: tc.name == "accept"})
				}
				if err != nil {
					t.Fatal(err)
				}
				state, err = s.Drive(ctx, id)
			}
			if err != nil || state.Status != tc.status {
				t.Fatalf("end got %s %v, want %s", state.Status, err, tc.status)
			}
			result, err := workflow.ReadResult(state)
			if tc.status == success {
				if err != nil || result.Confirm == nil || result.Confirm.Ticket != "ticket/A1/Lia/PASS" {
					t.Fatalf("ticket %+v %v", result, err)
				}
			} else if err == nil {
				t.Error("returned a ticket for unsuccessful booking")
			}
			if again, err := s.Submit(ctx, "order", input); again != id || err != nil {
				t.Fatalf("resubmission %s, %v", again, err)
			}
			if _, err = s.Drive(ctx, id); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(a.calls, tc.calls) {
				t.Fatalf("undo order %v, want %v", a.calls, tc.calls)
			}
			seat, receipt := a.Holds()
			if tc.retained && (seat != "A1/Lia" || receipt != "A1/Lia/PASS") || !tc.retained && (seat != "" || receipt != "") {
				t.Fatalf("unexpected holds %q %q", seat, receipt)
			}
			events, err := s.Events(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.status == manual {
				failures, err := workflowhost.Failures(events)
				if err != nil || len(failures) != 3 || failures[0].StepID != "confirm" || failures[2].StepID != "lock-voucher" || failures[2].Event != sdk.EventTypeWorkflowCompensationFailed || failures[2].Message != "failed voucher release" {
					t.Fatalf("failure details %+v %v", failures, err)
				}
			}
			if tc.status == undone || tc.status == manual {
				n := len(events)
				last := sdk.EventTypeWorkflowCompensated
				if tc.status == manual {
					last = sdk.EventTypeWorkflowCompensationFailed
				}
				if n < 2 || events[n-2].EventType != sdk.EventTypeWorkflowCompensating || events[n-1].EventType != last {
					t.Fatalf("invalid compensation bracket %v", events)
				}
				if tc.name != "cancel-and-undo" && (n < 3 || events[n-3].EventType != sdk.EventTypeWorkflowFailed) {
					t.Error("missing failure before compensation")
				}
			}
		})
	}
}
