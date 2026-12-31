package qualification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type Simulation struct {
	behaviors             map[string]Behavior
	mu                    sync.Mutex
	active                map[string]int
	total, peak, parallel int
	undo                  []string
	mismatch              string
}

func (s *Simulation) Call(name string, sc sdk.StepContext, inputs map[string]any, undo bool) (map[string]any, error) {
	b, ok := s.behaviors[name]
	problem := ""
	switch {
	case !ok:
		problem = "missing simulation for " + name
	case !contains(inputs, b.Inputs):
		problem = "adapter input assertion failed for " + name
	}
	s.mu.Lock()
	if problem != "" {
		s.mismatch = problem
		s.mu.Unlock()
		return nil, errors.New(problem)
	}
	if undo {
		s.undo = append(s.undo, strings.TrimPrefix(name, "undo-"))
	}
	s.active[sc.InstanceID]++
	s.total++
	s.peak = max(s.peak, s.total)
	s.parallel = max(s.parallel, s.active[sc.InstanceID])
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.total--
		s.active[sc.InstanceID]--
		s.mu.Unlock()
	}()
	if b.DelayMS > 0 {
		time.Sleep(time.Duration(b.DelayMS) * time.Millisecond)
	}
	if sc.Attempt <= b.FailAttempts {
		return nil, errors.New("simulated adapter error")
	}
	out := make(map[string]any, len(b.Outputs)+len(b.Copy))
	maps.Copy(out, b.Outputs)
	for key, from := range b.Copy {
		out[key] = inputs[from]
	}
	return out, nil
}

func contains(actual, expected map[string]any) bool {
	for key, want := range expected {
		got, exists := actual[key]
		if !exists || !reflect.DeepEqual(want, got) {
			return false
		}
	}
	return true
}

type CaseResult struct {
	Name              string         `json:"name"`
	Passed            bool           `json:"passed"`
	Diagnostic        string         `json:"diagnostic,omitempty"`
	Instances         int            `json:"instances"`
	Statuses          map[string]int `json:"statuses"`
	Events            []Event        `json:"first_instance_events,omitempty"`
	Undo              []string       `json:"undo,omitempty"`
	Reopened          bool           `json:"reopened_at_wait"`
	MaxActiveAdapters int            `json:"max_active_adapters"`
	MaxParallelSteps  int            `json:"max_parallel_steps_per_instance"`
	ElapsedMS         float64        `json:"elapsed_ms"`
	Throughput        float64        `json:"terminal_instances_per_second"`
	P50MS             float64        `json:"p50_ms"`
	P95MS             float64        `json:"p95_ms"`
}

type Compile func(*Simulation) (*sdk.WorkflowDefinition, []sdk.StepHandler, workflowhost.PackageInfo, error)

func RunCase(ctx context.Context, c Case, path, digest string, compile Compile) (r CaseResult) {
	r = CaseResult{Name: c.Name, Instances: c.Instances, Statuses: make(map[string]int)}
	if err := run(ctx, c, path, digest, compile, &r); err != nil {
		r.Diagnostic = err.Error()
	}
	r.Passed = r.Diagnostic == ""
	return r
}

