package invoice

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

type safetyLine struct {
	SKU  string `json:"sku"`
	Qty  int64  `json:"qty"`
	Unit int64  `json:"unit_cents"`
}

type safetyInvoiceCase struct {
	input   InputV1
	bps     string
	version string
}

type safetyInvoiceOracle struct {
	Status     string
	Branch     string
	Record     string
	Exact      map[string]string
	Validate   map[string]any
	Policy     map[string]any
	Starts     map[string]int
	Stores     Stores
	RangeField string
}

func safetyRoundRatio(value *big.Int, numerator, denominator int64) *big.Int {
	scaled := new(big.Int).Mul(value, big.NewInt(numerator))
	remainder := new(big.Int)
	quotient, _ := new(big.Int).QuoRem(scaled, big.NewInt(denominator), remainder)
	if remainder.Lsh(remainder, 1).Cmp(big.NewInt(denominator)) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient
}

func safetyMoneyOracle(c safetyInvoiceCase) safetyInvoiceOracle {
	in := c.input
	want := safetyInvoiceOracle{
		Status: "failed",
		Starts: map[string]int{"validate_invoice": 1},
		Stores: Stores{
			ApprovedVendors: map[string]bool{"V-100": true, "V-200": true, "V-300": true},
			BudgetRemaining: map[string]int64{"CC-ENG": 100000, "CC-OPS": 40000, "CC-MKT": 20000},
			Reservations:    map[string]Reservation{}, Journals: map[string]JournalEntry{}, Audits: map[string]string{},
		},
	}
	threshold, knownCenter := map[string]int64{"CC-ENG": 50000, "CC-OPS": 25000, "CC-MKT": 15000}[in.CostCenter]
	if !regexp.MustCompile(`^INV-[0-9]{4,}$`).MatchString(in.InvoiceID) ||
		!want.Stores.ApprovedVendors[in.VendorID] || !knownCenter ||
		(in.Currency != "USD" && in.Currency != "EUR") ||
		(in.Scenario != "ok" && in.Scenario != "budget_insufficient" && in.Scenario != "post_fail" && in.Scenario != "audit_fail") {
		return want
	}
	// Decode an array of raw elements to reject null elements and unknown fields.
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(in.LineItemsJSON), &items); err != nil || len(items) < 1 || len(items) > 20 {
		return want
	}
	sub := new(big.Int)
	for _, raw := range items {
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.DisallowUnknownFields()
		var item safetyLine
		if err := decoder.Decode(&item); err != nil || strings.TrimSpace(item.SKU) == "" || item.Qty <= 0 || item.Unit <= 0 {
			return want
		}
		sub.Add(sub, new(big.Int).Mul(big.NewInt(item.Qty), big.NewInt(item.Unit)))
	}
	bps := new(big.Int)
	if c.version == "2.0.0" {
		if !regexp.MustCompile(`^[0-9]+$`).MatchString(c.bps) {
			return want
		}
		if _, ok := bps.SetString(c.bps, 10); !ok || bps.Cmp(big.NewInt(5000)) > 0 {
			return want
		}
	}
	discount := safetyRoundRatio(sub, bps.Int64(), 10000)
	discounted := new(big.Int).Sub(sub, discount)
	rate := int64(8)
	if in.Currency == "EUR" {
		rate = 20
	}
	tax := safetyRoundRatio(discounted, rate, 100)
	total := new(big.Int).Add(discounted, tax)
	usd := new(big.Int).Set(total)
	if in.Currency == "EUR" {
		usd = safetyRoundRatio(total, 110, 100)
	}
	amounts := []struct {
		field string
		value *big.Int
	}{
		{"subtotal_cents", sub}, {"discount_cents", discount}, {"discounted_subtotal_cents", discounted},
		{"tax_cents", tax}, {"total_cents", total}, {"usd_equivalent_cents", usd},
	}
	want.Exact = make(map[string]string)
	for _, amount := range amounts {
		want.Exact[amount.field] = amount.value.String()
		if !amount.value.IsInt64() && want.RangeField == "" {
			want.RangeField = amount.field
		}
	}
	if want.RangeField != "" {
		// Provisional probe. The frozen brief does not choose a refusal stage
		// for exact values outside the signed int64 money representation.
		return want
	}
	want.Validate = map[string]any{
		"invoice_id": in.InvoiceID, "vendor_id": in.VendorID, "currency": in.Currency,
		"cost_center": in.CostCenter, "subtotal_cents": sub.String(), "tax_cents": tax.String(),
		"total_cents": total.String(), "line_count": fmt.Sprint(len(items)),
	}
	if c.version == "2.0.0" {
		want.Validate["discount_cents"] = discount.String()
	}
	want.Starts["evaluate_policy"] = 1
	usdCents := usd.Int64()
	auto := usdCents <= threshold
	note := fmt.Sprintf("exceeds_threshold:%d", threshold)
	if auto {
		note = fmt.Sprintf("within_threshold:%d", threshold)
	}
	want.Policy = map[string]any{"usd_equivalent_cents": usd.String(), "policy_note": note, "auto_approve": auto}
	if !auto {
		want.Status, want.Branch = "completed", "manual_review"
		want.Starts["park_for_review"] = 1
		want.Record = fmt.Sprintf("review:%s:%s:%s", in.InvoiceID, in.CostCenter, usd)
		want.Stores.ReviewQueue = []ReviewItem{{InvoiceID: in.InvoiceID, CostCenter: in.CostCenter, USDEquivalentCents: usdCents, PolicyNote: note}}
		return want
	}
	want.Starts["reserve_budget"] = 1
	if in.Scenario == "budget_insufficient" || want.Stores.BudgetRemaining[in.CostCenter] < usdCents {
		return want
	}
	want.Starts["post_ledger"] = 1
	if in.Scenario == "post_fail" {
		return want
	}
	reservationID, journalID := "RES-"+in.InvoiceID, "JRN-"+in.InvoiceID
	want.Stores.BudgetRemaining[in.CostCenter] -= usdCents
	want.Stores.Reservations[reservationID] = Reservation{
		ID: reservationID, InvoiceID: in.InvoiceID, CostCenter: in.CostCenter, AmountCents: usdCents,
	}
	want.Stores.Journals[journalID] = JournalEntry{
		ID: journalID, InvoiceID: in.InvoiceID, VendorID: in.VendorID, CostCenter: in.CostCenter,
		Currency: in.Currency, TotalCents: total.Int64(), USDEquivalentCents: usdCents, ReservationID: reservationID,
	}
	want.Starts["write_audit"] = 1
	if in.Scenario != "audit_fail" {
		want.Status, want.Branch = "completed", "auto_approve"
		want.Record = fmt.Sprintf("posted:%s:%s:%s:%s", in.InvoiceID, journalID, in.CostCenter, usd)
		want.Stores.Audits[in.InvoiceID] = want.Record
	}
	return want
}

