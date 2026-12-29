package workflowgen

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/sdk"
)

var (
	ErrRequirements = errors.New("invalid requirements")
	ErrStep         = errors.New("unknown step")
	ErrInventory    = errors.New("artifact inventory mismatch")
)

// ErrorCode preserves compiler and workspace codes for local diagnostics.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrBase):
		return "stale_base"
	case errors.Is(err, ErrVersion):
		return "version_conflict"
	case errors.Is(err, ErrChange):
		return "invalid_change"
	case errors.Is(err, ErrStep):
		return "unknown_step"
	case errors.Is(err, ErrInventory):
		return "artifact_mismatch"
	case errors.Is(err, ErrRequirements) && !errors.Is(err, workspace.ErrTooLarge):
		return "invalid_requirements"
	default:
		return authoring.ErrorCode(err)
	}
}

// Package retains the resolution used to generate Files. Inspection never
// guesses a binding or reads application source.
type Package struct {
	Identity
	Files      map[string][]byte
	spec       spec
	definition *sdk.WorkflowDefinition
}

type Identity struct {
	Profile            string `json:"profile"`
	Namespace          string `json:"namespace"`
	ID                 string `json:"id"`
	Version            string `json:"version"`
	RequirementsSHA256 string `json:"requirements_sha256"`
	WorkflowSHA256     string `json:"workflow_sha256"`
}

// Status distinguishes static checks from application evidence.
type Status struct {
	Requirements string `json:"requirements"`
	Graph        string `json:"graph"`
	Render       string `json:"render"`
	Integrity    string `json:"integrity"`
	Build        string `json:"build"`
	Application  string `json:"application_acceptance"`
	Host         string `json:"host_readiness"`
	Retained     string `json:"retained_compatibility"`
	Recovery     string `json:"recovery"`
}

type Report struct {
	Identity
	Status    Status            `json:"status"`
	Directory string            `json:"directory,omitempty"`
	Artifacts map[string]string `json:"artifact_sha256,omitempty"`
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func (p *Package) Report(dir string) Report {
	r := Report{Identity: p.Identity, Directory: dir, Status: Status{
		Requirements: "valid", Graph: "valid", Render: "passed", Integrity: "unchecked",
		Build: "not_run", Application: "not_run", Host: "unchecked", Retained: "unchecked", Recovery: "unchecked",
	}}
	if dir != "" {
		r.Artifacts = make(map[string]string, len(p.Files))
		for name, data := range p.Files {
			r.Artifacts[name] = digest(data)
		}
	}
	return r
}

// Verify compares every byte, including qualification.json, with a fresh
// render. A trusted, quiescent workspace is required throughout the check.
func (p *Package) Verify(ctx context.Context, ws *workspace.Workspace, dir string) (Report, error) {
	r := p.Report(dir)
	if err := ctx.Err(); err != nil {
		return r, err
	}
	names, err := ws.Names(dir, len(p.Files)+1)
	if err != nil {
		return r, fmt.Errorf("inspect %q: %w", dir, err)
	}
	for _, name := range names {
		if _, ok := p.Files[name]; !ok {
			return r, fmt.Errorf("%w: unexpected %q in %q; keep application files outside the generated directory", ErrInventory, name, dir)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Files)) {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		ref := dir + "/" + name
		b, err := ws.Read(ref)
		if err != nil {
			return r, fmt.Errorf("%w: read %q: %w", ErrInventory, ref, err)
		}
		if !bytes.Equal(b, p.Files[name]) {
			return r, fmt.Errorf("%w: %q expected sha256 %s, got %s; regenerate in a fresh directory and review the diff", ErrInventory, ref, r.Artifacts[name], digest(b))
		}
	}
	r.Status.Integrity = "verified"
	return r, nil
}

type Field struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Source string `json:"source,omitempty"`
}

