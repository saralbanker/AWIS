// Package qualification runs declarative acceptance suites against compiled
// workflow packages. The managed MCP server validates inputs before running it.
package qualification

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/awis/awis/internal/workflowgen"
)

const (
	MaxCases     = 12
	MaxInstances = 16
	MaxDelayMS   = 3000
	MaxValue     = 256
)

type Suite struct {
	Cases []Case `json:"cases"`
}

type Case struct {
	Name          string                    `json:"name"`
	Inputs        map[string]any            `json:"inputs"`
	Adapters      map[string]Behavior       `json:"adapters"`
	Signals       map[string]map[string]any `json:"signals,omitempty"`
	Instances     int                       `json:"instances,omitempty"`
	RestartAtWait string                    `json:"restart_at_wait,omitempty"`
	Expect        Expected                  `json:"expect"`
}

type Behavior struct {
	Inputs       map[string]any    `json:"inputs,omitempty"`
	Outputs      map[string]any    `json:"outputs,omitempty"`
	Copy         map[string]string `json:"copy,omitempty"`
	FailAttempts int               `json:"fail_attempts,omitempty"`
	DelayMS      int               `json:"delay_ms,omitempty"`
}

type Expected struct {
	Status      string                    `json:"status"`
	Outputs     map[string]map[string]any `json:"outputs,omitempty"`
	Events      []Event                   `json:"events,omitempty"`
	Undo        []string                  `json:"undo,omitempty"`
	MinParallel int                       `json:"min_parallel,omitempty"`
}

type Event struct {
	Type    string `json:"type"`
	Step    string `json:"step,omitempty"`
	Code    string `json:"code,omitempty"`
	Attempt int    `json:"attempt,omitempty"`
}

func Parse(raw string, view workflowgen.Inspection) (Suite, error) {
	var suite Suite
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&suite); err != nil {
		return suite, fmt.Errorf("suite_json: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF || len(suite.Cases) == 0 || len(suite.Cases) > MaxCases {
		return suite, fmt.Errorf("send one suite object with 1–%d cases", MaxCases)
	}
	inputs := make(map[string]workflowgen.Field, len(view.Inputs))
	ops := make(map[string]workflowgen.Operation, len(view.Operations))
	for _, key := range view.Inputs {
		kind := "string"
		if view.InputTypes[key] == "boolean" {
			kind = "bool"
		}
		inputs[key] = workflowgen.Field{Type: kind}
	}
	for _, op := range view.Operations {
		ops[op.ID] = op
		if op.UndoMethod != "" {
			ops["undo-"+op.ID] = workflowgen.Operation{ID: "undo-" + op.ID, Inputs: op.Outputs, MaxAttempts: 1}
		}
	}
	names := make(map[string]bool)
	for i := range suite.Cases {
		c := &suite.Cases[i]
		if len(c.Name) == 0 || len(c.Name) > 64 || names[c.Name] {
			return suite, fmt.Errorf("cases[%d].name must be unique and 1–64 bytes", i)
		}
		names[c.Name] = true
		if c.Instances == 0 {
			c.Instances = 1
		}
		if err := c.validate(inputs, ops); err != nil {
			return suite, fmt.Errorf("case %q: %w", c.Name, err)
		}
	}
	return suite, nil
}

