package release

import (
	"path/filepath"
	"reflect"
	"testing"

	wf "github.com/awis/awis/examples/generation/release/generated"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

func TestReleaseScreening(t *testing.T) {
	for _, tc := range []struct {
		input              wf.Inputs
		step, port, output string
	}{
		{wf.Inputs{Dataset: " DS-0042 ", Classification: "public"}, "manifest", "manifest", "release-manifest:DS-0042"},
		{wf.Inputs{Dataset: "DS-0042", Classification: "restricted"}, "hold", "reason", "release-denied:DS-0042"},
		{wf.Inputs{Dataset: "unregistered", Classification: "public"}, "", "", ""},
	} {
		t.Run(tc.input.Classification+"-"+tc.input.Dataset, func(t *testing.T) {
			session, err := wf.Open(t.Context(), screeningRules{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := session.Close(); err != nil {
					t.Error(err)
				}
			})
			id, err := session.Submit(t.Context(), "dataset-request", tc.input)
			if err != nil {
				t.Fatal(err)
			}
			for range 5 {
				if err := session.Tick(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			inst, err := session.Instance(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.step == "" {
				if inst.Status != sdk.InstanceStatusFailed || len(inst.Variables) != 1 {
					t.Fatalf("invalid dataset was not contained: %+v", inst)
				}
				return
			}
			output, _ := inst.Variables[tc.step].(map[string]any)
			if inst.Status != sdk.InstanceStatusCompleted || len(inst.Variables) != 3 || output[tc.port] != tc.output {
				t.Fatalf("unexpected branch or result: %+v", inst)
			}
			t.Log(tc.output)
		})
	}
}

// The direct host path can persist runtime state for pure adapters. This
// exercise deliberately uses no session request ledger or external effects.
func TestReleaseResumeWithExactIdentity(t *testing.T) {
	ctx := t.Context()
	def, handlers, _, err := wf.Compile(screeningRules{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "runtime.db")
	id, before := prepareRestart(t, path, def, handlers)
	reopened, err := workflowhost.Open(path, handlers...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reopened.Close(); err != nil {
			t.Error(err)
		}
	}()
	for range 3 {
		if err := reopened.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	inst, err := reopened.Instance(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	output, _ := inst.Variables["manifest"].(map[string]any)
	if inst.Status != sdk.InstanceStatusCompleted || inst.DefinitionVersion != "1.0.0" ||
		inst.Namespace != "research-demo" || output["manifest"] != "release-manifest:DS-0042" {
		t.Fatalf("resume selected an unexpected definition or output: %+v", inst)
	}
	after, err := reopened.Events(ctx, id)
	if err != nil || len(after) != len(before)+3 || !reflect.DeepEqual(before, after[:len(before)]) {
		t.Fatalf("committed prefix did not survive reopen: before %d, after %d, err %v", len(before), len(after), err)
	}
}

func prepareRestart(t *testing.T, path string, def *sdk.WorkflowDefinition, handlers []sdk.StepHandler) (sdk.InstanceID, []sdk.ExecutionEvent) {
	t.Helper()
	ctx := t.Context()
	host, err := workflowhost.Open(path, handlers...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := host.Register(ctx, *def); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"dataset": "DS-0042", "classification": "public"}
	if _, err := host.Submit(ctx, "wrong-namespace", def.ID, def.Version, data); err == nil {
		t.Fatal("direct host admitted the wrong namespace")
	}
	id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	events, err := host.Events(ctx, id)
	if err != nil || len(events) != 3 || events[2].StepID != "screen" || events[2].EventType != "StepCompleted" {
		t.Fatalf("expected to stop after screening was committed: %v, %v", events, err)
	}
	return id, events
}
