package managedhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/awis/awis/internal/core"
)

type eventPayload map[string]json.RawMessage

func (i *retainedInstance) verifyEvent(event core.ExecutionEvent) error {
	if err := verifyJSON(event.Payload); err != nil {
		return fmt.Errorf("invalid event JSON: %w", err)
	}
	var payload eventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload == nil {
		return errors.New("invalid event payload object")
	}

	if event.StepID != "" && i.approved.steps[event.StepID].ID == "" {
		return fmt.Errorf("unresolved event step %q", event.StepID)
	}
	switch event.EventType {
	case core.EventTypeWorkflowStarted:
		return verifyWorkflowPayload(event, payload, []string{"inputs"})
	case core.EventTypeStepStarted, core.EventTypeStepCompleted, core.EventTypeStepFailed:
		return i.verifyStepEvent(event, payload)
	case core.EventTypeStepFallbackActivated:
		return i.verifyFallback(event, payload)
	case core.EventTypeWorkflowCompleted, core.EventTypeWorkflowFailed, core.EventTypeWorkflowCancelled,
		core.EventTypeWorkflowCompensating, core.EventTypeWorkflowCompensated, core.EventTypeWorkflowCompensationFailed:
		return i.verifyWorkflowDecision(event, payload)
	default:
		return fmt.Errorf("%w: execution event type %q", ErrOutsideScope, event.EventType)
	}
}

func (i *retainedInstance) verifyStepEvent(event core.ExecutionEvent, payload eventPayload) error {
	if i.state != "" || event.StepID == "" {
		return errors.New("step event is outside live workflow execution")
	}
	var step string
	var attempt int
	if !decodeField(payload, "step_id", &step) || step != event.StepID ||
		!decodeField(payload, "attempt", &attempt) || attempt != 1 {
		return errors.New("invalid step event identity or attempt")
	}
	key := attemptKey{step: step, number: attempt}
	prior := i.attempts[key]
	var outputs json.RawMessage
	switch event.EventType {
	case core.EventTypeStepStarted:
		if !payload.fields("step_id", "attempt", "inputs") || !payload.object("inputs", true) || prior.event != "" {
			return errors.New("invalid or duplicate step start")
		}
	case core.EventTypeStepCompleted:
		var duration int64
		if prior.event != core.EventTypeStepStarted || !payload.fields("step_id", "attempt", "outputs", "duration_ms") ||
			!payload.object("outputs", true) || !decodeField(payload, "duration_ms", &duration) {
			return errors.New("invalid step completion or missing durable start")
		}
		outputs = payload["outputs"]
	case core.EventTypeStepFailed:
		var retrying bool
		if prior.event != core.EventTypeStepStarted || !payload.fields("step_id", "attempt", "error", "retrying") ||
			!payload.stepError() || !decodeField(payload, "retrying", &retrying) || retrying {
			return errors.New("invalid step failure, missing durable start, or unsupported retry")
		}
	}
	i.attempts[key] = attemptEvidence{event: event.EventType, outputs: outputs}
	return nil
}

func (i *retainedInstance) verifyFallback(event core.ExecutionEvent, payload eventPayload) error {
	var step, fallback, reason string
	if i.state != "" || !payload.fields("step_id", "fallback_step_id", "reason") ||
		!decodeField(payload, "step_id", &step) || step != event.StepID ||
		!decodeField(payload, "fallback_step_id", &fallback) || fallback == "" ||
		fallback != i.approved.steps[step].Fallback || !decodeField(payload, "reason", &reason) ||
		i.attempts[attemptKey{step: step, number: 1}].event != core.EventTypeStepFailed {
		return errors.New("invalid fallback event or unresolved fallback step")
	}
	return nil
}

