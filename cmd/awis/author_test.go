//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAuthorCLIWorkflowPackage(t *testing.T) {
	bin := buildBinary(t, t.TempDir())
	root := t.TempDir()
	const intent = "schema_version: 1\nkind: review\nid: review\nversion: 1.0.0\nname: Review\nwait_timeout: 3s\n"
	const approval = `{"inputs":{"request":"demo"},"signals":{"review":{"approved":true}}}`
	const cases = `{"cases":[{"name":"approve","inputs":{"request":"demo"},"signals":{"review":{"approved":true}},"expect":{"status":"completed","outputs":{"finalize":{"outcome":"approved"}}}}]}`
	writeAuthorTestFile(t, root, "intent.yaml", intent)
	writeAuthorTestFile(t, root, "approval.json", approval)
	writeAuthorTestFile(t, root, "timeout.json", `{"inputs":{"request":"demo"}}`)
	writeAuthorTestFile(t, root, "cases.json", cases)
	writeAuthorTestFile(t, root, "mismatch.json", `{"cases":[{"name":"approve","inputs":{"request":"demo"},"signals":{"review":{"approved":true}},"expect":{"status":"completed","outputs":{"finalize":{"outcome":"rejected"}}}}]}`)

	invoke := func(wantExit int, wantCode string, args ...string) []byte {
		t.Helper()
		commandArgs := append([]string{"--json", "author"}, args...)
		if args[0] != "discover" && args[0] != "inspect" {
			commandArgs = append(commandArgs, "--workspace", root)
		}
		cmd := exec.CommandContext(t.Context(), bin, commandArgs...)
		out, err := cmd.Output()
		var exitErr *exec.ExitError
		if err == nil && wantExit != 0 || err != nil && (!errors.As(err, &exitErr) || exitErr.ExitCode() != wantExit) {
			t.Fatalf("author %v: err=%v, stdout=%s, want exit %d", args, err, out, wantExit)
		}
		if wantExit == 0 || wantCode == "fixture_mismatch" {
			if !json.Valid(out) {
				t.Fatalf("author %v returned invalid JSON: %s", args, out)
			}
		} else if len(out) != 0 {
			t.Fatalf("author %v wrote to stdout on error: %s", args, out)
		}
		if wantExit != 0 && !bytes.Contains(exitErr.Stderr, []byte("["+wantCode+"]")) {
			t.Fatalf("author %v had unexpected error: %s", args, exitErr.Stderr)
		}
		return out
	}

	type component struct {
		ID      string `json:"id"`
		Version string `json:"version"`
		Kind    string `json:"kind"`
	}
	var catalog struct {
		Components []component `json:"components"`
	}
	if err := json.Unmarshal(invoke(0, "", "discover"), &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Components) < 2 {
		t.Fatalf("component discovery returned %v", catalog)
	}
	var inspected component
	if err := json.Unmarshal(invoke(0, "", "inspect", "wait-for-review@1.0.0"), &inspected); err != nil {
		t.Fatal(err)
	}
	if inspected != (component{ID: "wait-for-review", Version: "1.0.0", Kind: "signal"}) {
		t.Fatalf("inspect returned %#v", inspected)
	}
	invoke(1, "unresolved_component", "inspect", "wait-for-review@9.0.0")

	first := invoke(0, "", "create", "--intent", "intent.yaml", "--out", "review", "--check")
	checked := invoke(0, "", "validate", "review")
	if !bytes.Contains(first, []byte(`"id":"review"`)) || !bytes.Contains(checked, []byte(`"version":"1.0.0"`)) {
		t.Fatalf("missing workflow identity in create=%s validate=%s", first, checked)
	}
	invoke(0, "", "create", "--intent", "intent.yaml", "--out", "repeat")
	for _, name := range []string{"workflow.yaml", "awis.lock.json"} {
		read := func(bundle string) []byte {
			t.Helper()
			data, err := os.ReadFile(filepath.Join(root, bundle, name))
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		if !bytes.Equal(read("review"), read("repeat")) {
			t.Errorf("%s is not deterministic", name)
		}
	}

	if result := invoke(0, "", "test", "review", "--fixture", "cases.json"); !bytes.Contains(result, []byte(`"status":"passed"`)) {
		t.Fatalf("test evidence = %s", result)
	}
	result := invoke(0, "", "execute", "review", "--profile", "fixture", "--inputs", "approval.json", "--request-key", "review-demo-001")
	type evidence struct {
		Status    string                    `json:"status"`
		ErrorCode string                    `json:"error_code"`
		Output    map[string]map[string]any `json:"outputs"`
		Trace     []json.RawMessage         `json:"trace"`
	}
	var execution evidence
	if err := json.Unmarshal(result, &execution); err != nil {
		t.Fatal(err)
	}
	if execution.Status != "completed" || execution.Output["finalize"]["outcome"] != "approved" || len(execution.Trace) == 0 {
		t.Fatalf("missing terminal evidence: %s", result)
	}

	timedOut := invoke(0, "", "execute", "review", "--profile", "fixture", "--inputs", "timeout.json", "--request-key", "review-timeout")
	var timeout evidence
	if err := json.Unmarshal(timedOut, &timeout); err != nil {
		t.Fatal(err)
	}
	if timeout.Status != "failed" || timeout.ErrorCode != "signal_timeout" || len(timeout.Output) != 0 || len(timeout.Trace) == 0 {
		t.Fatalf("missing terminal timeout evidence: %s", timedOut)
	}

	invoke(1, "already_exists", "create", "--intent", "intent.yaml", "--out", "review")
	invoke(1, "invalid_path", "create", "--intent", "intent.yaml", "--out", "../escape")
	invoke(2, "unsupported_profile", "execute", "review", "--profile", "live", "--inputs", "approval.json", "--request-key", "key")
	mismatch := invoke(1, "fixture_mismatch", "test", "review", "--fixture", "mismatch.json")
	if !bytes.Contains(mismatch, []byte(`"evidence"`)) {
		t.Fatalf("mismatch did not return evidence: %s", mismatch)
	}
	invoke(2, "usage", "execute", "review", "--shell", "touch unsafe")
	if _, err := os.Stat(filepath.Join(root, ".awis", "runtime.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("fixture command left a runtime database: %v", err)
	}
}

func writeAuthorTestFile(t *testing.T, dir, name, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}
