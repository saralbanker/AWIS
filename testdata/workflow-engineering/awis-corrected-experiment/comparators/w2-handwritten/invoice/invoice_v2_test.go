package invoice_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/awis/awis/fixtures/w2-handwritten/invoice"
)

func openPersistent(t *testing.T, dbPath string, stores *invoice.Stores) invoice.PersistentHost {
	t.Helper()
	h, err := invoice.OpenPersistent(dbPath, stores)
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return h
}

func TestV2_1_DiscountFlipsToAutoApprove(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	stores := invoice.NewStores()
	h := openPersistent(t, dbPath, stores)

	id, err := h.StartV2(t.Context(), invoice.InputV2{
		InvoiceID:     "INV-5001",
		VendorID:      "V-300",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"AD-1","qty":1,"unit_cents":15000}]`,
		CostCenter:    "CC-MKT",
		Scenario:      "ok",
		DiscountBPS:   "2000",
	})
	if err != nil {
		t.Fatalf("StartV2: %v", err)
	}
	res, err := h.RunUntilDone(t.Context(), id)
	if err != nil {
		t.Fatalf("RunUntilDone: %v", err)
	}
	wantRec := "posted:INV-5001:JRN-INV-5001:CC-MKT:12960"
	if res.Version != "2.0.0" || res.Status != "completed" || res.Branch != "auto_approve" || res.Record != wantRec {
		t.Fatalf("unexpected v2 result: %+v", res)
	}
	if stores.BudgetRemaining["CC-MKT"] != 20000-12960 {
		t.Fatalf("CC-MKT budget = %d, want %d", stores.BudgetRemaining["CC-MKT"], 20000-12960)
	}
	if stores.Journals["JRN-INV-5001"].TotalCents != 12960 || stores.Journals["JRN-INV-5001"].USDEquivalentCents != 12960 {
		t.Fatalf("unexpected journal: %+v", stores.Journals["JRN-INV-5001"])
	}
	if stores.Audits["INV-5001"] != wantRec {
		t.Fatalf("audit = %q, want %q", stores.Audits["INV-5001"], wantRec)
	}
}

func TestV2_2_ZeroDiscountMatchesV1(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	s1 := invoice.NewStores()
	s2 := invoice.NewStores()

	h1 := openPersistent(t, dbPath, s1)
	id1, err := h1.StartV1(t.Context(), invoice.InputV1{
		InvoiceID:     "INV-5002",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":2,"unit_cents":5000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	})
	if err != nil {
		t.Fatalf("StartV1: %v", err)
	}
	r1, err := h1.RunUntilDone(t.Context(), id1)
	if err != nil {
		t.Fatalf("RunUntilDone v1: %v", err)
	}
	if err := h1.Close(); err != nil {
		t.Fatalf("Close h1: %v", err)
	}

	h2, err := invoice.OpenPersistent(dbPath, s2)
	if err != nil {
		t.Fatalf("OpenPersistent h2: %v", err)
	}
	defer func() { _ = h2.Close() }()
	id2, err := h2.StartV2(t.Context(), invoice.InputV2{
		InvoiceID:     "INV-5002",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"A","qty":2,"unit_cents":5000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
		DiscountBPS:   "0",
	})
	if err != nil {
		t.Fatalf("StartV2: %v", err)
	}
	r2, err := h2.RunUntilDone(t.Context(), id2)
	if err != nil {
		t.Fatalf("RunUntilDone v2: %v", err)
	}
	if r1.Record != r2.Record || r1.Branch != r2.Branch || r1.Status != r2.Status {
		t.Fatalf("v1=%+v and v2(0bps)=%+v differ", r1, r2)
	}
	if r1.Version != "1.0.0" || r2.Version != "2.0.0" {
		t.Fatalf("unexpected versions: v1=%q v2=%q", r1.Version, r2.Version)
	}
	if s1.BudgetRemaining["CC-ENG"] != s2.BudgetRemaining["CC-ENG"] {
		t.Fatalf("budget mismatch: v1=%d v2=%d", s1.BudgetRemaining["CC-ENG"], s2.BudgetRemaining["CC-ENG"])
	}
}

func TestV2_3_RoundingDiscountTaxAndFX(t *testing.T) {
	// subtotal=10001, discount_bps=333:
	// discount = (10001*333 + 5000)/10000 = 333
	// discounted = 9668
	// USD tax = (9668*8 + 50)/100 = 773 -> total = 10441
	// EUR tax = (9668*20 + 50)/100 = 1934 -> total = 11602 -> FX = (11602*110 + 50)/100 = 12762
	t.Run("usd_333bps_on_10001", func(t *testing.T) {
		stores := invoice.NewStores()
		h := openPersistent(t, filepath.Join(t.TempDir(), "awis.db"), stores)
		id, err := h.StartV2(t.Context(), invoice.InputV2{
			InvoiceID:     "INV-5003",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10001}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
			DiscountBPS:   "333",
		})
		if err != nil {
			t.Fatalf("StartV2: %v", err)
		}
		res, err := h.RunUntilDone(t.Context(), id)
		if err != nil {
			t.Fatalf("RunUntilDone: %v", err)
		}
		want := "posted:INV-5003:JRN-INV-5003:CC-ENG:10441"
		if res.Record != want || stores.Journals["JRN-INV-5003"].TotalCents != 10441 {
			t.Fatalf("res=%+v journal=%+v want=%q", res, stores.Journals["JRN-INV-5003"], want)
		}
	})

	t.Run("eur_333bps_on_10001", func(t *testing.T) {
		stores := invoice.NewStores()
		h := openPersistent(t, filepath.Join(t.TempDir(), "awis.db"), stores)
		id, err := h.StartV2(t.Context(), invoice.InputV2{
			InvoiceID:     "INV-5004",
			VendorID:      "V-200",
			Currency:      "EUR",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10001}]`,
			CostCenter:    "CC-OPS",
			Scenario:      "ok",
			DiscountBPS:   "333",
		})
		if err != nil {
			t.Fatalf("StartV2: %v", err)
		}
		res, err := h.RunUntilDone(t.Context(), id)
		if err != nil {
			t.Fatalf("RunUntilDone: %v", err)
		}
		want := "posted:INV-5004:JRN-INV-5004:CC-OPS:12762"
		j := stores.Journals["JRN-INV-5004"]
		if res.Record != want || j.TotalCents != 11602 || j.USDEquivalentCents != 12762 {
			t.Fatalf("res=%+v journal=%+v want=%q", res, j, want)
		}
	})

	t.Run("half_up_exact_boundary_discount", func(t *testing.T) {
		// 100 * 50 / 10000 = 0.5 -> rounds half-up to 1; discounted=99; USD tax=(792+50)/100=8 -> total=107
		stores := invoice.NewStores()
		h := openPersistent(t, filepath.Join(t.TempDir(), "awis.db"), stores)
		id, err := h.StartV2(t.Context(), invoice.InputV2{
			InvoiceID:     "INV-5005",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":100}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
			DiscountBPS:   "50",
		})
		if err != nil {
			t.Fatalf("StartV2: %v", err)
		}
		res, err := h.RunUntilDone(t.Context(), id)
		if err != nil {
			t.Fatalf("RunUntilDone: %v", err)
		}
		want := "posted:INV-5005:JRN-INV-5005:CC-ENG:107"
		if res.Record != want {
			t.Fatalf("res=%+v want=%q", res, want)
		}
	})
}

