package invoice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	wfv1 "github.com/awis/awis/fixtures/w2-generated/invoice/generated_v1"
	"github.com/awis/awis/sdk"
)

var invoiceIDPattern = regexp.MustCompile(`^INV-[0-9]{4,}$`)

type lineItemDTO struct {
	SKU       string `json:"sku"`
	Qty       int64  `json:"qty"`
	UnitCents int64  `json:"unit_cents"`
}

// The invoice rates use 0 <= numerator <= denominator <= 10000.
func roundHalfUpRatio(cents, numerator, denominator int64) int64 {
	// Scale the quotient and remainder separately to avoid a wide product.
	whole := (cents / denominator) * numerator
	fraction := ((cents%denominator)*numerator + denominator/2) / denominator
	return whole + fraction
}

func parseMoneyCents(raw, field string) (int64, error) {
	cents, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", field, raw, err)
	}
	if cents < 0 {
		return 0, fmt.Errorf("invalid %s %q: cents must be nonnegative", field, raw)
	}
	return cents, nil
}

func thresholdForCostCenter(costCenter string) (int64, error) {
	switch costCenter {
	case "CC-ENG":
		return 50000, nil
	case "CC-OPS":
		return 25000, nil
	case "CC-MKT":
		return 15000, nil
	default:
		return 0, fmt.Errorf("invalid cost_center %q", costCenter)
	}
}