func (i *retainedInstance) verifyWorkflowDecision(event core.ExecutionEvent, payload eventPayload) error {
	var exists bool
	switch event.EventType {
	case core.EventTypeWorkflowCompleted:
		exists = i.state == "" && len(i.replay.CurrentSteps) == 0 && i.verifyFinalOutputs(payload)
	case core.EventTypeWorkflowCancelled:
		exists = i.state == "" && len(i.replay.CurrentSteps) == 0 && i.cancelRequested
		var reason string
		if !decodeField(payload, "reason", &reason) || reason != i.cancelReason {
			return errors.New("workflow cancellation reason differs from the durable intent")
		}
	case core.EventTypeWorkflowFailed:
		exists = i.state == ""
		var step string
		if !decodeField(payload, "step_id", &step) ||
			(step != "" && i.attempts[attemptKey{step: step, number: 1}].event != core.EventTypeStepFailed) {
			return errors.New("unresolved failed workflow step")
		}
		i.failedStep = step
	case core.EventTypeWorkflowCompensating:
		var source string
		if !decodeField(payload, "from_step", &source) {
			return errors.New("invalid compensation source")
		}
		exists = len(i.approved.compensation) != 0 &&
			((i.state == core.EventTypeWorkflowFailed && source != "" && source == i.failedStep) ||
				(i.state == "" && source == "" && i.cancelRequested && i.cancelCompensate))
	case core.EventTypeWorkflowCompensated:
		exists = i.state == core.EventTypeWorkflowCompensating
	case core.EventTypeWorkflowCompensationFailed:
		exists = len(i.approved.compensation) != 0 &&
			(i.state == core.EventTypeWorkflowCompensating || i.state == core.EventTypeWorkflowFailed)
	}
	if !exists {
		return errors.New("invalid workflow decision or compensation bracket")
	}
	fields := map[core.EventType][]string{
		core.EventTypeWorkflowCompleted:          {"outputs", "duration_ms"},
		core.EventTypeWorkflowFailed:             {"step_id", "error"},
		core.EventTypeWorkflowCancelled:          {"reason"},
		core.EventTypeWorkflowCompensating:       {"from_step"},
		core.EventTypeWorkflowCompensated:        {},
		core.EventTypeWorkflowCompensationFailed: {"step_id", "error"},
	}
	if err := verifyWorkflowPayload(event, payload, fields[event.EventType]); err != nil {
		return err
	}
	i.state = event.EventType
	return nil
}

func (i *retainedInstance) verifyFinalOutputs(payload eventPayload) bool {
	expected := make(map[string]any)
	for _, id := range i.approved.finalSteps {
		if i.attempts[attemptKey{step: id, number: 1}].event == core.EventTypeStepCompleted {
			expected[id] = i.replay.Variables[id]
		}
	}
	var observed map[string]any
	return len(expected) != 0 && decodeField(payload, "outputs", &observed) && reflect.DeepEqual(expected, observed)
}

func verifyWorkflowPayload(event core.ExecutionEvent, payload eventPayload, fields []string) error {
	if !payload.fields(fields...) {
		return errors.New("unexpected workflow event payload fields")
	}
	switch event.EventType {
	case core.EventTypeWorkflowStarted:
		if !payload.object("inputs", false) {
			return errors.New("invalid workflow inputs")
		}
	case core.EventTypeWorkflowCompleted:
		var duration int64
		if !payload.object("outputs", true) || !decodeField(payload, "duration_ms", &duration) {
			return errors.New("invalid workflow outputs or duration")
		}
	case core.EventTypeWorkflowFailed:
		if !payload.stepError() {
			return errors.New("invalid workflow failure error")
		}
	case core.EventTypeWorkflowCompensationFailed:
		var step string
		if !decodeField(payload, "step_id", &step) || step != event.StepID || !payload.stepError() {
			return errors.New("invalid compensation failure step or error")
		}
		return nil
	case core.EventTypeWorkflowCancelled:
		var reason string
		if !decodeField(payload, "reason", &reason) {
			return errors.New("invalid cancellation reason")
		}
	}
	if event.StepID != "" {
		return errors.New("workflow-level event has a step reference")
	}
	return nil
}

func (p eventPayload) fields(fields ...string) bool {
	if len(p) != len(fields) {
		return false
	}
	for _, field := range fields {
		if p[field] == nil {
			return false
		}
	}
	return true
}

func (p eventPayload) object(field string, nullable bool) bool {
	var value map[string]any
	return json.Unmarshal(p[field], &value) == nil && (nullable || value != nil)
}

func (p eventPayload) stepError() bool {
	var value core.StepError
	return decodeField(p, "error", &value) && value.Code != ""
}

func decodeField[T any](payload eventPayload, field string, target *T) bool {
	raw := payload[field]
	return len(raw) != 0 && !bytes.Equal(raw, []byte("null")) && json.Unmarshal(raw, target) == nil
}
