package invoice

import (
	"context"
	"fmt"
	"sync"
)

type Reservation struct {
	ID          string
	InvoiceID   string
	CostCenter  string
	AmountCents int64
}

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

type ReviewItem struct {
	InvoiceID          string
	CostCenter         string
	USDEquivalentCents int64
	PolicyNote         string
}

type Stores struct {
	ApprovedVendors map[string]bool
	BudgetRemaining map[string]int64
	Reservations    map[string]Reservation
	Journals        map[string]JournalEntry
	Audits          map[string]string
	ReviewQueue     []ReviewItem
}

var storeLocks sync.Map // map[*Stores]*sync.Mutex

func lockStores(s *Stores) func() {
	if s == nil {
		return func() {}
	}
	v, _ := storeLocks.LoadOrStore(s, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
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

// RebuildAudit reconstructs the audit record deterministically from Stores.Journals["JRN-" + invoiceID]
// and stores it in Stores.Audits[invoiceID]. Returns error if no journal exists.
func (s *Stores) RebuildAudit(invoiceID string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("stores is nil")
	}
	unlock := lockStores(s)
	defer unlock()
	j, ok := s.Journals["JRN-"+invoiceID]
	if !ok {
		return "", fmt.Errorf("no journal entry for invoice %q", invoiceID)
	}
	record := fmt.Sprintf("posted:%s:%s:%s:%d", j.InvoiceID, j.ID, j.CostCenter, j.USDEquivalentCents)
	if s.Audits == nil {
		s.Audits = make(map[string]string)
	}
	s.Audits[invoiceID] = record
	return record, nil
}

type InputV1 struct {
	InvoiceID     string
	VendorID      string
	Currency      string
	LineItemsJSON string
	CostCenter    string
	Scenario      string
}

type InputV2 struct {
	InvoiceID     string
	VendorID      string
	Currency      string
	LineItemsJSON string
	CostCenter    string
	Scenario      string
	DiscountBPS   string
}

type RunResult struct {
	InstanceID string
	Version    string
	Status     string
	Record     string
	Branch     string // "auto_approve" or "manual_review" when completed
	Error      string
}

type Session interface {
	SubmitV1(ctx context.Context, key string, in InputV1) (RunResult, error)
	Close() error
}

type PersistentHost interface {
	StartV1(ctx context.Context, in InputV1) (string, error)
	StartV2(ctx context.Context, in InputV2) (string, error)
	StartVersion(ctx context.Context, version string, inputs map[string]any) (string, error)
	RunUntilDone(ctx context.Context, instanceID string) (RunResult, error)
	Inspect(ctx context.Context, instanceID string) (InstanceInspection, error)
	Close() error
}

type InstanceInspection struct {
	InstanceID string
	Version    string
	Status     string
	EventCount int
	StepStarts map[string]int
	StepStates map[string]string
	Record     string
}
