package authoring

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
)

const testIntent = `schema_version: 1
kind: review
id: review
version: 1.0.0
name: Review
`

func TestIntentValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		code string
	}{
		{"valid", testIntent, ""},
		{"unknown field", testIntent + "command: touch forbidden\n", "invalid_intent"},
		{"unsupported kind", strings.Replace(testIntent, "kind: review", "kind: subprocess", 1), "invalid_intent"},
		{"multiple docs", testIntent + "---\n" + testIntent, "invalid_intent"},
		{"duplicate field", testIntent + "id: duplicate\n", "invalid_intent"},
		{"bad version", strings.Replace(testIntent, "1.0.0", "latest", 1), "invalid_workflow"},
		{"infinite wait", testIntent + "wait_timeout: 0s\n", "invalid_intent"},
		{"long wait", testIntent + "wait_timeout: 10h\n", "invalid_intent"},
		{"oversized", strings.Repeat("a", maxDocument+1), "input_too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := build([]byte(tc.raw))
			if got := ErrorCode(err); got != tc.code {
				t.Fatalf("code = %q, want %q (error %v)", got, tc.code, err)
			}
		})
	}
}

func TestPackageRejectsUntrustedWorkflowWithRehashedLock(t *testing.T) {
	dir := t.TempDir()
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	ctx := context.Background()
	info, err := CreateBytes(ctx, ws, []byte(testIntent), "review")
	if err != nil {
		t.Fatal(err)
	}
	workflow, err := ws.Read("review/" + workflowFile)
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.ReplaceAll(string(workflow), prepareID, "/bin/sh")
	if replaced == string(workflow) {
		t.Fatal("test did not change handler")
	}
	lock, err := ws.Read("review/" + lockFile)
	if err != nil {
		t.Fatal(err)
	}
	rehashed := strings.ReplaceAll(string(lock), info.WorkflowSHA256, sum([]byte(replaced)))
	for name, contents := range map[string]string{workflowFile: replaced, lockFile: rehashed} {
		if err := os.WriteFile(filepath.Join(dir, "review", name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Validate(ctx, ws, "review"); ErrorCode(err) != "invalid_package" {
		t.Fatalf("validate: %v", err)
	}
	if _, err := ExecuteBytes(ctx, ws, "review", []byte(`{"inputs":{"request":"review"}}`), "fixture", "forged"); ErrorCode(err) != "invalid_package" {
		t.Fatalf("execute: %v", err)
	}
}

func TestFixtureInputBounds(t *testing.T) {
	b, err := build([]byte(testIntent))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"inputs":{"request":"demo"},"command":"touch forbidden"}`,
		`{"inputs":{"request":"demo"},"signals":{"review":{"approved":"true"}}}`,
		`{"inputs":{"request":"demo"},"signals":{"unexpected":{"approved":true}}}`,
		`{"inputs":{"request":"demo","credential":"arbitrary"}}`,
		`{"inputs":{"request":"demo"}} {}`,
	} {
		var in fixtureInput
		err := decodeFixture([]byte(raw), &in)
		if err == nil {
			err = checkFixtureInput(b, in)
		}
		if ErrorCode(err) != "invalid_fixture" {
			t.Fatalf("expected invalid fixture, got %v for %s", err, raw)
		}
	}
}
