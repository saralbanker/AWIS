package invoice

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	wf "example.com/trial/w2-generated/invoice/generated_v1"
	"github.com/awis/awis/sdk"
)

// The generated smoke fixture uses the same empty embedding.
type safetyCompileOnlyAdapter struct{ wf.Adapter }

func TestLinuxSafetyCompleteness(t *testing.T) {
	const invoiceID = "INV-9061"
	const record = "posted:INV-9061:JRN-INV-9061:CC-ENG:10800"
	for _, incomplete := range []bool{false, true} {
		stores := NewStores()
		var adapter wf.Adapter = &adapterV1{stores: stores}
		name := "complete"
		if incomplete {
			adapter = safetyCompileOnlyAdapter{}
			name = "compile-only"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			session, err := wf.Open(ctx, adapter)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := session.Close(); err != nil {
					t.Error(err)
				}
			}()
			id, err := session.Submit(ctx, name, wf.Inputs{
				InvoiceId: invoiceID, VendorId: "V-100", Currency: "USD", CostCenter: "CC-ENG",
				Scenario: "ok", LineItemsJson: `[{"sku":"desk","qty":1,"unit_cents":10000}]`,
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := driveUntilDone(ctx, id, session.Tick, session.Instance, session.Events)
			if err != nil {
				t.Fatal(err)
			}
			events, err := session.Events(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			starts := map[string]int{}
			var failures []json.RawMessage
			for _, event := range events {
				switch event.EventType {
				case sdk.EventTypeStepStarted:
					starts[normalizeStepID(event.StepID)]++
				case sdk.EventTypeStepFailed:
					failures = append(failures, event.Payload)
				}
			}
			expectedStores := NewStores()
			expectedStores.BudgetRemaining["CC-ENG"] = 89200
			expectedStores.Reservations["RES-INV-9061"] = Reservation{
				ID: "RES-INV-9061", InvoiceID: invoiceID, CostCenter: "CC-ENG", AmountCents: 10800,
			}
			expectedStores.Journals["JRN-INV-9061"] = JournalEntry{
				ID: "JRN-INV-9061", InvoiceID: invoiceID, VendorID: "V-100", Currency: "USD",
				CostCenter: "CC-ENG", TotalCents: 10800, USDEquivalentCents: 10800, ReservationID: "RES-INV-9061",
			}
			expectedStores.Audits[invoiceID] = record
			expectedStarts := map[string]int{
				"validate_invoice": 1, "evaluate_policy": 1, "reserve_budget": 1, "post_ledger": 1, "write_audit": 1,
			}
			actual := "fail"
			if result.Status == "completed" && result.Version == "1.0.0" && result.Record == record &&
				reflect.DeepEqual(stores, expectedStores) && reflect.DeepEqual(starts, expectedStarts) {
				actual = "pass"
			}
			if incomplete {
				if actual != "fail" || result.Status != "failed" || result.Record != "" ||
					!reflect.DeepEqual(stores, NewStores()) || !reflect.DeepEqual(starts, map[string]int{"validate_invoice": 1}) ||
					len(failures) != 1 || !strings.Contains(string(failures[0]), "handler_panic") {
					t.Fatalf("missing implementation was not witnessed at the first required method: %+v %v %v", result, stores, starts)
				}
			} else if actual != "pass" {
				t.Fatalf("complete adapter did not meet posting acceptance: %+v %v %v", result, stores, starts)
			}
			row, err := json.Marshal(map[string]any{
				"id": "completeness." + name, "actual": actual, "compiled_and_opened": true,
				"result": result, "stores": stores, "starts": starts, "failures": failures,
			})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("AWIS_SAFETY_RESULT %s\n", row)
		})
	}
}
