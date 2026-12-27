package authoring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"time"

	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/internal/core"
)

const (
	fixtureProfile = "fixture"
	fixtureBudget  = 5 * time.Second
	maxCases       = 16
)

var requestKeyPattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")

type fixtureInput struct {
	Inputs  map[string]any            `json:"inputs"`
	Signals map[string]map[string]any `json:"signals,omitempty"`
}

type fixtureExpectation struct {
	Status    core.InstanceStatus `json:"status"`
	Outputs   map[string]any      `json:"outputs,omitempty"`
	ErrorCode string              `json:"error_code,omitempty"`
}

type fixtureCase struct {
	Name string `json:"name"`
	fixtureInput
	Expect fixtureExpectation `json:"expect"`
}

type fixtureSuite struct {
	Cases []fixtureCase `json:"cases"`
}

// TraceEvent identifies a runtime event without its potentially sensitive payload.
type TraceEvent struct {
	Sequence int            `json:"sequence"`
	Type     core.EventType `json:"type"`
	Step     string         `json:"step,omitempty"`
}

// Evidence records terminal status, final-step outputs and ordered trace.
// RequestKey is for correlation within this fixture invocation.
type Evidence struct {
	RequestKey     string              `json:"request_key"`
	Profile        string              `json:"profile"`
	Workflow       string              `json:"workflow"`
	Version        string              `json:"version"`
	WorkflowSHA256 string              `json:"workflow_sha256"`
	InstanceID     core.InstanceID     `json:"instance_id"`
	Status         core.InstanceStatus `json:"status"`
	Outputs        map[string]any      `json:"outputs,omitempty"`
	ErrorCode      string              `json:"error_code,omitempty"`
	Trace          []TraceEvent        `json:"trace"`
}

// CaseResult pairs an assertion result with the runtime evidence.
type CaseResult struct {
	Name     string   `json:"name"`
	Passed   bool     `json:"passed"`
	Evidence Evidence `json:"evidence"`
}

// TestResult reports all completed fixture assertions.
type TestResult struct {
	Status string       `json:"status"`
	Cases  []CaseResult `json:"cases"`
}

// Execute reads the inputs for a single fixture execution.
func Execute(ctx context.Context, ws *workspace.Workspace, directory, inputsPath, profile, requestKey string) (Evidence, error) {
	if profile != fixtureProfile {
		return Evidence{}, problem("unsupported_profile", "execution requires the fixture profile")
	}
	raw, err := ws.Read(inputsPath)
	if err != nil {
		return Evidence{}, err
	}
	return ExecuteBytes(ctx, ws, directory, raw, profile, requestKey)
}

// ExecuteBytes executes a published package in a fresh fixture runtime.
func ExecuteBytes(ctx context.Context, ws *workspace.Workspace, directory string, raw []byte, profile, requestKey string) (result Evidence, err error) {
	if profile != fixtureProfile {
		return Evidence{}, problem("unsupported_profile", "execution requires the fixture profile")
	}
	if !requestKeyPattern.MatchString(requestKey) {
		return Evidence{}, problem("invalid_fixture", "request key must be a portable identifier of up to 64 characters")
	}
	var input fixtureInput
	if err := decodeFixture(raw, &input); err != nil {
		return Evidence{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, fixtureBudget)
	defer cancel()
	b, err := load(ctx, ws, directory)
	if err != nil {
		return Evidence{}, err
	}
	if err := checkFixtureInput(b, input); err != nil {
		return Evidence{}, err
	}
	run, err := newFixtureRuntime(ctx, b)
	if err != nil {
		return Evidence{}, err
	}
	defer func() { err = errors.Join(err, run.db.Close()) }()
	return run.execute(ctx, requestKey, input)
}

// Test reads and checks a suite of fixture cases.
func Test(ctx context.Context, ws *workspace.Workspace, directory, fixturesPath string) (TestResult, error) {
	raw, err := ws.Read(fixturesPath)
	if err != nil {
		return TestResult{}, err
	}
	return TestBytes(ctx, ws, directory, raw)
}

// TestBytes runs all cases in one isolated database with one workflow version.
func TestBytes(ctx context.Context, ws *workspace.Workspace, directory string, raw []byte) (TestResult, error) {
	return TestBoundBytes(ctx, ws, directory, raw, "")
}

// TestBoundBytes checks the expected workflow digest against the same validated
// package snapshot that will be executed. CLI callers may omit the digest.
func TestBoundBytes(ctx context.Context, ws *workspace.Workspace, directory string, raw []byte, expectedDigest string) (result TestResult, err error) {
	var suite fixtureSuite
	if err := decodeFixture(raw, &suite); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, fixtureBudget)
	defer cancel()
	b, err := load(ctx, ws, directory)
	if err != nil {
		return result, err
	}
	if expectedDigest != "" && b.info.WorkflowSHA256 != expectedDigest {
		return result, problem("evidence_mismatch", "the expected workflow digest differs from the validated package")
	}
	if err := checkSuite(b, suite); err != nil {
		return result, err
	}
	run, err := newFixtureRuntime(ctx, b)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, run.db.Close()) }()
	result.Status = "passed"
	for _, tc := range suite.Cases {
		ev, err := run.execute(ctx, tc.Name, tc.fixtureInput)
		if err != nil {
			result.Status = "error"
			return result, err
		}
		ok := ev.Status == tc.Expect.Status && ev.ErrorCode == tc.Expect.ErrorCode && equalOutputs(ev.Outputs, tc.Expect.Outputs)
		result.Cases = append(result.Cases, CaseResult{Name: tc.Name, Passed: ok, Evidence: ev})
		if !ok {
			result.Status = "failed"
		}
	}
	if result.Status == "failed" {
		return result, problem("fixture_mismatch", "one or more fixture expectations failed")
	}
	return result, nil
}