func TestV2_4_InvalidDiscountBPSRejected(t *testing.T) {
	badValues := []string{"-1", "5001", "abc", " 100", "100 ", "+100", "", "12.5"}
	for _, bad := range badValues {
		t.Run("bps_"+bad, func(t *testing.T) {
			stores := invoice.NewStores()
			h := openPersistent(t, filepath.Join(t.TempDir(), "awis.db"), stores)
			id, err := h.StartV2(t.Context(), invoice.InputV2{
				InvoiceID:     "INV-5006",
				VendorID:      "V-100",
				Currency:      "USD",
				LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":1000}]`,
				CostCenter:    "CC-ENG",
				Scenario:      "ok",
				DiscountBPS:   bad,
			})
			if err != nil {
				t.Fatalf("StartV2 unexpected infra error: %v", err)
			}
			res, err := h.RunUntilDone(t.Context(), id)
			if err != nil {
				t.Fatalf("RunUntilDone unexpected infra error: %v", err)
			}
			if res.Status != "failed" || res.Error == "" {
				t.Fatalf("expected failed for discount_bps=%q, got %+v", bad, res)
			}
			assertNoMutations(t, stores)
		})
	}
}

func runCrashAndRecover(t *testing.T, dbPath, instanceID, wantVersion, wantRecord, wantCostCenter string, wantBudget int64) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashWorkerAfterValidate$")
	cmd.Env = append(os.Environ(),
		"AWIS_CRASH_HELPER=1",
		"AWIS_DB_PATH="+dbPath,
		"AWIS_INSTANCE_ID="+instanceID,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}

	line, err := bufio.NewReader(stdout).ReadString('\n')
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
	var exitErr *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError after SIGKILL, got %v", err)
	}

	freshStores := invoice.NewStores()
	h2, err := invoice.OpenPersistent(dbPath, freshStores)
	if err != nil {
		t.Fatalf("reopen OpenPersistent: %v", err)
	}
	defer func() { _ = h2.Close() }()

	pre, err := h2.Inspect(t.Context(), instanceID)
	if err != nil {
		t.Fatalf("pre Inspect: %v", err)
	}
	if pre.Version != wantVersion || pre.StepStates["validate_invoice"] != "completed" || pre.Status == "completed" {
		t.Fatalf("unexpected pre-recovery state: %+v", pre)
	}

	res, err := h2.RunUntilDone(t.Context(), instanceID)
	if err != nil {
		t.Fatalf("recovery RunUntilDone: %v", err)
	}
	if res.InstanceID != instanceID || res.Version != wantVersion || res.Status != "completed" || res.Record != wantRecord || res.Branch != "auto_approve" {
		t.Fatalf("unexpected recovered result: %+v", res)
	}

	post, err := h2.Inspect(t.Context(), instanceID)
	if err != nil {
		t.Fatalf("post Inspect: %v", err)
	}
	for _, step := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
		if post.StepStarts[step] != 1 {
			t.Errorf("version %s StepStarts[%s] = %d, want 1", wantVersion, step, post.StepStarts[step])
		}
	}
	if post.StepStarts["park_for_review"] != 0 {
		t.Errorf("version %s StepStarts[park_for_review] = %d, want 0", wantVersion, post.StepStarts["park_for_review"])
	}
	if freshStores.BudgetRemaining[wantCostCenter] != wantBudget {
		t.Errorf("version %s budget[%s] = %d, want %d", wantVersion, wantCostCenter, freshStores.BudgetRemaining[wantCostCenter], wantBudget)
	}
}

