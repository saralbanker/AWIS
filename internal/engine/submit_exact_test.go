package engine

import (
	"context"
	"testing"

	"github.com/awis/awis/internal/core"
)

func TestSubmitExactIsolatesVersionsAndNamespaces(t *testing.T) {
	older := eventTriggerDef("exact", "application", "unused", "")
	higher := older
	higher.Version = "2.0.0"
	higher.Steps = []core.Step{nativeStep("a", "higher")}
	foreign := higher
	foreign.Namespace = "other"
	foreign.Version = "3.0.0"
	e, store := newTriggerEngine(t, []core.WorkflowDefinition{higher, foreign, older},
		&stepHandler{id: "ha", outputs: map[string]any{"selected": "older"}},
		&stepHandler{id: "higher", outputs: map[string]any{"selected": "higher"}})
	ctx := context.Background()
	for _, selection := range []struct {
		namespace, id string
		version       core.SemVer
	}{
		{"application", "exact", ""},
		{"", "exact", "1.0.0"},
		{"application", "", "1.0.0"},
		{"application", "exact", "invalid"},
		{"application", "exact", "1.0.1"},
		{"application", "exact", "3.0.0"},
		{"other", "exact", "2.0.0"},
	} {
		if id, err := e.SubmitExact(ctx, selection.namespace, selection.id, selection.version, nil); err == nil || id != "" {
			t.Fatalf("accepted invalid selection %+v: id=%q, err=%v", selection, id, err)
		}
	}
	if instances := instancesIn(t, store, ""); len(instances) != 0 {
		t.Fatalf("invalid selection created %d instances", len(instances))
	}

	for _, selection := range []struct {
		version core.SemVer
		output  string
	}{{"1.0.0", "older"}, {"2.0.0", "higher"}} {
		id, err := e.SubmitExact(ctx, "application", "exact", selection.version, nil)
		if err != nil {
			t.Fatal(err)
		}
		driveTicks(t, e, 5)
		inst, err := store.GetInstance(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if inst.DefinitionVersion != selection.version || inst.Status != core.InstanceStatusCompleted {
			t.Fatalf("unexpected instance: %+v", inst)
		}
		if outputs, ok := inst.Variables["a"].(map[string]any); !ok || outputs["selected"] != selection.output {
			t.Fatalf("version %s ran wrong handler: %v", selection.version, inst.Variables)
		}
	}
}
