//go:build linux || darwin

package main

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/foundation"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type noteCase struct {
	Inputs    map[string]any `json:"inputs"`
	Path      []string       `json:"path"`
	Outputs   map[string]any `json:"outputs"`
	ErrorCode string         `json:"error_code"`
}

type noteResult struct {
	path      []string
	outputs   map[string]any
	errorCode string
}

// Manual orchestration calls the same application operations.
func manualNotes(in map[string]any) noteResult {
	normalized, err := normalizeNote(in)
	if err != nil {
		return noteResult{path: []string{"normalize"}, errorCode: "handler_error"}
	}
	outputs, err := draftTask(normalized)
	if err != nil {
		return noteResult{path: []string{"normalize", "draft"}, errorCode: "handler_error"}
	}
	return noteResult{path: []string{"normalize", "draft"}, outputs: outputs}
}

func existingCatalog() map[string]workflowhost.Binding {
	text := map[string]string{"text": "string"}
	return map[string]workflowhost.Binding{
		"normalize-note@1.0.0": {
			Contract: workflowhost.Component{ID: "normalize-note", Version: "1.0.0", Kind: "native", Handler: "notes.normalize",
				Inputs: text, Outputs: text, Timeout: "1s", MaxAttempts: 1, Effect: "none"},
			Handler: baselineHandler{"notes.normalize", fixtureHandler(normalizeNote)},
		},
		"draft-task@1.0.0": {
			Contract: workflowhost.Component{ID: "draft-task", Version: "1.0.0", Kind: "native", Handler: "notes.draft",
				Inputs: text, Outputs: map[string]string{"task": "string"}, Timeout: "1s", MaxAttempts: 1, Effect: "none"},
			Handler: baselineHandler{"notes.draft", fixtureHandler(draftTask)},
		},
	}
}

type baselineHandler struct {
	id string
	sdk.StepHandler
}

func (h baselineHandler) ID() string { return h.id }

func observeExisting(t testing.TB, def *sdk.WorkflowDefinition, handlers []sdk.StepHandler, in map[string]any) noteResult {
	t.Helper()
	ctx := t.Context()
	host, err := workflowhost.Open(":memory:", handlers...)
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
	id, err := host.Submit(ctx, def.Namespace, def.ID, def.Version, in)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := host.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		inst, err := host.Instance(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if inst.Status == sdk.InstanceStatusCompleted || inst.Status == sdk.InstanceStatusFailed {
			break
		}
	}
	events, err := host.Events(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var result noteResult
	for _, event := range events {
		switch event.EventType {
		case core.EventTypeStepStarted:
			result.path = append(result.path, event.StepID)
		case core.EventTypeWorkflowCompleted, core.EventTypeWorkflowFailed:
			var payload struct {
				Outputs map[string]map[string]any `json:"outputs"`
				Error   core.StepError            `json:"error"`
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			result.outputs, result.errorCode = payload.Outputs["draft"], payload.Error.Code
		}
	}
	return result
}

func sameNote(t testing.TB, got noteResult, want noteCase) {
	t.Helper()
	if !slices.Equal(got.path, want.Path) || !maps.Equal(got.outputs, want.Outputs) || got.errorCode != want.ErrorCode {
		t.Fatalf("common acceptance mismatch: %+v", got)
	}
}

type noteExperiment struct {
	intent, manifest, plan, suite []byte
	cases                         []noteCase
	trust                         foundation.Trust
	ws                            *workspace.Workspace
}

func notesExperiment(t testing.TB) noteExperiment {
	t.Helper()
	ws, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	suite := read(t, "testdata/notes/suite.json")
	var cases struct {
		Cases []noteCase `json:"cases"`
	}
	if err := json.Unmarshal(suite, &cases); err != nil {
		t.Fatal(err)
	}
	return noteExperiment{
		read(t, "testdata/notes/existing.intent.yaml"), read(t, "testdata/notes/manifest.json"),
		read(t, "testdata/notes/plan.json"), suite, cases.Cases, fixtureTrust("notes", testImplementation), ws,
	}
}

func TestEquivalentNoteWorkflows(t *testing.T) {
	data := notesExperiment(t)
	def, handlers, _, err := workflowhost.Compile(data.intent, "notes", existingCatalog())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range data.cases {
		sameNote(t, manualNotes(tc.Inputs), tc)
		sameNote(t, observeExisting(t, def, handlers, tc.Inputs), tc)
	}
	pkg, err := foundation.Build(data.manifest, data.plan, data.trust)
	if err != nil {
		t.Fatal(err)
	}
	if err := pkg.Publish(t.Context(), data.ws, "package"); err != nil {
		t.Fatal(err)
	}
	if _, err := pkg.Qualify(t.Context(), data.ws, "package", data.suite); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkNotePreparation(b *testing.B) {
	data := notesExperiment(b)
	b.Run("Existing", func(b *testing.B) {
		catalog := existingCatalog()
		for b.Loop() {
			if _, _, _, err := workflowhost.Compile(data.intent, "notes", catalog); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Foundation", func(b *testing.B) {
		for b.Loop() {
			if _, err := foundation.Build(data.manifest, data.plan, data.trust); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkNoteAcceptance(b *testing.B) {
	data := notesExperiment(b)
	b.Run("Manual", func(b *testing.B) {
		for b.Loop() {
			for _, tc := range data.cases {
				sameNote(b, manualNotes(tc.Inputs), tc)
			}
		}
	})
	b.Run("Existing", func(b *testing.B) {
		def, handlers, _, err := workflowhost.Compile(data.intent, "notes", existingCatalog())
		if err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			for _, tc := range data.cases {
				sameNote(b, observeExisting(b, def, handlers, tc.Inputs), tc)
			}
		}
	})
	b.Run("Foundation", func(b *testing.B) {
		ws, err := workspace.Open(b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { _ = ws.Close() })
		pkg, err := foundation.Build(data.manifest, data.plan, data.trust)
		if err != nil {
			b.Fatal(err)
		}
		if err := pkg.Publish(b.Context(), ws, "package"); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			if _, err := pkg.Qualify(b.Context(), ws, "package", data.suite); err != nil {
				b.Fatal(err)
			}
		}
	})
}
