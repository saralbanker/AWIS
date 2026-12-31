package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/awis/awis/sdk"
)

// makeCompPlan constructs a *sdk.CompensationPlan without importing internal/core
// (since sdk exports CompensationPlan and CompensationRef, not CompensationStep).
func makeCompPlan(stepUndoPairs ...string) *sdk.CompensationPlan {
	type cs struct {
		StepID      string `json:"step_id"`
		UndoHandler string `json:"undo_handler"`
	}
	var steps []cs
	for i := 0; i+1 < len(stepUndoPairs); i += 2 {
		steps = append(steps, cs{StepID: stepUndoPairs[i], UndoHandler: stepUndoPairs[i+1]})
	}
	raw, _ := json.Marshal(map[string]any{"steps": steps})
	var plan sdk.CompensationPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		panic(err)
	}
	return &plan
}

type OpSpan struct {
	InstanceID string `json:"instance_id"`
	StepID     string `json:"step_id"`
	Attempt    int    `json:"attempt"`
	StartNS    int64  `json:"start_ns"`
	EndNS      int64  `json:"end_ns"`
	Err        string `json:"err,omitempty"`
}

type SpanRecorder struct {
	mu      sync.Mutex
	epoch   time.Time
	spans   []OpSpan
	active  int
	peak    int
	byInst  map[string]int
	peakPer int
}

func newSpanRecorder() *SpanRecorder {
	return &SpanRecorder{
		epoch:  time.Now(),
		byInst: make(map[string]int),
	}
}

func (r *SpanRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.epoch = time.Now()
	r.spans = nil
	r.active = 0
	r.peak = 0
	r.byInst = make(map[string]int)
	r.peakPer = 0
}

func (r *SpanRecorder) record(iid, sid string, attempt int, fn func() (map[string]any, error)) (map[string]any, error) {
	t0 := time.Since(r.epoch).Nanoseconds()
	r.mu.Lock()
	r.active++
	if r.active > r.peak {
		r.peak = r.active
	}
	r.byInst[iid]++
	if r.byInst[iid] > r.peakPer {
		r.peakPer = r.byInst[iid]
	}
	r.mu.Unlock()

	out, err := fn()
	t1 := time.Since(r.epoch).Nanoseconds()

	errStr := ""
	if err != nil {
		errStr = err.Error()
	}
	r.mu.Lock()
	r.active--
	r.byInst[iid]--
	r.spans = append(r.spans, OpSpan{
		InstanceID: iid,
		StepID:     sid,
		Attempt:    attempt,
		StartNS:    t0,
		EndNS:      t1,
		Err:        errStr,
	})
	r.mu.Unlock()
	return out, err
}

func (r *SpanRecorder) stats() (peakTotal, peakPerInst, count int, spans []OpSpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := make([]OpSpan, len(r.spans))
	copy(cp, r.spans)
	return r.peak, r.peakPer, len(r.spans), cp
}

type fnHandler struct {
	id string
	fn func(sc sdk.StepContext) (sdk.StepResult, error)
}

func (h *fnHandler) ID() string                                        { return h.id }
func (h *fnHandler) Execute(sc sdk.StepContext) (sdk.StepResult, error) { return h.fn(sc) }

func makeRecordedHandler(id string, rec *SpanRecorder, delay time.Duration, fn func(sc sdk.StepContext) (map[string]any, error)) sdk.StepHandler {
	return &fnHandler{
		id: id,
		fn: func(sc sdk.StepContext) (sdk.StepResult, error) {
			out, err := rec.record(sc.InstanceID, sc.StepID, sc.Attempt, func() (map[string]any, error) {
				if delay > 0 {
					time.Sleep(delay)
				}
				if fn != nil {
					return fn(sc)
				}
				return map[string]any{"ok": true, "step": sc.StepID}, nil
			})
			if err != nil {
				return sdk.StepResult{}, err
			}
			return sdk.StepResult{Outputs: out}, nil
		},
	}
}

func buildSequentialDef(id, version string, length int, handlerID string) sdk.WorkflowDefinition {
	steps := make([]sdk.Step, length)
	trans := make([]sdk.Transition, 0, max(0, length-1))
	for i := 0; i < length; i++ {
		sid := stepID(i + 1)
		steps[i] = sdk.Step{
			ID:      sid,
			Name:    sid,
			Type:    sdk.StepTypeNative,
			Handler: sdk.HandlerRef(handlerID),
		}
		if i > 0 {
			trans = append(trans, sdk.Transition{From: stepID(i), To: sid})
		}
	}
	return sdk.WorkflowDefinition{
		SchemaVersion: 1,
		ID:            id,
		Version:       sdk.SemVer(version),
		Namespace:     "stage3",
		Name:          id,
		Triggers:      []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
		Steps:         steps,
		Transitions:   trans,
		InitialStep:   stepID(1),
		FinalSteps:    []string{stepID(length)},
		Metadata:      map[string]any{},
	}
}

func buildParallelForkDef(id, version string, width, armDepth int, handlerID string) sdk.WorkflowDefinition {
	// start -> arm_i_j -> ... -> join
	steps := []sdk.Step{
		{ID: "start", Name: "start", Type: sdk.StepTypeNative, Handler: sdk.HandlerRef(handlerID)},
	}
	var trans []sdk.Transition
	for w := 1; w <= width; w++ {
		prev := "start"
		for d := 1; d <= armDepth; d++ {
			sid := fmt.Sprintf("a%02d_%02d", w, d)
			steps = append(steps, sdk.Step{
				ID:      sid,
				Name:    sid,
				Type:    sdk.StepTypeNative,
				Handler: sdk.HandlerRef(handlerID),
			})
			trans = append(trans, sdk.Transition{From: prev, To: sid})
			prev = sid
		}
		trans = append(trans, sdk.Transition{From: prev, To: "join"})
	}
	steps = append(steps, sdk.Step{ID: "join", Name: "join", Type: sdk.StepTypeNative, Handler: sdk.HandlerRef(handlerID)})
	return sdk.WorkflowDefinition{
		SchemaVersion: 1,
		ID:            id,
		Version:       sdk.SemVer(version),
		Namespace:     "stage3",
		Name:          id,
		Triggers:      []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
		Steps:         steps,
		Transitions:   trans,
		InitialStep:   "start",
		FinalSteps:    []string{"join"},
		Metadata:      map[string]any{},
	}
}

func buildSignalWorkflowDef(id, version, signalName, timeout, timeoutAction, handlerID string) sdk.WorkflowDefinition {
	return sdk.WorkflowDefinition{
		SchemaVersion: 1,
		ID:            id,
		Version:       sdk.SemVer(version),
		Namespace:     "stage3",
		Name:          id,
		Triggers:      []sdk.Trigger{{Type: sdk.TriggerTypeManual, Config: map[string]any{}}},
		Steps: []sdk.Step{
			{ID: "before", Name: "before", Type: sdk.StepTypeNative, Handler: sdk.HandlerRef(handlerID)},
			{
				ID:   "wait",
				Name: "wait",
				Type: sdk.StepTypeSignal,
				WaitSignal: &sdk.WaitConfig{
					SignalName:    signalName,
					Timeout:       sdk.Duration(timeout),
					TimeoutAction: timeoutAction,
				},
			},
			{ID: "after", Name: "after", Type: sdk.StepTypeNative, Handler: sdk.HandlerRef(handlerID)},
		},
		Transitions: []sdk.Transition{
			{From: "before", To: "wait"},
			{From: "wait", To: "after"},
		},
		InitialStep: "before",
		FinalSteps:  []string{"after"},
		Metadata:    map[string]any{},
	}
}
