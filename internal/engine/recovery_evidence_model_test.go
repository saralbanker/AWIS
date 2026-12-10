package engine

import (
	"fmt"
	"testing"
)

// EDR-013 decision model for ONE eligible undo in an already-open bracket.
// The original worker has stopped. An automatic retry can run the undo only
// after reserving the one durable retry for this incident. "finish" closes
// the remaining tail without invoking the handler. The model abstracts the
// actual storage operations and sheds no light on their atomicity in AWIS.
type undoEvidence struct {
	started, done               bool
	readable, fresh, budgetUsed bool
}

type recoveryAction string

const (
	preserveEvidence recoveryAction = "stop"
	reserveAndUndo   recoveryAction = "reserve then undo"
	reserveAndClose  recoveryAction = "reserve then finish"
)

func (e undoEvidence) action() recoveryAction {
	switch {
	case !e.readable || !e.fresh || e.budgetUsed:
		return preserveEvidence
	case e.started && e.done:
		return reserveAndClose
	case e.started || e.done:
		return preserveEvidence
	default:
		return reserveAndUndo
	}
}

type undoPrefix struct {
	name        string
	start, done bool
	effects     int
}

func TestExecutionModelUndoEvidence(t *testing.T) {
	// Hidden application truth is independent of the engine observation.
	// All prefixes of mark-start -> invoke/effect -> mark-done are included.
	prefixes := []undoPrefix{
		{"untouched", false, false, 0},
		{"marked", true, false, 0},
		{"effect", true, false, 1},
		{"done", true, true, 1},
	}
	for _, p := range prefixes {
		for _, fresh := range []bool{true, false} {
			for _, readable := range []bool{true, false} {
				for _, used := range []bool{false, true} {
					name := fmt.Sprintf("%s/fresh=%t/readable=%t/spent=%t", p.name, fresh, readable, used)
					t.Run(name, func(t *testing.T) {
						checkUndoPrefix(t, p, fresh, readable, used)
					})
				}
			}
		}
	}
}

func checkUndoPrefix(t *testing.T, p undoPrefix, fresh, readable, used bool) {
	t.Helper()
	// Expired rows and read failures can look just like two misses.
	e := undoEvidence{fresh: fresh, readable: readable, budgetUsed: used}
	if fresh && readable {
		e.started, e.done = p.start, p.done
	}
	action := e.action()
	if !fresh || !readable || used || (p.start && !p.done) {
		if action != preserveEvidence {
			t.Fatalf("EC-10/11: %s on uncertain or spent evidence", action)
		}
		return
	}
	if action != reserveAndUndo && action != reserveAndClose {
		t.Fatalf("decidable recovery made no progress: %s", action)
	}
	effects := p.effects
	if action == reserveAndUndo {
		effects++
	}
	if effects != 1 {
		t.Fatalf("EC-11: action=%s would leave %d effects", action, effects)
	}

	// The reservation is durable BEFORE either recovery action.
	// Crash immediately after reservation or after the action:
	// either successor must refuse another automatic attempt.
	e.budgetUsed = true
	if e.action() != preserveEvidence {
		t.Fatal("EC-10: renewed used budget after restart")
	}
}
