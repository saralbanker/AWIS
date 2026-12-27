package invoice

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/awis/awis/sdk"
)

// TestCrashWorkerAfterValidate is a subprocess helper used by TestD2 to execute
// exactly one AWIS worker tick (committing validate_invoice), announce readiness,
// and block until killed by SIGKILL from the parent test process.
func TestCrashWorkerAfterValidate(t *testing.T) {
	if os.Getenv("AWIS_CRASH_HELPER") != "1" {
		t.Skip("subprocess helper only")
	}
	dbPath := os.Getenv("AWIS_DB_PATH")
	instanceID := os.Getenv("AWIS_INSTANCE_ID")

	ph, err := OpenPersistent(dbPath, NewStores())
	if err != nil {
		fmt.Fprintf(os.Stderr, "open persistent: %v\n", err)
		os.Exit(2)
	}
	p := ph.(*persistentHost)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Execute ticks until validate_invoice has durably committed.
	for range 10 {
		if err := p.host.Tick(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "tick: %v\n", err)
			os.Exit(3)
		}
		insp, err := p.Inspect(ctx, instanceID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "inspect: %v\n", err)
			os.Exit(4)
		}
		if insp.StepStates["validate_invoice"] == "completed" {
			fmt.Println("VALIDATE_COMMITTED")
			_ = os.Stdout.Sync()
			select {}
		}
	}
	fmt.Fprintln(os.Stderr, "validate_invoice did not commit")
	os.Exit(5)
}

func TestV2DiscountCentsOutput(t *testing.T) {
	dbPath := t.TempDir() + "/awis.db"
	ph, err := OpenPersistent(dbPath, NewStores())
	if err != nil {
		t.Fatalf("OpenPersistent: %v", err)
	}
	defer func() { _ = ph.Close() }()
	p := ph.(*persistentHost)
	id, err := p.StartV2(t.Context(), InputV2{
		InvoiceID:     "INV-5010",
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
	if _, err := p.RunUntilDone(t.Context(), id); err != nil {
		t.Fatalf("RunUntilDone: %v", err)
	}
	inst, err := p.host.Instance(t.Context(), sdk.InstanceID(id))
	if err != nil {
		t.Fatalf("Instance: %v", err)
	}
	valOut, ok := inst.Variables["validate-invoice"].(map[string]any)
	if !ok {
		t.Fatalf("missing validate-invoice outputs: %+v", inst.Variables)
	}
	if valOut["discount_cents"] != "333" || valOut["tax_cents"] != "773" || valOut["total_cents"] != "10441" {
		t.Fatalf("unexpected validate-invoice outputs: %+v", valOut)
	}
}
