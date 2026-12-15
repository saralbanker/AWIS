package engine

import (
	"testing"

	"github.com/awis/awis/internal/core"
)

func TestLA_FailureRouteReplaysBeforeSiblingBatch(t *testing.T) {
	for _, tc := range []struct {
		name, condition string
	}{
		{"outputs", "steps.b2.outputs.flag == 'yes'"},
		{"status", "steps.b2.status == 'running'"},
		{"true", "steps.root.outputs.flag == 'no'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			def := c6R3H1Def()
			def.Transitions[len(def.Transitions)-1].Condition = core.Condition(tc.condition)
			for _, restart := range []bool{false, true} {
				run := func(fault *laFault) c5Outcome {
					t.Helper()
					var undo c5Undo
					out := c5Run(t, def, 2, fault, restart,
						&stepHandler{id: "la_root", outputs: map[string]any{"flag": "no"}},
						&stepHandler{id: "la_b1", err: errLAHandler},
						&stepHandler{id: "la_b2", outputs: map[string]any{"flag": "yes"}},
						&stepHandler{id: "la_oe"},
						undo.handler("undo-root"), undo.handler("undo-b1"), undo.handler("undo-b2"))
					out.undos = undo.calls()
					return out
				}
				clean := run(nil)
				lost := run(&laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeStepFailed, stepID: "b1", model: laModelAckLost})
				label := laLabel(tc.name, restart)
				laDiffPairs(t, label, clean.pairs, lost.pairs)
				c5DiffCalls(t, label, clean.calls, lost.calls)
				if clean.status != lost.status || clean.undos != lost.undos {
					t.Fatalf("%s: status=%s undos=%s, want %s %s", label, lost.status, lost.undos, clean.status, clean.undos)
				}
			}
		})
	}
}
