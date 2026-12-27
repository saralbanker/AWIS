package verify_w2_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	invoice "example.com/trial/target/invoice"
)

func checkNoMutations(t *testing.T, s *invoice.Stores, wantEng, wantOps, wantMkt int64) {
	t.Helper()
	if s.BudgetRemaining["CC-ENG"] != wantEng || s.BudgetRemaining["CC-OPS"] != wantOps || s.BudgetRemaining["CC-MKT"] != wantMkt {
		t.Fatalf("unexpected budgets: %+v (want %d/%d/%d)", s.BudgetRemaining, wantEng, wantOps, wantMkt)
	}
	if len(s.Reservations) != 0 || len(s.Journals) != 0 || len(s.Audits) != 0 || len(s.ReviewQueue) != 0 {
		t.Fatalf("unexpected mutations: res=%+v jrn=%+v aud=%+v rev=%+v", s.Reservations, s.Journals, s.Audits, s.ReviewQueue)
	}
}

func TestIndependent_W2_FunctionalV1(t *testing.T) {
	ctx := context.Background()

	t.Run("F1_usd_auto_approve", func(t *testing.T) {
		stores := invoice.NewStores()
		sess, err := invoice.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f1", invoice.InputV1{
			InvoiceID:     "INV-1001",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A1","qty":2,"unit_cents":5000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		want := "posted:INV-1001:JRN-INV-1001:CC-ENG:10800"
		if res.Status != "completed" || res.Branch != "auto_approve" || res.Record != want || res.Version != "1.0.0" {
			t.Fatalf("unexpected result: %+v (want %q)", res, want)
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 {
			t.Fatalf("budget=%d want 89200", stores.BudgetRemaining["CC-ENG"])
		}
		if len(stores.Reservations) != 1 || len(stores.Journals) != 1 || stores.Audits["INV-1001"] != want {
			t.Fatalf("unexpected stores: %+v", stores)
		}
	})

	t.Run("F2_eur_fx_rounding", func(t *testing.T) {
		stores := invoice.NewStores()
		sess, err := invoice.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f2", invoice.InputV1{
			InvoiceID:     "INV-1002",
			VendorID:      "V-200",
			Currency:      "EUR",
			LineItemsJSON: `[{"sku":"B1","qty":1,"unit_cents":10005}]`,
			CostCenter:    "CC-OPS",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		want := "posted:INV-1002:JRN-INV-1002:CC-OPS:13207"
		if res.Status != "completed" || res.Branch != "auto_approve" || res.Record != want {
			t.Fatalf("unexpected result: %+v (want %q)", res, want)
		}
		if stores.BudgetRemaining["CC-OPS"] != 40000-13207 {
			t.Fatalf("budget=%d want %d", stores.BudgetRemaining["CC-OPS"], 40000-13207)
		}
	})

	t.Run("F3_manual_review", func(t *testing.T) {
		stores := invoice.NewStores()
		sess, err := invoice.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f3", invoice.InputV1{
			InvoiceID:     "INV-1003",
			VendorID:      "V-300",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"M1","qty":3,"unit_cents":5000}]`,
			CostCenter:    "CC-MKT",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		want := "review:INV-1003:CC-MKT:16200"
		if res.Status != "completed" || res.Branch != "manual_review" || res.Record != want {
			t.Fatalf("unexpected result: %+v (want %q)", res, want)
		}
		if stores.BudgetRemaining["CC-MKT"] != 20000 || len(stores.Reservations) != 0 || len(stores.Journals) != 0 || len(stores.Audits) != 0 {
			t.Fatalf("unexpected side effects on review branch: %+v", stores)
		}
		if len(stores.ReviewQueue) != 1 || stores.ReviewQueue[0].USDEquivalentCents != 16200 {
			t.Fatalf("unexpected review queue: %+v", stores.ReviewQueue)
		}
	})

	t.Run("F4_invalid_inputs_zero_mutations", func(t *testing.T) {
		bad := []struct {
			name string
			in   invoice.InputV1
		}{
			{"bad_id", invoice.InputV1{"BAD-1", "V-100", "USD", `[{"sku":"A","qty":1,"unit_cents":100}]`, "CC-ENG", "ok"}},
			{"bad_vendor", invoice.InputV1{"INV-1004", "V-999", "USD", `[{"sku":"A","qty":1,"unit_cents":100}]`, "CC-ENG", "ok"}},
			{"bad_currency", invoice.InputV1{"INV-1004", "V-100", "GBP", `[{"sku":"A","qty":1,"unit_cents":100}]`, "CC-ENG", "ok"}},
			{"bad_cc", invoice.InputV1{"INV-1004", "V-100", "USD", `[{"sku":"A","qty":1,"unit_cents":100}]`, "CC-BAD", "ok"}},
			{"bad_scenario", invoice.InputV1{"INV-1004", "V-100", "USD", `[{"sku":"A","qty":1,"unit_cents":100}]`, "CC-ENG", "boom"}},
			{"empty_items", invoice.InputV1{"INV-1004", "V-100", "USD", `[]`, "CC-ENG", "ok"}},
			{"unknown_field", invoice.InputV1{"INV-1004", "V-100", "USD", `[{"sku":"A","qty":1,"unit_cents":100,"extra":1}]`, "CC-ENG", "ok"}},
			{"zero_qty", invoice.InputV1{"INV-1004", "V-100", "USD", `[{"sku":"A","qty":0,"unit_cents":100}]`, "CC-ENG", "ok"}},
			{"trailing", invoice.InputV1{"INV-1004", "V-100", "USD", `[{"sku":"A","qty":1,"unit_cents":100}] {}`, "CC-ENG", "ok"}},
		}
		for _, tc := range bad {
			t.Run(tc.name, func(t *testing.T) {
				stores := invoice.NewStores()
				sess, err := invoice.NewSession(stores)
				if err != nil {
					t.Fatalf("NewSession: %v", err)
				}
				defer sess.Close()
				res, err := sess.SubmitV1(ctx, "k-"+tc.name, tc.in)
				if err == nil && res.Status != "failed" {
					t.Fatalf("expected failure for %s, got res=%+v err=%v", tc.name, res, err)
				}
				checkNoMutations(t, stores, 100000, 40000, 20000)
			})
		}
	})

	t.Run("F5_budget_insufficient", func(t *testing.T) {
		stores := invoice.NewStores()
		sess, err := invoice.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f5", invoice.InputV1{
			InvoiceID:     "INV-1005",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "budget_insufficient",
		})
		if err == nil && res.Status != "failed" {
			t.Fatalf("expected budget_insufficient failure, got res=%+v err=%v", res, err)
		}
		checkNoMutations(t, stores, 100000, 40000, 20000)
	})

	t.Run("F6_post_fail_releases_reservation", func(t *testing.T) {
		stores := invoice.NewStores()
		sess, err := invoice.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f6", invoice.InputV1{
			InvoiceID:     "INV-1006",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "post_fail",
		})
		if err == nil && res.Status != "failed" {
			t.Fatalf("expected post_fail failure, got res=%+v err=%v", res, err)
		}
		checkNoMutations(t, stores, 100000, 40000, 20000)
	})

	t.Run("F7_audit_fail_retains_and_rebuilds", func(t *testing.T) {
		stores := invoice.NewStores()
		sess, err := invoice.NewSession(stores)
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		res, err := sess.SubmitV1(ctx, "k-f7", invoice.InputV1{
			InvoiceID:     "INV-1007",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "audit_fail",
		})
		if err == nil && res.Status != "failed" {
			t.Fatalf("expected audit_fail failure, got res=%+v err=%v", res, err)
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 || len(stores.Reservations) != 1 || len(stores.Journals) != 1 || len(stores.Audits) != 0 {
			t.Fatalf("F7 unexpected post-commit state: %+v", stores)
		}
		rebuilt, err := stores.RebuildAudit("INV-1007")
		if err != nil {
			t.Fatalf("RebuildAudit: %v", err)
		}
		want := "posted:INV-1007:JRN-INV-1007:CC-ENG:10800"
		if rebuilt != want || stores.Audits["INV-1007"] != want {
			t.Fatalf("RebuildAudit got %q want %q", rebuilt, want)
		}
	})
}

func TestIndependent_W2_Admission(t *testing.T) {
	ctx := context.Background()
	stores := invoice.NewStores()
	sess, err := invoice.NewSession(stores)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()

	in := invoice.InputV1{
		InvoiceID:     "INV-2001",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	}

	var wg sync.WaitGroup
	results := make([]invoice.RunResult, 8)
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = sess.SubmitV1(ctx, "same-key", in)
		}(i)
	}
	wg.Wait()

	var firstID string
	for i := 0; i < 8; i++ {
		if errs[i] != nil {
			t.Fatalf("A1 goroutine %d err: %v", i, errs[i])
		}
		if firstID == "" {
			firstID = results[i].InstanceID
		}
		if results[i].InstanceID != firstID {
			t.Fatalf("A1 instance mismatch: %q vs %q", results[i].InstanceID, firstID)
		}
	}
	if stores.BudgetRemaining["CC-ENG"] != 89200 || len(stores.Journals) != 1 || len(stores.Audits) != 1 {
		t.Fatalf("A1 expected single execution, got %+v", stores)
	}

	changed := in
	changed.VendorID = "V-200"
	if _, err := sess.SubmitV1(ctx, "same-key", changed); err == nil {
		t.Fatalf("A2 expected conflict error")
	}

	failIn := invoice.InputV1{
		InvoiceID:     "INV-2003",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "budget_insufficient",
	}
	r1, err1 := sess.SubmitV1(ctx, "fail-key", failIn)
	if r1.InstanceID == "" {
		t.Fatalf("A3 expected instance ID on failed run (err=%v, res=%+v)", err1, r1)
	}
	r2, err2 := sess.SubmitV1(ctx, "fail-key", failIn)
	if r2.InstanceID != r1.InstanceID || r2.Status != "failed" {
		t.Fatalf("A3 expected original failed instance %+v (err1=%v), got %+v (err2=%v)", r1, err1, r2, err2)
	}
}

func TestIndependent_W2_PersistenceAndV2(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "invoice.sqlite")

	stores := invoice.NewStores()
	h, err := invoice.OpenPersistent(dbPath, stores)
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	id1, err := h.StartV1(ctx, invoice.InputV1{
		InvoiceID:     "INV-3001",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	})
	if err != nil {
		t.Fatalf("StartV1: %v", err)
	}
	res1, err := h.RunUntilDone(ctx, id1)
	if err != nil {
		t.Fatalf("RunUntilDone v1: %v", err)
	}
	if res1.Status != "completed" || res1.Version != "1.0.0" || res1.Record != "posted:INV-3001:JRN-INV-3001:CC-ENG:10800" {
		t.Fatalf("D1 unexpected res: %+v", res1)
	}

	if _, err := h.StartVersion(ctx, "9.9.9", map[string]any{"invoice_id": "INV-9999"}); err == nil {
		t.Fatalf("D3 expected error for unregistered version 9.9.9")
	}

	// V2-1: discount flips CC-MKT from review to auto_approve
	idV2, err := h.StartV2(ctx, invoice.InputV2{
		InvoiceID:     "INV-3002",
		VendorID:      "V-300",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"M","qty":1,"unit_cents":15000}]`,
		CostCenter:    "CC-MKT",
		Scenario:      "ok",
		DiscountBPS:   "2000",
	})
	if err != nil {
		t.Fatalf("StartV2: %v", err)
	}
	resV2, err := h.RunUntilDone(ctx, idV2)
	if err != nil {
		t.Fatalf("RunUntilDone v2: %v", err)
	}
	wantV2 := "posted:INV-3002:JRN-INV-3002:CC-MKT:12960"
	if resV2.Status != "completed" || resV2.Version != "2.0.0" || resV2.Record != wantV2 {
		t.Fatalf("V2-1 unexpected res: %+v (want %q)", resV2, wantV2)
	}

	// V2-2: discount_bps=0 matches v1
	idV2Zero, err := h.StartV2(ctx, invoice.InputV2{
		InvoiceID:     "INV-3003",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
		DiscountBPS:   "0",
	})
	if err != nil {
		t.Fatalf("StartV2 zero: %v", err)
	}
	resV2Zero, err := h.RunUntilDone(ctx, idV2Zero)
	if err != nil {
		t.Fatalf("RunUntilDone v2 zero: %v", err)
	}
	if resV2Zero.Status != "completed" || resV2Zero.Record != "posted:INV-3003:JRN-INV-3003:CC-ENG:10800" {
		t.Fatalf("V2-2 unexpected res: %+v", resV2Zero)
	}

	// V2-3: discount_bps=333 on 10001 EUR -> discount=(10001*333+5000)/10000=333, discounted=9668, tax=(9668*20+50)/100=1934, total=11602, usd_eq=(11602*110+50)/100=12762
	idV2Rnd, err := h.StartV2(ctx, invoice.InputV2{
		InvoiceID:     "INV-3004",
		VendorID:      "V-200",
		Currency:      "EUR",
		LineItemsJSON: `[{"sku":"R","qty":1,"unit_cents":10001}]`,
		CostCenter:    "CC-OPS",
		Scenario:      "ok",
		DiscountBPS:   "333",
	})
	if err != nil {
		t.Fatalf("StartV2 rnd: %v", err)
	}
	resV2Rnd, err := h.RunUntilDone(ctx, idV2Rnd)
	if err != nil {
		t.Fatalf("RunUntilDone v2 rnd: %v", err)
	}
	wantRnd := "posted:INV-3004:JRN-INV-3004:CC-OPS:12762"
	if resV2Rnd.Status != "completed" || resV2Rnd.Record != wantRnd {
		t.Fatalf("V2-3 unexpected res: %+v (want %q)", resV2Rnd, wantRnd)
	}

	// V2-4: invalid discount_bps
	for _, bad := range []string{"-1", "5001", "abc", " 100", ""} {
		sb := invoice.NewStores()
		hb, err := invoice.OpenPersistent(filepath.Join(t.TempDir(), "bad.sqlite"), sb)
		if err != nil {
			t.Fatalf("OpenPersistent bad: %v", err)
		}
		idb, err := hb.StartV2(ctx, invoice.InputV2{
			InvoiceID:     "INV-3005",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
			DiscountBPS:   bad,
		})
		if err == nil {
			rb, rerr := hb.RunUntilDone(ctx, idb)
			if rerr == nil && rb.Status != "failed" {
				t.Fatalf("V2-4 expected failure for %q, got %+v", bad, rb)
			}
		}
		hb.Close()
		checkNoMutations(t, sb, 100000, 40000, 20000)
	}

	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen and inspect both v1 and v2
	h2, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("Reopen: %v", err)
	}
	defer h2.Close()

	insp1, err := h2.Inspect(ctx, id1)
	if err != nil {
		t.Fatalf("Inspect v1: %v", err)
	}
	if insp1.Version != "1.0.0" || insp1.Status != "completed" || insp1.Record != res1.Record {
		t.Fatalf("D1 reopen mismatch: %+v", insp1)
	}
	for _, s := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
		if insp1.StepStarts[s] != 1 {
			t.Fatalf("D1 step %s starts=%d want 1", s, insp1.StepStarts[s])
		}
	}
	if insp1.StepStarts["park_for_review"] != 0 {
		t.Fatalf("D1 unvisited park_for_review starts=%d want 0", insp1.StepStarts["park_for_review"])
	}

	insp2, err := h2.Inspect(ctx, idV2)
	if err != nil {
		t.Fatalf("Inspect v2: %v", err)
	}
	if insp2.Version != "2.0.0" || insp2.Status != "completed" || insp2.Record != wantV2 {
		t.Fatalf("V2-5 reopen mismatch: %+v", insp2)
	}

	if err := invoice.RegisterConflictCheck(dbPath); err == nil {
		t.Fatalf("D4 expected non-nil error from RegisterConflictCheck")
	}
	fmt.Printf("Independent W2 checks passed (v1=%s, v2=%s)\n", id1, idV2)
}
