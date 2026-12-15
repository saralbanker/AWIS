package engine

import (
	"context"
	"fmt"
	"strconv"

	"github.com/awis/awis/internal/core"
)

func resultCacheKey(iid core.InstanceID, stepID string, attempt int) core.IdempotencyKey {
	return core.IdempotencyKey(string(iid) + "/" + stepID + "/" + strconv.Itoa(attempt))
}

func (e *Engine) cacheUsage(ctx context.Context, key core.IdempotencyKey, usage core.Usage) {
	meta := core.StepResult{Outputs: map[string]any{
		"adapter": usage.Adapter, "model": usage.Model, "tokens_used": usage.TokensUsed,
	}}
	if err := e.storage.CacheResult(ctx, "usage/"+key, meta, idempotencyTTL); err != nil {
		e.log().Warn("completion usage cache write failed", "key", string(key), "error", err.Error())
	}
}

func (e *Engine) cachedUsage(ctx context.Context, step core.Step, key core.IdempotencyKey) *core.Usage {
	if step.Type != core.StepTypeIntelligence {
		return nil
	}
	meta, ok, err := e.storage.GetCachedResult(ctx, "usage/"+key)
	if err != nil {
		e.log().Warn("completion usage cache read failed", "key", string(key), "error", err.Error())
		return nil
	}
	if !ok {
		return nil
	}
	adapter, adapterOK := meta.Outputs["adapter"].(string)
	model, modelOK := meta.Outputs["model"].(string)
	tokens, tokensOK := meta.Outputs["tokens_used"].(float64)
	if !adapterOK || !modelOK || !tokensOK || tokens < 0 || float64(int(tokens)) != tokens {
		e.log().Warn("completion usage cache entry invalid", "key", string(key))
		return nil
	}
	return &core.Usage{Adapter: adapter, Model: model, TokensUsed: int(tokens)}
}

// settleCachedCompletion runs only for the latest, still-unsettled attempt.
// A durable StepCompleted is handled by event catch-up before this path.
func (e *Engine) settleCachedCompletion(ctx context.Context, inst core.WorkflowInstance, step core.Step, started core.ExecutionEvent, attempt int) (bool, error) {
	if attempt < 1 || step.Type == core.StepTypeSignal {
		return false, nil
	}
	key := resultCacheKey(inst.InstanceID, step.ID, attempt)
	out, found, err := e.storage.GetCachedResult(ctx, key)
	if err != nil {
		return false, fmt.Errorf("engine: read recovery result %s: %w", key, err)
	}
	if !found {
		return false, nil
	}
	item := dispatchItem{step: step, sc: core.StepContext{Attempt: attempt}, startedAt: started.EmittedAt}
	if err := e.settleSuccess(ctx, inst, item, dispatchResult{out: out, usage: e.cachedUsage(ctx, step, key)}); err != nil {
		return false, err
	}
	e.log().Info("completion recovered from cache", "instance_id", string(inst.InstanceID),
		"step_id", step.ID, "attempt", attempt)
	return true, nil
}
