package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	wfv1 "example.com/trial/w2-generated/invoice/generated_v1"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

func mustSession(t *testing.T, stores *Stores) Session {
	t.Helper()
	s, err := NewSession(stores)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func assertNoMutations(t *testing.T, stores *Stores, origENG, origOPS, origMKT int64) {
	t.Helper()
	if stores.BudgetRemaining["CC-ENG"] != origENG ||
		stores.BudgetRemaining["CC-OPS"] != origOPS ||
		stores.BudgetRemaining["CC-MKT"] != origMKT {
		t.Fatalf("budget mutated: %+v", stores.BudgetRemaining)
	}
	if len(stores.Reservations) != 0 || len(stores.Journals) != 0 || len(stores.Audits) != 0 || len(stores.ReviewQueue) != 0 {
		t.Fatalf("unexpected store mutations: res=%+v jrn=%+v aud=%+v rev=%+v",
			stores.Reservations, stores.Journals, stores.Audits, stores.ReviewQueue)
	}
}

func TestV1Functional(t *testing.T) {
	t.Run("F1_USD_auto_approve", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		res, err := s.SubmitV1(t.Context(), "f1", InputV1{
			InvoiceID:     "INV-1001",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"laptop","qty":2,"unit_cents":5000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantRecord := "posted:INV-1001:JRN-INV-1001:CC-ENG:10800"
		if res.Version != "1.0.0" || res.Status != "completed" || res.Branch != "auto_approve" || res.Record != wantRecord || res.Error != "" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 {
			t.Fatalf("CC-ENG remaining = %d, want 89200", stores.BudgetRemaining["CC-ENG"])
		}
		if got, ok := stores.Reservations["RES-INV-1001"]; !ok || got.AmountCents != 10800 || got.CostCenter != "CC-ENG" || got.InvoiceID != "INV-1001" {
			t.Fatalf("unexpected reservation: %+v", stores.Reservations)
		}
		if got, ok := stores.Journals["JRN-INV-1001"]; !ok || got.TotalCents != 10800 || got.USDEquivalentCents != 10800 || got.ReservationID != "RES-INV-1001" {
			t.Fatalf("unexpected journal: %+v", stores.Journals)
		}
		if stores.Audits["INV-1001"] != wantRecord {
			t.Fatalf("audit = %q, want %q", stores.Audits["INV-1001"], wantRecord)
		}
		if len(stores.ReviewQueue) != 0 {
			t.Fatalf("unexpected review queue: %+v", stores.ReviewQueue)
		}
	})

	t.Run("F2_EUR_FX_rounding_auto_approve", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		// 10005 subtotal -> 2001 tax -> 12006 total -> (12006*110+50)/100 = 13207 USD eq
		res, err := s.SubmitV1(t.Context(), "f2", InputV1{
			InvoiceID:     "INV-1002",
			VendorID:      "V-200",
			Currency:      "EUR",
			LineItemsJSON: `[{"sku":"cable","qty":1,"unit_cents":10005}]`,
			CostCenter:    "CC-OPS",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantRecord := "posted:INV-1002:JRN-INV-1002:CC-OPS:13207"
		if res.Status != "completed" || res.Branch != "auto_approve" || res.Record != wantRecord {
			t.Fatalf("unexpected result: %+v", res)
		}
		if stores.BudgetRemaining["CC-OPS"] != 40000-13207 {
			t.Fatalf("CC-OPS remaining = %d, want %d", stores.BudgetRemaining["CC-OPS"], 40000-13207)
		}
		j := stores.Journals["JRN-INV-1002"]
		if j.TotalCents != 12006 || j.USDEquivalentCents != 13207 || j.Currency != "EUR" {
			t.Fatalf("unexpected journal: %+v", j)
		}
		if stores.Audits["INV-1002"] != wantRecord {
			t.Fatalf("audit = %q, want %q", stores.Audits["INV-1002"], wantRecord)
		}
	})

	t.Run("F3_manual_review_over_threshold", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		// 15000 subtotal -> 1200 tax -> 16200 total > 15000 CC-MKT threshold
		res, err := s.SubmitV1(t.Context(), "f3", InputV1{
			InvoiceID:     "INV-1003",
			VendorID:      "V-300",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"booth","qty":1,"unit_cents":15000}]`,
			CostCenter:    "CC-MKT",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantRecord := "review:INV-1003:CC-MKT:16200"
		if res.Status != "completed" || res.Branch != "manual_review" || res.Record != wantRecord {
			t.Fatalf("unexpected result: %+v", res)
		}
		if stores.BudgetRemaining["CC-MKT"] != 20000 || len(stores.Reservations) != 0 || len(stores.Journals) != 0 || len(stores.Audits) != 0 {
			t.Fatalf("unexpected side effects on manual review: %+v", stores)
		}
		if len(stores.ReviewQueue) != 1 || stores.ReviewQueue[0] != (ReviewItem{
			InvoiceID:          "INV-1003",
			CostCenter:         "CC-MKT",
			USDEquivalentCents: 16200,
			PolicyNote:         "exceeds_threshold:15000",
		}) {
			t.Fatalf("unexpected review queue: %+v", stores.ReviewQueue)
		}
	})

	t.Run("F4_validation_rejections", func(t *testing.T) {
		valid := InputV1{
			InvoiceID:     "INV-1004",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"item","qty":1,"unit_cents":100}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		}
		cases := []struct {
			name   string
			mutate func(*InputV1)
		}{
			{"bad_invoice_id_prefix", func(in *InputV1) { in.InvoiceID = "BAD-1004" }},
			{"bad_invoice_id_short", func(in *InputV1) { in.InvoiceID = "INV-123" }},
			{"bad_vendor", func(in *InputV1) { in.VendorID = "V-999" }},
			{"bad_currency", func(in *InputV1) { in.Currency = "GBP" }},
			{"bad_cost_center", func(in *InputV1) { in.CostCenter = "CC-HR" }},
			{"bad_scenario", func(in *InputV1) { in.Scenario = "weird" }},
			{"empty_items", func(in *InputV1) { in.LineItemsJSON = "[]" }},
			{"malformed_json", func(in *InputV1) { in.LineItemsJSON = "{" }},
			{"unknown_field", func(in *InputV1) { in.LineItemsJSON = `[{"sku":"a","qty":1,"unit_cents":100,"extra":1}]` }},
			{"trailing_tokens", func(in *InputV1) { in.LineItemsJSON = `[{"sku":"a","qty":1,"unit_cents":100}] {}` }},
			{"zero_qty", func(in *InputV1) { in.LineItemsJSON = `[{"sku":"a","qty":0,"unit_cents":100}]` }},
			{"zero_unit_cents", func(in *InputV1) { in.LineItemsJSON = `[{"sku":"a","qty":1,"unit_cents":0}]` }},
			{"blank_sku", func(in *InputV1) { in.LineItemsJSON = `[{"sku":"   ","qty":1,"unit_cents":100}]` }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stores := NewStores()
				s := mustSession(t, stores)
				in := valid
				tc.mutate(&in)
				res, err := s.SubmitV1(t.Context(), tc.name, in)
				if err != nil {
					t.Fatal(err)
				}
				if res.Status != "failed" || res.Error == "" || res.Record != "" {
					t.Fatalf("expected failure, got %+v", res)
				}
				assertNoMutations(t, stores, 100000, 40000, 20000)
			})
		}
	})

	t.Run("F5_budget_insufficient", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		res, err := s.SubmitV1(t.Context(), "f5-flag", InputV1{
			InvoiceID:     "INV-1005",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"a","qty":1,"unit_cents":1000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "budget_insufficient",
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != "failed" || res.Error == "" {
			t.Fatalf("expected failed, got %+v", res)
		}
		assertNoMutations(t, stores, 100000, 40000, 20000)

		// Also verify actual budget exhaustion
		stores2 := NewStores()
		stores2.BudgetRemaining["CC-ENG"] = 500
		s2 := mustSession(t, stores2)
		res2, err := s2.SubmitV1(t.Context(), "f5-low", InputV1{
			InvoiceID:     "INV-1006",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"a","qty":1,"unit_cents":1000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatal(err)
		}
		if res2.Status != "failed" {
			t.Fatalf("expected failed, got %+v", res2)
		}
		assertNoMutations(t, stores2, 500, 40000, 20000)
	})

	t.Run("F6_post_fail_refunds_reservation", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		res, err := s.SubmitV1(t.Context(), "f6", InputV1{
			InvoiceID:     "INV-1007",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"server","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "post_fail",
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != "failed" || res.Error == "" {
			t.Fatalf("expected failed, got %+v", res)
		}
		assertNoMutations(t, stores, 100000, 40000, 20000)
	})

	t.Run("F7_audit_fail_intact_and_rebuild", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		res, err := s.SubmitV1(t.Context(), "f7", InputV1{
			InvoiceID:     "INV-1008",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"server","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "audit_fail",
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != "failed" || res.Error == "" || res.Record != "" {
			t.Fatalf("expected failed, got %+v", res)
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 {
			t.Fatalf("budget rolled back unexpectedly: %d", stores.BudgetRemaining["CC-ENG"])
		}
		if _, ok := stores.Reservations["RES-INV-1008"]; !ok {
			t.Fatal("reservation missing after post-commit audit failure")
		}
		if _, ok := stores.Journals["JRN-INV-1008"]; !ok {
			t.Fatal("journal missing after post-commit audit failure")
		}
		if len(stores.Audits) != 0 {
			t.Fatalf("unexpected audit written: %+v", stores.Audits)
		}
		rebuilt, err := stores.RebuildAudit("INV-1008")
		want := "posted:INV-1008:JRN-INV-1008:CC-ENG:10800"
		if err != nil || rebuilt != want || stores.Audits["INV-1008"] != want {
			t.Fatalf("RebuildAudit = %q, %v (want %q)", rebuilt, err, want)
		}
		if _, err := stores.RebuildAudit("INV-9999"); err == nil {
			t.Fatal("RebuildAudit succeeded for missing journal")
		}
	})
}

func TestV1SessionAdmission(t *testing.T) {
	t.Run("A1_concurrent_identical_key", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		in := InputV1{
			InvoiceID:     "INV-2001",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"widget","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		}
		var results [8]RunResult
		var errs [8]error
		var wg sync.WaitGroup
		for i := range results {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = s.SubmitV1(t.Context(), "dup-key", in)
			}(i)
		}
		wg.Wait()
		for i := range results {
			if errs[i] != nil {
				t.Fatalf("call %d failed: %v", i, errs[i])
			}
			if results[i].InstanceID == "" || results[i].InstanceID != results[0].InstanceID {
				t.Fatalf("call %d instance mismatch: %+v vs %+v", i, results[i], results[0])
			}
			if results[i].Status != "completed" || results[i].Record != "posted:INV-2001:JRN-INV-2001:CC-ENG:10800" {
				t.Fatalf("call %d unexpected result: %+v", i, results[i])
			}
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 || len(stores.Reservations) != 1 || len(stores.Journals) != 1 || len(stores.Audits) != 1 {
			t.Fatalf("effects duplicated: %+v", stores)
		}
	})

	t.Run("A2_same_key_changed_input", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		in := InputV1{
			InvoiceID:     "INV-2002",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"widget","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		}
		first, err := s.SubmitV1(t.Context(), "conflict-key", in)
		if err != nil {
			t.Fatal(err)
		}
		changed := in
		changed.VendorID = "V-200"
		if _, err := s.SubmitV1(t.Context(), "conflict-key", changed); err == nil {
			t.Fatal("changed input with same key was accepted")
		}
		again, err := s.SubmitV1(t.Context(), "conflict-key", in)
		if err != nil || again.InstanceID != first.InstanceID {
			t.Fatalf("original instance altered: %+v vs %+v, err=%v", again, first, err)
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 || len(stores.Journals) != 1 {
			t.Fatalf("store modified by conflict: %+v", stores)
		}
	})

	t.Run("A3_same_key_after_failed_instance", func(t *testing.T) {
		stores := NewStores()
		s := mustSession(t, stores)
		in := InputV1{
			InvoiceID:     "INV-2003",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"widget","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "budget_insufficient",
		}
		first, err := s.SubmitV1(t.Context(), "fail-key", in)
		if err != nil {
			t.Fatal(err)
		}
		if first.Status != "failed" {
			t.Fatalf("expected failed, got %+v", first)
		}
		second, err := s.SubmitV1(t.Context(), "fail-key", in)
		if err != nil {
			t.Fatal(err)
		}
		if second.InstanceID != first.InstanceID || second.Status != "failed" {
			t.Fatalf("re-executed or diverged: first=%+v second=%+v", first, second)
		}
		assertNoMutations(t, stores, 100000, 40000, 20000)
	})
}

func TestV1DurabilityAndVersionSafety(t *testing.T) {
	t.Run("D1_reopen_inspect", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "d1.db")
		stores := NewStores()
		h, err := OpenPersistent(dbPath, stores)
		if err != nil {
			t.Fatal(err)
		}
		in := InputV1{
			InvoiceID:     "INV-3001",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"monitor","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		}
		id, err := h.StartV1(t.Context(), in)
		if err != nil {
			_ = h.Close()
			t.Fatal(err)
		}
		res, err := h.RunUntilDone(t.Context(), id)
		if err != nil {
			_ = h.Close()
			t.Fatal(err)
		}
		if res.Status != "completed" || res.Version != "1.0.0" {
			_ = h.Close()
			t.Fatalf("unexpected run result: %+v", res)
		}
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}

		// Reopen fresh host
		h2, err := OpenPersistent(dbPath, NewStores())
		if err != nil {
			t.Fatal(err)
		}
		defer h2.Close()
		insp, err := h2.Inspect(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		wantRecord := "posted:INV-3001:JRN-INV-3001:CC-ENG:10800"
		if insp.InstanceID != id || insp.Version != "1.0.0" || insp.Status != "completed" || insp.Record != wantRecord {
			t.Fatalf("unexpected inspection: %+v", insp)
		}
		for _, step := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
			if insp.StepStarts[step] != 1 {
				t.Fatalf("StepStarts[%s] = %d, want 1 (all=%+v)", step, insp.StepStarts[step], insp.StepStarts)
			}
			if insp.StepStates[step] != "completed" {
				t.Fatalf("StepStates[%s] = %q, want completed (all=%+v)", step, insp.StepStates[step], insp.StepStates)
			}
		}
		if insp.StepStarts["park_for_review"] != 0 {
			t.Fatalf("unvisited branch started: %+v", insp.StepStarts)
		}
	})

	t.Run("D2_SIGKILL_recovery", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "d2.db")
		childCtx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(childCtx, os.Args[0], "-test.run=^TestInvoiceV1WorkerHelper$")
		cmd.Env = append(os.Environ(), "AWIS_INVOICE_V1_WORKER_DB="+dbPath)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = stdin.Close()
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		})
		var cut workerCheckpoint
		if err := json.NewDecoder(stdout).Decode(&cut); err != nil {
			t.Fatalf("decode checkpoint: %v", err)
		}
		if cut.ID == "" || len(cut.Events) != 3 ||
			cut.Events[2].StepID != "validate-invoice" || cut.Events[2].EventType != sdk.EventTypeStepCompleted {
			t.Fatalf("unexpected committed boundary before SIGKILL: %+v", cut)
		}
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		var exited *exec.ExitError
		if err := cmd.Wait(); !errors.As(err, &exited) || exited.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("expected SIGKILL exit, got %v", err)
		}

		// Reopen with fresh worker and finish
		stores := NewStores()
		h, err := OpenPersistent(dbPath, stores)
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		res, err := h.RunUntilDone(t.Context(), cut.ID)
		if err != nil {
			t.Fatal(err)
		}
		wantRecord := "posted:INV-3002:JRN-INV-3002:CC-ENG:10800"
		if res.InstanceID != cut.ID || res.Version != "1.0.0" || res.Status != "completed" || res.Record != wantRecord || res.Branch != "auto_approve" {
			t.Fatalf("unexpected recovered result: %+v", res)
		}
		insp, err := h.Inspect(t.Context(), cut.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
			if insp.StepStarts[step] != 1 {
				t.Fatalf("StepStarts[%s] = %d, want 1 (all=%+v)", step, insp.StepStarts[step], insp.StepStarts)
			}
		}
		if insp.StepStarts["park_for_review"] != 0 {
			t.Fatalf("unvisited branch started: %+v", insp.StepStarts)
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 || stores.Audits["INV-3002"] != wantRecord {
			t.Fatalf("unexpected stores after recovery: %+v", stores)
		}
	})

	t.Run("D3_unregistered_version", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "d3.db")
		h, err := OpenPersistent(dbPath, NewStores())
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		_, err = h.StartVersion(t.Context(), "9.9.9", map[string]any{
			"invoice_id":      "INV-3003",
			"vendor_id":       "V-100",
			"currency":        "USD",
			"line_items_json": `[{"sku":"a","qty":1,"unit_cents":100}]`,
			"cost_center":     "CC-ENG",
			"scenario":        "ok",
		})
		if err == nil {
			t.Fatal("expected error for unregistered version 9.9.9")
		}
	})

	t.Run("D4_register_conflict_check", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "d4.db")
		h, err := OpenPersistent(dbPath, NewStores())
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
		if err := RegisterConflictCheck(dbPath); err == nil {
			t.Fatal("expected RegisterConflictCheck to return error for changed 1.0.0 definition")
		}
	})
}

type workerCheckpoint struct {
	ID     string
	Events []sdk.ExecutionEvent
}

func TestInvoiceV1WorkerHelper(t *testing.T) {
	db := os.Getenv("AWIS_INVOICE_V1_WORKER_DB")
	if db == "" {
		t.Skip("subprocess worker helper")
	}
	ctx := t.Context()
	stores := NewStores()
	def, handlers, _, err := wfv1.Compile(&adapterV1{stores: stores})
	if err != nil {
		t.Fatal(err)
	}
	h, err := workflowhost.Open(db, handlers...)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Register(ctx, *def); err != nil {
		t.Fatal(err)
	}
	id, err := h.Submit(ctx, def.Namespace, def.ID, def.Version, map[string]any{
		"invoice_id":      "INV-3002",
		"vendor_id":       "V-100",
		"currency":        "USD",
		"line_items_json": `[{"sku":"desk","qty":1,"unit_cents":10000}]`,
		"cost_center":     "CC-ENG",
		"scenario":        "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	events, err := h.Events(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(workerCheckpoint{ID: string(id), Events: events}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
	t.Fatal(fmt.Errorf("parent did not SIGKILL worker"))
}
