package workflowgen_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/internal/workflowgen"
)

const parcel = "../../examples/parcel"

func TestApplicationGeneration(t *testing.T) {
	for _, fixture := range []struct{ spec, dir string }{
		{"specs/quote.json", "quote"},
		{"../reservation/requirements.json", "../reservation/generated"},
		{"specs/dispatch.json", "dispatch"},
		{"member/requirements.json", "member/generated"},
	} {
		t.Run(fixture.dir, func(t *testing.T) {
			raw := read(t, filepath.Join(parcel, fixture.spec))
			pkg, err := workflowgen.Build(raw)
			if err != nil {
				t.Fatal(err)
			}
			again, err := workflowgen.Render(raw)
			if err != nil || !maps.EqualFunc(pkg.Files, again, bytes.Equal) {
				t.Fatalf("repeat render: %v", err)
			}
			dir := filepath.Join(parcel, fixture.dir)
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 7 || len(pkg.Files) != 7 {
				t.Fatalf("bad inventory: %v %v", entries, err)
			}
			for name, b := range pkg.Files {
				if !bytes.Equal(b, read(t, filepath.Join(dir, name))) {
					t.Fatalf("stale %s", name)
				}
			}
			if fixture.dir == "quote" {
				doc, next, err := pkg.Evolve(read(t, filepath.Join(parcel, "specs/member.change.json")))
				if err != nil || !bytes.Equal(doc, read(t, filepath.Join(parcel, "member/requirements.json"))) {
					t.Fatalf("stale member version: %v", err)
				}
				impact, err := pkg.Compare(next, "")
				if err != nil || !slices.Equal(impact.Unchanged, []string{"rate"}) || len(impact.Operations) != 1 || !slices.Contains(impact.Operations[0].Changed, "input_ports") {
					t.Fatalf("incomplete changes: %+v %v", impact, err)
				}
			}
		})
	}
}

func TestExtendedObligations(t *testing.T) {
	pkg, err := workflowgen.Build(read(t, filepath.Join(parcel, "specs/dispatch.json")))
	if err != nil {
		t.Fatal(err)
	}
	view, err := pkg.Inspect("lookup")
	if err != nil || view.Operations[0].MaxAttempts != 2 || view.Operations[0].Timeout != "250ms" || view.Operations[0].Retry.Backoff != "immediate" ||
		len(view.Transitions) != 3 || !view.Transitions[2].OnError {
		t.Fatalf("lookup: %+v %v", view, err)
	}
	view, err = pkg.Inspect("review")
	if err != nil || view.Operations[0].Signal != "review" || view.Operations[0].Handler != "" || view.Operations[0].Outputs["approved"].Type != "bool" {
		t.Fatalf("wait: %+v %v", view, err)
	}
	view, err = pkg.Inspect("combine")
	if err != nil || view.Operations[0].Inputs["remote"].Type != "bool" || len(view.Transitions) != 4 {
		t.Fatalf("join: %+v %v", view, err)
	}
	guide := string(pkg.Files["README.md"])
	for _, text := range []string{"on terminal failure", "Wait up to `1s`", "Session.SignalReview", "handler_error", "concurrency-safe", "Cancellation does not undo"} {
		if !strings.Contains(guide, text) {
			t.Errorf("missing %q", text)
		}
	}
	if strings.Contains(guide, "Adapter.Review") {
		t.Error("wait advertised as a native method")
	}
}

