//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/foundation"
)

const testImplementation = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func read(t testing.TB, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func write(t testing.TB, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func expectCode(t *testing.T, err error, want string) {
	t.Helper()
	if foundation.ErrorCode(err) != want {
		t.Fatalf("error = %v, want code %s", err, want)
	}
}

func TestFoundationExamples(t *testing.T) {
	for _, domain := range []string{"documents", "invoice", "notes", "heldout"} {
		t.Run(domain, func(t *testing.T) {
			root := t.TempDir()
			if parent := os.Getenv("AWIS_FOUNDATION_EVIDENCE"); parent != "" {
				var err error
				root, err = os.MkdirTemp(parent, "composition-"+domain+".")
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("evidence: %s", root)
			}
			for _, name := range []string{"manifest.json", "plan.json", "suite.json"} {
				write(t, filepath.Join(root, name), read(t, filepath.Join("testdata", domain, name)))
			}
			call := func(args ...string) []byte {
				t.Helper()
				var out bytes.Buffer
				if err := run(t.Context(), append([]string{"-workspace", root}, args...), &out); err != nil {
					t.Fatal(err)
				}
				return out.Bytes()
			}
			discovery := call("discover", "manifest.json")
			write(t, filepath.Join(root, "discovery.json"), discovery)
			if !bytes.Contains(discovery, []byte(`"admission": "declaration-only"`)) {
				t.Fatalf("catalog omitted admission status: %s", discovery)
			}
			call("build", "manifest.json", "plan.json", "package")
			call("build", "manifest.json", "plan.json", "duplicate")
			for _, name := range []string{"composition.json", "intent.yaml", "workflow.yaml", "awis.lock.json", "foundation.lock.json"} {
				if !bytes.Equal(read(t, filepath.Join(root, "package", name)), read(t, filepath.Join(root, "duplicate", name))) {
					t.Fatalf("nondeterministic artifact %s", name)
				}
			}
			receipt := call("qualify", "manifest.json", "plan.json", "package", "suite.json")
			write(t, filepath.Join(root, "receipt.json"), receipt)
			verified := call("verify", "manifest.json", "plan.json", "package", "suite.json", "receipt.json")
			if !bytes.Equal(receipt, verified) {
				t.Fatal("execution did not reproduce the receipt")
			}
		})
	}
}

func replace(raw []byte, old, replacement string) []byte {
	return bytes.Replace(raw, []byte(old), []byte(replacement), 1)
}

func TestFoundationRejectsInvalidComposition(t *testing.T) {
	manifest := read(t, "testdata/notes/manifest.json")
	plan := read(t, "testdata/notes/plan.json")
	invoice := read(t, "testdata/invoice/plan.json")
	duplicateOperation := `{"id":"normalize-note","version":"1.0.0","inputs":{"text":{"type":"string","meaning":"note.raw.v1"}},"outputs":{"text":{"type":"string","meaning":"note.normalized.v1"}},"effect":"none","attempts":1,"timeout":"1s"},`
	manifestWithDuplicate := replace(manifest, `"operations": [`, `"operations": [`+duplicateOperation)
	manifestWithSecondVersion := replace(manifest, `"operations": [`,
		`"operations": [`+strings.Replace(duplicateOperation, "1.0.0", "2.0.0", 1))
	versionConflict := replace(plan, "draft-task@1.0.0", "normalize-note@2.0.0")
	cyclic := replace(plan, `"from": "normalize"`, `"from": "draft"`)
	// The compiler rejects an isolated self-cycle with one incoming edge.
	extraTransition := replace(invoice, `"transitions": [`, `"transitions": [{"from":"review","to":"hold"},`)
	tests := []struct {
		name, code     string
		manifest, plan []byte
	}{
		{"same-shape-different-meaning", "semantic_mismatch", manifest, replace(plan, "note.raw.v1", "invoice.reference.v1")},
		{"missing-capability", "unresolved_component", manifest, replace(plan, "draft-task@1.0.0", "missing@1.0.0")},
		{"ambiguous-selector", "unresolved_component", manifest, replace(plan, "draft-task@1.0.0", "draft-task")},
		{"invalid-dependency", "invalid_mapping", manifest, replace(plan, "steps.normalize.outputs.text", "steps.draft.outputs.text")},
		{"cyclic-dependency", "invalid_graph", manifest, cyclic},
		{"unsupported-join", "invalid_graph", read(t, "testdata/invoice/manifest.json"), extraTransition},
		{"unsupported-wait", "invalid_plan", manifest, replace(plan, `"initial":`, `"wait_timeout":"3s","initial":`)},
		{"unsafe-retry", "unsupported_retry", replace(manifest, `"attempts": 1`, `"attempts": 2`), plan},
		{"unauthorized-effects", "effect_not_allowed", replace(manifest, `"effect": "none"`, `"effect": "external"`), plan},
		{"untrusted-drift", "untrusted_component", replace(manifest, "note.raw.v1", "note.changed.v1"), plan},
		{"untrusted-command", "invalid_manifest", replace(manifest, `"attempts":`, `"command":"metadata-is-data","attempts":`), plan},
		{"duplicate-key", "invalid_manifest", replace(manifest, `"attempts": 1`, `"attempts":1,"attempts":1`), plan},
		{"case-alias", "invalid_manifest", replace(manifest, `"attempts": 1`, `"Attempts": 1`), plan},
		{"duplicate-reference", "ambiguous_component", manifestWithDuplicate, plan},
		{"version-conflict", "version_conflict", manifestWithSecondVersion, versionConflict},
		{"oversized", "input_too_large", bytes.Repeat([]byte(" "), workspace.MaxFileBytes+1), plan},
		{"trailing-document", "invalid_manifest", append(bytes.Clone(manifest), []byte("{}")...), plan},
		{"excessive-depth", "invalid_manifest", []byte(`{"operations":` + strings.Repeat("[", 16) + strings.Repeat("]", 16) + "}"), plan},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			trust := fixtureTrust("notes", testImplementation)
			if tc.name == "unsupported-join" {
				trust = fixtureTrust("invoice", testImplementation)
			}
			_, err := foundation.Build(tc.manifest, tc.plan, trust)
			expectCode(t, err, tc.code)
		})
	}
	// A trusted policy cannot be inferred from declarations or copied between namespaces.
	for _, trust := range []foundation.Trust{{Namespace: "notes", ImplementationSHA256: testImplementation}, fixtureTrust("invoice", testImplementation)} {
		_, err := foundation.Build(manifest, plan, trust)
		code := "untrusted_component"
		if trust.Namespace == "invoice" {
			code = "untrusted_catalog"
		}
		expectCode(t, err, code)
	}
}

