//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/foundation"
	"github.com/awis/awis/workflowhost"
)

const (
	oldReview = "review-invoice@1.0.0"
	newReview = "review-invoice@1.1.0"
)

var pilotBundleFiles = []string{"intent.yaml", "workflow.yaml", "awis.lock.json", "composition.json", "foundation.lock.json"}

func TestPilotReleaseIsolation(t *testing.T) {
	domain := filepath.Join("testdata", "pilot", "invoice")
	before := read(t, filepath.Join(domain, "catalog.json"))
	after := read(t, filepath.Join(domain, "catalog-updated.json"))
	trust := fixtureTrust("pilot-invoice", testImplementation)

	for _, id := range []string{"disposition-record", "invoice-disposition", "review-record", "hold-record", "invoice-screen"} {
		t.Run(id, func(t *testing.T) {
			root := t.TempDir()
			ws, err := workspace.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = ws.Close() })
			dir := filepath.Join(domain, id)
			oldPlan := read(t, filepath.Join(dir, "plan.json"))
			original := publishPilot(t, ws, before, oldPlan, trust, "original")
			retained := publishPilot(t, ws, after, oldPlan, trust, "retained")
			samePilotBundle(t, root, "original", "retained")

			// With the same executable, adding an unselected version also
			// preserves the evidence for every retained original package.
			oldSuite := read(t, filepath.Join(dir, "suite.json"))
			receipt, err := original.Qualify(t.Context(), ws, "original", oldSuite)
			if err != nil {
				t.Fatal(err)
			}
			claimed, err := receipt.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := retained.VerifyReceipt(t.Context(), ws, "retained", oldSuite, claimed); err != nil {
				t.Fatal(err)
			}

			oldLock := original.Info()
			if id == "hold-record" || id == "invoice-screen" {
				if slices.Contains(oldLock.Components, oldReview) || slices.Contains(oldLock.Components, newReview) {
					t.Fatal("an unaffected workflow selected a review operation")
				}
				return
			}
			nextPlan := read(t, filepath.Join(dir, "upgrade", "plan.json"))
			_, err = foundation.Build(before, nextPlan, trust)
			expectCode(t, err, "unresolved_component")
			unapproved := fixtureTrust("pilot-invoice", testImplementation)
			delete(unapproved.Approvals, newReview)
			_, err = foundation.Build(after, nextPlan, unapproved)
			expectCode(t, err, "untrusted_component")

			next := publishPilot(t, ws, after, nextPlan, trust, "updated")
			nextLock := next.Info()
			if oldLock.ID != nextLock.ID || oldLock.Version != "1.0.0" || nextLock.Version != "1.1.0" ||
				!slices.Contains(oldLock.Components, oldReview) || !slices.Contains(nextLock.Components, newReview) ||
				slices.Contains(nextLock.Components, oldReview) {
				t.Fatalf("wrong version selection: old %+v, new %+v", oldLock, nextLock)
			}
			if len(oldLock.Dependencies) != len(nextLock.Dependencies) {
				t.Fatal("dependency count changed")
			}
			for i, selected := range oldLock.Dependencies {
				upgraded := nextLock.Dependencies[i]
				if selected.Ref == oldReview {
					if upgraded.Ref != newReview || upgraded.HandlerID != "pilot-invoice."+newReview || selected.ContractSHA256 == upgraded.ContractSHA256 {
						t.Fatalf("incorrect reviewed dependency: %+v", upgraded)
					}
				} else if selected != upgraded {
					t.Fatalf("unrelated dependency changed: %+v to %+v", selected, upgraded)
				}
			}
			nextSuite := read(t, filepath.Join(dir, "upgrade", "suite.json"))
			_, err = next.VerifyReceipt(t.Context(), ws, "updated", nextSuite, claimed)
			expectCode(t, err, "evidence_mismatch")
		})
	}
}

func TestPilotSemanticMismatch(t *testing.T) {
	dir := filepath.Join("testdata", "pilot", "notes")
	badSource := "steps.normalize.outputs.text"
	goodSource := "steps.draft.outputs.task"
	plan := read(t, filepath.Join(dir, "assigned-task", "plan.json"))
	intent := read(t, filepath.Join(dir, "assigned-task", "intent.yaml"))
	for _, source := range [][]byte{plan, intent} {
		if !bytes.Contains(source, []byte(goodSource)) {
			t.Fatal("the semantic control needs the selected task output")
		}
	}
	_, _, _, err := workflowhost.Compile(replace(intent, goodSource, badSource), "pilot-notes", pilotExistingCatalog("pilot-notes"))
	if err != nil {
		t.Fatalf("same-type control must compile: %v", err)
	}
	_, err = foundation.Build(read(t, filepath.Join(dir, "catalog.json")), replace(plan, goodSource, badSource),
		fixtureTrust("pilot-notes", testImplementation))
	expectCode(t, err, "semantic_mismatch")
}