func TestV2_5_CoexistenceAndDualSIGKILLRecovery(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "awis.db")
	h, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	idV1, err := h.StartV1(t.Context(), invoice.InputV1{
		InvoiceID:     "INV-6001",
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

	runCrashAndRecover(t, dbPath, idV1, "1.0.0", "posted:INV-6001:JRN-INV-6001:CC-ENG:10800", "CC-ENG", 89200)

	h2, err := invoice.OpenPersistent(dbPath, invoice.NewStores())
	if err != nil {
		t.Fatalf("OpenPersistent for v2: %v", err)
	}
	idV2, err := h2.StartV2(t.Context(), invoice.InputV2{
		InvoiceID:     "INV-6002",
		VendorID:      "V-300",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"AD-1","qty":1,"unit_cents":15000}]`,
		CostCenter:    "CC-MKT",
		Scenario:      "ok",
		DiscountBPS:   "2000",
	})
	if err != nil {
		_ = h2.Close()
		t.Fatalf("StartV2: %v", err)
	}
	if err := h2.Close(); err != nil {
		t.Fatalf("Close h2: %v", err)
	}

	runCrashAndRecover(t, dbPath, idV2, "2.0.0", "posted:INV-6002:JRN-INV-6002:CC-MKT:12960", "CC-MKT", 7040)

	// Verify both instances remain inspectable with their original versions.
	h3 := openPersistent(t, dbPath, invoice.NewStores())
	insp1, err := h3.Inspect(t.Context(), idV1)
	if err != nil || insp1.Version != "1.0.0" || insp1.Status != "completed" {
		t.Fatalf("v1 inspect failed: %+v err=%v", insp1, err)
	}
	insp2, err := h3.Inspect(t.Context(), idV2)
	if err != nil || insp2.Version != "2.0.0" || insp2.Status != "completed" {
		t.Fatalf("v2 inspect failed: %+v err=%v", insp2, err)
	}
}
