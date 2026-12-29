// Package reservation demonstrates local, simulated resource holds.
// One account models one active booking, with no external effects.
package reservation

import (
	"errors"
	"sync"

	workflow "github.com/awis/awis/examples/reservation/generated"
	"github.com/awis/awis/sdk"
)

type Account struct {
	mu            sync.Mutex
	seat, receipt string
}

var _ workflow.Adapter = (*Account)(nil)

func (a *Account) Holds() (seat, receipt string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.seat, a.receipt
}

func (a *Account) HoldSeat(_ sdk.StepContext, in workflow.HoldSeatInput) (workflow.HoldSeatOutput, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.Guest == "" || a.seat != "" {
		return workflow.HoldSeatOutput{}, errors.New("seat unavailable or guest missing")
	}
	a.seat = "A1/" + in.Guest
	return workflow.HoldSeatOutput{Seat: a.seat, Held: true}, nil
}

func (a *Account) LockVoucher(_ sdk.StepContext, in workflow.LockVoucherInput) (workflow.LockVoucherOutput, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.Seat == "" || in.Seat != a.seat || a.receipt != "" || in.Voucher != "PASS" {
		return workflow.LockVoucherOutput{}, errors.New("invalid voucher or seat")
	}
	a.receipt = in.Seat + "/PASS"
	return workflow.LockVoucherOutput{Receipt: a.receipt}, nil
}

func (*Account) Confirm(_ sdk.StepContext, in workflow.ConfirmInput) (workflow.ConfirmOutput, error) {
	if !in.Approved {
		return workflow.ConfirmOutput{}, errors.New("guest declined")
	}
	return workflow.ConfirmOutput{Ticket: "ticket/" + in.Receipt}, nil
}

func (a *Account) UndoLockVoucher(_ sdk.StepContext, out workflow.LockVoucherOutput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.receipt == "" || a.receipt != out.Receipt {
		return errors.New("voucher receipt mismatch")
	}
	a.receipt = ""
	return nil
}

func (a *Account) UndoHoldSeat(_ sdk.StepContext, out workflow.HoldSeatOutput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !out.Held || out.Seat == "" || out.Seat != a.seat || a.receipt != "" {
		return errors.New("seat mismatch or voucher still locked")
	}
	a.seat = ""
	return nil
}