func TestPilotDiagnostics(t *testing.T) {
	dir := filepath.Join("testdata", "pilot", "invoice")
	original := read(t, filepath.Join(dir, "catalog.json"))
	catalog, err := foundation.Discover(original)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "catalog.json"), original)
	write(t, filepath.Join(root, "updated.json"), read(t, filepath.Join(dir, "catalog-updated.json")))
	write(t, filepath.Join(root, "plan.json"), read(t, "testdata/invoice/plan.json"))

	full := callPilot(t, root, "discover", "catalog.json")
	short := callPilot(t, root, "list", "catalog.json")
	var listed struct {
		Namespace string
		Admission string
		Refs      []string
	}
	if err := json.Unmarshal(short, &listed); err != nil || len(short) >= len(full) || listed.Namespace != catalog.Namespace ||
		listed.Admission != "declaration-only" || !slices.Equal(listed.Refs,
		[]string{"archive-invoice@1.0.0", "hold-invoice@1.0.0", "inspect-invoice@1.0.0", oldReview}) {
		t.Fatalf("invalid compact discovery %s (%v)", short, err)
	}
	inspection := callPilot(t, root, "inspect", "catalog.json", oldReview)
	var inspected foundation.Catalog
	if err := json.Unmarshal(inspection, &inspected); err != nil || !reflect.DeepEqual(inspected.Operations, catalog.Operations[3:]) {
		t.Fatalf("inspection changed the exact declaration: %s (%v)", inspection, err)
	}
	err = run(t.Context(), []string{"-workspace", root, "inspect", "catalog.json", "review-invoice"}, &bytes.Buffer{})
	if d, ok := errors.AsType[pilotDiagnostic](err); !ok || d.code != "unresolved_component" {
		t.Fatalf("an unversioned selector must fail: %v", err)
	}

	callPilot(t, root, "build", "catalog.json", "plan.json", "old")
	var report struct {
		Checked int
		Changes []changedDependency
	}
	clean := callPilot(t, root, "drift", "updated.json", "old")
	if err := json.Unmarshal(clean, &report); err != nil || report.Checked != 3 || len(report.Changes) != 0 {
		t.Fatalf("unselected changes altered the report: %s (%v)", clean, err)
	}

	var drifted struct {
		SchemaVersion int                   `json:"schema_version"`
		Namespace     string                `json:"namespace"`
		Operations    []foundation.Contract `json:"operations"`
	}
	if err := json.Unmarshal(original, &drifted); err != nil {
		t.Fatal(err)
	}
	for i := range drifted.Operations {
		if drifted.Operations[i].ID == "review-invoice" {
			drifted.Operations[i].Timeout = "2s"
		}
	}
	drifted.Operations = slices.DeleteFunc(drifted.Operations, func(c foundation.Contract) bool { return c.ID == "hold-invoice" })
	raw, err := json.Marshal(drifted)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "drifted.json"), raw)
	diff := callPilot(t, root, "drift", "drifted.json", "old")
	if err := json.Unmarshal(diff, &report); err != nil || report.Checked != 3 || len(report.Changes) != 2 ||
		report.Changes[0].Status != "missing" || !strings.HasPrefix(report.Changes[0].Ref, "hold-invoice@") ||
		report.Changes[1].Status != "changed" || report.Changes[1].Ref != oldReview ||
		report.Changes[1].LockedSHA256 != catalog.Operations[3].SHA256 ||
		len(report.Changes[1].CatalogSHA256) != 64 || report.Changes[1].CatalogSHA256 == report.Changes[1].LockedSHA256 {
		t.Fatalf("incorrect selected drift: %s (%v)", diff, err)
	}
}

func publishPilot(t *testing.T, ws *workspace.Workspace, catalog, plan []byte, trust foundation.Trust, target string) foundation.Package {
	t.Helper()
	pkg, err := foundation.Build(catalog, plan, trust)
	if err != nil {
		t.Fatal(err)
	}
	if err := pkg.Publish(t.Context(), ws, target); err != nil {
		t.Fatal(err)
	}
	return pkg
}

func samePilotBundle(t *testing.T, root, a, b string) {
	t.Helper()
	for _, name := range pilotBundleFiles {
		if !bytes.Equal(read(t, filepath.Join(root, a, name)), read(t, filepath.Join(root, b, name))) {
			t.Fatalf("%s differs in %s and %s", name, a, b)
		}
	}
}
