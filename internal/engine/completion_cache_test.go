package engine

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/awis/awis/internal/core"
)

type countedUsageRunner struct{ calls atomic.Int32 }

func (r *countedUsageRunner) Run(ctx context.Context, sc core.StepContext, step core.Step) (core.StepResult, *core.StepError) {
	result, _, err := r.RunWithUsage(ctx, sc, step)
	return result, err
}

func (r *countedUsageRunner) RunWithUsage(_ context.Context, _ core.StepContext, _ core.Step) (core.StepResult, *core.Usage, *core.StepError) {
	r.calls.Add(1)
	return core.StepResult{Outputs: map[string]any{"value": "ready"}},
		&core.Usage{Adapter: "local-test", Model: "test-model", TokensUsed: 37}, nil
}

func TestLA_CachedIntelligenceCompletionPreservesUsage(t *testing.T) {
	for _, mode := range []string{"usage", "missing_usage", "expired", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			def := laDefSingle()
			def.Steps[0] = intelStep("a", "draft", true, "")
			store, fault := laSetup(t, def)
			clk := newFakeClock(engineStart, 10*time.Millisecond)
			ids := laIDs()
			runner := &countedUsageRunner{}
			runners := map[core.StepType]Runner{core.StepTypeIntelligence: runner}
			cfg := Config{Clock: clk.now, NewID: ids}
			first := New(fault, runners, cfg, discardLogger())
			id := laSubmit(t, first, def.ID)
			fault.arm(laFault{op: laOpAppendEvent, nth: 1, eventType: core.EventTypeStepCompleted, stepID: "a"})
			laWantInjected(t, laTickUntilTripped(t, first, fault))
			ctx := t.Context()
			expire := func(key core.IdempotencyKey) {
				t.Helper()
				if err := store.CacheResult(ctx, key, core.StepResult{}, -time.Hour); err != nil {
					t.Fatal(err)
				}
			}
			key := resultCacheKey(id, "a", 1)
			switch mode {
			case "missing_usage":
				expire("usage/" + key)
			case "expired":
				expire(key)
			case "cancel":
				if err := first.Cancel(ctx, id, "test cancellation", false); err != nil {
					t.Fatal(err)
				}
			}
			restarted := New(fault, runners, cfg, discardLogger())
			laTickUntil(t, restarted, store, id, 5, laIsTerminal)
			events := laEvents(t, store, id)
			if runner.calls.Load() != 1 {
				t.Fatalf("runner calls=%d", runner.calls.Load())
			}
			if mode == "expired" {
				laCheck(t, store, id, mode, core.InstanceStatusFailed, laExpect{"a", "StepFailed(code=worker_crash"})
				return
			}
			wantStatus := core.InstanceStatusCompleted
			if mode == "cancel" {
				wantStatus = core.InstanceStatusCancelled
			}
			laCheck(t, store, id, mode, wantStatus, laExpect{"a", "StepCompleted"})
			if laCount(events, core.EventTypeStepCompleted) != 1 {
				t.Fatalf("completion count: %v", events)
			}
			var p map[string]any
			decodePayload(t, findEvent(t, events, core.EventTypeStepCompleted, "a"), &p)
			if mode == "missing_usage" {
				for _, key := range []string{"adapter", "model", "tokens_used"} {
					if _, set := p[key]; set {
						t.Fatalf("%q must be absent for missing usage: %v", key, p)
					}
				}
			} else if p["tokens_used"] != float64(37) || p["model"] != "test-model" || p["adapter"] != "local-test" {
				t.Fatalf("recovered usage payload=%v", p)
			}
		})
	}
}
