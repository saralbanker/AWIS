package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/awis/awis/internal/managedhost"
	"github.com/awis/awis/internal/managedinvoicefixture"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type admissionEntry struct {
	input  InputV1
	done   chan struct{}
	result RunResult
	err    error
}

type session struct {
	host     *workflowhost.Host
	mu       sync.Mutex
	admitted map[string]*admissionEntry
}

// NewSession creates an in-memory AWIS-hosted session for v1.0.0 with key-based
// duplicate admission.
func NewSession(stores *Stores) (Session, error) {
	if stores == nil {
		return nil, errors.New("stores is required")
	}
	g := &storeGuard{s: stores}
	def, handlers, err := compileV1(g)
	if err != nil {
		return nil, fmt.Errorf("compile v1 workflow: %w", err)
	}
	h, err := workflowhost.Open(":memory:", handlers...)
	if err != nil {
		return nil, fmt.Errorf("open in-memory workflowhost: %w", err)
	}
	if err := h.Register(context.Background(), *def); err != nil {
		_ = h.Close()
		return nil, fmt.Errorf("register v1 workflow: %w", err)
	}
	return &session{
		host:     h,
		admitted: make(map[string]*admissionEntry),
	}, nil
}

func (s *session) SubmitV1(ctx context.Context, key string, in InputV1) (RunResult, error) {
	if strings.TrimSpace(key) == "" {
		return RunResult{}, errors.New("admission key is required")
	}
	s.mu.Lock()
	if entry, exists := s.admitted[key]; exists {
		if entry.input != in {
			s.mu.Unlock()
			return RunResult{}, fmt.Errorf("admission key %q already used with different input", key)
		}
		s.mu.Unlock()
		select {
		case <-entry.done:
			return entry.result, entry.err
		case <-ctx.Done():
			return RunResult{}, ctx.Err()
		}
	}
	entry := &admissionEntry{
		input: in,
		done:  make(chan struct{}),
	}
	s.admitted[key] = entry
	s.mu.Unlock()

	defer close(entry.done)

	id, err := s.host.Submit(ctx, WorkflowNamespace, WorkflowID, sdk.SemVer(VersionV1), inputMapV1(in))
	if err != nil {
		entry.err = fmt.Errorf("submit v1: %w", err)
		return RunResult{}, entry.err
	}
	res, err := runUntilDone(ctx, s.host, string(id))
	entry.result = res
	entry.err = err
	return res, err
}

func (s *session) Close() error {
	return s.host.Close()
}

type persistentHost struct {
	host *managedhost.Host
}

type workflowOperations interface {
	Tick(context.Context) error
	Instance(context.Context, sdk.InstanceID) (sdk.WorkflowInstance, error)
	Events(context.Context, sdk.InstanceID) ([]sdk.ExecutionEvent, error)
}

// OpenPersistent verifies and opens the simulated invoice profile.
func OpenPersistent(dbPath string, stores *Stores) (PersistentHost, error) {
	return openPersistent(context.Background(), dbPath, stores, false)
}

func openPersistent(ctx context.Context, dbPath string, stores *Stores, conflict bool) (*persistentHost, error) {
	if stores == nil {
		return nil, errors.New("stores is required")
	}
	g := &storeGuard{s: stores}
	v1, h1, err := compileV1(g)
	if err != nil {
		return nil, err
	}
	v2, h2, err := compileV2(g)
	if err != nil {
		return nil, err
	}
	if conflict {
		v1.Name += " (conflicting)"
	}
	h, err := managedinvoicefixture.Open(ctx, dbPath, "handwritten", []managedinvoicefixture.Binding{
		{Definition: v1, Handlers: h1},
		{Definition: v2, Handlers: h2},
	}, true)
	if err != nil {
		return nil, err
	}
	return &persistentHost{host: h}, nil
}

func (p *persistentHost) StartV1(ctx context.Context, in InputV1) (string, error) {
	return p.StartVersion(ctx, VersionV1, inputMapV1(in))
}

func (p *persistentHost) StartV2(ctx context.Context, in InputV2) (string, error) {
	return p.StartVersion(ctx, VersionV2, inputMapV2(in))
}

func (p *persistentHost) StartVersion(ctx context.Context, version string, inputs map[string]any) (string, error) {
	id, err := p.host.Submit(ctx, WorkflowNamespace, WorkflowID, sdk.SemVer(version), inputs)
	if err != nil {
		return "", err
	}
	return string(id), nil
}

func (p *persistentHost) RunUntilDone(ctx context.Context, instanceID string) (RunResult, error) {
	return runUntilDone(ctx, p.host, instanceID)
}

func (p *persistentHost) Inspect(ctx context.Context, instanceID string) (InstanceInspection, error) {
	return inspectInstance(ctx, p.host, instanceID)
}

func (p *persistentHost) Close() error {
	return p.host.Close()
}

