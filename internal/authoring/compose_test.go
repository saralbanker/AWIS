package authoring

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/core"
)

func TestComposeExamples(t *testing.T) {
	ctx := context.Background()
	ws, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })

	for name, refs := range map[string][]string{
		"direct": {finalizeRef, prepareRef},
		"routed": {closeRef, finalizeRef, prepareRef, waitRef},
	} {
		t.Run(name, func(t *testing.T) {
			intent := example(t, name+".intent.yaml")
			info, err := CreateBytes(ctx, ws, intent, name)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(info.Components, refs) {
				t.Fatalf("components = %v, want %v", info.Components, refs)
			}
			if again, err := CreateBytes(ctx, ws, intent, name+"-again"); err != nil || info.WorkflowSHA256 != again.WorkflowSHA256 {
				t.Fatalf("repeat generation mismatch: %v (error: %v)", again, err)
			}
			result, err := TestBytes(ctx, ws, name, example(t, name+"-cases.json"))
			if err != nil || result.Status != "passed" {
				t.Fatalf("test result = %+v (error: %v)", result, err)
			}
			for _, c := range result.Cases {
				signal := false
				for i, event := range c.Evidence.Trace {
					if i > 0 && c.Evidence.Trace[i-1].Sequence >= event.Sequence {
						t.Fatalf("unordered trace: %v", c.Evidence.Trace)
					}
					signal = signal || event.Type == core.EventTypeSignalReceived
				}
				if signal != (name == "routed") {
					t.Fatalf("signal receipt disagrees with graph: %v", c.Evidence.Trace)
				}
			}
		})
	}
}

func TestComposeRejectsIncompatibleContracts(t *testing.T) {
	raw := string(example(t, "routed.intent.yaml"))
	for _, tc := range []struct{ old, new, code string }{
		{"prepare-request@1.0.0", "prepare-request@2.0.0", "unresolved_component"},
		{"prepare-request@1.0.0", "unregistered@1.0.0", "unresolved_component"},
		{"prepare-request@1.0.0", "prepare-request", "unresolved_component"},
		{"request: steps.intake.outputs.request", "request: steps.approval.outputs.approved", "invalid_mapping"},
		{"request: steps.intake.outputs.request", "request: steps.decline.outputs.outcome", "invalid_mapping"},
		{"request: workflow.inputs.subject", "request: '{{workflow.inputs.subject}}'", "invalid_mapping"},
		{"request: workflow.inputs.subject", "request: workflow.inputs.missing", "invalid_mapping"},
		{"subject: string", "subject: boolean", "invalid_mapping"},
		{"equals: false", "equals: true", "invalid_graph"},
		{"output: approved, equals: false", "output: undeclared, equals: false", "invalid_graph"},
		{"to: decline", "to: approve", "invalid_graph"},
		{"id: intake", "id: inputs", "invalid_graph"},
		{"config: {wait_timeout: 2s}", "config: {wait_timeout: 0s}", "invalid_intent"},
		{"config: {wait_timeout: 2s}", "config: {shell: hostile}", "invalid_intent"},
	} {
		t.Run(tc.new, func(t *testing.T) {
			_, err := build([]byte(strings.Replace(raw, tc.old, tc.new, 1)))
			if ErrorCode(err) != tc.code {
				t.Fatalf("got %q, want %q (%v)", ErrorCode(err), tc.code, err)
			}
		})
	}
}

func TestCatalogRequiresTrustedBinding(t *testing.T) {
	const missingRef = "missing-handler@1.0.0"
	catalog[missingRef] = componentBinding{component: Component{Kind: "native", Handler: "missing", Effect: "none"}}
	t.Cleanup(func() { delete(catalog, missingRef) })
	if _, err := Inspect(missingRef); ErrorCode(err) != "missing_binding" {
		t.Fatalf("inspect: %v", err)
	}

	component, err := Inspect(prepareRef)
	if err != nil {
		t.Fatal(err)
	}
	component.Inputs["request"] = "modified"
	again, err := Inspect(prepareRef)
	if err != nil || again.Inputs["request"] != "string" {
		t.Fatalf("catalog changed: %+v (%v)", again, err)
	}
}

func example(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../examples/authoring/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFixtureCannotOptIntoApplicationProfile(t *testing.T) {
	raw := strings.Replace(string(example(t, "routed.intent.yaml")), "schema_version: 1", "schema_version: 2", 1)
	if _, err := Render([]byte(raw)); ErrorCode(err) != "invalid_intent" {
		t.Fatalf("application intent exposed to fixture renderer: %v", err)
	}
}
