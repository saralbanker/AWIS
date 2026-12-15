package engine

import (
	"fmt"
	"maps"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/awis/awis/internal/core"
)

// D2-7: fixed seed makes the selection and its failure labels reproducible. The
// fixture has a single gather with b1 and b2, avoiding the documented adjacent
// gather and signal RC-1 ambiguities. Conditions exercise pre-gather sibling
// output/status and already settled root output, with both routing outcomes.
func TestFailureRouteSeededMatrix(t *testing.T) {
	const seed int64 = 120207
	cases := []struct {
		name, condition string
		routes          bool
	}{
		{"root_true", "steps.root.outputs.flag == 'no'", true},
		{"root_false", "steps.root.outputs.flag == 'yes'", false},
		{"sibling_output", "steps.b2.outputs.flag == 'yes'", false},
		{"sibling_status", "steps.b2.status == 'running'", false},
	}
	rng := rand.New(rand.NewSource(seed))
	rng.Shuffle(len(cases), func(i, j int) { cases[i], cases[j] = cases[j], cases[i] })
	for _, tc := range cases {
		width := 2 + rng.Intn(2)
		t.Run(fmt.Sprintf("seed_%d/%s/width_%d", seed, tc.name, width), func(t *testing.T) {
			def := c6R3H1Def()
			def.Transitions[len(def.Transitions)-1].Condition = core.Condition(tc.condition)
			if width == 3 {
				def.Steps = append(def.Steps, nativeStep("b3", "la_b3"))
				def.Transitions = append(def.Transitions, core.Transition{From: "root", To: "b3"})
				def.FinalSteps = append(def.FinalSteps, "b3")
				def.Compensation.Steps = append(def.Compensation.Steps, core.CompensationStep{StepID: "b3", UndoHandler: "undo-b3"})
			}
			run := func(ft *laFault, restart bool) c5Outcome {
				var undo c5Undo
				out := c5Run(t, def, width, ft, restart,
					&stepHandler{id: "la_root", outputs: map[string]any{"flag": "no"}},
					&stepHandler{id: "la_b1", err: errLAHandler},
					&stepHandler{id: "la_b2", outputs: map[string]any{"flag": "yes"}},
					&stepHandler{id: "la_b3", outputs: map[string]any{"flag": "yes"}},
					&stepHandler{id: "la_oe"},
					undo.handler("undo-root"), undo.handler("undo-b1"), undo.handler("undo-b2"), undo.handler("undo-b3"))
				out.undos = undo.calls()
				return out
			}
			base := run(nil, false)
			if base.errs != 0 {
				t.Fatalf("clean run returned %d errors", base.errs)
			}
			wantStatus, wantUndo := core.InstanceStatusCompensated, "undo-root"
			if tc.routes {
				wantStatus, wantUndo = core.InstanceStatusCompleted, ""
			}
			if base.status != wantStatus || base.undos != wantUndo {
				t.Fatalf("clean outcome status=%s undo=%q; want %s %q", base.status, base.undos, wantStatus, wantUndo)
			}
			checkRouteAttribution(t, base.evs, tc.routes)
			wantTargetCalls := int32(0)
			if tc.routes {
				wantTargetCalls = 1
			}
			if base.calls["la_oe"] != wantTargetCalls {
				t.Fatalf("clean on_error target calls=%d, want %d", base.calls["la_oe"], wantTargetCalls)
			}
			for _, site := range routeMatrixFaults(tc.routes) {
				for _, restart := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/restart_%t", site.name, restart), func(t *testing.T) {
						got := run(&site.fault, restart)
						// c5Run requires a fired and surfaced fault; prove it occurred after
						// the terminal failure became durable as well.
						if !c5HasEventType(got.atTrip, core.EventTypeStepFailed, "b1") {
							t.Fatal("fault fired before durable StepFailed(b1)")
						}
						checkRouteAttribution(t, got.evs, tc.routes)
						if got.status != base.status || got.undos != base.undos || !reflect.DeepEqual(got.pairs, base.pairs) || !reflect.DeepEqual(got.calls, base.calls) {
							t.Errorf("route divergence:\n clean status=%s undo=%q calls=%v events=%v\n fault status=%s undo=%q calls=%v events=%v", base.status, base.undos, base.calls, base.pairs, got.status, got.undos, got.calls, got.pairs)
						}
					})
				}
			}
		})
	}
}

type routeMatrixFault struct {
	name  string
	fault laFault
}

func routeMatrixFaults(routed bool) []routeMatrixFault {
	faults := []routeMatrixFault{
		{"step_failed_ack", laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeStepFailed, stepID: "b1", model: laModelAckLost}},
	}
	decisions := map[core.EventType]core.InstanceStatus{
		core.EventTypeWorkflowFailed:       core.InstanceStatusFailed,
		core.EventTypeWorkflowCompensating: core.InstanceStatusCompensating,
		core.EventTypeWorkflowCompensated:  core.InstanceStatusCompensated,
	}
	if routed {
		decisions = map[core.EventType]core.InstanceStatus{core.EventTypeWorkflowCompleted: core.InstanceStatusCompleted}
	}
	for _, event := range slices.Sorted(maps.Keys(decisions)) {
		for _, model := range []laFaultModel{laModelFailBeforeWrite, laModelAckLost} {
			faults = append(faults,
				routeMatrixFault{fmt.Sprintf("%s_append_%d", event, model), laFault{op: laOpAppendEvent, nth: 1, eventType: event, model: model}},
				routeMatrixFault{fmt.Sprintf("%s_projection_%d", event, model), laFault{op: laOpUpsertInstance, nth: 1, status: decisions[event], model: model}},
			)
		}
	}
	return faults
}

func checkRouteAttribution(t *testing.T, evs []core.ExecutionEvent, routes bool) {
	t.Helper()
	failures, workflows := 0, 0
	for _, ev := range evs {
		switch ev.EventType {
		case core.EventTypeStepFailed:
			if ev.StepID != "b1" {
				continue
			}
			var p stepFailedPayload
			decodePayload(t, ev, &p)
			if p.StepID != "b1" || p.Retrying || p.Error.Code != "handler_error" {
				t.Errorf("wrong original failure: %+v", p)
			}
			failures++
		case core.EventTypeWorkflowFailed:
			var p workflowFailedPayload
			decodePayload(t, ev, &p)
			if p.StepID != "b1" || p.Error.Code != "handler_error" {
				t.Errorf("wrong workflow failure attribution: %+v", p)
			}
			workflows++
		}
	}
	wantWorkflows := 1
	if routes {
		wantWorkflows = 0
	}
	if failures != 1 || workflows != wantWorkflows {
		t.Errorf("failure counts step=%d workflow=%d; want 1 and %d", failures, workflows, wantWorkflows)
	}
}
