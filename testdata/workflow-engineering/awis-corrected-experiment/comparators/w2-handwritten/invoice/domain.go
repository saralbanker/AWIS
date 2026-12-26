package invoice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	// WorkflowID is the AWIS workflow identifier for invoice approval.
	WorkflowID = "invoice-approval"
	// WorkflowNamespace is the AWIS namespace for invoice approval.
	WorkflowNamespace = "finance-ops"
	// VersionV1 is the initial workflow version.
	VersionV1 = "1.0.0"
)

var (
	invoiceIDRE = regexp.MustCompile(`^INV-[0-9]{4,}$`)

	validCurrencies = map[string]bool{
		"USD": true,
		"EUR": true,
	}
	validCostCenters = map[string]int64{
		"CC-ENG": 50000,
		"CC-OPS": 25000,
		"CC-MKT": 15000,
	}
	validScenarios = map[string]bool{
		"ok":                  true,
		"budget_insufficient": true,
		"post_fail":           true,
		"audit_fail":          true,
	}
)

// Reservation represents a budget reservation for an auto-approved invoice.
type Reservation struct {
	ID          string
	InvoiceID   string
	CostCenter  string
	AmountCents int64
}

// JournalEntry represents a posted ledger journal entry.
type JournalEntry struct {
	ID                 string
	InvoiceID          string
	VendorID           string
	Currency           string
	CostCenter         string
	TotalCents         int64
	USDEquivalentCents int64
	ReservationID      string
}

// ReviewItem represents an invoice routed to manual review.
type ReviewItem struct {
	InvoiceID          string
	CostCenter         string
	USDEquivalentCents int64
	PolicyNote         string
}

// Stores holds the controlled in-memory fixture state for invoice processing.
type Stores struct {
	ApprovedVendors map[string]bool
	BudgetRemaining map[string]int64
	Reservations    map[string]Reservation
	Journals        map[string]JournalEntry
	Audits          map[string]string
	ReviewQueue     []ReviewItem
}

// NewStores creates default fixtures:
//
//	ApprovedVendors: V-100, V-200, V-300
//	BudgetRemaining: CC-ENG=100000, CC-OPS=40000, CC-MKT=20000
func NewStores() *Stores {
	return &Stores{
		ApprovedVendors: map[string]bool{
			"V-100": true,
			"V-200": true,
			"V-300": true,
		},
		BudgetRemaining: map[string]int64{
			"CC-ENG": 100000,
			"CC-OPS": 40000,
			"CC-MKT": 20000,
		},
		Reservations: make(map[string]Reservation),
		Journals:     make(map[string]JournalEntry),
		Audits:       make(map[string]string),
		ReviewQueue:  nil,
	}
}

// RebuildAudit reconstructs the audit record deterministically from
// Stores.Journals["JRN-" + invoiceID] and stores it in Stores.Audits[invoiceID].
// Returns an error if no journal exists.
func (s *Stores) RebuildAudit(invoiceID string) (string, error) {
	if s == nil {
		return "", errors.New("stores is nil")
	}
	j, ok := s.Journals["JRN-"+invoiceID]
	if !ok {
		return "", fmt.Errorf("no journal entry found for invoice %q", invoiceID)
	}
	record := formatPostedRecord(j.InvoiceID, j.ID, j.CostCenter, strconv.FormatInt(j.USDEquivalentCents, 10))
	if s.Audits == nil {
		s.Audits = make(map[string]string)
	}
	s.Audits[invoiceID] = record
	return record, nil
}

// InputV1 holds the string inputs for v1.0.0 of invoice-approval.
type InputV1 struct {
	InvoiceID     string
	VendorID      string
	Currency      string
	LineItemsJSON string
	CostCenter    string
	Scenario      string
}

// InputV2 holds the string inputs for v2.0.0 of invoice-approval.
type InputV2 struct {
	InvoiceID     string
	VendorID      string
	Currency      string
	LineItemsJSON string
	CostCenter    string
	Scenario      string
	DiscountBPS   string
}

// RunResult summarizes a workflow execution result.
type RunResult struct {
	InstanceID string
	Version    string
	Status     string
	Record     string
	Branch     string // "auto_approve" or "manual_review" when completed
	Error      string
}

// Session runs v1.0.0 workflow instances in-memory with key-based admission.
type Session interface {
	SubmitV1(ctx context.Context, key string, in InputV1) (RunResult, error)
	Close() error
}

