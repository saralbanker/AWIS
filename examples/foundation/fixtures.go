package main

import (
	"errors"
	"strings"

	"github.com/awis/awis/internal/foundation"
	"github.com/awis/awis/sdk"
)

type fixtureHandler func(map[string]any) (map[string]any, error)

func (fixtureHandler) ID() string { return "synthetic.fixture" }

func (h fixtureHandler) Execute(ctx sdk.StepContext) (sdk.StepResult, error) {
	outputs, err := h(ctx.Inputs)
	return sdk.StepResult{Outputs: outputs}, err
}

func fixtureTrust(namespace, executable string) foundation.Trust {
	trust := foundation.Trust{Namespace: namespace, ImplementationSHA256: executable}
	// These are reviewed local pins, independent of the manifest supplied at run time.
	switch namespace {
	case "pilot-notes", "pilot-invoice":
		trust.Approvals = pilotApprovals(namespace)
	case "heldout":
		trust.Approvals = heldoutApprovals()
	case "invoice":
		trust.Approvals = map[string]foundation.Approval{
			"inspect-invoice@1.0.0": {ContractSHA256: "7e53cd52c07272992535b1ae7edef8ed2c7529bfd78e820aae3bbeadcbde5670", Handler: fixtureHandler(inspectInvoice)},
			"review-invoice@1.0.0":  {ContractSHA256: "a4d725d962c90b57aa1d12d065ef7f645a665cad15ad91393a10088dd657176c", Handler: fixtureHandler(reviewInvoice)},
			"hold-invoice@1.0.0":    {ContractSHA256: "8f9dc7edacd13c004ab8d11eb366ccdf11225997f904627723e86fe55818b08e", Handler: fixtureHandler(holdInvoice)},
		}
	case "notes":
		trust.Approvals = map[string]foundation.Approval{
			"normalize-note@1.0.0": {ContractSHA256: "e4f65579522daf7bcf689d656b4a6399848c685841b86c5467235978273de09a", Handler: fixtureHandler(normalizeNote)},
			"draft-task@1.0.0":     {ContractSHA256: "b2636bdc59c0baa5120aa4ce72ba84308dd16c5115b9575ed0cc4f21d68ef3e7", Handler: fixtureHandler(draftTask)},
		}
	case "documents":
		trust.Approvals = map[string]foundation.Approval{
			"validate-document@1.0.0": {ContractSHA256: "14259b2d28bd1431ea38c5723d79a4312e8ba172c25ddfa7546376d2284ca44c", Handler: fixtureHandler(validateDocument)},
			"render-preview@1.0.0":    {ContractSHA256: "584f136fac659ffe3407459bf3cd2135cc2ed29ad79071486011309482ee502e", Handler: fixtureHandler(renderPreview)},
		}
	}
	return trust
}

func inspectInvoice(in map[string]any) (map[string]any, error) {
	ref := strings.TrimSpace(in["reference"].(string))
	return map[string]any{"reference": ref, "eligible": strings.HasPrefix(ref, "INV-")}, nil
}

func reviewInvoice(in map[string]any) (map[string]any, error) {
	return map[string]any{"decision": "review:" + in["reference"].(string)}, nil
}

func holdInvoice(in map[string]any) (map[string]any, error) {
	return map[string]any{"decision": "hold:" + in["reference"].(string)}, nil
}

func normalizeNote(in map[string]any) (map[string]any, error) {
	text := strings.TrimSpace(in["text"].(string))
	if text == "" {
		return nil, errors.New("empty synthetic note")
	}
	return map[string]any{"text": text}, nil
}

func draftTask(in map[string]any) (map[string]any, error) {
	return map[string]any{"task": "Task: " + in["text"].(string)}, nil
}

func validateDocument(in map[string]any) (map[string]any, error) {
	body := in["body"].(string)
	if !strings.HasPrefix(body, "# ") {
		return nil, errors.New("synthetic document requires a title")
	}
	return map[string]any{"body": body}, nil
}

func renderPreview(in map[string]any) (map[string]any, error) {
	return map[string]any{"preview": "Preview: " + in["body"].(string)}, nil
}
