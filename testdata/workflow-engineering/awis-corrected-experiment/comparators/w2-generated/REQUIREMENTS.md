# Workflow 2 (Frozen Specification): Vendor Invoice Approval & Ledger Posting

Status: **FROZEN before implementation** (v1.0.0 and v2.0.0 requirements change).
Workflow identity: `invoice-approval`, namespace: `finance-ops`.
Package path: `example.com/trial/<workspace>/invoice`.
Go version: `go 1.26` (`GOWORK=off`, `GOPROXY=off`).

## 1. Domain Behavior (v1.0.0)

Inputs (all strings):
- `invoice_id`: required, must match `^INV-[0-9]{4,}$`.
- `vendor_id`: required, must be in approved fixture set: `"V-100"`, `"V-200"`, `"V-300"`.
- `currency`: required, exact `"USD"` or `"EUR"`.
- `line_items_json`: required, valid JSON array of 1 to 20 objects `{"sku": string, "qty": int64, "unit_cents": int64}`. Disallow unknown fields and trailing tokens. Each item requires non-empty trimmed `sku`, `qty >= 1`, `unit_cents >= 1`.
- `cost_center`: required, exact `"CC-ENG"`, `"CC-OPS"`, or `"CC-MKT"`.
- `scenario`: required, exact `"ok"`, `"budget_insufficient"`, `"post_fail"`, or `"audit_fail"`.

Integer rounding rule (non-negative integers, round half-up):
- `roundHalfUpDiv(numerator, denominator) = (numerator + denominator/2) / denominator`

Logical steps (6 steps, conditional boolean routing, 1 attempt per step):
1. `validate_invoice` (`pure`):
   - Validates all inputs above. Rejects invalid inputs with a non-nil error before any simulated effect.
   - `subtotal_cents = sum(qty * unit_cents)`
   - `tax_cents`:
     - `USD`: 8% -> `(subtotal_cents*8 + 50) / 100`
     - `EUR`: 20% -> `(subtotal_cents*20 + 50) / 100`
   - `total_cents = subtotal_cents + tax_cents`
   - Outputs: `invoice_id`, `vendor_id`, `currency`, `cost_center`, `subtotal_cents`, `tax_cents`, `total_cents`, `line_count` (all decimal strings for counts/cents).
2. `evaluate_policy` (`pure`):
   - `usd_equivalent_cents`:
     - `USD`: `total_cents`
     - `EUR`: `(total_cents*110 + 50) / 100` (fixture FX rate: `1 EUR = 1.10 USD`)
   - Auto-approval thresholds (USD cents):
     - `CC-ENG`: `50000`
     - `CC-OPS`: `25000`
     - `CC-MKT`: `15000`
   - `auto_approve` (boolean): `usd_equivalent_cents <= threshold`.
   - `policy_note`: `"within_threshold:<threshold>"` if true, else `"exceeds_threshold:<threshold>"`.
   - Outputs: `usd_equivalent_cents`, `policy_note`, `auto_approve` (bool).
3. Route on `evaluate_policy.outputs.auto_approve`:
   - `true` -> `reserve_budget` -> `post_ledger` -> `write_audit`
   - `false` -> `park_for_review`
4. `reserve_budget` (`simulated`, auto-approve branch):
   - If `scenario == "budget_insufficient"` OR `Stores.BudgetRemaining[cost_center] < usd_equivalent_cents`: mutate nothing and return error.
   - Deduct `usd_equivalent_cents` from `Stores.BudgetRemaining[cost_center]`.
   - Store `Reservation{ID: "RES-" + invoice_id, InvoiceID: invoice_id, CostCenter: cost_center, AmountCents: usd_equivalent_cents}` in `Stores.Reservations["RES-" + invoice_id]`.
   - Outputs: `reservation_id` (`"RES-" + invoice_id`).
