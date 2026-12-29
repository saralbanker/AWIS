package workflowhost_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

const approvalIntent = `schema_version: 2
kind: graph
id: review
version: 1.0.0
name: Review request
graph:
  inputs: {reference: string}
  initial: fetch
  steps:
    - {id: fetch, name: Fetch, component: fetch@1.0.0, inputs: {ref: workflow.inputs.reference}}
    - {id: approval, name: Review, component: decision@1.0.0, config: {wait_timeout: 3s}}
    - {id: release, name: Release, component: record@1.0.0, inputs: {value: steps.fetch.outputs.record}}
    - {id: reject, name: Deny, component: record@1.0.0, inputs: {value: steps.approval.outputs.reason}}
    - {id: failed, name: Unavailable, component: record@1.0.0, inputs: {value: workflow.inputs.reference}}
  transitions:
    - {from: fetch, to: approval}
    - {from: fetch, to: failed, on_error: true}
    - {from: approval, to: release, when: {output: approved, equals: true}}
    - {from: approval, to: reject, when: {output: approved, equals: false}}
`

func approvalCatalog() map[string]workflowhost.Binding {
	str := func(key string) map[string]string { return map[string]string{key: "string"} }
	fetch := binding("fetch", "1.0.0", str("ref"), str("record"), func(sc sdk.StepContext) (sdk.StepResult, error) {
		if sc.Attempt == 1 || sc.Inputs["ref"] == "gone" {
			return sdk.StepResult{}, errors.New("temporarily unavailable")
		}
		return sdk.StepResult{Outputs: map[string]any{"record": "found"}}, nil
	})
	fetch.Contract.Effect = "pure"
	fetch.Contract.MaxAttempts = 2
	record := binding("record", "1.0.0", str("value"), str("result"), func(sc sdk.StepContext) (sdk.StepResult, error) {
		return sdk.StepResult{Outputs: map[string]any{"result": sc.Inputs["value"]}}, nil
	})
	record.Contract.Effect = "simulated"
	return map[string]workflowhost.Binding{
		"fetch@1.0.0":    fetch,
		"record@1.0.0":   record,
		"decision@1.0.0": {Contract: workflowhost.Component{ID: "decision", Version: "1.0.0", Kind: "signal", Effect: "none", MaxAttempts: 1, Outputs: map[string]string{"approved": "boolean", "reason": "string"}}},
	}
}

func TestApplicationGraphV2(t *testing.T) {
	def, handlers, info, err := workflowhost.Compile([]byte(approvalIntent), "review-app", approvalCatalog())
	if err != nil {
		t.Fatal(err)
	}
	if def.SchemaVersion != 1 || len(handlers) != 2 || len(info.Components) != 3 || def.Steps[0].Retry == nil ||
		!slices.Equal(def.Steps[0].Retry.RetryableErrors, []string{"handler_error"}) || def.Steps[1].WaitSignal.SignalName != "approval" {
		t.Fatalf("incorrect binding: %+v %+v", def, info)
	}
	h := open(t, ":memory:", handlers)
	ctx := t.Context()
	if err = h.Register(ctx, *def); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ref          string
		approved     bool
		step, result string
	}{
		{"available", true, "release", "found"}, {"denied", false, "reject", "missing permit"}, {"gone", false, "failed", "gone"},
	} {
		t.Run(tc.step, func(t *testing.T) {
			id := submit(t, h, def, map[string]any{"reference": tc.ref})
			if tc.ref != "gone" {
				if err := h.Signal(ctx, id, "approval", map[string]any{"approved": tc.approved, "reason": "missing permit"}); err != nil {
					t.Fatal(err)
				}
			}
			inst := complete(t, h, id)
			if inst.Variables[tc.step].(map[string]any)["result"] != tc.result {
				t.Fatal(inst.Variables)
			}
			if tc.step == "failed" && (inst.Variables["fetch"] != nil || inst.Variables["approval"] != nil) {
				t.Fatal(inst.Variables)
			}
		})
	}
}

