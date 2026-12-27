package workflowgen_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/workflowgen"
)

const examples = "../../examples/generation"

func TestDemonstrationsMatchFreshGeneration(t *testing.T) {
	for _, name := range []string{"checkout", "release", "calibration"} {
		t.Run(name, func(t *testing.T) {
			requirements := filepath.Join(examples, "specs", name+".json")
			root := t.TempDir()
			raw := read(t, requirements)
			write(t, filepath.Join(root, "spec.json"), raw)
			for _, dir := range []string{"first", "second"} {
				if err := workflowgen.Generate(t.Context(), root, "spec.json", dir); err != nil {
					t.Fatal(err)
				}
			}
			golden := filepath.Join(examples, name, "generated")
			dirs := []string{golden, filepath.Join(root, "first"), filepath.Join(root, "second")}
			entries, err := os.ReadDir(golden)
			if err != nil {
				t.Fatal(err)
			}
			var manifest struct {
				Files map[string]string `json:"file_sha256"`
			}
			if err := json.Unmarshal(read(t, filepath.Join(golden, "qualification.json")), &manifest); err != nil {
				t.Fatal(err)
			}
			for _, dir := range dirs {
				files, err := os.ReadDir(dir)
				if err != nil || len(files) != len(entries) || len(manifest.Files) != len(entries)-1 {
					t.Fatalf("artifact count mismatch in %s: %v", dir, err)
				}
				for _, entry := range entries {
					expected := read(t, filepath.Join(golden, entry.Name()))
					actual := read(t, filepath.Join(dir, entry.Name()))
					if !bytes.Equal(expected, actual) {
						t.Fatalf("%s differs from current generation; regenerate to a fresh directory", entry.Name())
					}
					if entry.Name() != "qualification.json" && manifest.Files[entry.Name()] != fmt.Sprintf("%x", sha256.Sum256(actual)) {
						t.Fatalf("qualification hash mismatch for %s", entry.Name())
					}
				}
			}

			custom := filepath.Join(root, "first", "custom.go")
			write(t, custom, []byte("package workflow\n\nconst custom = true\n"))
			customized := read(t, custom)
			upgraded := bytes.Replace(raw, []byte(`"version": "1.0.0"`), []byte(`"version": "1.1.0"`), 1)
			write(t, filepath.Join(root, "spec.json"), upgraded)
			if err := workflowgen.Generate(t.Context(), root, "spec.json", "first"); !errors.Is(err, workspace.ErrExists) {
				t.Fatalf("existing destination: %v", err)
			}
			if err := workflowgen.Generate(t.Context(), root, "spec.json", "upgrade"); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(customized, read(t, custom)) ||
				!bytes.Equal(read(t, filepath.Join(golden, "bindings_gen.go")), read(t, filepath.Join(root, "first", "bindings_gen.go"))) ||
				bytes.Equal(read(t, filepath.Join(root, "first", "bindings_gen.go")), read(t, filepath.Join(root, "upgrade", "bindings_gen.go"))) {
				t.Fatal("regeneration altered the existing package or failed to produce new bindings")
			}
		})
	}
}

func TestImplementationGuideTracksRequirementsChanges(t *testing.T) {
	raw := string(read(t, filepath.Join(examples, "specs", "release.json")))
	changed := strings.NewReplacer(
		"Dataset release screening", "# a\\n[b](javascript:bad) | `c` <script> & !",
		"screen", "check-data",
		`"classification":"workflow.inputs.classification"`, `"category":"workflow.inputs.classification"`,
		`"reason":"string"`, `"reviewed":"boolean"`,
		`"id":"hold", "effect":"pure"`, `"id":"hold", "effect":"extension"`,
		`"equals":true`, `"equals":false`,
		`"equals":false`, `"equals":true`,
	).Replace(raw)
	files, err := workflowgen.Render([]byte(changed))
	if err != nil {
		t.Fatal(err)
	}
	guide := string(files["README.md"])
	for _, fragment := range []string{
		"# \\# a \\[b\\]\\(javascript\\:bad\\) \\| \\`c\\` \\<script\\> \\& \\!",
		"[`Adapter` in contracts_gen.go](contracts_gen.go)",
		"| `check-data` | `Adapter.CheckData`, `CheckDataInput`, `CheckDataOutput` | `Category` ← `workflow.inputs.classification`",
		"| `manifest` | `Adapter.Manifest`, `ManifestInput`, `ManifestOutput` | `Dataset` ← `steps.check-data.outputs.dataset` | `pure` |",
		"| `hold` | `Adapter.Hold`, `HoldInput`, `HoldOutput` | `Dataset` ← `steps.check-data.outputs.dataset` | `extension` |",
		"Starts at `check-data`. Successful terminal steps: `manifest`, `hold`.",
		"`check-data` → `manifest` on success when `steps.check-data.outputs.publishable == false`",
		"`check-data` → `hold` on success when `steps.check-data.outputs.publishable == true`",
	} {
		if !strings.Contains(guide, fragment) {
			t.Errorf("guide missing %q", fragment)
		}
	}
	if strings.Contains(guide, "Adapter.Screen") || strings.Contains(guide, "<script>") {
		t.Error("guide contains a stale method or active HTML")
	}
	contracts := string(files["contracts_gen.go"])
	for _, fragment := range []string{
		"CheckData(sdk.StepContext, CheckDataInput) (CheckDataOutput, error)",
		"Manifest(sdk.StepContext, ManifestInput) (ManifestOutput, error)",
		"Hold(sdk.StepContext, HoldInput) (HoldOutput, error)",
		"Category string",
		"Reviewed bool",
	} {
		if !strings.Contains(contracts, fragment) {
			t.Errorf("contracts missing %q", fragment)
		}
	}
}

