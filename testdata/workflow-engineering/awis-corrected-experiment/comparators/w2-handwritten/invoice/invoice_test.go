package invoice_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/awis/awis/fixtures/w2-handwritten/invoice"
)

func mustSession(t *testing.T, stores *invoice.Stores) invoice.Session {
	t.Helper()
	sess, err := invoice.NewSession(stores)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	t.Cleanup(func() {
		if err := sess.Close(); err != nil {
			t.Errorf("Session.Close: %v", err)
		}
	})
	return sess
}

func assertNoMutations(t *testing.T, s *invoice.Stores) {
	t.Helper()
	if s.BudgetRemaining["CC-ENG"] != 100000 || s.BudgetRemaining["CC-OPS"] != 40000 || s.BudgetRemaining["CC-MKT"] != 20000 {
		t.Fatalf("unexpected budget mutation: %+v", s.BudgetRemaining)
	}
	if len(s.Reservations) != 0 {
		t.Fatalf("expected 0 reservations, got %+v", s.Reservations)
	}
	if len(s.Journals) != 0 {
		t.Fatalf("expected 0 journals, got %+v", s.Journals)
	}
	if len(s.Audits) != 0 {
		t.Fatalf("expected 0 audits, got %+v", s.Audits)
	}
	if len(s.ReviewQueue) != 0 {
		t.Fatalf("expected 0 review items, got %+v", s.ReviewQueue)
	}
}

func TestF1_USDAutoApprove(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)

	in := invoice.InputV1{
		InvoiceID:     "INV-1001",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"CPU-1","qty":2,"unit_cents":5000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	}
	res, err := sess.SubmitV1(t.Context(), "k-f1", in)
	if err != nil {
		t.Fatalf("SubmitV1: %v", err)
	}
	if res.Version != "1.0.0" || res.Status != "completed" || res.Branch != "auto_approve" {
		t.Fatalf("unexpected result: %+v", res)
	}
	wantRec := "posted:INV-1001:JRN-INV-1001:CC-ENG:10800"
	if res.Record != wantRec {
		t.Fatalf("record = %q, want %q", res.Record, wantRec)
	}
	if stores.BudgetRemaining["CC-ENG"] != 89200 {
		t.Fatalf("CC-ENG budget = %d, want 89200", stores.BudgetRemaining["CC-ENG"])
	}
	if r, ok := stores.Reservations["RES-INV-1001"]; !ok || r.AmountCents != 10800 || r.CostCenter != "CC-ENG" {
		t.Fatalf("unexpected reservation: %+v", stores.Reservations)
	}
	if j, ok := stores.Journals["JRN-INV-1001"]; !ok || j.TotalCents != 10800 || j.USDEquivalentCents != 10800 || j.ReservationID != "RES-INV-1001" {
		t.Fatalf("unexpected journal: %+v", stores.Journals)
	}
	if stores.Audits["INV-1001"] != wantRec {
		t.Fatalf("audit = %q, want %q", stores.Audits["INV-1001"], wantRec)
	}
	if len(stores.ReviewQueue) != 0 {
		t.Fatalf("expected empty review queue, got %+v", stores.ReviewQueue)
	}
}

func TestF2_EURWithFXRoundingAutoApprove(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)

	// 10005 subtotal -> 20% tax = (200100 + 50)/100 = 2001 -> total = 12006
	// FX 1.10 -> (12006*110 + 50)/100 = (1320660 + 50)/100 = 13207
	in := invoice.InputV1{
		InvoiceID:     "INV-1002",
		VendorID:      "V-200",
		Currency:      "EUR",
		LineItemsJSON: `[{"sku":"SVC-1","qty":1,"unit_cents":10005}]`,
		CostCenter:    "CC-OPS",
		Scenario:      "ok",
	}
	res, err := sess.SubmitV1(t.Context(), "k-f2", in)
	if err != nil {
		t.Fatalf("SubmitV1: %v", err)
	}
	wantRec := "posted:INV-1002:JRN-INV-1002:CC-OPS:13207"
	if res.Status != "completed" || res.Branch != "auto_approve" || res.Record != wantRec {
		t.Fatalf("unexpected result: %+v", res)
	}
	if stores.BudgetRemaining["CC-OPS"] != 40000-13207 {
		t.Fatalf("CC-OPS budget = %d, want %d", stores.BudgetRemaining["CC-OPS"], 40000-13207)
	}
	if j := stores.Journals["JRN-INV-1002"]; j.TotalCents != 12006 || j.USDEquivalentCents != 13207 {
		t.Fatalf("unexpected journal: %+v", j)
	}
	if stores.Audits["INV-1002"] != wantRec {
		t.Fatalf("audit = %q, want %q", stores.Audits["INV-1002"], wantRec)
	}
}