func TestApplicationGraphV2Boundary(t *testing.T) {
	for _, tt := range []struct{ from, to string }{
		{"schema_version: 2", "schema_version: 1"},
		{"3s", "10m"},
		{"from: fetch, to: failed, on_error: true", "from: fetch, to: failed, on_error: false"},
		{"value: workflow.inputs.reference", "value: steps.fetch.outputs.record"},
		{"value: steps.fetch.outputs.record", "value: steps.reject.outputs.result"},
		{"from: approval, to: reject", "from: approval, to: failed"},
	} {
		raw := strings.Replace(approvalIntent, tt.from, tt.to, 1)
		if _, _, _, err := workflowhost.Compile([]byte(raw), "review-app", approvalCatalog()); err == nil {
			t.Errorf("accepted substitution %s", tt.to)
		}
	}
	for _, tt := range []struct {
		ref  string
		edit func(*workflowhost.Binding)
	}{
		{"decision", func(b *workflowhost.Binding) { b.Handler = handler{id: "unsolicited"} }},
		{"decision", func(b *workflowhost.Binding) { b.Contract.Inputs = map[string]string{"x": "string"} }},
		{"fetch", func(b *workflowhost.Binding) { b.Contract.Effect = "simulated" }},
		{"fetch", func(b *workflowhost.Binding) { b.Contract.MaxAttempts = 6 }},
		{"fetch", func(b *workflowhost.Binding) { b.Contract.Timeout = "1ns" }},
		{"record", func(b *workflowhost.Binding) { b.Contract.Outputs["result"] = "number" }},
	} {
		catalog := approvalCatalog()
		key := tt.ref + "@1.0.0"
		b := catalog[key]
		tt.edit(&b)
		catalog[key] = b
		if _, _, _, err := workflowhost.Compile([]byte(approvalIntent), "review-app", catalog); err == nil {
			t.Errorf("accepted invalid binding %s", key)
		}
	}
}

func TestStructuredFork(t *testing.T) {
	const raw = `schema_version: 2
kind: graph
id: quotes
version: 1.0.0
name: Combined quotes
graph:
  inputs: {ref: string}
  initial: start
  steps:
    - {id: start, name: Start, component: ask@1.0.0, inputs: {ref: workflow.inputs.ref}}
    - {id: left, name: Left, component: ask@1.0.0, inputs: {ref: steps.start.outputs.quote}}
    - {id: right, name: Right, component: ask@1.0.0, inputs: {ref: steps.start.outputs.quote}}
    - {id: extra, name: Further, component: ask@1.0.0, inputs: {ref: steps.left.outputs.quote}}
    - {id: join, name: Join, component: combine@1.0.0, inputs: {a: steps.extra.outputs.quote, b: steps.right.outputs.quote}}
  transitions:
    - {from: start, to: left}
    - {from: start, to: right}
    - {from: left, to: extra}
    - {from: extra, to: join}
    - {from: right, to: join}
`
	fields := map[string]string{"quote": "string", "ok": "boolean"}
	ask := binding("ask", "1.0.0", map[string]string{"ref": "string"}, fields, func(sc sdk.StepContext) (sdk.StepResult, error) {
		return sdk.StepResult{Outputs: map[string]any{"quote": sc.Inputs["ref"].(string) + "/" + sc.StepID, "ok": true}}, nil
	})
	ask.Contract.Effect = "pure"
	join := binding("combine", "1.0.0", map[string]string{"a": "string", "b": "string"}, map[string]string{"quotes": "string"}, func(sc sdk.StepContext) (sdk.StepResult, error) {
		return sdk.StepResult{Outputs: map[string]any{"quotes": sc.Inputs["a"].(string) + "+" + sc.Inputs["b"].(string)}}, nil
	})
	join.Contract.Effect = "simulated"
	catalog := map[string]workflowhost.Binding{"ask@1.0.0": ask, "combine@1.0.0": join}
	def, handlers := compile(t, []byte(raw), "quotes-app", catalog)
	h := open(t, ":memory:", handlers)
	if err := h.Register(t.Context(), *def); err != nil {
		t.Fatal(err)
	}
	inst := complete(t, h, submit(t, h, def, map[string]any{"ref": "X"}))
	if inst.Variables["join"].(map[string]any)["quotes"] != "X/start/left/extra+X/start/right" {
		t.Fatal(inst.Variables)
	}
	// Moving the convergence up one step is legal. The downstream consumer
	// can still read from either ancestor and must observe the same values.
	shorter := strings.Replace(raw, "from: right, to: join", "from: right, to: extra", 1)
	earlier, ops := compile(t, []byte(shorter), "quotes-app", catalog)
	second := open(t, ":memory:", ops)
	if err := second.Register(t.Context(), *earlier); err != nil {
		t.Fatal(err)
	}
	again := complete(t, second, submit(t, second, earlier, map[string]any{"ref": "X"}))
	if again.Variables["join"].(map[string]any)["quotes"] != "X/start/left/extra+X/start/right" {
		t.Fatal(again.Variables)
	}
	for _, pair := range [][2]string{
		{"schema_version: 2", "schema_version: 1"},
		{"ref: steps.left.outputs.quote", "ref: steps.right.outputs.quote"},
		{"from: extra, to: join", "from: extra, to: left"},
		{"from: right, to: join", "from: right, to: left"},
		{"from: left, to: extra", "from: left, to: left"},
		{"from: start, to: left", "from: start, to: left, when: {output: ok, equals: false}"},
		{"from: start, to: left}\n    - {from: start, to: right}", "from: start, to: left, when: {output: ok, equals: true}}\n    - {from: start, to: right, when: {output: ok, equals: false}}"},
	} {
		change := strings.Replace(raw, pair[0], pair[1], 1)
		if _, _, _, err := workflowhost.Compile([]byte(change), "quotes-app", catalog); err == nil {
			t.Errorf("accepted %s", pair[1])
		}
	}
	ask.Contract.Effect = "simulated"
	catalog["ask@1.0.0"] = ask
	if _, _, _, err := workflowhost.Compile([]byte(raw), "quotes-app", catalog); err == nil {
		t.Error("accepted mutable fork")
	}
}