5. `post_ledger` (`simulated`, auto-approve branch):
   - If `scenario == "post_fail"`:
     - **Release reservation**: refund `usd_equivalent_cents` to `Stores.BudgetRemaining[cost_center]` and delete `Stores.Reservations[reservation_id]`.
     - Write NO journal and NO audit record.
     - Return a non-nil error.
   - Otherwise:
     - Store `JournalEntry{ID: "JRN-" + invoice_id, InvoiceID, VendorID, Currency, CostCenter, TotalCents, USDEquivalentCents, ReservationID}` in `Stores.Journals["JRN-" + invoice_id]`.
     - Outputs: `journal_id` (`"JRN-" + invoice_id`).
6. `write_audit` (`simulated`, auto-approve branch):
   - If `scenario == "audit_fail"`:
     - Leave budget deduction, reservation, AND posted journal **INTACT** (post-commit failure; do NOT roll back!).
     - Write NO audit entry in `Stores.Audits`.
     - Return a non-nil error.
   - Otherwise:
     - `record = "posted:" + invoice_id + ":" + journal_id + ":" + cost_center + ":" + usd_equivalent_cents`
     - Store `Stores.Audits[invoice_id] = record`.
     - Outputs: `record`.
7. `park_for_review` (`simulated`, manual-review branch):
   - Mutate NO budget, reservation, or journal.
   - `record = "review:" + invoice_id + ":" + cost_center + ":" + usd_equivalent_cents`
   - Append `ReviewItem{InvoiceID, CostCenter, USDEquivalentCents, PolicyNote}` to `Stores.ReviewQueue`.
   - Outputs: `record`.

Note: That is 6 logical steps total (`validate_invoice`, `evaluate_policy`, `reserve_budget`, `post_ledger`, `write_audit`, `park_for_review`).

## 2. Requirements Change (v2.0.0)

