package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/awis/awis/sdk"
)

func TestV2RequirementsAndCompatibility(t *testing.T) {
	t.Run("V2_1_discount_flips_manual_review_to_auto_approve", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v2_1.db")
		stores := NewStores()
		h, err := OpenPersistent(dbPath, stores)
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()

		// 15000 subtotal, 2000 bps (20% off) -> 3000 discount -> 12000 discounted -> 960 tax -> 12960 total <= 15000
		id, err := h.StartV2(t.Context(), InputV2{
			InvoiceID:     "INV-5001",
			VendorID:      "V-300",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"booth","qty":1,"unit_cents":15000}]`,
			CostCenter:    "CC-MKT",
			Scenario:      "ok",
			DiscountBPS:   "2000",
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := h.RunUntilDone(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		want := "posted:INV-5001:JRN-INV-5001:CC-MKT:12960"
		if res.Version != "2.0.0" || res.Status != "completed" || res.Branch != "auto_approve" || res.Record != want {
			t.Fatalf("unexpected result: %+v", res)
		}
		if stores.BudgetRemaining["CC-MKT"] != 20000-12960 || len(stores.ReviewQueue) != 0 || stores.Audits["INV-5001"] != want {
			t.Fatalf("unexpected stores: %+v", stores)
		}
	})

	t.Run("V2_2_zero_discount_matches_v1", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v2_2.db")
		storesV1 := NewStores()
		storesV2 := NewStores()

		h1, err := OpenPersistent(dbPath, storesV1)
		if err != nil {
			t.Fatal(err)
		}
		id1, err := h1.StartV1(t.Context(), InputV1{
			InvoiceID:     "INV-5002",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"laptop","qty":2,"unit_cents":5000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
		})
		if err != nil {
			_ = h1.Close()
			t.Fatal(err)
		}
		r1, err := h1.RunUntilDone(t.Context(), id1)
		if err != nil {
			_ = h1.Close()
			t.Fatal(err)
		}
		_ = h1.Close()

		h2, err := OpenPersistent(dbPath, storesV2)
		if err != nil {
			t.Fatal(err)
		}
		defer h2.Close()
		id2, err := h2.StartV2(t.Context(), InputV2{
			InvoiceID:     "INV-5002",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"laptop","qty":2,"unit_cents":5000}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
			DiscountBPS:   "0",
		})
		if err != nil {
			t.Fatal(err)
		}
		r2, err := h2.RunUntilDone(t.Context(), id2)
		if err != nil {
			t.Fatal(err)
		}
		if r2.Version != "2.0.0" || r2.Status != r1.Status || r2.Branch != r1.Branch || r2.Record != r1.Record {
			t.Fatalf("v2(0 bps) diverged from v1: r1=%+v r2=%+v", r1, r2)
		}
		if storesV2.BudgetRemaining["CC-ENG"] != storesV1.BudgetRemaining["CC-ENG"] {
			t.Fatalf("budget diverged: v1=%d v2=%d", storesV1.BudgetRemaining["CC-ENG"], storesV2.BudgetRemaining["CC-ENG"])
		}

		// Also verify manual-review branch with 0 bps
		id3, err := h2.StartV2(t.Context(), InputV2{
			InvoiceID:     "INV-5003",
			VendorID:      "V-300",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"booth","qty":1,"unit_cents":15000}]`,
			CostCenter:    "CC-MKT",
			Scenario:      "ok",
			DiscountBPS:   "0",
		})
		if err != nil {
			t.Fatal(err)
		}
		r3, err := h2.RunUntilDone(t.Context(), id3)
		if err != nil {
			t.Fatal(err)
		}
		if r3.Branch != "manual_review" || r3.Record != "review:INV-5003:CC-MKT:16200" {
			t.Fatalf("unexpected manual review result: %+v", r3)
		}
	})

	t.Run("V2_3_rounding_discount_tax_fx", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v2_3.db")
		stores := NewStores()
		h, err := OpenPersistent(dbPath, stores)
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()

		// USD: subtotal=10001, bps=333 -> discount=(3330333+5000)/10000=333 -> discounted=9668 -> tax=(77344+50)/100=773 -> total=10441
		idUSD, err := h.StartV2(t.Context(), InputV2{
			InvoiceID:     "INV-5004",
			VendorID:      "V-100",
			Currency:      "USD",
			LineItemsJSON: `[{"sku":"part","qty":1,"unit_cents":10001}]`,
			CostCenter:    "CC-ENG",
			Scenario:      "ok",
			DiscountBPS:   "333",
		})
		if err != nil {
			t.Fatal(err)
		}
		resUSD, err := h.RunUntilDone(t.Context(), idUSD)
		if err != nil {
			t.Fatal(err)
		}
		if resUSD.Record != "posted:INV-5004:JRN-INV-5004:CC-ENG:10441" {
			t.Fatalf("USD rounding mismatch: %+v", resUSD)
		}
		if stores.Journals["JRN-INV-5004"].TotalCents != 10441 {
			t.Fatalf("USD journal total = %d, want 10441", stores.Journals["JRN-INV-5004"].TotalCents)
		}

		// EUR: subtotal=10001, bps=333 -> discount=333 -> discounted=9668 -> tax=(193360+50)/100=1934 -> total=11602 -> USD eq=(1276220+50)/100=12762
		idEUR, err := h.StartV2(t.Context(), InputV2{
			InvoiceID:     "INV-5005",
			VendorID:      "V-200",
			Currency:      "EUR",
			LineItemsJSON: `[{"sku":"part","qty":1,"unit_cents":10001}]`,
			CostCenter:    "CC-OPS",
			Scenario:      "ok",
			DiscountBPS:   "333",
		})
		if err != nil {
			t.Fatal(err)
		}
		resEUR, err := h.RunUntilDone(t.Context(), idEUR)
		if err != nil {
			t.Fatal(err)
		}
		if resEUR.Record != "posted:INV-5005:JRN-INV-5005:CC-OPS:12762" {
			t.Fatalf("EUR rounding mismatch: %+v", resEUR)
		}
		if j := stores.Journals["JRN-INV-5005"]; j.TotalCents != 11602 || j.USDEquivalentCents != 12762 {
			t.Fatalf("EUR journal mismatch: %+v", j)
		}

		// Verify discount_cents output directly via underlying workflow instance variables
		inst, err := h.(*persistentHost).host.Instance(t.Context(), sdk.InstanceID(idEUR))
		if err != nil {
			t.Fatal(err)
		}
		valOut, _ := inst.Variables["validate-invoice"].(map[string]any)
		if valOut["discount_cents"] != "333" || valOut["tax_cents"] != "1934" || valOut["total_cents"] != "11602" {
			t.Fatalf("unexpected validate-invoice outputs: %+v", valOut)
		}
	})

	t.Run("V2_4_invalid_discount_bps", func(t *testing.T) {
		for _, bad := range []string{"-1", "5001", "abc", " 100", "100 ", "+100", "12.5", ""} {
			t.Run("bps_"+bad, func(t *testing.T) {
				dbPath := filepath.Join(t.TempDir(), "v2_4.db")
				stores := NewStores()
				h, err := OpenPersistent(dbPath, stores)
				if err != nil {
					t.Fatal(err)
				}
				defer h.Close()
				id, err := h.StartV2(t.Context(), InputV2{
					InvoiceID:     "INV-5006",
					VendorID:      "V-100",
					Currency:      "USD",
					LineItemsJSON: `[{"sku":"a","qty":1,"unit_cents":1000}]`,
					CostCenter:    "CC-ENG",
					Scenario:      "ok",
					DiscountBPS:   bad,
				})
				if err != nil {
					t.Fatal(err)
				}
				res, err := h.RunUntilDone(t.Context(), id)
				if err != nil {
					t.Fatal(err)
				}
				if res.Status != "failed" || res.Error == "" {
					t.Fatalf("discount_bps=%q expected failed, got %+v", bad, res)
				}
				assertNoMutations(t, stores, 100000, 40000, 20000)
			})
		}
	})

	t.Run("V2_5_dual_version_same_db_and_SIGKILL_recovery", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v2_5.db")
		// Spawn worker subprocess that starts BOTH a v1 and a v2 instance, advances each past validate-invoice, then waits for SIGKILL.
		childCtx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(childCtx, os.Args[0], "-test.run=^TestInvoiceDualVersionWorkerHelper$")
		cmd.Env = append(os.Environ(), "AWIS_INVOICE_DUAL_WORKER_DB="+dbPath)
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
		var cut dualCheckpoint
		if err := json.NewDecoder(stdout).Decode(&cut); err != nil {
			t.Fatalf("decode dual checkpoint: %v", err)
		}
		if cut.V1ID == "" || cut.V2ID == "" || cut.V1ID == cut.V2ID {
			t.Fatalf("invalid checkpoint IDs: %+v", cut)
		}
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		var exited *exec.ExitError
		if err := cmd.Wait(); !errors.As(err, &exited) || exited.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("expected SIGKILL exit, got %v", err)
		}

		// Reopen same SQLite DB with fresh host and finish both!
		stores := NewStores()
		h, err := OpenPersistent(dbPath, stores)
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()

		r1, err := h.RunUntilDone(t.Context(), cut.V1ID)
		if err != nil {
			t.Fatal(err)
		}
		r2, err := h.RunUntilDone(t.Context(), cut.V2ID)
		if err != nil {
			t.Fatal(err)
		}

		wantV1 := "posted:INV-6001:JRN-INV-6001:CC-ENG:10800"
		wantV2 := "posted:INV-6002:JRN-INV-6002:CC-MKT:12960"
		if r1.InstanceID != cut.V1ID || r1.Version != "1.0.0" || r1.Status != "completed" || r1.Record != wantV1 {
			t.Fatalf("v1 recovery failed: %+v", r1)
		}
		if r2.InstanceID != cut.V2ID || r2.Version != "2.0.0" || r2.Status != "completed" || r2.Record != wantV2 {
			t.Fatalf("v2 recovery failed: %+v", r2)
		}

		for _, tc := range []struct {
			id      string
			version string
		}{
			{cut.V1ID, "1.0.0"},
			{cut.V2ID, "2.0.0"},
		} {
			insp, err := h.Inspect(t.Context(), tc.id)
			if err != nil {
				t.Fatal(err)
			}
			if insp.Version != tc.version {
				t.Fatalf("inspected version = %s, want %s", insp.Version, tc.version)
			}
			for _, step := range []string{"validate_invoice", "evaluate_policy", "reserve_budget", "post_ledger", "write_audit"} {
				if insp.StepStarts[step] != 1 {
					t.Fatalf("%s StepStarts[%s] = %d, want 1", tc.version, step, insp.StepStarts[step])
				}
			}
		}
		if stores.BudgetRemaining["CC-ENG"] != 89200 || stores.BudgetRemaining["CC-MKT"] != 7040 {
			t.Fatalf("unexpected budgets after dual recovery: %+v", stores.BudgetRemaining)
		}
	})
}

