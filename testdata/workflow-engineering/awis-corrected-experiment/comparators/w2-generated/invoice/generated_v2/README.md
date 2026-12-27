# Vendor Invoice Approval \& Ledger Posting

Workflow `finance-ops/invoice-approval@2.0.0` · Go requirements v1 · `experimental-go-fixture-v1`

## Implement the adapter

Implement every method of [`Adapter` in contracts_gen.go](contracts_gen.go)
in application-owned Go files. The table maps step and operation IDs to the
required methods and types. Input sources use selectors from
[workflow.intent.yaml](workflow.intent.yaml).

| Step / operation | Adapter method and types | Input field ← source | Declared effect |
| --- | --- | --- | --- |
| `validate-invoice` | `Adapter.ValidateInvoice`, `ValidateInvoiceInput`, `ValidateInvoiceOutput` | `CostCenter` ← `workflow.inputs.cost_center`, `Currency` ← `workflow.inputs.currency`, `DiscountBps` ← `workflow.inputs.discount_bps`, `InvoiceId` ← `workflow.inputs.invoice_id`, `LineItemsJson` ← `workflow.inputs.line_items_json`, `Scenario` ← `workflow.inputs.scenario`, `VendorId` ← `workflow.inputs.vendor_id` | `pure` |
| `evaluate-policy` | `Adapter.EvaluatePolicy`, `EvaluatePolicyInput`, `EvaluatePolicyOutput` | `CostCenter` ← `steps.validate-invoice.outputs.cost_center`, `Currency` ← `steps.validate-invoice.outputs.currency`, `TotalCents` ← `steps.validate-invoice.outputs.total_cents` | `pure` |
| `reserve-budget` | `Adapter.ReserveBudget`, `ReserveBudgetInput`, `ReserveBudgetOutput` | `CostCenter` ← `steps.validate-invoice.outputs.cost_center`, `InvoiceId` ← `steps.validate-invoice.outputs.invoice_id`, `Scenario` ← `workflow.inputs.scenario`, `UsdEquivalentCents` ← `steps.evaluate-policy.outputs.usd_equivalent_cents` | `simulated` |
| `post-ledger` | `Adapter.PostLedger`, `PostLedgerInput`, `PostLedgerOutput` | `CostCenter` ← `steps.validate-invoice.outputs.cost_center`, `Currency` ← `steps.validate-invoice.outputs.currency`, `InvoiceId` ← `steps.validate-invoice.outputs.invoice_id`, `ReservationId` ← `steps.reserve-budget.outputs.reservation_id`, `Scenario` ← `workflow.inputs.scenario`, `TotalCents` ← `steps.validate-invoice.outputs.total_cents`, `UsdEquivalentCents` ← `steps.evaluate-policy.outputs.usd_equivalent_cents`, `VendorId` ← `steps.validate-invoice.outputs.vendor_id` | `simulated` |
| `write-audit` | `Adapter.WriteAudit`, `WriteAuditInput`, `WriteAuditOutput` | `CostCenter` ← `steps.validate-invoice.outputs.cost_center`, `InvoiceId` ← `steps.validate-invoice.outputs.invoice_id`, `JournalId` ← `steps.post-ledger.outputs.journal_id`, `Scenario` ← `workflow.inputs.scenario`, `UsdEquivalentCents` ← `steps.evaluate-policy.outputs.usd_equivalent_cents` | `simulated` |
| `park-for-review` | `Adapter.ParkForReview`, `ParkForReviewInput`, `ParkForReviewOutput` | `CostCenter` ← `steps.validate-invoice.outputs.cost_center`, `InvoiceId` ← `steps.validate-invoice.outputs.invoice_id`, `PolicyNote` ← `steps.evaluate-policy.outputs.policy_note`, `UsdEquivalentCents` ← `steps.evaluate-policy.outputs.usd_equivalent_cents` | `simulated` |

The application supplies business rules, output values, and error handling.
Effects describe the required adapter behavior. AWIS trusts native adapters.
The application owns any external effects, durable deduplication, and
reconciliation needed for its use case. The generated profile configures one
attempt per step and supplies an in-memory session for fixtures.

## Routing

Starts at `validate-invoice`. Successful terminal steps: `write-audit`, `park-for-review`.

- `validate-invoice` → `evaluate-policy` on success.
- `evaluate-policy` → `reserve-budget` on success when `steps.evaluate-policy.outputs.auto_approve == true`.
- `evaluate-policy` → `park-for-review` on success when `steps.evaluate-policy.outputs.auto_approve == false`.
- `reserve-budget` → `post-ledger` on success.
- `post-ledger` → `write-audit` on success.

## Verify

- Use Go 1.26 or newer and a module that resolves `github.com/awis/awis` to
  a compatible AWIS checkout. Resolve its Go dependencies.
- From this generated package directory, run
  `go test . -run '^TestGeneratedDefinitionCompiles$'` to check the generated
  definition and bindings.
- From the application module, run `go test ./...` with application tests for
  adapter behavior, errors, and each applicable route. For in-memory tests,
  pass the adapter to `Open`, call `Submit` with a request key and `Inputs`,
  drive `Tick` from one worker, and check `Instance` or `Events`. Close the
  session when done. Use `Compile` for direct Go host integration.
- [qualification.json](qualification.json) records generation fingerprints.
  Use application test results as evidence of application behavior.

Generate into a fresh directory and review differences before updating
generated files. Keep the adapter and its tests in separate files.