// An undo has no argument mapping. Its complete input contract has to
// accept exactly what the successful forward step persisted.
func TestUndoContract(t *testing.T) {
	const raw = `schema_version: 2
kind: graph
id: booking
version: 1.0.0
name: Booking
graph:
  inputs: {reference: string}
  initial: hold
  steps:
    - {id: hold, name: Hold, component: record@1.0.0, inputs: {value: workflow.inputs.reference}, config: {undo_component: release@1.0.0}}
    - {id: confirm, name: Confirm, component: fetch@1.0.0, inputs: {ref: steps.hold.outputs.result}}
  transitions:
    - {from: hold, to: confirm}
`
	undo := binding("release", "1.0.0", map[string]string{"result": "string"}, nil, nil)
	undo.Contract.Effect = "simulated"
	undo.Contract.Timeout = "30s"
	catalog := approvalCatalog()
	catalog["release@1.0.0"] = undo
	def, handlers, info, err := workflowhost.Compile([]byte(raw), "booking-app", catalog)
	if err != nil {
		t.Fatal(err)
	}
	if len(handlers) != 3 || len(info.Components) != 3 || def.Compensation == nil || len(def.Compensation.Steps) != 1 || def.Compensation.Steps[0].UndoHandler != "release@1.0.0" || def.Compensation.Steps[0].StepID != "hold" {
		t.Fatalf("incomplete plan %v %+v", def.Compensation, info)
	}
	for _, bad := range []string{"", "release@2.0.0", "record@1.0.0", "fetch@1.0.0"} {
		if _, _, _, err := workflowhost.Compile([]byte(strings.Replace(raw, "release@1.0.0", `"`+bad+`"`, 1)), "booking-app", catalog); err == nil {
			t.Fatalf("accepted undo reference %q", bad)
		}
	}
	for _, edit := range []func(*workflowhost.Component){
		func(c *workflowhost.Component) { c.Inputs = map[string]string{"result": "boolean"} },
		func(c *workflowhost.Component) { c.Inputs = map[string]string{"other": "string"} },
		func(c *workflowhost.Component) { c.Outputs = map[string]string{"result": "string"} },
		func(c *workflowhost.Component) { c.Timeout = "3s" },
		func(c *workflowhost.Component) { c.MaxAttempts = 2 },
		func(c *workflowhost.Component) { c.Effect = "extension" },
	} {
		wrong := undo
		edit(&wrong.Contract)
		catalog["release@1.0.0"] = wrong
		if _, _, _, err := workflowhost.Compile([]byte(raw), "booking-app", catalog); err == nil {
			t.Errorf("accepted undo contract %+v", wrong.Contract)
		}
	}
}