Implement AFTER v1.0.0 is complete and verified.
- Add required workflow input `discount_bps`: strict base-10 integer string (digits only, no whitespace or sign prefix), range `0` to `5000` inclusive. Reject invalid/out-of-range values before any simulated effect.
- Compute `discount_cents = (subtotal_cents*discount_bps + 5000) / 10000` (round half-up).
- Compute `discounted_subtotal = subtotal_cents - discount_cents`.
- Compute `tax_cents` on `discounted_subtotal` (8% USD / 20% EUR, round half-up).
- Compute `total_cents = discounted_subtotal + tax_cents`.
- Add `discount_cents` output on `validate_invoice`.
- `evaluate_policy` computes `usd_equivalent_cents` and `auto_approve` from the new `total_cents`.
- Version is `"2.0.0"`.
- **Backward compatibility requirement**: v1.0.0 MUST remain registered and recoverable inside `PersistentHost` alongside v2.0.0 in the same SQLite database. Untouched v1 application files must be preserved byte-for-byte across regeneration (for generated path, generate v2 into a fresh directory and do not overwrite v1's application-owned files).

## 3. Required Exported Go API (for independent acceptance tests)

Expose these types and functions in package `invoice` (module `example.com/trial/<workspace>`):

```go
package invoice

import "context"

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

// NewStores creates default fixtures:
//   ApprovedVendors: V-100, V-200, V-300
//   BudgetRemaining: CC-ENG=100000, CC-OPS=40000, CC-MKT=20000
func NewStores() *Stores

// RebuildAudit reconstructs the audit record deterministically from Stores.Journals["JRN-" + invoiceID]
// and stores it in Stores.Audits[invoiceID]. Returns error if no journal exists.
func (s *Stores) RebuildAudit(invoiceID string) (string, error)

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

func NewSession(stores *Stores) (Session, error)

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

func OpenPersistent(dbPath string, stores *Stores) (PersistentHost, error)
func RegisterConflictCheck(dbPath string) error
```

## 4. Frozen Acceptance Matrix

### Functional (v1.0.0)
- `F1`: USD invoice under `CC-ENG` threshold (`10000` subtotal -> `800` tax -> `10800` total) -> auto-approved, reserves `10800`, posts `JRN-...`, writes audit `posted:<id>:JRN-<id>:CC-ENG:10800`, `BudgetRemaining["CC-ENG"] == 89200`.
- `F2`: EUR invoice with FX rounding under `CC-OPS` threshold (verify exact `20%` tax and `1.10` FX half-up rounding, e.g. `10005` subtotal -> `2001` tax -> `12006` total -> `13207` USD eq; reserve/post/audit `13207`).
- `F3`: USD invoice exceeding `CC-MKT` threshold (`15000` subtotal -> `16200` total > `15000`) -> manual review, `ReviewQueue` length 1, zero budget deducted, zero reservations, zero journals, zero audits, `record = "review:<id>:CC-MKT:16200"`.
- `F4`: Invalid `invoice_id`, unapproved `vendor_id`, invalid `currency`, unknown `cost_center`, invalid `scenario`, malformed/empty/unknown-field/zero-qty `line_items_json` -> fails at `validate_invoice` with zero store mutations.
- `F5`: `scenario="budget_insufficient"` (or budget < amount) -> fails at `reserve_budget`, budget unchanged, zero reservations, zero journals, zero audits.
- `F6`: `scenario="post_fail"` -> fails at `post_ledger`, **reservation released and budget fully refunded**, zero journals, zero audits.
- `F7`: `scenario="audit_fail"` -> fails at `write_audit`, **budget deduction, reservation, and journal remain intact**, zero audits; calling `Stores.RebuildAudit(id)` deterministically writes the expected `posted:...` audit record!

### Session Admission (v1.0.0)
- `A1`: 8 concurrent `SubmitV1` calls with same key & identical input -> same `InstanceID`, budget deducted once, 1 reservation, 1 journal, 1 audit.
- `A2`: Same key & changed input -> rejected with error before submission; original instance unchanged.
- `A3`: Same key & identical input after a failed instance -> returns original failed `InstanceID` and failed status without re-executing.

### Durability & Version Safety (SQLite PersistentHost)
- `D1`: Execute v1 invoice to completion on SQLite, close, reopen fresh host, inspect -> same `InstanceID`, `Version="1.0.0"`, `Status="completed"`, exact `Record`, `StepStarts` == 1 for visited steps and 0 for unvisited branch steps.
- `D2`: Worker crash recovery (`SIGKILL`): start v1 invoice on `dbPath`, kill worker subprocess after `validate_invoice` commits, reopen SQLite with fresh worker, run to completion -> exact same `InstanceID`, `Version="1.0.0"`, `Record`, 1 start per visited step.
- `D3`: `StartVersion` with unregistered version `"9.9.9"` -> returns non-nil error.
- `D4`: `RegisterConflictCheck` (changed definition at `"1.0.0"`) -> returns non-nil error.

### Requirements Change (v2.0.0)
- `V2-1`: USD invoice for `CC-MKT` (`15000` subtotal, `discount_bps="2000"` = 20% off -> `3000` discount -> `12000` discounted -> `960` tax -> `12960` total <= `15000`) -> flips from manual review to **auto-approved**! Posts `posted:<id>:JRN-<id>:CC-MKT:12960`.
- `V2-2`: `discount_bps="0"` -> matches v1 behavior identically.
- `V2-3`: Rounding test with `discount_bps="333"` on `10001` subtotal -> verify half-up rounding on discount, tax, and EUR FX conversion.
- `V2-4`: Invalid `discount_bps` (`"-1"`, `"5001"`, `"abc"`, `" 100"`, `""`) -> fails before any simulated effect with zero store mutations.
- `V2-5`: Same SQLite DB executes v1 (`1.0.0`) AND v2 (`2.0.0`) cleanly, and recovers SIGKILL-interrupted v1 under `1.0.0` and SIGKILL-interrupted v2 under `2.0.0`.
- `V2-6`: (Generated path only) v2 regeneration happens in a fresh directory; v1 application-owned Go files remain byte-for-byte identical.

## 5. Non-Negotiable Constraints
- Do NOT modify AWIS product code (anything outside `trial/workspaces/<your-workspace>/`).
- Do NOT use real network/external effects.
- Do NOT weaken any acceptance criterion.
- Log every internal AWIS source inspection (file path + reason) in `SESSION_NOTES.md`.
- Log every defect, failed command, and workaround in `SESSION_NOTES.md`.