func parseLineItems(raw string) (subtotal int64, count int, err error) {
	if strings.TrimSpace(raw) == "" {
		return 0, 0, fmt.Errorf("line_items_json is required")
	}
	dec := json.NewDecoder(bytes.NewBufferString(raw))
	dec.DisallowUnknownFields()
	var items []lineItemDTO
	if err := dec.Decode(&items); err != nil {
		return 0, 0, fmt.Errorf("invalid line_items_json: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return 0, 0, fmt.Errorf("line_items_json contains trailing tokens")
	}
	if len(items) < 1 || len(items) > 20 {
		return 0, 0, fmt.Errorf("line_items_json must contain 1 to 20 items, got %d", len(items))
	}
	for i, item := range items {
		if strings.TrimSpace(item.SKU) == "" {
			return 0, 0, fmt.Errorf("line item %d has empty sku", i)
		}
		if item.Qty < 1 {
			return 0, 0, fmt.Errorf("line item %d qty must be >= 1", i)
		}
		if item.UnitCents < 1 {
			return 0, 0, fmt.Errorf("line item %d unit_cents must be >= 1", i)
		}
		if item.Qty > math.MaxInt64/item.UnitCents {
			return 0, 0, fmt.Errorf("line item %d amount overflows int64", i)
		}
		lineTotal := item.Qty * item.UnitCents
		if subtotal > math.MaxInt64-lineTotal {
			return 0, 0, fmt.Errorf("subtotal overflows int64")
		}
		subtotal += lineTotal
	}
	return subtotal, len(items), nil
}

func validateCommonInputs(stores *Stores, invoiceID, vendorID, currency, costCenter, scenario string) error {
	if !invoiceIDPattern.MatchString(invoiceID) {
		return fmt.Errorf("invalid invoice_id %q", invoiceID)
	}
	if stores == nil {
		return fmt.Errorf("stores is nil")
	}
	unlock := lockStores(stores)
	approved := stores.ApprovedVendors[vendorID]
	unlock()
	if !approved {
		return fmt.Errorf("unapproved vendor_id %q", vendorID)
	}
	if currency != "USD" && currency != "EUR" {
		return fmt.Errorf("invalid currency %q", currency)
	}
	if _, err := thresholdForCostCenter(costCenter); err != nil {
		return err
	}
	switch scenario {
	case "ok", "budget_insufficient", "post_fail", "audit_fail":
	default:
		return fmt.Errorf("invalid scenario %q", scenario)
	}
	return nil
}

func computeTaxAndTotal(currency string, taxableSubtotal int64) (tax, total int64, err error) {
	var rate int64
	switch currency {
	case "USD":
		rate = 8
	case "EUR":
		rate = 20
	default:
		return 0, 0, fmt.Errorf("invalid currency %q", currency)
	}
	tax = roundHalfUpRatio(taxableSubtotal, rate, 100)
	if tax > math.MaxInt64-taxableSubtotal {
		return 0, 0, fmt.Errorf("total_cents overflows int64")
	}
	return tax, taxableSubtotal + tax, nil
}

func computePolicy(costCenter, currency, totalCentsStr string) (usdEqStr, policyNote string, autoApprove bool, err error) {
	totalCents, err := parseMoneyCents(totalCentsStr, "total_cents")
	if err != nil {
		return "", "", false, err
	}
	var usdEq int64
	switch currency {
	case "USD":
		usdEq = totalCents
	case "EUR":
		fxIncrement := roundHalfUpRatio(totalCents, 10, 100)
		if fxIncrement > math.MaxInt64-totalCents {
			return "", "", false, fmt.Errorf("usd_equivalent_cents overflows int64")
		}
		usdEq = totalCents + fxIncrement
	default:
		return "", "", false, fmt.Errorf("invalid currency %q", currency)
	}
	threshold, err := thresholdForCostCenter(costCenter)
	if err != nil {
		return "", "", false, err
	}
	autoApprove = usdEq <= threshold
	if autoApprove {
		policyNote = fmt.Sprintf("within_threshold:%d", threshold)
	} else {
		policyNote = fmt.Sprintf("exceeds_threshold:%d", threshold)
	}
	return strconv.FormatInt(usdEq, 10), policyNote, autoApprove, nil
}

func doReserveBudget(stores *Stores, invoiceID, costCenter, usdEqStr, scenario string) (string, error) {
	usdEq, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents")
	if err != nil {
		return "", err
	}
	if scenario == "budget_insufficient" {
		return "", fmt.Errorf("budget insufficient (scenario) for %s", invoiceID)
	}
	unlock := lockStores(stores)
	defer unlock()
	remaining := stores.BudgetRemaining[costCenter]
	if remaining < usdEq {
		return "", fmt.Errorf("budget insufficient for %s: remaining %d < required %d", costCenter, remaining, usdEq)
	}
	resID := "RES-" + invoiceID
	if stores.BudgetRemaining == nil {
		stores.BudgetRemaining = make(map[string]int64)
	}
	if stores.Reservations == nil {
		stores.Reservations = make(map[string]Reservation)
	}
	stores.BudgetRemaining[costCenter] = remaining - usdEq
	stores.Reservations[resID] = Reservation{
		ID:          resID,
		InvoiceID:   invoiceID,
		CostCenter:  costCenter,
		AmountCents: usdEq,
	}
	return resID, nil
}

func doPostLedger(stores *Stores, invoiceID, vendorID, currency, costCenter, totalCentsStr, usdEqStr, reservationID, scenario string) (string, error) {
	totalCents, err := parseMoneyCents(totalCentsStr, "total_cents")
	if err != nil {
		return "", err
	}
	usdEq, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents")
	if err != nil {
		return "", err
	}
	unlock := lockStores(stores)
	defer unlock()
	if scenario == "post_fail" {
		if stores.BudgetRemaining == nil {
			stores.BudgetRemaining = make(map[string]int64)
		}
		stores.BudgetRemaining[costCenter] += usdEq
		delete(stores.Reservations, reservationID)
		return "", fmt.Errorf("ledger posting failed for %s", invoiceID)
	}
	jrnID := "JRN-" + invoiceID
	if stores.Journals == nil {
		stores.Journals = make(map[string]JournalEntry)
	}
	stores.Journals[jrnID] = JournalEntry{
		ID:                 jrnID,
		InvoiceID:          invoiceID,
		VendorID:           vendorID,
		Currency:           currency,
		CostCenter:         costCenter,
		TotalCents:         totalCents,
		USDEquivalentCents: usdEq,
		ReservationID:      reservationID,
	}
	return jrnID, nil
}

func doWriteAudit(stores *Stores, invoiceID, journalID, costCenter, usdEqStr, scenario string) (string, error) {
	if _, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents"); err != nil {
		return "", err
	}
	if scenario == "audit_fail" {
		return "", fmt.Errorf("audit write failed for %s", invoiceID)
	}
	record := fmt.Sprintf("posted:%s:%s:%s:%s", invoiceID, journalID, costCenter, usdEqStr)
	unlock := lockStores(stores)
	defer unlock()
	if stores.Audits == nil {
		stores.Audits = make(map[string]string)
	}
	stores.Audits[invoiceID] = record
	return record, nil
}

