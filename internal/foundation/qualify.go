package foundation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/sdk"
	"github.com/awis/awis/workflowhost"
)

type fixture struct {
	ID           string                 `json:"id"`
	Inputs       map[string]any         `json:"inputs"`
	Path         []string               `json:"path"`
	Outputs      map[string]any         `json:"outputs,omitempty"`
	ErrorCode    string                 `json:"error_code,omitempty"`
	Observations map[string]observation `json:"observations,omitempty"`
}

type observation struct {
	Inputs  map[string]any `json:"inputs"`
	Outputs map[string]any `json:"outputs,omitempty"`
}

type Trace struct {
	Type core.EventType `json:"type"`
	Step string         `json:"step,omitempty"`
}

type CaseEvidence struct {
	ID     string             `json:"id"`
	Status sdk.InstanceStatus `json:"status"`
	Trace  []Trace            `json:"trace"`
}

type Receipt struct {
	SchemaVersion        int            `json:"schema_version"`
	Profile              string         `json:"profile"`
	Namespace            string         `json:"namespace"`
	WorkflowID           string         `json:"workflow_id"`
	Version              string         `json:"version"`
	PackageSHA256        string         `json:"package_sha256"`
	SuiteSHA256          string         `json:"suite_sha256"`
	ImplementationSHA256 string         `json:"implementation_sha256"`
	Cases                []CaseEvidence `json:"cases"`
}

func (r Receipt) Bytes() ([]byte, error) {
	raw, err := json.MarshalIndent(r, "", "  ")
	return append(raw, '\n'), err
}

// Qualify verifies a package and runs bounded synthetic cases in separate
// in-memory databases. The trusted Go handlers remain an application boundary.
func (p Package) Qualify(ctx context.Context, ws *workspace.Workspace, directory string, suiteRaw []byte) (Receipt, error) {
	if err := p.Verify(ctx, ws, directory); err != nil {
		return Receipt{}, err
	}
	return p.runSuite(ctx, suiteRaw)
}

// VerifyReceipt reruns the named scope and checks the complete local receipt.
func (p Package) VerifyReceipt(ctx context.Context, ws *workspace.Workspace, directory string, suiteRaw, claimed []byte) (Receipt, error) {
	observed, err := p.Qualify(ctx, ws, directory, suiteRaw)
	if err != nil {
		return Receipt{}, err
	}
	raw, err := observed.Bytes()
	if err != nil {
		return Receipt{}, err
	}
	if !bytes.Equal(raw, claimed) {
		return Receipt{}, problem("evidence_mismatch", "receipt differs from this package, suite, executable or observed result")
	}
	return observed, nil
}

