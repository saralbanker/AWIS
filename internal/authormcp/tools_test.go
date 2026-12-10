//go:build linux || darwin

package authormcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
)

type toolReply struct {
	IsError           bool            `json:"isError"`
	StructuredContent json.RawMessage `json:"structuredContent"`
}

func (p *rpcProbe) callTool(id int, name string, arguments map[string]string) toolReply {
	p.t.Helper()
	frame, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": arguments},
	})
	if err != nil {
		p.t.Fatal(err)
	}
	p.send(string(frame))
	res := p.receive()
	if res.Error != nil {
		p.t.Fatalf("call %s protocol error: %+v", name, res.Error)
	}
	data, err := json.Marshal(res.Result)
	if err != nil {
		p.t.Fatal(err)
	}
	var reply toolReply
	if err := json.Unmarshal(data, &reply); err != nil || len(reply.StructuredContent) == 0 {
		p.t.Fatalf("call %s invalid result: %s (%v)", name, data, err)
	}
	return reply
}

func assertToolError(t *testing.T, reply toolReply, want string) {
	t.Helper()
	var errorReply struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(reply.StructuredContent, &errorReply); err != nil || !reply.IsError || errorReply.Error.Code != want {
		t.Fatalf("want %s, got %s (%v)", want, reply.StructuredContent, err)
	}
}

func fixtureFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "examples", "authoring", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAuthoringTools(t *testing.T) {
	root := t.TempDir()
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	probe := startProbe(t, authoringTools(ws)...)
	probe.ready()

	catalog := probe.callTool(2, "discover", map[string]string{})
	if catalog.IsError || !strings.Contains(string(catalog.StructuredContent), "prepare-request") {
		t.Fatalf("catalog: %s", catalog.StructuredContent)
	}

	component := probe.callTool(3, "inspect", map[string]string{"ref": "prepare-request@1.0.0"})
	if component.IsError || !strings.Contains(string(component.StructuredContent), "awis.fixture.prepare-request") {
		t.Fatalf("component: %s", component.StructuredContent)
	}

	intent := fixtureFile(t, "review.intent.yaml")
	createArgs := map[string]string{"bundle": "review", "intent_yaml": intent}
	created := probe.callTool(4, "create", createArgs)
	validated := probe.callTool(5, "validate", map[string]string{"bundle": "review"})
	if created.IsError || validated.IsError || string(created.StructuredContent) != string(validated.StructuredContent) {
		t.Fatalf("create and validate differ: %s and %s", created.StructuredContent, validated.StructuredContent)
	}
	assertToolError(t, probe.callTool(6, "create", createArgs), "already_exists")

	fixture := fixtureFile(t, "review-cases.json")
	passed := probe.callTool(7, "test", map[string]string{"bundle": "review", "fixture_json": fixture})
	if passed.IsError || !strings.Contains(string(passed.StructuredContent), `"status":"passed"`) ||
		!strings.Contains(string(passed.StructuredContent), `"type":"SignalReceived"`) ||
		!strings.Contains(string(passed.StructuredContent), `"error_code":"signal_timeout"`) {
		t.Fatalf("test evidence: %s", passed.StructuredContent)
	}
	wrong := strings.Replace(fixture, `"outcome": "approved"`, `"outcome": "rejected"`, 1)
	failed := probe.callTool(8, "test", map[string]string{"bundle": "review", "fixture_json": wrong})
	assertToolError(t, failed, "fixture_mismatch")
	if !strings.Contains(string(failed.StructuredContent), `"evidence":{`) {
		t.Fatalf("missing failed assertion evidence: %s", failed.StructuredContent)
	}
}

func TestAuthoringToolPermissions(t *testing.T) {
	const secret = "AWIS_PRIVATE_SENTINEL_NO_MCP_ACCESS"
	root := t.TempDir()
	outside := t.TempDir()
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	if err := os.WriteFile(filepath.Join(outside, "intent.yaml"), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	probe := startProbe(t, authoringTools(ws)...)
	probe.ready()

	for i, bundle := range []string{"../outside", "/tmp/outside", "some/workflow", "escape"} {
		reply := probe.callTool(i+2, "validate", map[string]string{"bundle": bundle})
		assertToolError(t, reply, "invalid_path")
		if strings.Contains(string(reply.StructuredContent), secret) {
			t.Fatal("secret appeared in an error reply")
		}
	}
	assertToolError(t, probe.callTool(6, "create", map[string]string{
		"bundle": "bad", "intent_yaml": "unsupported", "command": "touch unauthorized",
	}), "invalid_arguments")
	assertToolError(t, probe.callTool(7, "test", map[string]string{
		"bundle": "review", "fixture_json": "{}", "profile": "live",
	}), "invalid_arguments")
	assertToolError(t, probe.callTool(8, "create", map[string]string{
		"bundle": "too-large", "intent_yaml": strings.Repeat("x", workspace.MaxFileBytes+1),
	}), "input_too_large")
	invalid := probe.callTool(9, "create", map[string]string{
		"bundle": "bad", "intent_yaml": fixtureFile(t, "review.intent.yaml") + secret + ": true\n",
	})
	assertToolError(t, invalid, "invalid_intent")
	if strings.Contains(string(invalid.StructuredContent), secret) {
		t.Fatal("untrusted intent was copied into an error")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "escape" {
		t.Fatalf("unauthorized writes: %v (%v)", entries, err)
	}
}