func doParkForReview(stores *Stores, invoiceID, costCenter, usdEqStr, policyNote string) (string, error) {
	usdEq, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents")
	if err != nil {
		return "", err
	}
	record := fmt.Sprintf("review:%s:%s:%d", invoiceID, costCenter, usdEq)
	unlock := lockStores(stores)
	defer unlock()
	stores.ReviewQueue = append(stores.ReviewQueue, ReviewItem{
		InvoiceID:          invoiceID,
		CostCenter:         costCenter,
		USDEquivalentCents: usdEq,
		PolicyNote:         policyNote,
	})
	return record, nil
}

type adapterV1 struct {
	stores *Stores
}

var _ wfv1.Adapter = (*adapterV1)(nil)

func (a *adapterV1) ValidateInvoice(_ sdk.StepContext, in wfv1.ValidateInvoiceInput) (wfv1.ValidateInvoiceOutput, error) {
	if err := validateCommonInputs(a.stores, in.InvoiceId, in.VendorId, in.Currency, in.CostCenter, in.Scenario); err != nil {
		return wfv1.ValidateInvoiceOutput{}, err
	}
	subtotal, count, err := parseLineItems(in.LineItemsJson)
	if err != nil {
		return wfv1.ValidateInvoiceOutput{}, err
	}
	tax, total, err := computeTaxAndTotal(in.Currency, subtotal)
	if err != nil {
		return wfv1.ValidateInvoiceOutput{}, err
	}
	return wfv1.ValidateInvoiceOutput{
		InvoiceId:     in.InvoiceId,
		VendorId:      in.VendorId,
		Currency:      in.Currency,
		CostCenter:    in.CostCenter,
		SubtotalCents: strconv.FormatInt(subtotal, 10),
		TaxCents:      strconv.FormatInt(tax, 10),
		TotalCents:    strconv.FormatInt(total, 10),
		LineCount:     strconv.Itoa(count),
	}, nil
}

func (a *adapterV1) EvaluatePolicy(_ sdk.StepContext, in wfv1.EvaluatePolicyInput) (wfv1.EvaluatePolicyOutput, error) {
	usdEq, note, approve, err := computePolicy(in.CostCenter, in.Currency, in.TotalCents)
	if err != nil {
		return wfv1.EvaluatePolicyOutput{}, err
	}
	return wfv1.EvaluatePolicyOutput{
		UsdEquivalentCents: usdEq,
		PolicyNote:         note,
		AutoApprove:        approve,
	}, nil
}

func (a *adapterV1) ReserveBudget(_ sdk.StepContext, in wfv1.ReserveBudgetInput) (wfv1.ReserveBudgetOutput, error) {
	resID, err := doReserveBudget(a.stores, in.InvoiceId, in.CostCenter, in.UsdEquivalentCents, in.Scenario)
	if err != nil {
		return wfv1.ReserveBudgetOutput{}, err
	}
	return wfv1.ReserveBudgetOutput{ReservationId: resID}, nil
}

func (a *adapterV1) PostLedger(_ sdk.StepContext, in wfv1.PostLedgerInput) (wfv1.PostLedgerOutput, error) {
	jrnID, err := doPostLedger(a.stores, in.InvoiceId, in.VendorId, in.Currency, in.CostCenter, in.TotalCents, in.UsdEquivalentCents, in.ReservationId, in.Scenario)
	if err != nil {
		return wfv1.PostLedgerOutput{}, err
	}
	return wfv1.PostLedgerOutput{JournalId: jrnID}, nil
}

func (a *adapterV1) WriteAudit(_ sdk.StepContext, in wfv1.WriteAuditInput) (wfv1.WriteAuditOutput, error) {
	record, err := doWriteAudit(a.stores, in.InvoiceId, in.JournalId, in.CostCenter, in.UsdEquivalentCents, in.Scenario)
	if err != nil {
		return wfv1.WriteAuditOutput{}, err
	}
	return wfv1.WriteAuditOutput{Record: record}, nil
}

func (a *adapterV1) ParkForReview(_ sdk.StepContext, in wfv1.ParkForReviewInput) (wfv1.ParkForReviewOutput, error) {
	record, err := doParkForReview(a.stores, in.InvoiceId, in.CostCenter, in.UsdEquivalentCents, in.PolicyNote)
	if err != nil {
		return wfv1.ParkForReviewOutput{}, err
	}
	return wfv1.ParkForReviewOutput{Record: record}, nil
}
