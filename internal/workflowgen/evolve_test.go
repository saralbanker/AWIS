package workflowgen_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/internal/workflowgen"
)

func TestEvolveReproducesIndependentRevision(t *testing.T) {
	root := filepath.Join(examples, "specs")
	pkg, err := workflowgen.Build(read(t, filepath.Join(root, "calibration.json")))
	if err != nil {
		t.Fatal(err)
	}
	delta := read(t, filepath.Join(examples, "changes", "calibration-v2.json"))
	expected := read(t, filepath.Join(root, "calibration-v2.json"))
	want, err := workflowgen.Build(expected)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		raw, next, err := pkg.Evolve(delta)
		if err != nil {
			t.Fatal(err)
		}
		var before, after any
		if json.Unmarshal(expected, &before) != nil || json.Unmarshal(raw, &after) != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("different requirements: %s", raw)
		}
		if !maps.EqualFunc(want.Files, next.Files, bytes.Equal) || len(next.Files) != 7 {
			t.Fatal("did not reproduce every file")
		}
		impact, err := pkg.Compare(next, "")
		if err != nil || !slices.Contains(impact.Changed, "workflow_inputs") || len(impact.Operations) != 1 ||
			impact.Operations[0].ID != "measure" || !slices.Equal(impact.Operations[0].Changed, []string{"selectors"}) ||
			len(impact.Unchanged) != 3 || impact.Next.Status.Retained != "unchecked" {
			t.Fatalf("incomplete impact: %+v %v", impact, err)
		}
	}
}

func TestChangeControls(t *testing.T) {
	base := read(t, filepath.Join(examples, "specs", "release.json"))
	p, err := workflowgen.Build(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ fields, code string }{
		{`"version":"1.0.0"`, "version_conflict"},
		{`"version":"2.0.0","version":"3.0.0"`, "invalid_change"},
		{`"version":"2.0.0","namespace":"different"`, "invalid_change"},
		{`"version":"2.0.0","routes":[]`, "invalid_change"},
		{`"version":"2.0.0","inputs":null`, "invalid_change"},
		{`"version":"2.0.0","inputs":[]`, "invalid_mapping"},
		{`"version":"2.0.0","replace_steps":[{"id":"new"}]`, "invalid_change"},
		{`"version":"2.0.0","replace_steps":[{"id":"hold"},{"id":"hold"}]`, "invalid_change"},
		{`"version":"2.0.0","replace_steps":[{"id":"hold","effect":"live"}]`, "invalid_requirements"},
		{`"version":"2.0.0","replace_steps":[{"id":"hold","effect":"pure","inputs":{"a":"steps.manifest.outputs.manifest"}}]`, "invalid_mapping"},
	} {
		raw := fmt.Appendf(nil, `{"base_sha256":%q,%s}`, p.RequirementsSHA256, tc.fields)
		doc, next, err := p.Evolve(raw)
		if doc != nil || next != nil || workflowgen.ErrorCode(err) != tc.code {
			t.Fatalf("%s: %v", tc.fields, err)
		}
	}
	if _, err = p.Compare(p, ""); workflowgen.ErrorCode(err) != "version_conflict" {
		t.Fatal(err)
	}
	stale, err := workflowgen.Build(append(base, ' '))
	if err != nil || stale.WorkflowSHA256 != p.WorkflowSHA256 {
		t.Fatal(err)
	}
	_, _, err = stale.Evolve(fmt.Appendf(nil, `{"base_sha256":%q,"version":"2.0.0"}`, p.RequirementsSHA256))
	if workflowgen.ErrorCode(err) != "stale_base" {
		t.Fatal(err)
	}
}

func TestImpactIncludesEffectsAndRoutes(t *testing.T) {
	raw := string(read(t, filepath.Join(examples, "specs", "release.json")))
	base, err := workflowgen.Build([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.NewReplacer("1.0.0", "1.2.0-rc.1+test", `"effect":"pure"`, `"effect":"simulated"`, `"equals":true`, `"equals":false`, `"equals":false`, `"equals":true`).Replace(raw)
	next, err := workflowgen.Build([]byte(edited))
	if err != nil {
		t.Fatal(err)
	}
	impact, err := base.Compare(next, "")
	if err != nil || !slices.Contains(impact.Changed, "routes") || len(impact.Operations) != 3 || !slices.Contains(impact.Operations[0].Changed, "effect") {
		t.Fatalf("impact %+v: %v", impact, err)
	}
	for _, invalid := range []string{"1.0.0junk", "1.0.00", "1.1.0-01", "2.0.0+x..y", "2.0.0/../alias", "1.0.0\\n# bad"} {
		if _, err = workflowgen.Build([]byte(strings.Replace(raw, "1.0.0", invalid, 1))); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}