func (c Case) validate(inputs map[string]workflowgen.Field, ops map[string]workflowgen.Operation) error {
	if c.Instances < 1 || c.Instances > MaxInstances {
		return fmt.Errorf("instances must be 1–%d", MaxInstances)
	}
	if !terminal(c.Expect.Status) {
		return fmt.Errorf("expect.status must be completed, failed, cancelled, compensated or compensation_failed")
	}
	if err := fields(c.Inputs, inputs, true); err != nil {
		return fmt.Errorf("inputs: %w", err)
	}
	if c.RestartAtWait != "" && (ops[c.RestartAtWait].Signal == "" || c.Instances != 1) {
		return fmt.Errorf("restart_at_wait requires a signal step and a single instance")
	}
	for _, step := range slices.Sorted(maps.Keys(c.Signals)) {
		op := ops[step]
		if op.Signal == "" {
			return fmt.Errorf("signals.%s: use a declared signal step", step)
		}
		if err := fields(c.Signals[step], op.Outputs, true); err != nil {
			return fmt.Errorf("signals.%s: %w", step, err)
		}
	}
	for _, step := range slices.Sorted(maps.Keys(c.Adapters)) {
		op, found := ops[step]
		b := c.Adapters[step]
		if !found || op.Signal != "" {
			return fmt.Errorf("adapters.%s: use a native or undo operation", step)
		}
		if err := b.validate(op); err != nil {
			return fmt.Errorf("adapters.%s: %w", step, err)
		}
	}
	for _, step := range slices.Sorted(maps.Keys(c.Expect.Outputs)) {
		op, found := ops[step]
		if !found || (op.Handler == "" && op.Signal == "") {
			return fmt.Errorf("expect.outputs.%s: use a workflow step", step)
		}
		if err := fields(c.Expect.Outputs[step], op.Outputs, false); err != nil {
			return fmt.Errorf("expect.outputs.%s: %w", step, err)
		}
	}
	if len(c.Expect.Events) > 24 || len(c.Expect.Undo) > 16 || c.Expect.MinParallel < 0 || c.Expect.MinParallel > 16 {
		return fmt.Errorf("expect allows 24 events, 16 undo steps and min_parallel 0–16")
	}
	for i, e := range c.Expect.Events {
		if e.Type == "" || len(e.Type) > 48 || len(e.Code) > 64 || e.Attempt < 0 || e.Attempt > 5 ||
			(e.Step != "" && ops[e.Step].ID == "") {
			return fmt.Errorf("expect.events[%d]: specify event type and optional declared step, error code and attempt 1–5", i)
		}
	}
	for _, step := range c.Expect.Undo {
		if ops["undo-"+step].ID == "" || ops[step].UndoMethod == "" {
			return fmt.Errorf("expect.undo: %q is not a compensatable workflow step", step)
		}
	}
	return nil
}

func (b Behavior) validate(op workflowgen.Operation) error {
	if b.FailAttempts < 0 || b.FailAttempts > op.MaxAttempts || b.DelayMS < 0 || b.DelayMS > MaxDelayMS {
		return fmt.Errorf("fail_attempts must be 0–%d, delay_ms 0–%d", op.MaxAttempts, MaxDelayMS)
	}
	if err := fields(b.Inputs, op.Inputs, false); err != nil {
		return fmt.Errorf("inputs assertion: %w", err)
	}
	if err := fields(b.Outputs, op.Outputs, false); err != nil {
		return fmt.Errorf("outputs: %w", err)
	}
	for _, port := range slices.Sorted(maps.Keys(b.Copy)) {
		input := b.Copy[port]
		if _, exists := b.Outputs[port]; exists || op.Outputs[port].Type == "" ||
			op.Outputs[port].Type != op.Inputs[input].Type {
			return fmt.Errorf("copy.%s must map a distinct output to an input of the same type", port)
		}
	}
	if b.FailAttempts < op.MaxAttempts && len(b.Outputs)+len(b.Copy) != len(op.Outputs) {
		return fmt.Errorf("provide outputs or copy for every output port on a potentially successful operation")
	}
	return nil
}

func fields(values map[string]any, shape map[string]workflowgen.Field, exact bool) error {
	for _, key := range slices.Sorted(maps.Keys(values)) {
		switch v := values[key].(type) {
		case string:
			if shape[key].Type == "string" && len(v) <= MaxValue {
				continue
			}
		case bool:
			if shape[key].Type == "bool" {
				continue
			}
		}
		return fmt.Errorf("%q must be a declared %s port with a value of at most %d bytes", key, shape[key].Type, MaxValue)
	}
	if exact && len(values) != len(shape) {
		return fmt.Errorf("supply all declared ports: %v", slices.Sorted(maps.Keys(shape)))
	}
	return nil
}

func terminal(status string) bool {
	switch status {
	case "completed", "failed", "cancelled", "compensated", "compensation_failed":
		return true
	}
	return false
}
