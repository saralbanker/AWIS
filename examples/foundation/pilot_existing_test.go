//go:build linux || darwin

package main

import (
	"strings"

	"github.com/awis/awis/workflowhost"
)

// Existing V1 authoring also gets a reusable catalog. Define it independently
// of the composition manifest and reuse the same operation bodies.
func pilotExistingCatalog(namespace string) map[string]workflowhost.Binding {
	bindings := make(map[string]workflowhost.Binding)
	add := func(ref string, h fixtureHandler, inputs, outputs map[string]string) {
		id, version, _ := strings.Cut(ref, "@")
		handlerID := namespace + "." + ref
		bindings[ref] = workflowhost.Binding{
			Contract: workflowhost.Component{ID: id, Version: version, Kind: "native", Handler: handlerID,
				Inputs: inputs, Outputs: outputs, Timeout: "1s", MaxAttempts: 1, Effect: "none"},
			Handler: baselineHandler{handlerID, h},
		}
	}
	switch namespace {
	case "pilot-notes":
		text := map[string]string{"text": "string"}
		add("normalize-note@1.0.0", normalizeNote, text, text)
		add("draft-task@1.0.0", draftTask, text, map[string]string{"task": "string"})
		add("assign-task@1.0.0", assignTask, map[string]string{"task": "string", "owner": "string"}, map[string]string{"assignment": "string"})
		add("summarize-note@1.0.0", summarizeNote, text, map[string]string{"summary": "string"})
	case "pilot-invoice":
		reference := map[string]string{"reference": "string"}
		decision := map[string]string{"decision": "string"}
		add("inspect-invoice@1.0.0", inspectInvoice, reference, map[string]string{"reference": "string", "eligible": "boolean"})
		add("review-invoice@1.0.0", reviewInvoice, reference, decision)
		add("review-invoice@1.1.0", reviewInvoiceV11, reference, decision)
		add("hold-invoice@1.0.0", holdInvoice, reference, decision)
		add("archive-invoice@1.0.0", archiveInvoice, map[string]string{"reference": "string", "decision": "string"}, map[string]string{"record": "string"})
	}
	return bindings
}
