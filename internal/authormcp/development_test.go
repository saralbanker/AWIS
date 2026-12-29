//go:build linux || darwin

package authormcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/workflowgen"
)

func TestDevelopmentReferences(t *testing.T) {
	root := t.TempDir()
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	start := func() *rpcProbe {
		p := startProbe(t, developmentTools(ws)...)
		p.ready()
		return p
	}
	p := start()
	raw, err := os.ReadFile("../../examples/parcel/specs/dispatch.json")
	if err != nil {
		t.Fatal(err)
	}
	first := p.callTool(2, "awis_validate", map[string]string{"format": "go-requirements", "specification": string(raw)})
	var index struct {
		Ref      string               `json:"specification_ref"`
		Workflow workflowgen.Identity `json:"workflow"`
	}
	if json.Unmarshal(first.StructuredContent, &index) != nil || !strings.HasPrefix(index.Ref, "ref:") || index.Workflow.ID != "parcel-dispatch" {
		t.Fatal(string(first.StructuredContent))
	}
	issue := map[string]string{"bundle": "parcel", "specification": index.Ref}
	assertToolError(t, start().callTool(2, "awis_generate", issue), "reference_unavailable")
	created := p.callTool(3, "awis_generate", issue)
	if created.IsError || !strings.Contains(string(created.StructuredContent), index.Ref) {
		t.Fatal(string(created.StructuredContent))
	}
	assertToolError(t, p.callTool(4, "awis_generate", issue), "already_exists")
	inspect := func(id int, artifact string) toolReply {
		return p.callTool(id, "awis_inspect", map[string]string{"bundle": "parcel", "specification": index.Ref, "format": "go-requirements", "artifact": artifact})
	}
	step := inspect(5, "step:review")
	var view workflowgen.Inspection
	if json.Unmarshal(step.StructuredContent, &view) != nil || view.Status.Integrity != "verified" || view.Status.Application != "not_run" || len(view.Operations) != 1 || view.Operations[0].Signal != "review" {
		t.Fatalf("step: %s", step.StructuredContent)
	}
	for i, tc := range []struct{ artifact, code string }{
		{"step:", "unknown_step"}, {"step:absent", "unknown_step"}, {"../go.mod", "unknown_artifact"},
		{"host_gen.go@-1", "invalid_offset"}, {"contracts_gen.go@123456", "invalid_offset"},
		{"bindings_gen.go@02", "invalid_offset"}, {"bindings_gen.go@../../file", "invalid_offset"},
	} {
		assertToolError(t, inspect(i+6, tc.artifact), tc.code)
	}
	if err = os.WriteFile(filepath.Join(root, "parcel", "README.md"), []byte("CHANGED-REQUIREMENTS"), 0600); err != nil {
		t.Fatal(err)
	}
	reply := inspect(15, "step:review")
	assertToolError(t, reply, "evidence_mismatch")
	if strings.Contains(string(reply.StructuredContent), "CHANGED-REQUIREMENTS") {
		t.Error("leaked workspace content")
	}
	for i := range referenceLimit {
		other := strings.Replace(string(raw), "Parcel dispatch", fmt.Sprintf("Parcel %d", i), 1)
		if reply := p.callTool(i+16, "awis_validate", map[string]string{"format": "go-requirements", "specification": other}); reply.IsError {
			t.Fatal(string(reply.StructuredContent))
		}
	}
	assertToolError(t, inspect(27, "step:review"), "reference_unavailable")
}

func TestReferenceLimitConcurrent(t *testing.T) {
	var refs references
	var group sync.WaitGroup
	for i := range 64 {
		group.Go(func() {
			body := fmt.Sprintf("inline-%d", i)
			key := refs.remember(body)
			if got, err := refs.resolve(key); err == nil && got != body {
				t.Errorf("reference returned %q instead of %q", got, body)
			}
		})
	}
	group.Wait()
	seen := map[string]bool{}
	for _, entry := range refs.entries {
		if entry.key == "" || seen[entry.key] {
			t.Fatal("empty or duplicate key")
		}
		seen[entry.key] = true
	}
	if len(seen) != referenceLimit {
		t.Fatal("unbounded references")
	}
}
