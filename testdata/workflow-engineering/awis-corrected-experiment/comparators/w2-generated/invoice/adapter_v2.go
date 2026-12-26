package invoice

import (
	"fmt"
	"strconv"

	wfv2 "example.com/trial/w2-generated/invoice/generated_v2"
	"github.com/awis/awis/sdk"
)

func extraVersions(stores *Stores) ([]registeredVersion, error) {
	v2Def, v2Handlers, _, err := wfv2.Compile(&adapterV2{stores: stores})
	if err != nil {
		return nil, err
	}
	return []registeredVersion{{def: v2Def, handlers: v2Handlers}}, nil
}

func validateDiscountBPS(raw string) (int64, error) {
	if raw == "" {
		return 0, fmt.Errorf("discount_bps is required")
	}
	for i := range len(raw) {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, fmt.Errorf("invalid discount_bps %q: must be digits only", raw)
		}
	}
	bps, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || bps < 0 || bps > 5000 {
		return 0, fmt.Errorf("invalid discount_bps %q: must be in range 0..5000", raw)
	}
	return bps, nil
}

type adapterV2 struct {
	stores *Stores
}

var _ wfv2.Adapter = (*adapterV2)(nil)

func (a *adapterV2) ValidateInvoice(_ sdk.StepContext, in wfv2.ValidateInvoiceInput) (wfv2.ValidateInvoiceOutput, error) {
	if err := validateCommonInputs(a.stores, in.InvoiceId, in.VendorId, in.Currency, in.CostCenter, in.Scenario); err != nil {
		return wfv2.ValidateInvoiceOutput{}, err
	}
	bps, err := validateDiscountBPS(in.DiscountBps)
	if err != nil {
		return wfv2.ValidateInvoiceOutput{}, err
	}
	subtotal, count, err := parseLineItems(in.LineItemsJson)
	if err != nil {
		return wfv2.ValidateInvoiceOutput{}, err
	}
	discount := roundHalfUpRatio(subtotal, bps, 10000)
	discountedSubtotal := subtotal - discount
	tax, total, err := computeTaxAndTotal(in.Currency, discountedSubtotal)
	if err != nil {
		return wfv2.ValidateInvoiceOutput{}, err
	}
	return wfv2.ValidateInvoiceOutput{
		InvoiceId:     in.InvoiceId,
		VendorId:      in.VendorId,
		Currency:      in.Currency,
		CostCenter:    in.CostCenter,
		SubtotalCents: strconv.FormatInt(subtotal, 10),
		DiscountCents: strconv.FormatInt(discount, 10),
		TaxCents:      strconv.FormatInt(tax, 10),
		TotalCents:    strconv.FormatInt(total, 10),
		LineCount:     strconv.Itoa(count),
	}, nil
}

func (a *adapterV2) EvaluatePolicy(_ sdk.StepContext, in wfv2.EvaluatePolicyInput) (wfv2.EvaluatePolicyOutput, error) {
	usdEq, note, approve, err := computePolicy(in.CostCenter, in.Currency, in.TotalCents)
	if err != nil {
		return wfv2.EvaluatePolicyOutput{}, err
	}
	return wfv2.EvaluatePolicyOutput{
		UsdEquivalentCents: usdEq,
		PolicyNote:         note,
		AutoApprove:        approve,
	}, nil
}

func (a *adapterV2) ReserveBudget(_ sdk.StepContext, in wfv2.ReserveBudgetInput) (wfv2.ReserveBudgetOutput, error) {
	resID, err := doReserveBudget(a.stores, in.InvoiceId, in.CostCenter, in.UsdEquivalentCents, in.Scenario)
	if err != nil {
		return wfv2.ReserveBudgetOutput{}, err
	}
	return wfv2.ReserveBudgetOutput{ReservationId: resID}, nil
}

func (a *adapterV2) PostLedger(_ sdk.StepContext, in wfv2.PostLedgerInput) (wfv2.PostLedgerOutput, error) {
	jrnID, err := doPostLedger(a.stores, in.InvoiceId, in.VendorId, in.Currency, in.CostCenter, in.TotalCents, in.UsdEquivalentCents, in.ReservationId, in.Scenario)
	if err != nil {
		return wfv2.PostLedgerOutput{}, err
	}
	return wfv2.PostLedgerOutput{JournalId: jrnID}, nil
}

func (a *adapterV2) WriteAudit(_ sdk.StepContext, in wfv2.WriteAuditInput) (wfv2.WriteAuditOutput, error) {
	record, err := doWriteAudit(a.stores, in.InvoiceId, in.JournalId, in.CostCenter, in.UsdEquivalentCents, in.Scenario)
	if err != nil {
		return wfv2.WriteAuditOutput{}, err
	}
	return wfv2.WriteAuditOutput{Record: record}, nil
}

func (a *adapterV2) ParkForReview(_ sdk.StepContext, in wfv2.ParkForReviewInput) (wfv2.ParkForReviewOutput, error) {
	record, err := doParkForReview(a.stores, in.InvoiceId, in.CostCenter, in.UsdEquivalentCents, in.PolicyNote)
	if err != nil {
		return wfv2.ParkForReviewOutput{}, err
	}
	return wfv2.ParkForReviewOutput{Record: record}, nil
}