// RegisterConflictCheck asks guarded startup to verify a conflicting v1.
func RegisterConflictCheck(dbPath string) error {
	h, err := openPersistent(context.Background(), dbPath, NewStores(), true)
	if err != nil {
		return err
	}
	return h.Close()
}

func isTerminalStatus(st sdk.InstanceStatus) bool {
	switch st {
	case sdk.InstanceStatusCompleted,
		sdk.InstanceStatusFailed,
		sdk.InstanceStatusCancelled,
		sdk.InstanceStatusCompensated,
		"compensation_failed":
		return true
	default:
		return false
	}
}

func runUntilDone(ctx context.Context, h workflowOperations, instanceID string) (RunResult, error) {
	id := sdk.InstanceID(instanceID)
	const maxTicks = 64
	for range maxTicks {
		if err := ctx.Err(); err != nil {
			return RunResult{}, err
		}
		if err := h.Tick(ctx); err != nil {
			return RunResult{}, fmt.Errorf("tick: %w", err)
		}
		inst, err := h.Instance(ctx, id)
		if err != nil {
			return RunResult{}, fmt.Errorf("instance %q: %w", instanceID, err)
		}
		if isTerminalStatus(inst.Status) {
			evs, err := h.Events(ctx, id)
			if err != nil {
				return RunResult{}, fmt.Errorf("events %q: %w", instanceID, err)
			}
			return buildRunResult(inst, evs), nil
		}
	}
	return RunResult{}, fmt.Errorf("instance %q did not reach terminal state within %d ticks", instanceID, maxTicks)
}

func inspectInstance(ctx context.Context, h workflowOperations, instanceID string) (InstanceInspection, error) {
	id := sdk.InstanceID(instanceID)
	inst, err := h.Instance(ctx, id)
	if err != nil {
		return InstanceInspection{}, fmt.Errorf("instance %q: %w", instanceID, err)
	}
	evs, err := h.Events(ctx, id)
	if err != nil {
		return InstanceInspection{}, fmt.Errorf("events %q: %w", instanceID, err)
	}
	stepStarts := make(map[string]int)
	stepStates := make(map[string]string)
	for _, ev := range evs {
		stepID := ev.StepID
		if stepID == "" && len(ev.Payload) > 0 {
			var p struct {
				StepID string `json:"step_id"`
			}
			if json.Unmarshal(ev.Payload, &p) == nil {
				stepID = p.StepID
			}
		}
		if stepID != "" {
			stepID = strings.ReplaceAll(stepID, "-", "_")
		}
		switch ev.EventType {
		case sdk.EventTypeStepStarted:
			if stepID != "" {
				stepStarts[stepID]++
				stepStates[stepID] = "started"
			}
		case sdk.EventTypeStepCompleted:
			if stepID != "" {
				stepStates[stepID] = "completed"
			}
		case sdk.EventTypeStepFailed:
			if stepID != "" {
				stepStates[stepID] = "failed"
			}
		case sdk.EventTypeStepFallbackActivated:
			if stepID != "" {
				stepStates[stepID] = "fallback"
			}
		}
	}
	record, _ := extractOutcome(inst)
	return InstanceInspection{
		InstanceID: string(inst.InstanceID),
		Version:    string(inst.DefinitionVersion),
		Status:     string(inst.Status),
		EventCount: len(evs),
		StepStarts: stepStarts,
		StepStates: stepStates,
		Record:     record,
	}, nil
}

func extractOutcome(inst sdk.WorkflowInstance) (record, branch string) {
	if m, ok := inst.Variables["write-audit"].(map[string]any); ok {
		if r, ok := m["record"].(string); ok {
			return r, "auto_approve"
		}
	}
	if m, ok := inst.Variables["park-for-review"].(map[string]any); ok {
		if r, ok := m["record"].(string); ok {
			return r, "manual_review"
		}
	}
	return "", ""
}

func buildRunResult(inst sdk.WorkflowInstance, evs []sdk.ExecutionEvent) RunResult {
	res := RunResult{
		InstanceID: string(inst.InstanceID),
		Version:    string(inst.DefinitionVersion),
		Status:     string(inst.Status),
	}
	record, branch := extractOutcome(inst)
	if inst.Status == sdk.InstanceStatusCompleted {
		res.Record = record
		res.Branch = branch
	}
	if inst.Status == sdk.InstanceStatusFailed {
		for i := len(evs) - 1; i >= 0; i-- {
			ev := evs[i]
			if ev.EventType == sdk.EventTypeWorkflowFailed || ev.EventType == sdk.EventTypeStepFailed {
				var p struct {
					StepID string        `json:"step_id"`
					Error  sdk.StepError `json:"error"`
				}
				if json.Unmarshal(ev.Payload, &p) == nil && p.Error.Message != "" {
					res.Error = p.Error.Message
					break
				}
			}
		}
	}
	return res
}