// PersistentHost runs workflow instances backed by SQLite storage.
type PersistentHost interface {
	StartV1(ctx context.Context, in InputV1) (string, error)
	StartV2(ctx context.Context, in InputV2) (string, error)
	StartVersion(ctx context.Context, version string, inputs map[string]any) (string, error)
	RunUntilDone(ctx context.Context, instanceID string) (RunResult, error)
	Inspect(ctx context.Context, instanceID string) (InstanceInspection, error)
	Close() error
}

// InstanceInspection reports persisted state and step event counts for an instance.
type InstanceInspection struct {
	InstanceID string
	Version    string
	Status     string
	EventCount int
	StepStarts map[string]int
	StepStates map[string]string
	Record     string
}

// storeGuard synchronizes all handler accesses to a *Stores pointer.
type storeGuard struct {
	mu sync.Mutex
	s  *Stores
}

func (g *storeGuard) isApprovedVendor(vendorID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.s == nil || g.s.ApprovedVendors == nil {
		return false
	}
	return g.s.ApprovedVendors[vendorID]
}

func (g *storeGuard) reserveBudget(invoiceID, costCenter string, usdEq int64, scenario string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if scenario == "budget_insufficient" {
		return "", fmt.Errorf("budget insufficient for invoice %s (scenario)", invoiceID)
	}
	rem, ok := g.s.BudgetRemaining[costCenter]
	if !ok || rem < usdEq {
		return "", fmt.Errorf("budget insufficient for cost center %s: remaining=%d required=%d", costCenter, rem, usdEq)
	}
	resID := "RES-" + invoiceID
	g.s.BudgetRemaining[costCenter] = rem - usdEq
	if g.s.Reservations == nil {
		g.s.Reservations = make(map[string]Reservation)
	}
	g.s.Reservations[resID] = Reservation{
		ID:          resID,
		InvoiceID:   invoiceID,
		CostCenter:  costCenter,
		AmountCents: usdEq,
	}
	return resID, nil
}

