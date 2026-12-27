package checkout

import (
	"errors"
	"fmt"
	"sync"

	wf "github.com/awis/awis/examples/generation/checkout/generated"
	"github.com/awis/awis/sdk"
)

// manualCheckout implements synchronous application orchestration. It shares the
// adapter and data contracts so the comparison measures orchestration effort.
type manualCheckout struct {
	mu    sync.Mutex
	store *fixtureStore
	prior map[string]manualResult
}

type manualResult struct {
	input    wf.Inputs
	id       string
	receipt  string
	failedAt string
	err      error
}

func (m *manualCheckout) run(key string, input wf.Inputs) manualResult {
	if key == "" || len(key) > 128 {
		return manualResult{err: errors.New("request key must contain 1–128 bytes")}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if prior, found := m.prior[key]; found {
		if prior.input != input {
			return manualResult{err: errManualConflict}
		}
		return prior
	}
	result := m.execute(fmt.Sprintf("manual-%d", len(m.prior)+1), input)
	m.prior[key] = result
	return result
}

var errManualConflict = errors.New("request key already used with different inputs")

func (m *manualCheckout) execute(id string, input wf.Inputs) (result manualResult) {
	result.id, result.input = id, input
	sc := sdk.StepContext{InstanceID: id, Attempt: 1}
	fail := func(step string, err error) manualResult {
		result.failedAt, result.err = step, err
		return result
	}
	valid, err := m.store.Validate(sc, wf.ValidateInput{Customer: input.Customer, Cart: input.Cart, Scenario: input.Scenario})
	if err != nil {
		return fail("validate", err)
	}
	price, err := m.store.Price(sc, wf.PriceInput{Cart: valid.Cart})
	if err != nil {
		return fail("price", err)
	}
	reserve, err := m.store.Reserve(sc, wf.ReserveInput{Cart: valid.Cart})
	if err != nil {
		return fail("reserve", err)
	}
	pay, err := m.store.Pay(sc, wf.PayInput{Reservation: reserve.Reservation, Total: price.Total, Scenario: input.Scenario})
	if err != nil {
		return fail("pay", err)
	}
	persist, err := m.store.Persist(sc, wf.PersistInput{
		Customer: valid.Customer, Reservation: reserve.Reservation, Payment: pay.Payment, Total: price.Total, Scenario: input.Scenario,
	})
	if err != nil {
		return fail("persist", err)
	}
	receipt, err := m.store.Receipt(sc, wf.ReceiptInput{Order: persist.Order, Scenario: input.Scenario})
	if err != nil {
		return fail("receipt", err)
	}
	result.receipt = receipt.Receipt
	return result
}
