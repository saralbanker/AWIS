package workflowhost

import (
	"encoding/json"
	"fmt"

	"github.com/awis/awis/sdk"
)

// Failure describes one recorded error. Sequence points to the original
// event. Attempt and Retrying apply to StepFailed only. Treat provider
// messages as private application data.
type Failure struct {
	Sequence int           `json:"sequence"`
	Event    sdk.EventType `json:"event"`
	StepID   string        `json:"step_id,omitempty"`
	Attempt  int           `json:"attempt,omitempty"`
	Retrying bool          `json:"retrying"`
	Code     string        `json:"code"`
	Message  string        `json:"message"`
}

// Failures selects failure records from the ordered Events of one instance.
// A successful retry or handled failure can end in completion. Always inspect
// the actual instance status. This projection omits inputs and error details.
func Failures(events []sdk.ExecutionEvent) ([]Failure, error) {
	var out []Failure
	for i, event := range events {
		if i > 0 && (events[0].InstanceID != event.InstanceID || events[i-1].SequenceNum >= event.SequenceNum) {
			return nil, fmt.Errorf("workflowhost: expected ordered events for one instance at sequence %d", event.SequenceNum)
		}
		switch event.EventType {
		case sdk.EventTypeStepFailed, sdk.EventTypeWorkflowFailed, sdk.EventTypeWorkflowCompensationFailed:
		default:
			continue
		}
		var payload struct {
			StepID   string `json:"step_id"`
			Attempt  int    `json:"attempt"`
			Retrying *bool  `json:"retrying"`
			Error    struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.Error.Code == "" ||
			event.StepID != "" && event.StepID != payload.StepID ||
			event.EventType == sdk.EventTypeStepFailed && (payload.Attempt < 1 || payload.Retrying == nil || payload.StepID == "") {
			return nil, fmt.Errorf("workflowhost: invalid %s payload at sequence %d", event.EventType, event.SequenceNum)
		}
		f := Failure{Sequence: event.SequenceNum, Event: event.EventType, StepID: payload.StepID, Code: payload.Error.Code, Message: payload.Error.Message}
		if event.EventType == sdk.EventTypeStepFailed {
			f.Attempt, f.Retrying = payload.Attempt, *payload.Retrying
		}
		out = append(out, f)
	}
	return out, nil
}