func (g *storeGuard) postLedger(invoiceID, vendorID, currency, costCenter string, totalCents, usdEq int64, reservationID, scenario string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if scenario == "post_fail" {
		// Compensate: release reservation and refund budget.
		if res, ok := g.s.Reservations[reservationID]; ok {
			g.s.BudgetRemaining[res.CostCenter] += res.AmountCents
			delete(g.s.Reservations, reservationID)
		}
		return "", fmt.Errorf("post ledger failed for invoice %s (scenario)", invoiceID)
	}
	jrnID := "JRN-" + invoiceID
	if g.s.Journals == nil {
		g.s.Journals = make(map[string]JournalEntry)
	}
	g.s.Journals[jrnID] = JournalEntry{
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

func (g *storeGuard) writeAudit(invoiceID, journalID, costCenter, usdEqStr, scenario string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if scenario == "audit_fail" {
		// Post-commit failure: leave budget deduction, reservation, and journal intact.
		return "", fmt.Errorf("write audit failed for invoice %s (scenario)", invoiceID)
	}
	record := formatPostedRecord(invoiceID, journalID, costCenter, usdEqStr)
	if g.s.Audits == nil {
		g.s.Audits = make(map[string]string)
	}
	g.s.Audits[invoiceID] = record
	return record, nil
}

func (g *storeGuard) parkForReview(invoiceID, costCenter string, usdEq int64, usdEqStr, policyNote string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.s.ReviewQueue = append(g.s.ReviewQueue, ReviewItem{
		InvoiceID:          invoiceID,
		CostCenter:         costCenter,
		USDEquivalentCents: usdEq,
		PolicyNote:         policyNote,
	})
	return "review:" + invoiceID + ":" + costCenter + ":" + usdEqStr
}

func formatPostedRecord(invoiceID, journalID, costCenter, usdEqStr string) string {
	return "posted:" + invoiceID + ":" + journalID + ":" + costCenter + ":" + usdEqStr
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

type lineItem struct {
	SKU       string `json:"sku"`
	Qty       int64  `json:"qty"`
	UnitCents int64  `json:"unit_cents"`
}

func parseLineItems(raw string) ([]lineItem, int64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, 0, errors.New("line_items_json is required")
	}
	dec := json.NewDecoder(bytes.NewBufferString(raw))
	dec.DisallowUnknownFields()

	var items []lineItem
	if err := dec.Decode(&items); err != nil {
		return nil, 0, fmt.Errorf("invalid line_items_json: %w", err)
	}
	// Reject trailing tokens after the JSON array.
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, 0, errors.New("line_items_json must not contain trailing tokens")
	}
	if len(items) < 1 || len(items) > 20 {
		return nil, 0, fmt.Errorf("line_items_json must contain between 1 and 20 items, got %d", len(items))
	}

	var subtotal int64
	for i, item := range items {
		if strings.TrimSpace(item.SKU) == "" {
			return nil, 0, fmt.Errorf("line item %d: sku must be non-empty", i)
		}
		if item.Qty < 1 {
			return nil, 0, fmt.Errorf("line item %d: qty must be >= 1", i)
		}
		if item.UnitCents < 1 {
			return nil, 0, fmt.Errorf("line item %d: unit_cents must be >= 1", i)
		}
		if item.Qty > math.MaxInt64/item.UnitCents {
			return nil, 0, fmt.Errorf("line item %d: line total overflows int64", i)
		}
		lineTotal := item.Qty * item.UnitCents
		if subtotal > math.MaxInt64-lineTotal {
			return nil, 0, errors.New("subtotal overflows int64")
		}
		subtotal += lineTotal
	}
	return items, subtotal, nil
}

func computeTaxAndTotal(currency string, taxableSubtotal int64) (tax, total int64, err error) {
	rate := int64(8)
	if currency == "EUR" {
		rate = 20
	}
	tax = roundHalfUpRatio(taxableSubtotal, rate, 100)
	if tax > math.MaxInt64-taxableSubtotal {
		return 0, 0, errors.New("total_cents overflows int64")
	}
	return tax, taxableSubtotal + tax, nil
}

func validateBaseInputs(g *storeGuard, invoiceID, vendorID, currency, lineItemsJSON, costCenter, scenario string) (subtotal int64, lineCount int, err error) {
	if !invoiceIDRE.MatchString(invoiceID) {
		return 0, 0, fmt.Errorf("invalid invoice_id %q: must match ^INV-[0-9]{4,}$", invoiceID)
	}
	if !g.isApprovedVendor(vendorID) {
		return 0, 0, fmt.Errorf("unapproved vendor_id %q", vendorID)
	}
	if !validCurrencies[currency] {
		return 0, 0, fmt.Errorf("invalid currency %q: must be USD or EUR", currency)
	}
	if _, ok := validCostCenters[costCenter]; !ok {
		return 0, 0, fmt.Errorf("unknown cost_center %q", costCenter)
	}
	if !validScenarios[scenario] {
		return 0, 0, fmt.Errorf("invalid scenario %q", scenario)
	}
	items, sub, err := parseLineItems(lineItemsJSON)
	if err != nil {
		return 0, 0, err
	}
	return sub, len(items), nil
}

func evalPolicy(totalCentsStr, currency, costCenter string) (usdEq int64, usdEqStr, policyNote string, autoApprove bool, err error) {
	totalCents, err := parseMoneyCents(totalCentsStr, "total_cents")
	if err != nil {
		return 0, "", "", false, err
	}
	threshold, ok := validCostCenters[costCenter]
	if !ok {
		return 0, "", "", false, fmt.Errorf("unknown cost_center %q", costCenter)
	}
	switch currency {
	case "USD":
		usdEq = totalCents
	case "EUR":
		fxIncrement := roundHalfUpRatio(totalCents, 10, 100)
		if fxIncrement > math.MaxInt64-totalCents {
			return 0, "", "", false, errors.New("usd_equivalent_cents overflows int64")
		}
		usdEq = totalCents + fxIncrement
	default:
		return 0, "", "", false, fmt.Errorf("invalid currency %q", currency)
	}
	usdEqStr = strconv.FormatInt(usdEq, 10)
	autoApprove = usdEq <= threshold
	if autoApprove {
		policyNote = fmt.Sprintf("within_threshold:%d", threshold)
	} else {
		policyNote = fmt.Sprintf("exceeds_threshold:%d", threshold)
	}
	return usdEq, usdEqStr, policyNote, autoApprove, nil
}

func strInput(inputs map[string]any, key string) (string, error) {
	v, ok := inputs[key]
	if !ok {
		return "", fmt.Errorf("missing input %q", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("input %q must be string, got %T", key, v)
	}
	return s, nil
}

func inputMapV1(in InputV1) map[string]any {
	return map[string]any{
		"invoice_id":      in.InvoiceID,
		"vendor_id":       in.VendorID,
		"currency":        in.Currency,
		"line_items_json": in.LineItemsJSON,
		"cost_center":     in.CostCenter,
		"scenario":        in.Scenario,
	}
}