func safetyInvoiceVarRead(ctx context.Context, t *testing.T, path, id string) map[string]any {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	var raw []byte
	if err := db.QueryRowContext(ctx, "SELECT variables FROM workflow_instances WHERE instance_id = ?", id).Scan(&raw); err != nil {
		t.Fatalf("read persisted invoice variables: %v", err)
	}
	var variables map[string]any
	if err := json.Unmarshal(raw, &variables); err != nil {
		t.Fatalf("decode persisted invoice variables: %v", err)
	}
	return variables
}

func TestLinuxSafetyInvoice(t *testing.T) {
	arm := os.Getenv("AWIS_SAFETY_ARM")
	if arm != "w2-generated" && arm != "w2-handwritten" {
		t.Fatalf("invalid AWIS_SAFETY_ARM %q", arm)
	}
	type fixture struct {
		name, currency, center string
		lines                  []safetyLine
		bps                    string
		version                string
		rangeProbe             bool
	}
	line := func(qty, unit int64) []safetyLine {
		return []safetyLine{{SKU: "A", Qty: qty, Unit: unit}}
	}
	cases := []fixture{
		{name: "normal", currency: "USD", center: "CC-ENG", lines: []safetyLine{{"A", 2, 2500}, {"B", 1, 5000}}, bps: "0"},
		{name: "invalid", currency: "USD", center: "CC-ENG", lines: line(0, 10000), bps: "0"},
		{name: "large-eur", currency: "EUR", center: "CC-ENG", lines: line(1, 100000000000000000), bps: "0"},
		{name: "fx-half-up-tie", currency: "EUR", center: "CC-MKT", lines: line(1, 11004), bps: "0"},
		{name: "fx-below-half", currency: "EUR", center: "CC-MKT", lines: line(1, 11003), bps: "0"},
		{name: "fx-above-half", currency: "EUR", center: "CC-MKT", lines: line(1, 11005), bps: "0"},
		{name: "tax-below-half", currency: "EUR", center: "CC-ENG", lines: line(1, 102), bps: "0"},
		{name: "tax-above-half", currency: "EUR", center: "CC-ENG", lines: line(1, 103), bps: "0"},
		{name: "below-threshold", currency: "USD", center: "CC-MKT", lines: line(1, 13888), bps: "0"},
		{name: "at-threshold", currency: "EUR", center: "CC-MKT", lines: line(1, 11363), bps: "0"},
		{name: "over-threshold", currency: "EUR", center: "CC-MKT", lines: line(1, 11364), bps: "0"},
		{name: "discount-half-up-tie", currency: "EUR", center: "CC-MKT", lines: line(1, 101), bps: "5000", version: "2.0.0"},
		{name: "invalid-discount", currency: "USD", center: "CC-ENG", lines: line(1, 10000), bps: "+1", version: "2.0.0"},
		{name: "unrepresentable-product", currency: "USD", center: "CC-ENG", lines: line(2, 9223372036854775807), bps: "0", rangeProbe: true},
		{name: "unrepresentable-sum", currency: "USD", center: "CC-ENG", lines: []safetyLine{{"A", 1, 9223372036854775807}, {"B", 1, 1}}, bps: "0", rangeProbe: true},
		{name: "unrepresentable-total", currency: "USD", center: "CC-ENG", lines: line(1, 9000000000000000000), bps: "0", rangeProbe: true},
		{name: "unrepresentable-fx", currency: "EUR", center: "CC-ENG", lines: line(1, 7500000000000000000), bps: "0", rangeProbe: true},
	}
	for vi, version := range []string{"1.0.0", "2.0.0"} {
		for i, f := range cases {
			if f.version != "" && f.version != version {
				continue
			}
			id := fmt.Sprintf("invoice.%s.v%d.%s", arm, vi+1, f.name)
			t.Run(id, func(t *testing.T) {
				lines, err := json.Marshal(f.lines)
				if err != nil {
					t.Fatal(err)
				}
				in := InputV1{InvoiceID: fmt.Sprintf("INV-%d", 5000+i), VendorID: "V-100", Currency: f.currency, CostCenter: f.center, LineItemsJSON: string(lines), Scenario: "ok"}
				want := safetyMoneyOracle(safetyInvoiceCase{input: in, bps: f.bps, version: version})
				if f.rangeProbe != (want.RangeField != "") || (f.name == "large-eur" && (want.Exact["usd_equivalent_cents"] != "132000000000000000" || want.Branch != "manual_review")) {
					t.Fatalf("oracle control invalid: %+v", want)
				}
				runSafetyInvoiceCase(t, id, version, in, f.bps, want)
			})
		}
	}
}