func (p Package) runSuite(ctx context.Context, raw []byte) (Receipt, error) {
	var suite struct {
		SchemaVersion int       `json:"schema_version"`
		Cases         []fixture `json:"cases"`
	}
	if err := decode(raw, &suite, "invalid_suite"); err != nil {
		return Receipt{}, err
	}
	if suite.SchemaVersion != 1 || len(suite.Cases) == 0 || len(suite.Cases) > 16 {
		return Receipt{}, problem("invalid_suite", "provide schema version 1 and 1–16 fixture cases")
	}
	seen := make(map[string]bool)
	finals := make(map[string]bool)
	for _, tc := range suite.Cases {
		if !nameRE.MatchString(tc.ID) || seen[tc.ID] || len(tc.Path) == 0 || len(tc.Path) > maxSteps ||
			!validValues(tc.Inputs, p.plan.Inputs) {
			return Receipt{}, problem("invalid_suite", "cases require unique IDs, an expected path and matching workflow inputs")
		}
		seen[tc.ID] = true
		for _, id := range tc.Path {
			if _, ok := p.operations[id]; !ok {
				return Receipt{}, problem("invalid_suite", "case %s references an unknown step", tc.ID)
			}
		}
		last := tc.Path[len(tc.Path)-1]
		for id, expected := range tc.Observations {
			ports := p.operations[id]
			failed := tc.ErrorCode != "" && id == last
			if !slices.Contains(tc.Path, id) || !validValues(expected.Inputs, ports.Inputs) ||
				(failed && expected.Outputs != nil) || (!failed && !validValues(expected.Outputs, ports.Outputs)) {
				return Receipt{}, problem("invalid_suite", "case %s has an invalid step observation", tc.ID)
			}
		}
		if tc.ErrorCode == "" {
			if !slices.Contains(p.definition.FinalSteps, last) || !validValues(tc.Outputs, p.operations[last].Outputs) {
				return Receipt{}, problem("invalid_suite", "case %s requires expected outputs from a final step", tc.ID)
			}
			finals[last] = true
		} else if !portRE.MatchString(tc.ErrorCode) || tc.Outputs != nil {
			return Receipt{}, problem("invalid_suite", "case %s requires either expected outputs or an error code", tc.ID)
		}
	}
	if len(finals) != len(p.definition.FinalSteps) {
		return Receipt{}, problem("incomplete_coverage", "provide a successful case for each final step")
	}
	receipt := Receipt{
		SchemaVersion: 1, Profile: Profile, Namespace: p.lock.Namespace, WorkflowID: p.lock.ID, Version: p.lock.Version,
		PackageSHA256: digest(p.files[lockName]), SuiteSHA256: digest(raw), ImplementationSHA256: p.implementation,
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, tc := range suite.Cases {
		observed, err := p.runCase(ctx, tc)
		if err != nil {
			return Receipt{}, err
		}
		receipt.Cases = append(receipt.Cases, observed)
	}
	return receipt, nil
}

func validValues(values map[string]any, ports map[string]Port) bool {
	if values == nil || len(values) != len(ports) {
		return false
	}
	for key, port := range ports {
		switch values[key].(type) {
		case string:
			if port.Type != "string" {
				return false
			}
		case bool:
			if port.Type != "boolean" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (p Package) runCase(ctx context.Context, tc fixture) (_ CaseEvidence, err error) {
	host, err := workflowhost.Open(":memory:", p.handlers...)
	if err != nil {
		return CaseEvidence{}, err
	}
	defer func() { err = errors.Join(err, host.Close()) }()
	if err := host.Register(ctx, *p.definition); err != nil {
		return CaseEvidence{}, err
	}
	id, err := host.Submit(ctx, p.lock.Namespace, p.lock.ID, sdk.SemVer(p.lock.Version), tc.Inputs)
	if err != nil {
		return CaseEvidence{}, err
	}
	for range 2*maxSteps + 1 {
		if err := ctx.Err(); err != nil {
			return CaseEvidence{}, err
		}
		if err := host.Tick(ctx); err != nil {
			return CaseEvidence{}, err
		}
		inst, err := host.Instance(ctx, id)
		if err != nil {
			return CaseEvidence{}, err
		}
		if inst.Status == sdk.InstanceStatusCompleted || inst.Status == sdk.InstanceStatusFailed {
			events, err := host.Events(ctx, id)
			if err != nil {
				return CaseEvidence{}, err
			}
			if inst.DefinitionID != p.lock.ID || string(inst.DefinitionVersion) != p.lock.Version || inst.Namespace != p.lock.Namespace {
				return CaseEvidence{}, problem("qualification_mismatch", "case %s ran a different workflow identity", tc.ID)
			}
			return p.checkTrace(tc, inst.Status, events)
		}
	}
	return CaseEvidence{}, problem("fixture_limit", "case %s exceeded the tick limit", tc.ID)
}

func (p Package) checkTrace(tc fixture, status sdk.InstanceStatus, events []sdk.ExecutionEvent) (CaseEvidence, error) {
	mismatch := problem("qualification_mismatch", "case %s disagrees with the expected status, ordered path, error or outputs", tc.ID)
	wantStatus := sdk.InstanceStatusCompleted
	terminal := core.EventTypeWorkflowCompleted
	want := []Trace{{Type: core.EventTypeWorkflowStarted}}
	for i, step := range tc.Path {
		settlement := core.EventTypeStepCompleted
		if i == len(tc.Path)-1 && tc.ErrorCode != "" {
			wantStatus, terminal, settlement = sdk.InstanceStatusFailed, core.EventTypeWorkflowFailed, core.EventTypeStepFailed
		}
		want = append(want, Trace{core.EventTypeStepStarted, step}, Trace{settlement, step})
	}
	want = append(want, Trace{Type: terminal})
	if status != wantStatus || len(events) != len(want) {
		return CaseEvidence{}, mismatch
	}
	for i, ev := range events {
		if (Trace{ev.EventType, ev.StepID}) != want[i] || (i > 0 && ev.SequenceNum <= events[i-1].SequenceNum) {
			return CaseEvidence{}, mismatch
		}
		if err := p.checkPayload(tc, ev); err != nil {
			return CaseEvidence{}, mismatch
		}
	}
	return CaseEvidence{tc.ID, status, want}, nil
}

func (p Package) checkPayload(tc fixture, event sdk.ExecutionEvent) error {
	var payload struct {
		Attempt int            `json:"attempt"`
		StepID  string         `json:"step_id"`
		Inputs  map[string]any `json:"inputs"`
		Outputs map[string]any `json:"outputs"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
		Retrying bool `json:"retrying"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}
	expected, assertValues := tc.Observations[event.StepID]
	switch event.EventType {
	case core.EventTypeStepStarted:
		if payload.Attempt == 1 && (!assertValues || maps.Equal(payload.Inputs, expected.Inputs)) {
			return nil
		}
	case core.EventTypeStepCompleted:
		if payload.Attempt == 1 && validValues(payload.Outputs, p.operations[event.StepID].Outputs) &&
			(!assertValues || maps.Equal(payload.Outputs, expected.Outputs)) {
			return nil
		}
	case core.EventTypeStepFailed:
		if payload.Attempt == 1 && !payload.Retrying && payload.Error.Code == tc.ErrorCode {
			return nil
		}
	case core.EventTypeWorkflowCompleted:
		last := tc.Path[len(tc.Path)-1]
		outputs, ok := payload.Outputs[last].(map[string]any)
		if len(payload.Outputs) == 1 && ok && validValues(outputs, p.operations[last].Outputs) && maps.Equal(outputs, tc.Outputs) {
			return nil
		}
	case core.EventTypeWorkflowFailed:
		if payload.Error.Code == tc.ErrorCode && payload.StepID == tc.Path[len(tc.Path)-1] {
			return nil
		}
	default:
		return nil
	}
	return errors.New("unexpected execution payload")
}