type Operation struct {
	UndoMethod  string           `json:"undo_method,omitempty"`
	UndoHandler string           `json:"undo_handler,omitempty"`
	Signal      string           `json:"signal,omitempty"`
	Retry       *sdk.RetryPolicy `json:"retry,omitempty"`
	ID          string           `json:"id"`
	Handler     string           `json:"handler,omitempty"`
	Effect      string           `json:"effect"`
	Method      string           `json:"method"`
	Inputs      map[string]Field `json:"inputs,omitempty"`
	Outputs     map[string]Field `json:"outputs,omitempty"`
	Timeout     string           `json:"timeout"`
	MaxAttempts int              `json:"max_attempts"`
}

type Inspection struct {
	InputTypes map[string]string `json:"input_types,omitempty"`
	Report
	Initial     string           `json:"initial"`
	Finals      []string         `json:"finals"`
	Inputs      []string         `json:"workflow_inputs"`
	Operations  []Operation      `json:"operations"`
	Transitions []sdk.Transition `json:"transitions,omitempty"`
	Contracts   string           `json:"contracts"`
	Obligations []string         `json:"application_obligations"`
}

// Inspect selects one operation with its incident edges, or the entire graph.
func (p *Package) Inspect(id string) (Inspection, error) {
	d := p.definition
	view := Inspection{Report: p.Report(""), Initial: d.InitialStep, Finals: d.FinalSteps,
		Inputs: p.spec.Inputs, InputTypes: p.spec.InputTypes, Contracts: "contracts_gen.go#Adapter", Obligations: []string{
			"Select and implement providers. Confirm units, policy and argument order.",
			"Propagate failures and own effects, deduplication and reconciliation.",
			"Build and exercise independent positive and negative application cases.",
		}}
	if p.spec.SchemaVersion == 2 {
		view.Obligations = append(view.Obligations, "Keep parallel operations pure and concurrency-safe. Native work may outlive a deadline. Inspect terminal outputs for handled failures.")
	}
	for i, s := range p.spec.Steps {
		if id != "" && s.ID != id {
			continue
		}
		node := d.Steps[i]
		op := Operation{ID: s.ID, Handler: string(node.Handler), Effect: s.Effect, Timeout: string(node.Timeout),
			MaxAttempts: 1, Method: fmt.Sprintf("%[1]s(sdk.StepContext, %[1]sInput) (%[1]sOutput, error)", goName(s.ID)),
			Inputs: map[string]Field{}, Outputs: map[string]Field{}}
		if s.Compensate != nil {
			op.UndoMethod = fmt.Sprintf("Undo%[1]s(sdk.StepContext, %[1]sOutput) error", goName(s.ID))
			for _, undo := range d.Compensation.Steps {
				if undo.StepID == s.ID {
					op.UndoHandler = string(undo.UndoHandler)
				}
			}
			view.Obligations = append(view.Obligations, "Undo "+s.ID+" from its recorded outputs only. Compensate completed simulated work in reverse order. Reconcile failed or uncertain effects separately.")
		}
		if node.Retry != nil {
			op.MaxAttempts = node.Retry.Attempts
			op.Retry = node.Retry
		}
		if node.WaitSignal != nil {
			op.Handler = ""
			op.Signal = node.WaitSignal.SignalName
			op.Method = fmt.Sprintf("Session.Signal%[1]s(context.Context, sdk.InstanceID, %[1]sOutput) error", goName(s.ID))
			op.Effect = "wait"
			op.Timeout = string(node.WaitSignal.Timeout)
			view.Obligations = append(view.Obligations, "Authorize "+s.ID+" signal senders. Intake is not delivery. Timeout fails the instance.")
		}
		for port, source := range s.Inputs {
			op.Inputs[port] = Field{goName(port), goType(s.InputType(port)), source}
		}
		for port, kind := range s.Outputs {
			op.Outputs[port] = Field{Name: goName(port), Type: goType(kind)}
		}
		view.Operations = append(view.Operations, op)
	}
	if len(view.Operations) == 0 {
		return Inspection{}, fmt.Errorf("%w %q in %s/%s@%s; omit -step to list operations", ErrStep, id, p.Namespace, p.ID, p.Version)
	}
	for _, edge := range d.Transitions {
		if id == "" || edge.From == id || edge.To == id {
			view.Transitions = append(view.Transitions, edge)
		}
	}
	return view, nil
}
