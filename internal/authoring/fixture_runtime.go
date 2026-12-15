package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/storage"
	"github.com/awis/awis/sdk"
)

const maxTicks = 128

type fixtureRuntime struct {
	b      bundle
	db     *storage.DB
	store  *storage.SQLiteStorage
	rt     *sdk.Runtime
	offset atomic.Int64
}

func newFixtureRuntime(ctx context.Context, b bundle) (*fixtureRuntime, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	run := &fixtureRuntime{b: b}
	const epoch = 1735689600
	cfg := sdk.DeterministicMode()
	cfg.Clock = func() time.Time { return time.Unix(epoch, run.offset.Load()).UTC() }
	cfg.Namespace = namespace
	cfg.WorkerID = namespace
	db, err := storage.Open(":memory:", cfg.Clock)
	if err != nil {
		return nil, err
	}
	run.db = db
	run.store = storage.NewSQLiteStorage(db, cfg.Clock)
	cfg.Storage = run.store
	if err := run.register(cfg); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return run, nil
}

func (r *fixtureRuntime) register(cfg sdk.Config) error {
	rt, err := sdk.NewRuntime(cfg)
	if err != nil {
		return err
	}
	for _, h := range r.b.handlers {
		if err := rt.RegisterHandler(h); err != nil {
			return err
		}
	}
	if err := rt.RegisterWorkflow(r.b.def); err != nil {
		return err
	}
	r.rt = rt
	return nil
}

func (r *fixtureRuntime) execute(ctx context.Context, requestKey string, in fixtureInput) (Evidence, error) {
	id, err := r.rt.Submit(ctx, r.b.def.ID, in.Inputs)
	if err != nil {
		return Evidence{}, err
	}
	waitHandled := make(map[string]bool)
	for range maxTicks {
		if err := ctx.Err(); err != nil {
			return Evidence{}, err
		}
		if err := r.rt.Tick(ctx); err != nil {
			return Evidence{}, err
		}
		status, err := r.rt.Status(ctx, id)
		if err != nil {
			return Evidence{}, err
		}
		switch status.Status {
		case core.InstanceStatusCompleted, core.InstanceStatusFailed:
			return r.evidence(ctx, requestKey, status)
		case core.InstanceStatusWaiting:
			if err := r.handleWait(ctx, status, in, waitHandled); err != nil {
				return Evidence{}, err
			}
		}
	}
	return Evidence{}, problem("fixture_limit", "workflow exceeded the fixture tick limit")
}

func (r *fixtureRuntime) handleWait(ctx context.Context, status core.WorkflowStatus, in fixtureInput, handled map[string]bool) error {
	if len(status.CurrentSteps) != 1 {
		return problem("fixture_limit", "fixture processing requires exactly one waiting step")
	}
	id := status.CurrentSteps[0]
	if handled[id] {
		return nil
	}
	for _, step := range r.b.def.Steps {
		if step.ID != id || step.WaitSignal == nil {
			continue
		}
		handled[id] = true
		if signal, ok := in.Signals[id]; ok {
			return r.rt.Signal(ctx, status.InstanceID, step.WaitSignal.SignalName, signal)
		}
		wait, err := time.ParseDuration(string(step.WaitSignal.Timeout))
		if err != nil {
			return err
		}
		// The store compares RFC3339Nano strings. Move into the next second
		// so a whole-second deadline sorts before the current timestamp.
		r.offset.Add(int64(wait + time.Second))
		return nil
	}
	return problem("fixture_limit", "runtime waited on an unknown fixture step")
}

func (r *fixtureRuntime) evidence(ctx context.Context, key string, status core.WorkflowStatus) (Evidence, error) {
	events, err := r.store.ReadEvents(ctx, status.InstanceID, 0)
	if err != nil {
		return Evidence{}, err
	}
	ev := Evidence{
		RequestKey: key, Profile: fixtureProfile, Workflow: status.DefinitionID, Version: string(status.Version),
		WorkflowSHA256: r.b.info.WorkflowSHA256, InstanceID: status.InstanceID, Status: status.Status,
	}
	for _, event := range events {
		ev.Trace = append(ev.Trace, TraceEvent{Sequence: event.SequenceNum, Type: event.EventType, Step: event.StepID})
	}
	if len(events) == 0 {
		return Evidence{}, fmt.Errorf("fixture terminal status has no execution events")
	}
	terminal := events[len(events)-1]
	var summary struct {
		Outputs map[string]any `json:"outputs"`
		Error   core.StepError `json:"error"`
	}
	if err := json.Unmarshal(terminal.Payload, &summary); err != nil {
		return Evidence{}, err
	}
	switch {
	case status.Status == core.InstanceStatusCompleted && terminal.EventType == core.EventTypeWorkflowCompleted:
		ev.Outputs = summary.Outputs
	case status.Status == core.InstanceStatusFailed && terminal.EventType == core.EventTypeWorkflowFailed:
		ev.ErrorCode = summary.Error.Code
	default:
		return Evidence{}, fmt.Errorf("fixture terminal status disagrees with the execution trace")
	}
	return ev, nil
}
