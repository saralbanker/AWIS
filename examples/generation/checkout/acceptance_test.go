package checkout

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"

	wf "github.com/awis/awis/examples/generation/checkout/generated"
	"github.com/awis/awis/sdk"
)

const cart = `[{"sku":"notebook","quantity":1},{"sku":"pencil","quantity":2}]`

type result struct {
	id, receipt, failedAt string
}

type runCheckout func(string, wf.Inputs) result

// These application expectations are maintained independently of the generator.
func TestCheckoutEquivalence(t *testing.T) {
	for _, implementation := range []string{"generated", "handwritten"} {
		t.Run(implementation, func(t *testing.T) {
			for _, tc := range []struct {
				name, cart, customer, scenario, failedAt           string
				stockNotebook, stockPencil, charges, orders, voids int
			}{
				{"paid", cart, " C-100 ", "ok", "", 2, 6, 1, 1, 0},
				{"bad-customer", cart, "unknown", "ok", "validate", 3, 8, 0, 0, 0},
				{"bad-cart", `[{"sku":"pencil","quantity":0}]`, "C-100", "ok", "validate", 3, 8, 0, 0, 0},
				{"empty-cart", "[]", "C-100", "ok", "validate", 3, 8, 0, 0, 0},
				{"insufficient-stock", `[{"sku":"pencil","quantity":1},{"sku":"notebook","quantity":4}]`, "C-100", "ok", "reserve", 3, 8, 0, 0, 0},
				{"payment-declined", cart, "C-100", "decline", "pay", 3, 8, 0, 0, 0},
				{"write-rejected", cart, "C-100", "persist-error", "persist", 3, 8, 0, 0, 1},
				{"receipt-recovery", cart, "C-100", "receipt-error", "receipt", 2, 6, 1, 1, 0},
			} {
				t.Run(tc.name, func(t *testing.T) {
					store := newFixtureStore()
					run, submitConflict := checkoutRunner(t, implementation, store)
					input := wf.Inputs{Customer: tc.customer, Cart: tc.cart, Scenario: tc.scenario}
					first := run("request-1", input)
					if first.id == "" || first.failedAt != tc.failedAt {
						t.Fatalf("unexpected result: %+v", first)
					}
					if duplicate := run("request-1", input); duplicate != first {
						t.Fatalf("duplicate diverged: %+v then %+v", first, duplicate)
					}
					changed := input
					changed.Customer += "!"
					submitConflict("request-1", changed)
					if store.stock["notebook"] != tc.stockNotebook || store.stock["pencil"] != tc.stockPencil ||
						len(store.payments) != tc.charges || len(store.orders) != tc.orders ||
						len(store.reservations) != 0 || store.voids != tc.voids {
						t.Fatalf("unexpected fixture state: %+v", store)
					}
					wantReceipt := fmt.Sprintf("Order %s for C-100: USD 16.00", first.id)
					if tc.failedAt == "" && first.receipt != wantReceipt || tc.failedAt != "" && first.receipt != "" {
						t.Fatalf("receipt = %q", first.receipt)
					}
					if tc.orders != 0 {
						if stored := store.orders[first.id]; stored.Total != 1600 || stored.Customer != "C-100" ||
							store.payments[stored.Payment] != 1600 || !slices.Equal(stored.Items, []line{{"notebook", 1}, {"pencil", 2}}) {
							t.Fatalf("unexpected persisted order: %+v", stored)
						}
					}
					if tc.scenario == "receipt-error" {
						got, err := store.receiptFor(first.id)
						if err != nil || got != wantReceipt {
							t.Fatalf("receipt recovery returned %q, %v", got, err)
						}
					}
				})
			}
		})
	}
}