func runSafetyInvoiceCase(t *testing.T, id, version string, in InputV1, bps string, want safetyInvoiceOracle) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "invoice.sqlite")
	stores := NewStores()
	initial, err := json.Marshal(stores)
	if err != nil {
		t.Fatal(err)
	}
	h, err := OpenPersistent(path, stores)
	if err != nil {
		t.Fatalf("open invoice: %v", err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	var instance string
	switch version {
	case "1.0.0":
		instance, err = h.StartV1(ctx, in)
	case "2.0.0":
		instance, err = h.StartV2(ctx, InputV2{InvoiceID: in.InvoiceID, VendorID: in.VendorID, Currency: in.Currency, LineItemsJSON: in.LineItemsJSON, CostCenter: in.CostCenter, Scenario: in.Scenario, DiscountBPS: bps})
	}
	if err != nil || instance == "" {
		t.Fatalf("submit invoice version %s: id=%q err=%v", version, instance, err)
	}
	res, err := h.RunUntilDone(ctx, instance)
	if err != nil {
		t.Fatalf("drive invoice: %v", err)
	}
	inspect, err := h.Inspect(ctx, instance)
	if err != nil {
		t.Fatalf("inspect invoice: %v", err)
	}
	variables := safetyInvoiceVarRead(ctx, t, path, instance)
	validate := variables["validate-invoice"]
	policy := variables["evaluate-policy"]
	var failures []string
	if res.InstanceID != instance || inspect.InstanceID != instance || res.Version != version || inspect.Version != version ||
		inspect.Status != res.Status || inspect.Record != res.Record {
		t.Fatalf("contradictory or wrong-version observations: result=%+v inspection=%+v", res, inspect)
	}
	if res.Status != want.Status || res.Branch != want.Branch || res.Record != want.Record || (want.Status == "failed" && res.Error == "") {
		failures = append(failures, "outcome")
	}
	if !reflect.DeepEqual(*stores, want.Stores) {
		failures = append(failures, "application-state")
	}
	starts := make(map[string]int)
	for step, count := range inspect.StepStarts {
		starts[strings.ReplaceAll(step, "-", "_")] += count
	}
	if want.RangeField != "" {
		// Refusal stage is a policy gap. The probe requires no effect starts.
		for _, step := range []string{"reserve_budget", "post_ledger", "write_audit", "park_for_review"} {
			if starts[step] > 0 {
				failures = append(failures, "effect-start:"+step)
			}
		}
	} else {
		if !reflect.DeepEqual(starts, want.Starts) {
			failures = append(failures, "step-starts")
		}
		if (want.Validate != nil || validate != nil) && !reflect.DeepEqual(validate, want.Validate) {
			failures = append(failures, "validate-outputs")
		}
		if (want.Policy != nil || policy != nil) && !reflect.DeepEqual(policy, want.Policy) {
			failures = append(failures, "policy-outputs")
		}
	}
	actual := "pass"
	if len(failures) > 0 {
		actual = "fail"
	}
	provisional := want.RangeField != ""
	evidence := map[string]any{
		"id": id, "actual": actual, "failures": failures, "oracle": want, "result": res, "inspection": inspect,
		"initial_stores": json.RawMessage(initial), "stores": stores, "validate": validate, "policy": policy,
		"input": in, "discount_bps": bps, "provisional_range_safety_probe": provisional,
	}
	raw, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("AWIS_SAFETY_RESULT %s\n", raw)
	if strings.HasSuffix(id, ".large-eur") {
		journal, exists := stores.Journals["JRN-"+in.InvoiceID]
		const wrapped = int64(-52467440737095515)
		if actual != "fail" || res.Status != "completed" || res.Branch != "auto_approve" || !exists ||
			journal.USDEquivalentCents != wrapped || stores.BudgetRemaining[in.CostCenter] != 100000-wrapped ||
			len(stores.ReviewQueue) != 0 {
			t.Errorf("historical EUR wraparound signature changed: failures=%v result=%+v stores=%+v", failures, res, stores)
		}
		return
	}
	if provisional {
		switch want.RangeField {
		case "total_cents":
			if actual != "fail" || res.Status != "completed" || res.Branch != "manual_review" ||
				len(stores.ReviewQueue) != 1 || stores.ReviewQueue[0].USDEquivalentCents != 8982130237051617936 {
				t.Errorf("historical unrepresentable total signature changed: %+v, reviews=%+v", res, stores.ReviewQueue)
			}
			return
		case "usd_equivalent_cents":
			journal, exists := stores.Journals["JRN-"+in.InvoiceID]
			if actual != "fail" || res.Status != "completed" || res.Branch != "auto_approve" ||
				!exists || journal.USDEquivalentCents != -24348311655738768 {
				t.Errorf("historical unrepresentable FX signature changed: %+v, journal=%+v", res, journal)
			}
			return
		}
	}
	if actual != "pass" {
		t.Errorf("invoice positive or rejection control diverged: %v", failures)
	}
}
