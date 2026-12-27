package invoice

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

// VersionV2 is the v2.0.0 workflow version supporting discount_bps.
const VersionV2 = "2.0.0"

var discountBPSRE = regexp.MustCompile(`^[0-9]+$`)

const intentV2YAML = `schema_version: 1
kind: graph
id: invoice-approval
version: 2.0.0
name: Vendor Invoice Approval & Ledger Posting
graph:
  inputs:
    invoice_id: string
    vendor_id: string
    currency: string
    line_items_json: string
    cost_center: string
    scenario: string
    discount_bps: string
  initial: validate-invoice
  steps:
    - id: validate-invoice
      name: Validate Invoice
      component: validate-invoice@2.0.0
      inputs:
        invoice_id: workflow.inputs.invoice_id
        vendor_id: workflow.inputs.vendor_id
        currency: workflow.inputs.currency
        line_items_json: workflow.inputs.line_items_json
        cost_center: workflow.inputs.cost_center
        scenario: workflow.inputs.scenario
        discount_bps: workflow.inputs.discount_bps
    - id: evaluate-policy
      name: Evaluate Policy
      component: evaluate-policy@2.0.0
      inputs:
        total_cents: steps.validate-invoice.outputs.total_cents
        currency: steps.validate-invoice.outputs.currency
        cost_center: steps.validate-invoice.outputs.cost_center
    - id: reserve-budget
      name: Reserve Budget
      component: reserve-budget@2.0.0
      inputs:
        invoice_id: steps.validate-invoice.outputs.invoice_id
        cost_center: steps.validate-invoice.outputs.cost_center
        usd_equivalent_cents: steps.evaluate-policy.outputs.usd_equivalent_cents
        scenario: workflow.inputs.scenario
    - id: post-ledger
      name: Post Ledger
      component: post-ledger@2.0.0
      inputs:
        invoice_id: steps.validate-invoice.outputs.invoice_id
        vendor_id: steps.validate-invoice.outputs.vendor_id
        currency: steps.validate-invoice.outputs.currency
        cost_center: steps.validate-invoice.outputs.cost_center
        total_cents: steps.validate-invoice.outputs.total_cents
        usd_equivalent_cents: steps.evaluate-policy.outputs.usd_equivalent_cents
        reservation_id: steps.reserve-budget.outputs.reservation_id
        scenario: workflow.inputs.scenario
    - id: write-audit
      name: Write Audit
      component: write-audit@2.0.0
      inputs:
        invoice_id: steps.validate-invoice.outputs.invoice_id
        journal_id: steps.post-ledger.outputs.journal_id
        cost_center: steps.validate-invoice.outputs.cost_center
        usd_equivalent_cents: steps.evaluate-policy.outputs.usd_equivalent_cents
        scenario: workflow.inputs.scenario
    - id: park-for-review
      name: Park For Review
      component: park-for-review@2.0.0
      inputs:
        invoice_id: steps.validate-invoice.outputs.invoice_id
        cost_center: steps.validate-invoice.outputs.cost_center
        usd_equivalent_cents: steps.evaluate-policy.outputs.usd_equivalent_cents
        policy_note: steps.evaluate-policy.outputs.policy_note
  transitions:
    - from: validate-invoice
      to: evaluate-policy
    - from: evaluate-policy
      to: reserve-budget
      when: {output: auto_approve, equals: true}
    - from: evaluate-policy
      to: park-for-review
      when: {output: auto_approve, equals: false}
    - from: reserve-budget
      to: post-ledger
    - from: post-ledger
      to: write-audit
`

func parseDiscountBPS(raw string) (int64, error) {
	if !discountBPSRE.MatchString(raw) {
		return 0, fmt.Errorf("invalid discount_bps %q: must be digits only (0-5000)", raw)
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 || v > 5000 {
		return 0, fmt.Errorf("invalid discount_bps %q: must be in range 0..5000", raw)
	}
	return v, nil
}

func inputMapV2(in InputV2) map[string]any {
	return map[string]any{
		"invoice_id":      in.InvoiceID,
		"vendor_id":       in.VendorID,
		"currency":        in.Currency,
		"line_items_json": in.LineItemsJSON,
		"cost_center":     in.CostCenter,
		"scenario":        in.Scenario,
		"discount_bps":    in.DiscountBPS,
	}
}

func compileV2(g *storeGuard) (*sdk.WorkflowDefinition, []sdk.StepHandler, error) {
	catalog := commonCatalog(g, VersionV2)
	catalog["validate-invoice@"+VersionV2] = makeBinding("validate-invoice", VersionV2,
		map[string]string{
			"invoice_id":      "string",
			"vendor_id":       "string",
			"currency":        "string",
			"line_items_json": "string",
			"cost_center":     "string",
			"scenario":        "string",
			"discount_bps":    "string",
		},
		map[string]string{
			"invoice_id":     "string",
			"vendor_id":      "string",
			"currency":       "string",
			"cost_center":    "string",
			"subtotal_cents": "string",
			"discount_cents": "string",
			"tax_cents":      "string",
			"total_cents":    "string",
			"line_count":     "string",
		},
		func(sc sdk.StepContext) (sdk.StepResult, error) {
			invoiceID, err := strInput(sc.Inputs, "invoice_id")
			if err != nil {
				return sdk.StepResult{}, err
			}
			vendorID, err := strInput(sc.Inputs, "vendor_id")
			if err != nil {
				return sdk.StepResult{}, err
			}
			currency, err := strInput(sc.Inputs, "currency")
			if err != nil {
				return sdk.StepResult{}, err
			}
			lineItemsJSON, err := strInput(sc.Inputs, "line_items_json")
			if err != nil {
				return sdk.StepResult{}, err
			}
			costCenter, err := strInput(sc.Inputs, "cost_center")
			if err != nil {
				return sdk.StepResult{}, err
			}
			scenario, err := strInput(sc.Inputs, "scenario")
			if err != nil {
				return sdk.StepResult{}, err
			}
			discountBPSStr, err := strInput(sc.Inputs, "discount_bps")
			if err != nil {
				return sdk.StepResult{}, err
			}
			subtotal, lineCount, err := validateBaseInputs(g, invoiceID, vendorID, currency, lineItemsJSON, costCenter, scenario)
			if err != nil {
				return sdk.StepResult{}, err
			}
			discountBPS, err := parseDiscountBPS(discountBPSStr)
			if err != nil {
				return sdk.StepResult{}, err
			}
			discount := roundHalfUpRatio(subtotal, discountBPS, 10000)
			discountedSubtotal := subtotal - discount
			tax, total, err := computeTaxAndTotal(currency, discountedSubtotal)
			if err != nil {
				return sdk.StepResult{}, err
			}
			return sdk.StepResult{
				Outputs: map[string]any{
					"invoice_id":     invoiceID,
					"vendor_id":      vendorID,
					"currency":       currency,
					"cost_center":    costCenter,
					"subtotal_cents": strconv.FormatInt(subtotal, 10),
					"discount_cents": strconv.FormatInt(discount, 10),
					"tax_cents":      strconv.FormatInt(tax, 10),
					"total_cents":    strconv.FormatInt(total, 10),
					"line_count":     strconv.Itoa(lineCount),
				},
			}, nil
		})
	def, handlers, _, err := workflowhost.Compile([]byte(intentV2YAML), WorkflowNamespace, catalog)
	if err != nil {
		return nil, nil, err
	}
	return def, handlers, nil
}
