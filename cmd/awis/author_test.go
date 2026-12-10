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

	invoke := func(wantExit int, args ...string) []byte {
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
		if !json.Valid(out) {
			t.Fatalf("author %v returned invalid JSON: %s", args, out)
		}
		return out
	}

	type component struct {
		ID      string `json:"id"`
		Version string `json:"version"`
		Kind    string `json:"kind"`
	}
	var catalog []component
	if err := json.Unmarshal(invoke(0, "discover"), &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog) < 2 {
		t.Fatalf("component discovery returned %v", catalog)
	}
	var inspected component
	if err := json.Unmarshal(invoke(0, "inspect", "wait-for-review@1.0.0"), &inspected); err != nil {
		t.Fatal(err)
	}
	if inspected != (component{ID: "wait-for-review", Version: "1.0.0", Kind: "signal"}) {
		t.Fatalf("inspect returned %#v", inspected)
	}
	assertAuthorError(t, invoke(1, "inspect", "wait-for-review@9.0.0"), "unresolved_component")

	first := invoke(0, "create", "--intent", "intent.yaml", "--out", "review", "--check")
	checked := invoke(0, "validate", "review")
	if !bytes.Contains(first, []byte(`"id":"review"`)) || !bytes.Contains(checked, []byte(`"version":"1.0.0"`)) {
		t.Fatalf("missing workflow identity in create=%s validate=%s", first, checked)
	}
	invoke(0, "create", "--intent", "intent.yaml", "--out", "repeat")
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

	if result := invoke(0, "test", "review", "--fixture", "cases.json"); !bytes.Contains(result, []byte(`"status":"passed"`)) {
		t.Fatalf("test evidence = %s", result)
	}
	result := invoke(0, "execute", "review", "--profile", "fixture", "--inputs", "approval.json", "--request-key", "review-demo-001")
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

	timedOut := invoke(0, "execute", "review", "--profile", "fixture", "--inputs", "timeout.json", "--request-key", "review-timeout")
	var timeout evidence
	if err := json.Unmarshal(timedOut, &timeout); err != nil {
		t.Fatal(err)
	}
	if timeout.Status != "failed" || timeout.ErrorCode != "signal_timeout" || len(timeout.Output) != 0 || len(timeout.Trace) == 0 {
		t.Fatalf("missing terminal timeout evidence: %s", timedOut)
	}

	assertAuthorError(t, invoke(1, "create", "--intent", "intent.yaml", "--out", "review"), "already_exists")
	assertAuthorError(t, invoke(1, "create", "--intent", "intent.yaml", "--out", "../escape"), "invalid_path")
	assertAuthorError(t, invoke(2, "execute", "review", "--profile", "live", "--inputs", "approval.json", "--request-key", "key"), "unsupported_profile")
	mismatch := invoke(1, "test", "review", "--fixture", "mismatch.json")
	assertAuthorError(t, mismatch, "fixture_mismatch")
	if !bytes.Contains(mismatch, []byte(`"evidence"`)) {
		t.Fatalf("mismatch did not return evidence: %s", mismatch)
	}
	assertAuthorError(t, invoke(2, "execute", "review", "--shell", "touch unsafe"), "usage")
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

func assertAuthorError(t *testing.T, data []byte, want string) {
	t.Helper()
	var result struct {
		Error authorFailure `json:"error"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Error.Code != want {
		t.Errorf("error code = %q, want %q: %s", result.Error.Code, want, data)
	}
}