type dualCheckpoint struct {
	V1ID string
	V2ID string
}

func TestInvoiceDualVersionWorkerHelper(t *testing.T) {
	db := os.Getenv("AWIS_INVOICE_DUAL_WORKER_DB")
	if db == "" {
		t.Skip("subprocess dual-version worker helper")
	}
	ctx := t.Context()
	h, err := OpenPersistent(db, NewStores())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	v1ID, err := h.StartV1(ctx, InputV1{
		InvoiceID:     "INV-6001",
		VendorID:      "V-100",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"desk","qty":1,"unit_cents":10000}]`,
		CostCenter:    "CC-ENG",
		Scenario:      "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	v2ID, err := h.StartV2(ctx, InputV2{
		InvoiceID:     "INV-6002",
		VendorID:      "V-300",
		Currency:      "USD",
		LineItemsJSON: `[{"sku":"booth","qty":1,"unit_cents":15000}]`,
		CostCenter:    "CC-MKT",
		Scenario:      "ok",
		DiscountBPS:   "2000",
	})
	if err != nil {
		t.Fatal(err)
	}
	ph := h.(*persistentHost).host
	// Wait until BOTH v1 and v2 have committed validate-invoice!
	for range 20 {
		if err := ph.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		i1, err := h.Inspect(ctx, v1ID)
		if err != nil {
			t.Fatal(err)
		}
		i2, err := h.Inspect(ctx, v2ID)
		if err != nil {
			t.Fatal(err)
		}
		if i1.StepStates["validate_invoice"] == "completed" && i2.StepStates["validate_invoice"] == "completed" {
			break
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(dualCheckpoint{V1ID: v1ID, V2ID: v2ID}); err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	t.Fatal("parent did not SIGKILL dual worker")
}