func run(ctx context.Context, c Case, path, digest string, compile Compile, r *CaseResult) error {
	sim := &Simulation{behaviors: c.Adapters, active: make(map[string]int)}
	def, handlers, info, err := compile(sim)
	if err != nil {
		return err
	}
	if info.WorkflowSHA256 != digest {
		return fmt.Errorf("compiled workflow fingerprint differs from generation")
	}
	signals := make(map[string]string)
	for _, step := range def.Steps {
		if step.WaitSignal != nil {
			signals[step.ID] = step.WaitSignal.SignalName
		}
	}
	h, err := workflowhost.Open(path, handlers...)
	if err != nil {
		return err
	}
	defer func() {
		if h != nil {
			_ = h.Close()
		}
	}()
	if err := h.Register(ctx, *def); err != nil {
		return err
	}

	type instance struct {
		id       sdk.InstanceID
		started  time.Time
		done     bool
		signaled map[string]bool
	}
	started := time.Now()
	instances := make([]instance, c.Instances)
	for i := range instances {
		began := time.Now()
		id, err := h.Submit(ctx, def.Namespace, def.ID, def.Version, c.Inputs)
		if err != nil {
			return err
		}
		instances[i] = instance{id: id, started: began, signaled: make(map[string]bool)}
	}

	var latencies []float64
	var assertion error
	for len(latencies) < len(instances) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := h.Tick(ctx); err != nil {
			return err
		}
		progress := false
		for i := range instances {
			in := &instances[i]
			if in.done {
				continue
			}
			state, err := h.Instance(ctx, in.id)
			if err != nil {
				return err
			}
			if terminal(string(state.Status)) {
				progress = true
				in.done = true
				r.Statuses[string(state.Status)]++
				latencies = append(latencies, millis(time.Since(in.started)))
				log, err := h.Events(ctx, in.id)
				if err != nil {
					return err
				}
				events := projectEvents(log)
				if i == 0 {
					r.Events = events[:min(len(events), 64)]
				}
				if err := match(c.Expect, state, events); err != nil && assertion == nil {
					assertion = fmt.Errorf("instance %d: %w", i+1, err)
				}
				continue
			}
			if state.Status != sdk.InstanceStatusWaiting {
				continue
			}
			for _, step := range state.CurrentSteps {
				if step == c.RestartAtWait && !r.Reopened {
					if err := h.Close(); err != nil {
						return err
					}
					h, err = workflowhost.Open(path, handlers...)
					if err != nil {
						return err
					}
					restored, err := h.Instance(ctx, in.id)
					if err != nil {
						return err
					}
					if restored.Status != sdk.InstanceStatusWaiting || !slices.Equal(restored.CurrentSteps, state.CurrentSteps) {
						return errors.New("reopened instance did not preserve its wait state")
					}
					r.Reopened = true
				}
				if payload, ok := c.Signals[step]; ok && !in.signaled[step] {
					if err := h.Signal(ctx, in.id, signals[step], payload); err != nil {
						return err
					}
					in.signaled[step] = true
					progress = true
				}
			}
		}
		if !progress {
			time.Sleep(5 * time.Millisecond)
		}
	}
	r.ElapsedMS = millis(time.Since(started))
	r.Throughput = float64(len(instances)) * 1000 / r.ElapsedMS
	slices.Sort(latencies)
	r.P50MS = percentile(latencies, .50)
	r.P95MS = percentile(latencies, .95)

	sim.mu.Lock()
	defer sim.mu.Unlock()
	r.MaxActiveAdapters, r.MaxParallelSteps = sim.peak, sim.parallel
	r.Undo = slices.Clone(sim.undo)
	switch {
	case sim.mismatch != "":
		return errors.New(sim.mismatch)
	case c.RestartAtWait != "" && !r.Reopened:
		return fmt.Errorf("restart checkpoint %s was not reached", c.RestartAtWait)
	case c.Expect.Undo != nil && !slices.Equal(r.Undo, c.Expect.Undo):
		return fmt.Errorf("undo order %v, expected %v", r.Undo, c.Expect.Undo)
	case r.MaxParallelSteps < c.Expect.MinParallel:
		return fmt.Errorf("max parallel steps %d, expected at least %d", r.MaxParallelSteps, c.Expect.MinParallel)
	}
	return assertion
}

func match(want Expected, state sdk.WorkflowInstance, events []Event) error {
	if string(state.Status) != want.Status {
		return fmt.Errorf("status %s, expected %s", state.Status, want.Status)
	}
	for _, step := range slices.Sorted(maps.Keys(want.Outputs)) {
		got, ok := state.Variables[step].(map[string]any)
		if !ok || !contains(got, want.Outputs[step]) {
			return fmt.Errorf("output assertion failed for step %s", step)
		}
	}
	next := 0
	for _, got := range events {
		if next == len(want.Events) {
			break
		}
		e := want.Events[next]
		if e.Type == got.Type && (e.Step == "" || e.Step == got.Step) &&
			(e.Attempt == 0 || e.Attempt == got.Attempt) && (e.Code == "" || e.Code == got.Code) {
			next++
		}
	}
	if next < len(want.Events) {
		return fmt.Errorf("ordered event assertion %d did not match: %+v", next+1, want.Events[next])
	}
	return nil
}

func projectEvents(log []sdk.ExecutionEvent) []Event {
	events := make([]Event, 0, len(log))
	for _, e := range log {
		var p struct {
			Attempt int `json:"attempt"`
			Error   struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(e.Payload, &p)
		events = append(events, Event{Type: string(e.EventType), Step: e.StepID, Attempt: p.Attempt, Code: p.Error.Code})
	}
	return events
}

func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func percentile(sorted []float64, p float64) float64 {
	return sorted[int(math.Ceil(float64(len(sorted))*p))-1]
}