func TestFoundationIntegrityAndQualification(t *testing.T) {
	manifest := read(t, "testdata/notes/manifest.json")
	plan := read(t, "testdata/notes/plan.json")
	suite := read(t, "testdata/notes/suite.json")
	trust := fixtureTrust("notes", testImplementation)
	pkg, err := foundation.Build(manifest, plan, trust)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	ctx := t.Context()
	if err := pkg.Publish(ctx, ws, "pkg"); err != nil {
		t.Fatal(err)
	}
	expectCode(t, pkg.Publish(ctx, ws, "pkg"), "already_exists")
	expectCode(t, pkg.Publish(ctx, ws, "../outside"), "invalid_path")
	if err := os.Symlink("pkg", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	expectCode(t, pkg.Verify(ctx, ws, "alias"), "invalid_path")

	for _, name := range []string{"composition.json", "workflow.yaml", "awis.lock.json", "foundation.lock.json"} {
		path := filepath.Join(root, "pkg", name)
		original := read(t, path)
		write(t, path, append(bytes.Clone(original), '\n'))
		_, err := pkg.Qualify(ctx, ws, "pkg", suite)
		expectCode(t, err, "invalid_package")
		write(t, path, original)
	}

	receipt, err := pkg.Qualify(ctx, ws, "pkg", suite)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := receipt.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"File report", "empty synthetic note", "instance_id", "payload"} {
		if bytes.Contains(claimed, []byte(secret)) {
			t.Fatalf("receipt includes %q", secret)
		}
	}
	_, err = pkg.VerifyReceipt(ctx, ws, "pkg", suite, replace(claimed, "completed", "failed"))
	expectCode(t, err, "evidence_mismatch")
	_, err = pkg.VerifyReceipt(ctx, ws, "pkg", append(bytes.Clone(suite), '\n'), claimed)
	expectCode(t, err, "evidence_mismatch")
	_, err = pkg.Qualify(ctx, ws, "pkg", replace(suite, "Task: File report", "incorrect"))
	expectCode(t, err, "qualification_mismatch")
	wrongObservation := replace(suite, `"text": "File report"`, `"text": "wrong intermediate data"`)
	_, err = pkg.Qualify(ctx, ws, "pkg", wrongObservation)
	expectCode(t, err, "qualification_mismatch")
	_, err = pkg.Qualify(ctx, ws, "pkg", []byte(`{"schema_version":1,"cases":[{"id":"rejected","inputs":{"text":""},"path":["normalize"],"error_code":"handler_error"}]}`))
	expectCode(t, err, "incomplete_coverage")

	trust.ImplementationSHA256 = strings.Repeat("b", 64)
	newer, err := foundation.Build(manifest, plan, trust)
	if err != nil {
		t.Fatal(err)
	}
	_, err = newer.VerifyReceipt(ctx, ws, "pkg", suite, claimed)
	expectCode(t, err, "evidence_mismatch")
	// A broken fixture implementation returned structurally wrong output.
	entry := trust.Approvals["draft-task@1.0.0"]
	entry.Handler = fixtureHandler(func(map[string]any) (map[string]any, error) {
		return map[string]any{"task": true}, nil
	})
	trust.Approvals["draft-task@1.0.0"] = entry
	broken, err := foundation.Build(manifest, plan, trust)
	if err != nil {
		t.Fatal(err)
	}
	_, err = broken.Qualify(ctx, ws, "pkg", suite)
	expectCode(t, err, "qualification_mismatch")
}

func TestFoundationStableContractIdentity(t *testing.T) {
	raw := read(t, "testdata/notes/manifest.json")
	original, err := foundation.Discover(raw)
	if err != nil {
		t.Fatal(err)
	}
	var reversed struct {
		Namespace     string            `json:"namespace"`
		Operations    []json.RawMessage `json:"operations"`
		SchemaVersion int               `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &reversed); err != nil {
		t.Fatal(err)
	}
	reversed.Operations[0], reversed.Operations[1] = reversed.Operations[1], reversed.Operations[0]
	changed, err := json.Marshal(reversed)
	if err != nil {
		t.Fatal(err)
	}
	another, err := foundation.Discover(changed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, another) {
		t.Fatal("catalog order changed exact references or digests")
	}
}
