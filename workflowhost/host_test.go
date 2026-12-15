package workflowhost_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type handler struct {
	id  string
	run func(sdk.StepContext) (sdk.StepResult, error)
}

func (h handler) ID() string { return h.id }
func (h handler) Execute(ctx sdk.StepContext) (sdk.StepResult, error) {
	return h.run(ctx)
}

func binding(id, version string, inputs, outputs map[string]string, fn func(sdk.StepContext) (sdk.StepResult, error)) workflowhost.Binding {
	h := handler{id: id + "@" + version, run: fn}
	return workflowhost.Binding{
		Contract: workflowhost.Component{
			ID: id, Version: version, Kind: "native", Handler: h.ID(),
			Inputs: inputs, Outputs: outputs, Timeout: "2s", MaxAttempts: 1,
		},
		Handler: h,
	}
}

func TestQualificationInvoiceIntake(t *testing.T) {
	invoice := map[string]string{"reference": "string"}
	catalog := map[string]workflowhost.Binding{
		"inspect-invoice@1.0.0": binding("inspect-invoice", "1.0.0", invoice,
			map[string]string{"reference": "string", "verified": "boolean"},
			func(sc sdk.StepContext) (sdk.StepResult, error) {
				ref := strings.TrimSpace(sc.Inputs["reference"].(string))
				return sdk.StepResult{Outputs: map[string]any{"reference": ref, "verified": strings.HasPrefix(ref, "INV-")}}, nil
			}),
	}
	disposition := map[string]string{"result": "string"}
	for _, outcome := range []string{"book", "hold"} {
		id := outcome + "-invoice"
		catalog[id+"@1.0.0"] = binding(id, "1.0.0", invoice, disposition, func(sc sdk.StepContext) (sdk.StepResult, error) {
			return sdk.StepResult{Outputs: map[string]any{"result": outcome + ":" + sc.Inputs["reference"].(string)}}, nil
		})
	}
	raw := read(t, "testdata/invoice.intent.yaml")
	def, handlers := compile(t, raw, "accounts", catalog)
	h := open(t, ":memory:", handlers)
	ctx := t.Context()
	if err := h.Register(ctx, *def); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Submit(ctx, "publishing", def.ID, def.Version, nil); err == nil {
		t.Fatal("foreign namespace accepted")
	}
	for _, tc := range []struct{ input, target, result string }{
		{" INV-41 ", "book", "book:INV-41"},
		{" DRAFT-7 ", "hold", "hold:DRAFT-7"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			id := submit(t, h, def, map[string]any{"reference": tc.input})
			inst := complete(t, h, id)
			if len(inst.Variables) != 3 || !reflect.DeepEqual(inst.Variables[tc.target], map[string]any{"result": tc.result}) {
				t.Fatalf("unexpected routing outputs: %v", inst.Variables)
			}
		})
	}
}

func TestQualificationArtifactPublication(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact.txt")
	body := map[string]string{"body": "string"}
	catalog := map[string]workflowhost.Binding{
		"normalize@1.0.0": binding("normalize", "1.0.0", body, body, func(sc sdk.StepContext) (sdk.StepResult, error) {
			return sdk.StepResult{Outputs: map[string]any{"body": strings.TrimSpace(sc.Inputs["body"].(string))}}, nil
		}),
	}
	for _, version := range []string{"1.0.0", "2.0.0"} {
		catalog["publish@"+version] = binding("publish", version, body, nil, func(sc sdk.StepContext) (sdk.StepResult, error) {
			return sdk.StepResult{}, os.WriteFile(path, []byte(version+": "+sc.Inputs["body"].(string)+"\n"), 0600)
		})
	}
	raw := read(t, "testdata/artifact.intent.yaml")
	oldDef, oldHandlers := compile(t, raw, "publishing", catalog)
	newIntent := strings.ReplaceAll(string(raw), "version: 1.0.0", "version: 2.0.0")
	newIntent = strings.ReplaceAll(newIntent, "publish@1.0.0", "publish@2.0.0")
	newDef, newHandlers := compile(t, []byte(newIntent), "publishing", catalog)
	handlers := append(slices.Clone(oldHandlers), catalog["publish@2.0.0"].Handler)
	if len(newHandlers) != 2 {
		t.Fatalf("want two bindings, got %d", len(newHandlers))
	}
	database := filepath.Join(dir, "awis.db")
	ctx := t.Context()
	h, err := workflowhost.Open(database, handlers...)
	if err != nil {
		t.Fatal(err)
	}
	for _, def := range []*sdk.WorkflowDefinition{oldDef, newDef} {
		if err := h.Register(ctx, *def); err != nil {
			_ = h.Close()
			t.Fatal(err)
		}
	}
	id := submit(t, h, oldDef, map[string]any{"body": " draft "})
	if err := h.Tick(ctx); err != nil {
		_ = h.Close()
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}

	h = open(t, database, handlers)
	inst := complete(t, h, id)
	if inst.DefinitionVersion != "1.0.0" || string(read(t, path)) != "1.0.0: draft\n" {
		t.Fatalf("old workflow selected after reopen: %+v", inst)
	}
	evs, err := h.Events(ctx, id)
	if err != nil || len(evs) != 6 {
		t.Fatalf("want six events across reopen, got %d: %v", len(evs), err)
	}
	complete(t, h, submit(t, h, newDef, map[string]any{"body": " final "}))
	if got := string(read(t, path)); got != "2.0.0: final\n" {
		t.Fatalf("artifact after version two: %q", got)
	}
}

func compile(t *testing.T, raw []byte, ns string, catalog map[string]workflowhost.Binding) (*sdk.WorkflowDefinition, []sdk.StepHandler) {
	t.Helper()
	def, handlers, info, err := workflowhost.Compile(raw, ns, catalog)
	if err != nil {
		t.Fatal(err)
	}
	again, _, repeated, err := workflowhost.Compile(raw, ns, catalog)
	if err != nil || info.WorkflowSHA256 == "" || !reflect.DeepEqual(info, repeated) || !reflect.DeepEqual(def, again) {
		t.Fatalf("compilation not repeatable: %v", err)
	}
	if _, _, _, err := workflowhost.Compile(raw, ns, nil); err == nil {
		t.Fatal("compiled a missing binding")
	}
	return def, handlers
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func open(t *testing.T, path string, handlers []sdk.StepHandler) *workflowhost.Host {
	t.Helper()
	h, err := workflowhost.Open(path, handlers...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return h
}

func submit(t *testing.T, h *workflowhost.Host, def *sdk.WorkflowDefinition, input map[string]any) sdk.InstanceID {
	t.Helper()
	id, err := h.Submit(t.Context(), def.Namespace, def.ID, def.Version, input)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func complete(t *testing.T, h *workflowhost.Host, id sdk.InstanceID) sdk.WorkflowInstance {
	t.Helper()
	ctx := t.Context()
	for range 5 {
		if err := h.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		inst, err := h.Instance(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if inst.Status == sdk.InstanceStatusCompleted {
			return inst
		}
	}
	t.Fatalf("instance %s did not complete", id)
	return sdk.WorkflowInstance{}
}
