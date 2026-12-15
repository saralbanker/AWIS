package engine

import (
	"reflect"
	"slices"
	"testing"

	"github.com/awis/awis/internal/core"
)

// Ordered commits in a successful one-step run. Stopping after one boundary
// is stopping before the next. The receipt belongs to the test application.
type executionCut int

const (
	afterSubmit executionCut = iota
	afterClaim
	afterStartEvent
	afterStartProjection
	afterEffect
	afterCache
	afterResultEvent
	afterResultProjection
	afterTerminalEvent
	afterTerminalProjection
)

var cutNames = [...]string{
	"submit", "claim", "start-event", "start-projection", "effect",
	"cache", "result-event", "result-projection", "terminal-event", "terminal-projection",
}

type executionPrefix struct {
	events                []pair
	status                core.InstanceStatus
	active                bool
	projectedResult       bool
	claim, receipt, cache bool
}

// This is a reference trace, independent of the production fold, scheduler
// and RC-1 helpers. See docs/08-engine-hardening/execution-correctness.md.
func prefixAt(cut executionCut) executionPrefix {
	p := executionPrefix{
		events:          []pair{{core.EventTypeWorkflowStarted, ""}},
		status:          core.InstanceStatusRunning,
		claim:           cut >= afterClaim && cut < afterTerminalProjection,
		active:          cut >= afterStartProjection && cut < afterResultProjection,
		projectedResult: cut >= afterResultProjection,
		receipt:         cut >= afterEffect,
		cache:           cut >= afterCache,
	}
	if cut >= afterStartEvent {
		p.events = append(p.events, pair{core.EventTypeStepStarted, "a"})
	}
	if cut >= afterResultEvent {
		p.events = append(p.events, pair{core.EventTypeStepCompleted, "a"})
	}
	if cut >= afterTerminalEvent {
		p.events = append(p.events, pair{core.EventTypeWorkflowCompleted, ""})
	}
	if cut == afterTerminalProjection {
		p.status = core.InstanceStatusCompleted
	}
	return p
}

// RC-1 with the approved EDR-014 Phase 1 amendment. Assumptions: one
// non-signal step, one attempt, eventual ticks, expired orphan lease, no
// cancellation or compensation. The engine cannot consult the receipt.
func (p executionPrefix) outcome(cacheFresh bool) (core.InstanceStatus, []pair, int) {
	started := slices.Contains(p.events, pair{core.EventTypeStepStarted, "a"})
	done := slices.Contains(p.events, pair{core.EventTypeStepCompleted, "a"})
	if !started || done || (p.cache && cacheFresh) {
		return core.InstanceStatusCompleted, prefixAt(afterTerminalProjection).events, 1
	}
	effects := 0
	if p.receipt {
		effects = 1
	}
	return core.InstanceStatusFailed, []pair{
		{core.EventTypeWorkflowStarted, ""}, {core.EventTypeStepStarted, "a"},
		{core.EventTypeStepFailed, "a"}, {core.EventTypeWorkflowFailed, ""},
	}, effects
}

// The two histories are indistinguishable to AWIS. Any decision based
// solely on AWIS's observation is identical in both worlds.
func TestExecutionModelEffectAmbiguity(t *testing.T) {
	before := prefixAt(afterStartProjection)
	after := prefixAt(afterEffect)
	beforeStatus, beforeEvents, beforeEffects := before.outcome(true)
	afterStatus, afterEvents, afterEffects := after.outcome(true)
	// Mask the external observer, which is inaccessible to recovery.
	after.receipt = false
	if !reflect.DeepEqual(before, after) {
		t.Fatal("the local evidence distinguishes the two histories")
	}
	if beforeEffects != 0 || afterEffects != 1 || beforeStatus != afterStatus || !slices.Equal(beforeEvents, afterEvents) {
		t.Fatalf("EC-12: expected identical local outcomes with zero vs one application effects")
	}
}