func TestRejectUnsafeExtensions(t *testing.T) {
	raw := string(read(t, filepath.Join(parcel, "specs/dispatch.json")))
	for _, tc := range []struct{ from, to, want string }{
		{`"schema_version": 2`, `"schema_version": 1`, "input_types requires"},
		{`"express":"boolean"`, `"ghost":"boolean"`, "input_types"},
		{`"express":"boolean"`, `"express":"number"`, "input_types"},
		{`"max_attempts":2`, `"max_attempts":0`, "total attempts"},
		{`"max_attempts":2`, `"max_attempts":6`, "total attempts"},
		{`"timeout":"250ms"`, `"timeout":"0"`, "timeout between"},
		{`"timeout":"250ms"`, `"timeout":"2m"`, "timeout between"},
		{`"lookup", "effect":"pure"`, `"lookup", "effect":"simulated"`, "pure behavior"},
		{`"screen", "effect":"pure"`, `"screen", "effect":"extension"`, "pure native step"},
		{`"wait_timeout":"1s"`, `"wait_timeout":"1ms"`, "review wait_timeout"},
		{`"wait_timeout":"1s"`, `"wait_timeout":"1s","effect":"pure"`, "payload outputs"},
		{`"on_error":true`, `"on_error":true,"when":{"output":"x","equals":true}`, "unconditional on_error"},
		{`"from":"rate","to":"combine"`, `"from":"rate","to":"review"`, "fork lookup arm at combine"},
		{`"from":"review","to":"release"`, `"from":"review","to":"blocked"`, "release is unreachable"},
		{`"zone":"steps.lookup.outputs.zone"`, `"zone":"steps.rate.outputs.cents"`, "matching workflow input"},
	} {
		edited := strings.Replace(raw, tc.from, tc.to, 1)
		if edited == raw || !json.Valid([]byte(edited)) {
			t.Fatalf("bad test mutation %s", tc.from)
		}
		if files, err := workflowgen.Render([]byte(edited)); err == nil || !strings.Contains(err.Error(), tc.want) || files != nil {
			t.Errorf("%s: want %q, got %v", tc.to, tc.want, err)
		}
	}
}

func TestLegacyProfileStillClosed(t *testing.T) {
	raw := string(read(t, filepath.Join(examples, "specs/release.json")))
	for _, unsupported := range []string{`"timeout":"1s"`, `"max_attempts":1`, `"wait_timeout":"1s"`, `"retry":{}`, `"compensation":{}`} {
		if _, err := workflowgen.Build([]byte(strings.Replace(raw, `"id":"screen"`, `"id":"screen",`+unsupported, 1))); err == nil {
			t.Errorf("v1 accepted %s", unsupported)
		}
	}
}

func TestCompensationBoundary(t *testing.T) {
	raw := string(read(t, "../../examples/reservation/requirements.json"))
	pkg, err := workflowgen.Build([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	view, err := pkg.Inspect("hold-seat")
	if err != nil || view.Operations[0].UndoHandler != "workshop-reservation/undo-hold-seat@1.0.0" ||
		view.Operations[0].UndoMethod != "UndoHoldSeat(sdk.StepContext, HoldSeatOutput) error" {
		t.Fatalf("missing compensation contract %+v %v", view, err)
	}
	without := strings.ReplaceAll(strings.Replace(raw, "1.0.0", "2.0.0", 1), `, "compensate":true`, "")
	next, err := workflowgen.Build([]byte(without))
	if err != nil {
		t.Fatal(err)
	}
	diff, err := pkg.Compare(next, "")
	if err != nil || len(diff.Operations) != 2 || !slices.Equal(diff.Operations[0].Changed, []string{"compensation"}) {
		t.Fatalf("diff %+v %v", diff, err)
	}
	for _, tc := range []struct{ from, to, want string }{
		{`"schema_version": 2`, `"schema_version": 1`, "schema_version 2"},
		{`"compensate":true`, `"compensate":false`, "compensate: true"},
		{`"effect":"simulated"`, `"effect":"pure"`, "simulated native"},
		{`"effect":"simulated"`, `"effect":"extension"`, "simulated native"},
		{`"wait_timeout":"10s"`, `"wait_timeout":"10s","compensate":true`, "native operation"},
		{`"id":"confirm"`, `"id":"undo-hold-seat"`, "undo method"},
	} {
		_, err = workflowgen.Build([]byte(strings.Replace(raw, tc.from, tc.to, 1)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("replacement %s: got %v, want %s", tc.to, err, tc.want)
		}
	}
	dispatch := string(read(t, filepath.Join(parcel, "specs/dispatch.json")))
	if _, err = workflowgen.Build([]byte(strings.Replace(dispatch, `"effect":"simulated"`, `"effect":"simulated", "compensate":true`, 1))); err == nil || !strings.Contains(err.Error(), "single success chain") {
		t.Errorf("compensated fork: %v", err)
	}
}