func equalOutputs(actual, expected map[string]any) bool {
	return (len(actual) == 0 && len(expected) == 0) || reflect.DeepEqual(actual, expected)
}

func decodeFixture(raw []byte, dest any) error {
	if len(raw) > maxDocument {
		return problem("input_too_large", "fixture exceeds %d bytes", maxDocument)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return problem("invalid_fixture", "fixture must be valid JSON and contain only supported fields")
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return problem("invalid_fixture", "fixture must contain one JSON object")
	}
	return nil
}

func checkSuite(b bundle, suite fixtureSuite) error {
	if len(suite.Cases) == 0 || len(suite.Cases) > maxCases {
		return problem("invalid_fixture", "provide between 1 and %d cases", maxCases)
	}
	names := make(map[string]bool, len(suite.Cases))
	for _, tc := range suite.Cases {
		if !requestKeyPattern.MatchString(tc.Name) || names[tc.Name] {
			return problem("invalid_fixture", "case names must be unique portable identifiers")
		}
		names[tc.Name] = true
		switch tc.Expect.Status {
		case core.InstanceStatusCompleted:
			if tc.Expect.Outputs == nil || tc.Expect.ErrorCode != "" {
				return problem("invalid_fixture", "completed cases must declare expected outputs and omit error_code")
			}
		case core.InstanceStatusFailed:
			if len(tc.Expect.Outputs) > 0 || tc.Expect.ErrorCode == "" {
				return problem("invalid_fixture", "failed cases must declare expected error_code and omit outputs")
			}
		default:
			return problem("invalid_fixture", "expected status must be completed or failed")
		}
		if err := checkFixtureInput(b, tc.fixtureInput); err != nil {
			return err
		}
	}
	return nil
}

func checkFixtureInput(b bundle, input fixtureInput) error {
	if err := checkValues(b.inputs, input.Inputs); err != nil {
		return problem("invalid_fixture", "workflow inputs: %v", err)
	}
	for _, id := range slices.Sorted(maps.Keys(input.Signals)) {
		fields, ok := b.signals[id]
		if !ok {
			return problem("invalid_fixture", "fixture names an unknown signal step")
		}
		if err := checkValues(fields, input.Signals[id]); err != nil {
			return problem("invalid_fixture", "signal step %s: %v", id, err)
		}
	}
	return nil
}

func checkValues(fields map[string]string, values map[string]any) error {
	if len(values) != len(fields) {
		return fmt.Errorf("provide exactly the declared fields")
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		switch fields[key] {
		case "boolean":
			if _, ok := values[key].(bool); !ok {
				return fmt.Errorf("%s must be a boolean", key)
			}
		case "string":
			text, ok := values[key].(string)
			if !ok || len(text) == 0 || len(text) > 1024 {
				return fmt.Errorf("%s must be a nonempty string of at most 1024 bytes", key)
			}
		}
	}
	return nil
}
