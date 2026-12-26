package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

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
	host *workflowhost.Host
}

// OpenPersistent opens a SQLite-backed AWIS host with registered workflow
// definitions and returns a PersistentHost.
func OpenPersistent(dbPath string, stores *Stores) (PersistentHost, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, errors.New("dbPath is required")
	}
	if stores == nil {
		return nil, errors.New("stores is required")
	}
	g := &storeGuard{s: stores}
	defV1, handlersV1, err := compileV1(g)
	if err != nil {
		return nil, fmt.Errorf("compile v1 workflow: %w", err)
	}
	defV2, handlersV2, err := compileV2(g)
	if err != nil {
		return nil, fmt.Errorf("compile v2 workflow: %w", err)
	}
	allHandlers := make([]sdk.StepHandler, 0, len(handlersV1)+len(handlersV2))
	allHandlers = append(allHandlers, handlersV1...)
	allHandlers = append(allHandlers, handlersV2...)
	h, err := workflowhost.Open(dbPath, allHandlers...)
	if err != nil {
		return nil, fmt.Errorf("open persistent workflowhost: %w", err)
	}
	if err := registerIfAbsent(context.Background(), h, *defV1); err != nil {
		_ = h.Close()
		return nil, fmt.Errorf("register v1 workflow: %w", err)
	}
	if err := registerIfAbsent(context.Background(), h, *defV2); err != nil {
		_ = h.Close()
		return nil, fmt.Errorf("register v2 workflow: %w", err)
	}
	return &persistentHost{host: h}, nil
}

func registerIfAbsent(ctx context.Context, h *workflowhost.Host, def sdk.WorkflowDefinition) error {
	err := h.Register(ctx, def)
	if err == nil {
		return nil
	}
	// On reopen of an existing database, tolerate already-registered identical
	// version errors while surfacing any real error.
	if strings.Contains(err.Error(), "already registered") || strings.Contains(err.Error(), "already exists") || strings.Contains(err.Error(), "UNIQUE constraint") {
		return nil
	}
	return err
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

// RegisterConflictCheck verifies that registering a changed workflow definition
// under version "1.0.0" in dbPath fails with a non-nil error.
func RegisterConflictCheck(dbPath string) error {
	if strings.TrimSpace(dbPath) == "" {
		return errors.New("dbPath is required")
	}
	g := &storeGuard{s: NewStores()}
	defV1, handlersV1, err := compileV1(g)
	if err != nil {
		return fmt.Errorf("compile v1 workflow: %w", err)
	}
	h, err := workflowhost.Open(dbPath, handlersV1...)
	if err != nil {
		return fmt.Errorf("open workflowhost for conflict check: %w", err)
	}
	defer func() { _ = h.Close() }()

	// Ensure v1.0.0 is registered first if dbPath is fresh.
	if err := registerIfAbsent(context.Background(), h, *defV1); err != nil {
		return fmt.Errorf("seed v1 workflow: %w", err)
	}

	// Build a conflicting definition at the exact same ID and version "1.0.0".
	conflict := *defV1
	conflict.Name = defV1.Name + " (conflicting)"
	if err := h.Register(context.Background(), conflict); err != nil {
		return err
	}
	return nil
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

func runUntilDone(ctx context.Context, h *workflowhost.Host, instanceID string) (RunResult, error) {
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

func inspectInstance(ctx context.Context, h *workflowhost.Host, instanceID string) (InstanceInspection, error) {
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