func checkoutRunner(t *testing.T, implementation string, store *fixtureStore) (runCheckout, func(string, wf.Inputs)) {
	t.Helper()
	if implementation == "handwritten" {
		m := &manualCheckout{store: store, prior: make(map[string]manualResult)}
		return func(key string, input wf.Inputs) result {
				out := m.run(key, input)
				return result{out.id, out.receipt, out.failedAt}
			}, func(key string, changed wf.Inputs) {
				if err := m.run(key, changed).err; !errors.Is(err, errManualConflict) {
					t.Fatalf("want request conflict, got %v", err)
				}
			}
	}
	session := openSession(t, store)
	return func(key string, input wf.Inputs) result {
			id, err := session.Submit(t.Context(), key, input)
			if err != nil {
				t.Fatal(err)
			}
			inst := settle(t, session, id)
			if inst.DefinitionID != "checkout" || inst.Namespace != "commerce-demo" || inst.DefinitionVersion != "1.0.0" {
				t.Fatalf("incorrect exact-submit identity: %+v", inst)
			}
			events, err := session.Events(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			var starts, failures []string
			lastSequence := 0
			for _, event := range events {
				if event.SequenceNum <= lastSequence || event.InstanceID != id || event.Namespace != inst.Namespace {
					t.Fatalf("unexpected event ordering or identity: %+v", event)
				}
				lastSequence = event.SequenceNum
				switch event.EventType {
				case "StepStarted":
					starts = append(starts, event.StepID)
				case "StepFailed":
					failures = append(failures, event.StepID)
				}
			}
			order := []string{"validate", "price", "reserve", "pay", "persist", "receipt"}
			if inst.Status == sdk.InstanceStatusFailed {
				index := -1
				if len(failures) == 1 {
					index = slices.Index(order, failures[0])
				}
				if index < 0 || !slices.Equal(starts, order[:index+1]) || events[len(events)-1].EventType != "WorkflowFailed" {
					t.Fatalf("failure was not contained: starts=%v failures=%v events=%v", starts, failures, events)
				}
				return result{id: string(id), failedAt: failures[0]}
			}
			if !slices.Equal(starts, order) || len(failures) != 0 || events[len(events)-1].EventType != "WorkflowCompleted" {
				t.Fatalf("unexpected successful history: %v", events)
			}
			output, _ := inst.Variables["receipt"].(map[string]any)
			receipt, _ := output["receipt"].(string)
			return result{id: string(id), receipt: receipt}
		}, func(key string, changed wf.Inputs) {
			if _, err := session.Submit(t.Context(), key, changed); !errors.Is(err, wf.ErrRequestConflict) {
				t.Fatalf("want request conflict, got %v", err)
			}
		}
}

func TestConcurrentDuplicateAndFailureIsolation(t *testing.T) {
	store := newFixtureStore()
	session := openSession(t, store)
	if _, err := session.Submit(t.Context(), "", wf.Inputs{}); err == nil {
		t.Fatal("empty request key accepted")
	}
	input := wf.Inputs{Customer: "C-100", Cart: cart, Scenario: "decline"}
	var ids [12]sdk.InstanceID
	var errs [len(ids)]error
	var group sync.WaitGroup
	for i := range ids {
		group.Go(func() { ids[i], errs[i] = session.Submit(t.Context(), "shared", input) })
	}
	group.Wait()
	for i, id := range ids {
		if errs[i] != nil || id == "" || id != ids[0] {
			t.Fatalf("concurrent submission %d = %q, %v", i, id, errs[i])
		}
	}
	if settle(t, session, ids[0]).Status != sdk.InstanceStatusFailed {
		t.Fatal("declined request unexpectedly completed")
	}
	before, err := session.Events(t.Context(), ids[0])
	if err != nil {
		t.Fatal(err)
	}
	input.Scenario = "ok"
	next, err := session.Submit(t.Context(), "independent", input)
	if err != nil || next == ids[0] {
		t.Fatalf("independent submission = %q, %v", next, err)
	}
	if settle(t, session, next).Status != sdk.InstanceStatusCompleted || len(store.orders) != 1 || len(store.payments) != 1 {
		t.Fatalf("later request failed or effects repeated: %+v", store)
	}
	after, err := session.Events(t.Context(), ids[0])
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("failed request history changed: %v", err)
	}
	t.Log("12 concurrent repeats shared one instance; decline left the next request able to complete")
}

func openSession(t *testing.T, adapter wf.Adapter) *wf.Session {
	t.Helper()
	session, err := wf.Open(t.Context(), adapter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	return session
}

func settle(t *testing.T, session *wf.Session, id sdk.InstanceID) sdk.WorkflowInstance {
	t.Helper()
	for range 20 {
		if err := session.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		inst, err := session.Instance(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if inst.Status == sdk.InstanceStatusCompleted || inst.Status == sdk.InstanceStatusFailed {
			return inst
		}
	}
	t.Fatalf("instance %s did not finish", id)
	return sdk.WorkflowInstance{}
}

func TestMissingAdapterRejected(t *testing.T) {
	var typedNil *fixtureStore
	for _, adapter := range []wf.Adapter{nil, typedNil} {
		if _, _, _, err := wf.Compile(adapter); err == nil {
			t.Fatal("missing adapter passed compilation")
		}
	}
}
