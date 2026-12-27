package invoice

import (
	"strconv"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

const intentV1YAML = `schema_version: 1
kind: graph
id: invoice-approval
version: 1.0.0
name: Vendor Invoice Approval & Ledger Posting
graph:
  inputs:
    invoice_id: string
    vendor_id: string
    currency: string
    line_items_json: string
    cost_center: string
    scenario: string
  initial: validate-invoice
  steps:
    - id: validate-invoice
      name: Validate Invoice
      component: validate-invoice@1.0.0
      inputs:
        invoice_id: workflow.inputs.invoice_id
        vendor_id: workflow.inputs.vendor_id
        currency: workflow.inputs.currency
        line_items_json: workflow.inputs.line_items_json
        cost_center: workflow.inputs.cost_center
        scenario: workflow.inputs.scenario
    - id: evaluate-policy
      name: Evaluate Policy
      component: evaluate-policy@1.0.0
      inputs:
        total_cents: steps.validate-invoice.outputs.total_cents
        currency: steps.validate-invoice.outputs.currency
        cost_center: steps.validate-invoice.outputs.cost_center
    - id: reserve-budget
      name: Reserve Budget
      component: reserve-budget@1.0.0
      inputs:
        invoice_id: steps.validate-invoice.outputs.invoice_id
        cost_center: steps.validate-invoice.outputs.cost_center
        usd_equivalent_cents: steps.evaluate-policy.outputs.usd_equivalent_cents
        scenario: workflow.inputs.scenario
    - id: post-ledger
      name: Post Ledger
      component: post-ledger@1.0.0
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
      component: write-audit@1.0.0
      inputs:
        invoice_id: steps.validate-invoice.outputs.invoice_id
        journal_id: steps.post-ledger.outputs.journal_id
        cost_center: steps.validate-invoice.outputs.cost_center
        usd_equivalent_cents: steps.evaluate-policy.outputs.usd_equivalent_cents
        scenario: workflow.inputs.scenario
    - id: park-for-review
      name: Park For Review
      component: park-for-review@1.0.0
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

type stepHandler struct {
	id  string
	run func(sdk.StepContext) (sdk.StepResult, error)
}

func (h stepHandler) ID() string { return h.id }
func (h stepHandler) Execute(ctx sdk.StepContext) (sdk.StepResult, error) {
	return h.run(ctx)
}

func makeBinding(id, version string, inputs, outputs map[string]string, fn func(sdk.StepContext) (sdk.StepResult, error)) workflowhost.Binding {
	h := stepHandler{id: id + "@" + version, run: fn}
	return workflowhost.Binding{
		Contract: workflowhost.Component{
			ID:          id,
			Version:     version,
			Kind:        "native",
			Handler:     h.ID(),
			Inputs:      inputs,
			Outputs:     outputs,
			Timeout:     "5s",
			MaxAttempts: 1,
		},
		Handler: h,
	}
}

func commonCatalog(g *storeGuard, ver string) map[string]workflowhost.Binding {
	return map[string]workflowhost.Binding{
		"evaluate-policy@" + ver: makeBinding("evaluate-policy", ver,
			map[string]string{
				"total_cents": "string",
				"currency":    "string",
				"cost_center": "string",
			},
			map[string]string{
				"usd_equivalent_cents": "string",
				"policy_note":          "string",
				"auto_approve":         "boolean",
			},
			func(sc sdk.StepContext) (sdk.StepResult, error) {
				totalStr, err := strInput(sc.Inputs, "total_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				currency, err := strInput(sc.Inputs, "currency")
				if err != nil {
					return sdk.StepResult{}, err
				}
				costCenter, err := strInput(sc.Inputs, "cost_center")
				if err != nil {
					return sdk.StepResult{}, err
				}
				_, usdEqStr, policyNote, autoApprove, err := evalPolicy(totalStr, currency, costCenter)
				if err != nil {
					return sdk.StepResult{}, err
				}
				return sdk.StepResult{
					Outputs: map[string]any{
						"usd_equivalent_cents": usdEqStr,
						"policy_note":          policyNote,
						"auto_approve":         autoApprove,
					},
				}, nil
			}),
		"reserve-budget@" + ver: makeBinding("reserve-budget", ver,
			map[string]string{
				"invoice_id":           "string",
				"cost_center":          "string",
				"usd_equivalent_cents": "string",
				"scenario":             "string",
			},
			map[string]string{
				"reservation_id": "string",
			},
			func(sc sdk.StepContext) (sdk.StepResult, error) {
				invoiceID, err := strInput(sc.Inputs, "invoice_id")
				if err != nil {
					return sdk.StepResult{}, err
				}
				costCenter, err := strInput(sc.Inputs, "cost_center")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEqStr, err := strInput(sc.Inputs, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				scenario, err := strInput(sc.Inputs, "scenario")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEq, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				resID, err := g.reserveBudget(invoiceID, costCenter, usdEq, scenario)
				if err != nil {
					return sdk.StepResult{}, err
				}
				return sdk.StepResult{
					Outputs: map[string]any{"reservation_id": resID},
				}, nil
			}),
		"post-ledger@" + ver: makeBinding("post-ledger", ver,
			map[string]string{
				"invoice_id":           "string",
				"vendor_id":            "string",
				"currency":             "string",
				"cost_center":          "string",
				"total_cents":          "string",
				"usd_equivalent_cents": "string",
				"reservation_id":       "string",
				"scenario":             "string",
			},
			map[string]string{
				"journal_id": "string",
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
				costCenter, err := strInput(sc.Inputs, "cost_center")
				if err != nil {
					return sdk.StepResult{}, err
				}
				totalStr, err := strInput(sc.Inputs, "total_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEqStr, err := strInput(sc.Inputs, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				resID, err := strInput(sc.Inputs, "reservation_id")
				if err != nil {
					return sdk.StepResult{}, err
				}
				scenario, err := strInput(sc.Inputs, "scenario")
				if err != nil {
					return sdk.StepResult{}, err
				}
				totalCents, err := parseMoneyCents(totalStr, "total_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEq, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				jrnID, err := g.postLedger(invoiceID, vendorID, currency, costCenter, totalCents, usdEq, resID, scenario)
				if err != nil {
					return sdk.StepResult{}, err
				}
				return sdk.StepResult{
					Outputs: map[string]any{"journal_id": jrnID},
				}, nil
			}),
		"write-audit@" + ver: makeBinding("write-audit", ver,
			map[string]string{
				"invoice_id":           "string",
				"journal_id":           "string",
				"cost_center":          "string",
				"usd_equivalent_cents": "string",
				"scenario":             "string",
			},
			map[string]string{
				"record": "string",
			},
			func(sc sdk.StepContext) (sdk.StepResult, error) {
				invoiceID, err := strInput(sc.Inputs, "invoice_id")
				if err != nil {
					return sdk.StepResult{}, err
				}
				journalID, err := strInput(sc.Inputs, "journal_id")
				if err != nil {
					return sdk.StepResult{}, err
				}
				costCenter, err := strInput(sc.Inputs, "cost_center")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEqStr, err := strInput(sc.Inputs, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				scenario, err := strInput(sc.Inputs, "scenario")
				if err != nil {
					return sdk.StepResult{}, err
				}
				if _, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents"); err != nil {
					return sdk.StepResult{}, err
				}
				record, err := g.writeAudit(invoiceID, journalID, costCenter, usdEqStr, scenario)
				if err != nil {
					return sdk.StepResult{}, err
				}
				return sdk.StepResult{
					Outputs: map[string]any{"record": record},
				}, nil
			}),
		"park-for-review@" + ver: makeBinding("park-for-review", ver,
			map[string]string{
				"invoice_id":           "string",
				"cost_center":          "string",
				"usd_equivalent_cents": "string",
				"policy_note":          "string",
			},
			map[string]string{
				"record": "string",
			},
			func(sc sdk.StepContext) (sdk.StepResult, error) {
				invoiceID, err := strInput(sc.Inputs, "invoice_id")
				if err != nil {
					return sdk.StepResult{}, err
				}
				costCenter, err := strInput(sc.Inputs, "cost_center")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEqStr, err := strInput(sc.Inputs, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				policyNote, err := strInput(sc.Inputs, "policy_note")
				if err != nil {
					return sdk.StepResult{}, err
				}
				usdEq, err := parseMoneyCents(usdEqStr, "usd_equivalent_cents")
				if err != nil {
					return sdk.StepResult{}, err
				}
				record := g.parkForReview(invoiceID, costCenter, usdEq, usdEqStr, policyNote)
				return sdk.StepResult{
					Outputs: map[string]any{"record": record},
				}, nil
			}),
	}
}

func compileV1(g *storeGuard) (*sdk.WorkflowDefinition, []sdk.StepHandler, error) {
	catalog := commonCatalog(g, VersionV1)
	catalog["validate-invoice@"+VersionV1] = makeBinding("validate-invoice", VersionV1,
		map[string]string{
			"invoice_id":      "string",
			"vendor_id":       "string",
			"currency":        "string",
			"line_items_json": "string",
			"cost_center":     "string",
			"scenario":        "string",
		},
		map[string]string{
			"invoice_id":     "string",
			"vendor_id":      "string",
			"currency":       "string",
			"cost_center":    "string",
			"subtotal_cents": "string",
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
			subtotal, lineCount, err := validateBaseInputs(g, invoiceID, vendorID, currency, lineItemsJSON, costCenter, scenario)
			if err != nil {
				return sdk.StepResult{}, err
			}
			tax, total, err := computeTaxAndTotal(currency, subtotal)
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
					"tax_cents":      strconv.FormatInt(tax, 10),
					"total_cents":    strconv.FormatInt(total, 10),
					"line_count":     strconv.Itoa(lineCount),
				},
			}, nil
		})
	def, handlers, _, err := workflowhost.Compile([]byte(intentV1YAML), WorkflowNamespace, catalog)
	if err != nil {
		return nil, nil, err
	}
	return def, handlers, nil
}