func TestRejectUnsupportedRequirements(t *testing.T) {
	raw := string(read(t, filepath.Join(examples, "specs", "release.json")))
	for _, tc := range []struct{ name, previous, next, diagnostic string }{
		{"duplicate", `"schema_version": 1`, `"schema_version": 1, "schema_version": 1`, "unique"},
		{"trailing", raw, raw + "{}", "trailing data"},
		{"null", `"namespace": "research-demo"`, `"namespace": null`, "no nulls"},
		{"unknown retry policy", `"effect":"pure"`, `"effect":"pure","attempts":2`, "unknown field"},
		{"live effect", `"effect":"pure"`, `"effect":"live"`, "requires effect"},
		{"type mismatch", `"dataset":"steps.screen.outputs.dataset"`, `"dataset":"steps.screen.outputs.publishable"`, "matching workflow input"},
		{"cross branch", `"dataset":"steps.screen.outputs.dataset"`, `"dataset":"steps.hold.outputs.reason"`, "ancestor string output"},
		{"incomplete route", `"equals":false`, `"equals":true`, "both outcomes"},
		{"Go field collision", `"dataset", "classification"`, `"item_id", "item__id"`, "conflicting Go name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := strings.Replace(raw, tc.previous, tc.next, 1)
			if bad == raw {
				t.Fatal("control failed to change requirements")
			}
			files, err := workflowgen.Render([]byte(bad))
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) || files != nil {
				t.Fatalf("unexpected diagnostic: %v, produced %d files", err, len(files))
			}
			root := t.TempDir()
			write(t, filepath.Join(root, "bad.json"), []byte(bad))
			if err := workflowgen.Generate(t.Context(), root, "bad.json", "package"); err == nil {
				t.Fatal("published invalid requirements")
			}
			if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
				t.Fatalf("invalid requirements left output or staging files: %v, %v", entries, err)
			}
		})
	}
}

func TestWorkspacePublication(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	raw := read(t, filepath.Join(examples, "specs", "release.json"))
	write(t, filepath.Join(root, "spec.json"), raw)
	write(t, filepath.Join(root, "invalid.json"), []byte("{}"))
	write(t, filepath.Join(outside, "foreign.json"), raw)
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(root, "spec.json"), filepath.Join(root, "alias.json")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, input, output string }{
		{"input symlink", "link/foreign.json", "new"},
		{"input traversal", "../spec.json", "new"},
		{"input hard link", "alias.json", "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := workflowgen.Generate(t.Context(), root, tc.input, tc.output)
			if !errors.Is(err, workspace.ErrInvalidPath) {
				t.Fatalf("want invalid path, got %v", err)
			}
		})
	}
	if err := os.Remove(filepath.Join(root, "alias.json")); err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{"../escape", "/absolute", "link/escape", "."} {
		if err := workflowgen.Generate(t.Context(), root, "spec.json", output); !errors.Is(err, workspace.ErrInvalidPath) {
			t.Fatalf("output %q: want invalid path, got %v", output, err)
		}
	}
	if err := workflowgen.Generate(t.Context(), root, "invalid.json", "new"); err == nil {
		t.Fatal("invalid specification was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "new")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("invalid requirements left a package: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "escape")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("generation escaped workspace: %v", err)
	}

	var errs [2]error
	var group sync.WaitGroup
	for i := range errs {
		group.Go(func() { errs[i] = workflowgen.Generate(t.Context(), root, "spec.json", "new") })
	}
	group.Wait()
	succeeded := 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, workspace.ErrExists):
		default:
			t.Fatal(err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("want exactly one publication, got %v", errs)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".awis-publish-") {
			t.Fatalf("unexpected staging directory %q", entry.Name())
		}
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func write(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
}