func TestF3_ManualReviewExceedsThreshold(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)

	in := invoice.InputV1{
		InvoiceID:     "INV-1003",
		VendorID:      "V-300",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"AD-1","qty":1,"unit_cents":15000}]`,
		CostCenter:    "CC-MKT",
		Scenario:      "ok",
	}
	res, err := sess.SubmitV1(t.Context(), "k-f3", in)
	if err != nil {
		t.Fatalf("SubmitV1: %v", err)
	}
	wantRec := "review:INV-1003:CC-MKT:16200"
	if res.Status != "completed" || res.Branch != "manual_review" || res.Record != wantRec {
		t.Fatalf("unexpected result: %+v", res)
	}
	if stores.BudgetRemaining["CC-MKT"] != 20000 {
		t.Fatalf("CC-MKT budget mutated: %d", stores.BudgetRemaining["CC-MKT"])
	}
	if len(stores.Reservations) != 0 || len(stores.Journals) != 0 || len(stores.Audits) != 0 {
		t.Fatalf("unexpected mutations on manual review: res=%v jrn=%v aud=%v", stores.Reservations, stores.Journals, stores.Audits)
	}
	if len(stores.ReviewQueue) != 1 {
		t.Fatalf("ReviewQueue len = %d, want 1", len(stores.ReviewQueue))
	}
	item := stores.ReviewQueue[0]
	if item.InvoiceID != "INV-1003" || item.CostCenter != "CC-MKT" || item.USDEquivalentCents != 16200 || item.PolicyNote != "exceeds_threshold:15000" {
		t.Fatalf("unexpected review item: %+v", item)
	}
}

func TestF4_ValidationRejections(t *testing.T) {
	base := invoice.InputV1{
		InvoiceID:     "INV-1004",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	}
	cases := []struct {
		name   string
		mutate func(*invoice.InputV1)
	}{
		{"bad_invoice_id", func(in *invoice.InputV1) { in.InvoiceID = "INV-12" }},
		{"bad_invoice_prefix", func(in *invoice.InputV1) { in.InvoiceID = "BILL-1004" }},
		{"unapproved_vendor", func(in *invoice.InputV1) { in.VendorID = "V-999" }},
		{"invalid_currency", func(in *invoice.InputV1) { in.Currency = "GBP" }},
		{"unknown_cost_center", func(in *invoice.InputV1) { in.CostCenter = "CC-HR" }},
		{"invalid_scenario", func(in *invoice.InputV1) { in.Scenario = "boom" }},
		{"empty_line_items", func(in *invoice.InputV1) { in.LineItemsJSON = `[]` }},
		{"null_line_items", func(in *invoice.InputV1) { in.LineItemsJSON = `null` }},
		{"malformed_json", func(in *invoice.InputV1) { in.LineItemsJSON = `[{` }},
		{"unknown_field", func(in *invoice.InputV1) { in.LineItemsJSON = `[{"sku":"A","qty":1,"unit_cents":1000,"extra":1}]` }},
		{"trailing_token", func(in *invoice.InputV1) { in.LineItemsJSON = `[{"sku":"A","qty":1,"unit_cents":1000}] {}` }},
		{"zero_qty", func(in *invoice.InputV1) { in.LineItemsJSON = `[{"sku":"A","qty":0,"unit_cents":1000}]` }},
		{"zero_unit_cents", func(in *invoice.InputV1) { in.LineItemsJSON = `[{"sku":"A","qty":1,"unit_cents":0}]` }},
		{"blank_sku", func(in *invoice.InputV1) { in.LineItemsJSON = `[{"sku":"   ","qty":1,"unit_cents":1000}]` }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stores := invoice.NewStores()
			sess := mustSession(t, stores)
			in := base
			tc.mutate(&in)
			res, err := sess.SubmitV1(t.Context(), "k-"+tc.name, in)
			if err != nil {
				t.Fatalf("SubmitV1 returned unexpected infra error: %v", err)
			}
			if res.Status != "failed" || res.Error == "" {
				t.Fatalf("expected failed status with error, got %+v", res)
			}
			assertNoMutations(t, stores)
		})
	}
}

func TestF5_BudgetInsufficient(t *testing.T) {
	t.Run("scenario", func(t *testing.T) {
		stores := invoice.NewStores()
		sess := mustSession(t, stores)
		res, err := sess.SubmitV1(t.Context(), "k-f5-s", invoice.InputV1{
			InvoiceID:     "INV-1005",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "budget_insufficient",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		if res.Status != "failed" {
			t.Fatalf("status = %q, want failed (%+v)", res.Status, res)
		}
		assertNoMutations(t, stores)
	})

	t.Run("actual_low_budget", func(t *testing.T) {
		stores := invoice.NewStores()
		stores.BudgetRemaining["CC-ENG"] = 500
		sess := mustSession(t, stores)
		res, err := sess.SubmitV1(t.Context(), "k-f5-b", invoice.InputV1{
			InvoiceID:     "INV-1006",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		})
		if err != nil {
			t.Fatalf("SubmitV1: %v", err)
		}
		if res.Status != "failed" {
			t.Fatalf("status = %q, want failed (%+v)", res.Status, res)
		}
		if stores.BudgetRemaining["CC-ENG"] != 500 || len(stores.Reservations) != 0 || len(stores.Journals) != 0 || len(stores.Audits) != 0 {
			t.Fatalf("unexpected mutation: %+v", stores)
		}
	})
}

func TestF6_PostFailCompensatesReservation(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)
	res, err := sess.SubmitV1(t.Context(), "k-f6", invoice.InputV1{
		InvoiceID:     "INV-1007",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "post_fail",
	})
	if err != nil {
		t.Fatalf("SubmitV1: %v", err)
	}
	if res.Status != "failed" {
		t.Fatalf("status = %q, want failed (%+v)", res.Status, res)
	}
	assertNoMutations(t, stores)
}

func TestF7_AuditFailLeavesCommittedAndRebuildAudit(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)
	res, err := sess.SubmitV1(t.Context(), "k-f7", invoice.InputV1{
		InvoiceID:     "INV-1008",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "audit_fail",
	})
	if err != nil {
		t.Fatalf("SubmitV1: %v", err)
	}
	if res.Status != "failed" {
		t.Fatalf("status = %q, want failed (%+v)", res.Status, res)
	}
	if stores.BudgetRemaining["CC-ENG"] != 89200 {
		t.Fatalf("budget = %d, want 89200 (must stay deducted)", stores.BudgetRemaining["CC-ENG"])
	}
	if _, ok := stores.Reservations["RES-INV-1008"]; !ok {
		t.Fatalf("reservation must remain intact")
	}
	if _, ok := stores.Journals["JRN-INV-1008"]; !ok {
		t.Fatalf("journal must remain intact")
	}
	if len(stores.Audits) != 0 {
		t.Fatalf("audits must be empty before rebuild, got %+v", stores.Audits)
	}

	rebuilt, err := stores.RebuildAudit("INV-1008")
	if err != nil {
		t.Fatalf("RebuildAudit: %v", err)
	}
	want := "posted:INV-1008:JRN-INV-1008:CC-ENG:10800"
	if rebuilt != want || stores.Audits["INV-1008"] != want {
		t.Fatalf("rebuilt = %q, store = %q, want %q", rebuilt, stores.Audits["INV-1008"], want)
	}

	if _, err := stores.RebuildAudit("INV-9999"); err == nil {
		t.Fatalf("expected error for missing journal")
	}
}

func TestA1_ConcurrentDuplicateAdmission(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)
	in := invoice.InputV1{
		InvoiceID:     "INV-2001",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	}

	const n = 8
	results := make([]invoice.RunResult, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := range n {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = sess.SubmitV1(t.Context(), "dup-key", in)
		}(i)
	}
	wg.Wait()

	for i := range n {
		if errs[i] != nil {
			t.Fatalf("caller %d error: %v", i, errs[i])
		}
		if results[i].InstanceID != results[0].InstanceID {
			t.Fatalf("caller %d got InstanceID %q, want %q", i, results[i].InstanceID, results[0].InstanceID)
		}
		if results[i].Status != "completed" || results[i].Record != "posted:INV-2001:JRN-INV-2001:CC-ENG:10800" {
			t.Fatalf("caller %d unexpected result: %+v", i, results[i])
		}
	}
	if stores.BudgetRemaining["CC-ENG"] != 89200 {
		t.Fatalf("budget = %d, want 89200", stores.BudgetRemaining["CC-ENG"])
	}
	if len(stores.Reservations) != 1 || len(stores.Journals) != 1 || len(stores.Audits) != 1 {
		t.Fatalf("expected exactly 1 effect each: res=%d jrn=%d aud=%d", len(stores.Reservations), len(stores.Journals), len(stores.Audits))
	}
}

func TestA2_DuplicateKeyDifferentInputRejected(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)
	in1 := invoice.InputV1{
		InvoiceID:     "INV-2002",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	}
	in2 := in1
	in2.InvoiceID = "INV-2003"

	res1, err := sess.SubmitV1(t.Context(), "same-key", in1)
	if err != nil {
		t.Fatalf("first SubmitV1: %v", err)
	}
	if _, err := sess.SubmitV1(t.Context(), "same-key", in2); err == nil {
		t.Fatalf("expected error for conflicting input with same key")
	}
	if len(stores.Journals) != 1 || stores.Journals["JRN-INV-2002"].ID != "JRN-INV-2002" {
		t.Fatalf("original state changed: %+v", stores.Journals)
	}
	if res1.Status != "completed" {
		t.Fatalf("unexpected res1: %+v", res1)
	}
}

func TestA3_DuplicateKeyAfterFailureReturnsOriginalFailure(t *testing.T) {
	stores := invoice.NewStores()
	sess := mustSession(t, stores)
	in := invoice.InputV1{
		InvoiceID:     "INV-2004",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "budget_insufficient",
	}
	r1, err := sess.SubmitV1(t.Context(), "fail-key", in)
	if err != nil {
		t.Fatalf("first SubmitV1: %v", err)
	}
	if r1.Status != "failed" {
		t.Fatalf("expected failed, got %+v", r1)
	}
	r2, err := sess.SubmitV1(t.Context(), "fail-key", in)
	if err != nil {
		t.Fatalf("second SubmitV1: %v", err)
	}
	if r2.InstanceID != r1.InstanceID || r2.Status != "failed" || r2.Error != r1.Error {
		t.Fatalf("expected original failed result %+v, got %+v", r1, r2)
	}
	assertNoMutations(t, stores)
}

func TestD1_PersistentReopenInspect(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	stores := invoice.NewStores()
	h, err := invoice.OpenPersistent(dbPath, stores)
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	id, err := h.StartV1(t.Context(), invoice.InputV1{
		InvoiceID:     "INV-3001",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":2,"unit_cents":5000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	})
	if err != nil {
		_ = h.Close()
		t.Fatalf("StartV1: %v", err)
	}
	res, err := h.RunUntilDone(t.Context(), id)
	if err != nil {
		_ = h.Close()
		t.Fatalf("RunUntilDone: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	h2, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("reopen OpenPersistent: %v", err)
	}
	defer func() { _ = h2.Close() }()

	insp, err := h2.Inspect(t.Context(), id)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	wantRec := "posted:INV-3001:JRN-INV-3001:CC-ENG:10800"
	if insp.InstanceID != id || insp.Version != "1.0.0" || insp.Status != "completed" || insp.Record != wantRec || res.Record != wantRec {
		t.Fatalf("unexpected inspection: %+v (res=%+v)", insp, res)
	}
	for _, step := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
		if insp.StepStarts[step] != 1 {
			t.Errorf("StepStarts[%s] = %d, want 1", step, insp.StepStarts[step])
		}
		if insp.StepStates[step] != "completed" {
			t.Errorf("StepStates[%s] = %q, want completed", step, insp.StepStates[step])
		}
	}
	if insp.StepStarts["park_for_review"] != 0 {
		t.Errorf("StepStarts[park_for_review] = %d, want 0", insp.StepStarts["park_for_review"])
	}
	if insp.EventCount == 0 {
		t.Errorf("expected EventCount > 0")
	}
}

func TestD2_SIGKILLRecoveryAfterValidateCommit(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	h, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	id, err := h.StartV1(t.Context(), invoice.InputV1{
		InvoiceID:     "INV-3002",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":2,"unit_cents":5000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	})
	if err != nil {
		_ = h.Close()
		t.Fatalf("StartV1: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashWorkerAfterValidate$")
	cmd.Env = append(os.Environ(),
		"AWIS_CRASH_HELPER=1",
		"AWIS_DB_PATH="+dbPath,
		"AWIS_INSTANCE_ID="+id,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}

	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("reading ready signal: %v", err)
	}
	if strings.TrimSpace(line) != "VALIDATE_COMMITTED" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("unexpected helper output: %q", line)
	}

	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("SIGKILL: %v", err)
	}
	err = cmd.Wait()
	if err == nil {
		t.Fatalf("expected killed subprocess to exit non-zero")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %T: %v", err, err)
	}

	freshStores := invoice.NewStores()
	h2, err := invoice.OpenPersistent(dbPath, freshStores)
	if err != nil {
		t.Fatalf("reopen OpenPersistent: %v", err)
	}
	defer func() { _ = h2.Close() }()

	pre, err := h2.Inspect(t.Context(), id)
	if err != nil {
		t.Fatalf("pre-recovery Inspect: %v", err)
	}
	if pre.StepStates["validate_invoice"] != "completed" {
		t.Fatalf("expected validate_invoice completed before recovery, got %+v", pre)
	}
	if pre.Status == "completed" {
		t.Fatalf("instance completed before SIGKILL recovery test could recover it: %+v", pre)
	}

	res, err := h2.RunUntilDone(t.Context(), id)
	if err != nil {
		t.Fatalf("recovery RunUntilDone: %v", err)
	}
	wantRec := "posted:INV-3002:JRN-INV-3002:CC-ENG:10800"
	if res.InstanceID != id || res.Version != "1.0.0" || res.Status != "completed" || res.Record != wantRec || res.Branch != "auto_approve" {
		t.Fatalf("unexpected recovered result: %+v", res)
	}

	post, err := h2.Inspect(t.Context(), id)
	if err != nil {
		t.Fatalf("post-recovery Inspect: %v", err)
	}
	for _, step := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
		if post.StepStarts[step] != 1 {
			t.Errorf("StepStarts[%s] = %d, want 1", step, post.StepStarts[step])
		}
	}
	if post.StepStarts["park_for_review"] != 0 {
		t.Errorf("StepStarts[park_for_review] = %d, want 0", post.StepStarts["park_for_review"])
	}
	if freshStores.BudgetRemaining["CC-ENG"] != 89200 {
		t.Errorf("CC-ENG budget = %d, want 89200", freshStores.BudgetRemaining["CC-ENG"])
	}
}

func TestD3_UnregisteredVersionRejected(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	h, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	defer func() { _ = h.Close() }()

	if _, err := h.StartVersion(t.Context(), "9.9.9", map[string]any{}); err == nil {
		t.Fatalf("expected error for unregistered version 9.9.9")
	}
}

func TestD4_RegisterConflictCheck(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	h, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := invoice.RegisterConflictCheck(dbPath); err == nil {
		t.Fatalf("expected RegisterConflictCheck to return non-nil error")
	}
}
