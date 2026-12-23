package checkout

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	wf "github.com/awis/awis/examples/generation/checkout/generated"
	"github.com/awis/awis/sdk"
)

type line struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

type order struct {
	Customer, Payment string
	Total             int
	Items             []line
}

type fixtureStore struct {
	prices       map[string]int
	stock        map[string]int
	reservations map[string][]line
	payments     map[string]int
	orders       map[string]order
	voids        int
}

var _ wf.Adapter = (*fixtureStore)(nil)

func newFixtureStore() *fixtureStore {
	return &fixtureStore{
		prices:       map[string]int{"notebook": 1250, "pencil": 175},
		stock:        map[string]int{"notebook": 3, "pencil": 8},
		reservations: make(map[string][]line),
		payments:     make(map[string]int),
		orders:       make(map[string]order),
	}
}

func (s *fixtureStore) Validate(_ sdk.StepContext, in wf.ValidateInput) (wf.ValidateOutput, error) {
	customer := strings.TrimSpace(in.Customer)
	if customer != "C-100" {
		return wf.ValidateOutput{}, errors.New("unknown customer")
	}
	switch in.Scenario {
	case "ok", "decline", "persist-error", "receipt-error":
	default:
		return wf.ValidateOutput{}, errors.New("unknown fixture scenario")
	}
	var cart []line
	if err := json.Unmarshal([]byte(in.Cart), &cart); err != nil || len(cart) == 0 || len(cart) > 20 {
		return wf.ValidateOutput{}, errors.New("invalid cart")
	}
	seen := make(map[string]bool)
	for _, item := range cart {
		if s.prices[item.SKU] == 0 || item.Quantity < 1 || item.Quantity > 100 || seen[item.SKU] {
			return wf.ValidateOutput{}, errors.New("invalid cart line")
		}
		seen[item.SKU] = true
	}
	canonical, err := json.Marshal(cart)
	return wf.ValidateOutput{Customer: customer, Cart: string(canonical)}, err
}

func (s *fixtureStore) Price(_ sdk.StepContext, in wf.PriceInput) (wf.PriceOutput, error) {
	var cart []line
	if err := json.Unmarshal([]byte(in.Cart), &cart); err != nil {
		return wf.PriceOutput{}, err
	}
	total := 0
	for _, item := range cart {
		total += s.prices[item.SKU] * item.Quantity
	}
	return wf.PriceOutput{Total: strconv.Itoa(total)}, nil
}

func (s *fixtureStore) Reserve(sc sdk.StepContext, in wf.ReserveInput) (wf.ReserveOutput, error) {
	var cart []line
	if err := json.Unmarshal([]byte(in.Cart), &cart); err != nil {
		return wf.ReserveOutput{}, err
	}
	for _, item := range cart {
		if s.stock[item.SKU] < item.Quantity {
			return wf.ReserveOutput{}, errors.New("out of stock")
		}
	}
	for _, item := range cart {
		s.stock[item.SKU] -= item.Quantity
	}
	s.reservations[sc.InstanceID] = cart
	return wf.ReserveOutput{Reservation: sc.InstanceID}, nil
}

func (s *fixtureStore) Pay(_ sdk.StepContext, in wf.PayInput) (wf.PayOutput, error) {
	if in.Scenario == "decline" {
		s.release(in.Reservation)
		return wf.PayOutput{}, errors.New("simulated payment declined")
	}
	total, err := strconv.Atoi(in.Total)
	if err != nil || total <= 0 {
		s.release(in.Reservation)
		return wf.PayOutput{}, errors.New("invalid payment total")
	}
	s.payments[in.Reservation] = total
	return wf.PayOutput{Payment: in.Reservation}, nil
}

func (s *fixtureStore) Persist(_ sdk.StepContext, in wf.PersistInput) (wf.PersistOutput, error) {
	total := s.payments[in.Payment]
	if in.Scenario == "persist-error" || total <= 0 || strconv.Itoa(total) != in.Total || in.Payment != in.Reservation {
		// This fixture fails before writing an order. A real ambiguous write
		// requires reconciliation before voiding the payment.
		if _, found := s.payments[in.Payment]; found {
			delete(s.payments, in.Payment)
			s.voids++
		}
		s.release(in.Reservation)
		return wf.PersistOutput{}, errors.New("simulated order write failed")
	}
	s.orders[in.Reservation] = order{
		Customer: in.Customer, Payment: in.Payment, Total: total, Items: s.reservations[in.Reservation],
	}
	delete(s.reservations, in.Reservation) // Commit reserved stock.
	return wf.PersistOutput{Order: in.Reservation}, nil
}

func (s *fixtureStore) Receipt(_ sdk.StepContext, in wf.ReceiptInput) (wf.ReceiptOutput, error) {
	if in.Scenario == "receipt-error" {
		return wf.ReceiptOutput{}, errors.New("simulated receipt failed after commit")
	}
	value, err := s.receiptFor(in.Order)
	return wf.ReceiptOutput{Receipt: value}, err
}

func (s *fixtureStore) release(reservation string) {
	for _, item := range s.reservations[reservation] {
		s.stock[item.SKU] += item.Quantity
	}
	delete(s.reservations, reservation)
}

func (s *fixtureStore) receiptFor(id string) (string, error) {
	stored, found := s.orders[id]
	if !found {
		return "", errors.New("order missing")
	}
	return fmt.Sprintf("Order %s for %s: USD %d.%02d", id, stored.Customer, stored.Total/100, stored.Total%100), nil
}
