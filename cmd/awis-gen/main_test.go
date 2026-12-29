package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const release = "examples/generation/specs/release.json"

func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	if code := run(t.Context(), args, &out, &diag); code != want {
		t.Fatalf("run %v: got %d, want %d: %s %s", args, code, want, &out, &diag)
	}
	if want != 0 {
		if out.Len() != 0 {
			t.Fatalf("unexpected success output %s", &out)
		}
		return diag.String()
	}
	return out.String()
}

func TestEngineeringJourney(t *testing.T) {
	root := t.TempDir()
	spec, err := os.ReadFile("../../" + release)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "release.json"), spec, 0600); err != nil {
		t.Fatal(err)
	}
	call := func(want int, cmd string, extra ...string) string {
		t.Helper()
		args := []string{"-workspace", root, "-spec", "release.json"}
		if cmd != "" {
			args = append([]string{cmd}, args...)
		}
		return invoke(t, want, append(args, extra...)...)
	}
	checked := call(0, "validate")
	if !strings.Contains(checked, `"application_acceptance":"not_run"`) || !strings.Contains(checked, `"integrity":"unchecked"`) {
		t.Fatal(checked)
	}
	step := call(0, "inspect", "-step", "screen")
	for _, part := range []string{"Screen(sdk.StepContext, ScreenInput) (ScreenOutput, error)", "workflow.inputs.classification", "bool", "dataset-release/screen@1.0.0", "steps.screen.outputs.publishable == false"} {
		if !strings.Contains(step, part) {
			t.Errorf("missing %q: %s", part, step)
		}
	}
	if strings.Contains(step, "ManifestInput") {
		t.Error("unexpected unrelated operation")
	}
	if diag := call(1, "inspect", "-step", "other"); !strings.Contains(diag, "unknown_step") {
		t.Fatal(diag)
	}
	if got := call(0, "", "-out", "legacy"); got != "legacy\n" {
		t.Fatal(got)
	}
	generated := call(0, "generate", "-out", "pkg")
	var inventory struct {
		Artifacts map[string]string `json:"artifact_sha256"`
	}
	if err = json.Unmarshal([]byte(generated), &inventory); err != nil || len(inventory.Artifacts) != 7 {
		t.Fatal(generated)
	}
	if diag := call(1, "generate", "-out", "pkg"); !strings.Contains(diag, "already_exists") {
		t.Fatal(diag)
	}
	if verified := call(0, "verify", "-out", "pkg"); !strings.Contains(verified, `"integrity":"verified"`) || !strings.Contains(verified, `"build":"not_run"`) {
		t.Fatal(verified)
	}
	for _, name := range []string{"extra.go", "qualification.json", "bindings_gen.go"} {
		f := filepath.Join(root, "pkg", name)
		if err = os.WriteFile(f, []byte("additional or stale"), 0600); err != nil {
			t.Fatal(err)
		}
		if diag := call(1, "verify", "-out", "pkg"); !strings.Contains(diag, "artifact_mismatch") || !strings.Contains(diag, name) {
			t.Fatal(diag)
		}
		if err = os.Remove(f); err != nil {
			t.Fatal(err)
		}
		if name != "extra.go" {
			if diag := call(1, "verify", "-out", "pkg"); !strings.Contains(diag, name) {
				t.Fatal(diag)
			}
			b, err := os.ReadFile(filepath.Join(root, "legacy", name))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(f, b, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = os.Symlink(filepath.Join(root, "pkg"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if diag := call(1, "verify", "-out", "linked"); !strings.Contains(diag, "invalid_path") {
		t.Fatal(diag)
	}
}

func TestCLIUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"unknown"}, {"validate", "-spec", "x", "-out", "y"}, {"generate", "-spec", "x"}, {"verify", "-spec", "x", "-out", "y", "-step", "z"}} {
		invoke(t, 2, args...)
	}
	invoke(t, 0, "help")
	invoke(t, 0, "-h")
}

func TestActionableFailure(t *testing.T) {
	root := t.TempDir()
	raw, err := os.ReadFile("../../" + release)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		old, new string
		want     []string
	}{
		{"steps.screen.outputs.dataset", "steps.hold.outputs.reason", []string{"invalid_mapping", "step manifest input dataset", "steps.hold.outputs.reason", "ancestor string"}},
		{"classification", "bad-port", []string{"invalid_requirements", "bad-port", "[a-z0-9_]"}},
		{"schema_version", "ſchema_version", []string{"invalid_requirements", "lowercase"}},
	} {
		if err = os.WriteFile(filepath.Join(root, "bad.json"), bytes.Replace(raw, []byte(tc.old), []byte(tc.new), 1), 0600); err != nil {
			t.Fatal(err)
		}
		got := invoke(t, 1, "validate", "-workspace", root, "-spec", "bad.json")
		for _, part := range tc.want {
			if !strings.Contains(got, part) {
				t.Fatalf("expected %q: %s", part, got)
			}
		}
	}
}

func TestEvolvePublishesBothOrNeither(t *testing.T) {
	root := t.TempDir()
	for target, origin := range map[string]string{"base.json": "specs/calibration.json", "new.json": "specs/calibration-v2.json", "delta.json": "changes/calibration-v2.json"} {
		b, err := os.ReadFile("../../examples/generation/" + origin)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(root, target), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"evolve", "-workspace", root, "-spec", "base.json", "-change", "delta.json", "-out", "revision"}
	if got := invoke(t, 0, args...); !strings.Contains(got, "revision/generated") {
		t.Fatal(got)
	}
	if got := invoke(t, 1, args...); !strings.Contains(got, "already_exists") {
		t.Fatal(got)
	}
	invoke(t, 0, "verify", "-workspace", root, "-spec", "new.json", "-out", "revision/generated")
	invoke(t, 0, "verify", "-workspace", root, "-spec", "revision/requirements.json", "-out", "revision/generated")
	if got := invoke(t, 0, "diff", "-workspace", root, "-spec", "new.json", "-base", "base.json"); !strings.Contains(got, "selectors") {
		t.Fatal(got)
	}
	args[4] = "new.json"
	args[8] = "stale"
	if got := invoke(t, 1, args...); !strings.Contains(got, "stale_base") {
		t.Fatal(got)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 4 {
		t.Fatalf("publication debris: %v %v", entries, err)
	}
}
