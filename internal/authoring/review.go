package authoring

import (
	"fmt"

	"github.com/awis/awis/internal/core"
)

const (
	prepareID  = "awis.fixture.prepare-request"
	finalizeID = "awis.fixture.finalize-request"
	closeID    = "awis.fixture.close-request"
)

func compile(in intent) (bundle, workflowSource, error) {
	if in.Kind != "review" {
		return bundle{}, workflowSource{}, problem("invalid_intent", "kind must be review")
	}
	wait, err := normalizeTimeout(in.WaitTimeout)
	if err != nil {
		return bundle{}, workflowSource{}, err
	}
	request := map[string]string{"request": "string"}
	approval := map[string]string{"approved": "boolean"}
	outcome := map[string]string{"outcome": "string"}
	source := workflowHeader(in)
	source.Initial = "prepare"
	source.Finals = []string{"finalize", "close"}
	source.Steps = []stepSource{
		{ID: "prepare", Name: "Prepare request", Type: "native", Handler: prepareID, Timeout: "1s",
			Inputs: map[string]string{"request": "{{workflow.inputs.request}}"}, Outputs: outputDeclarations(request)},
		{ID: "review", Name: "Wait for review", Type: "signal", Outputs: outputDeclarations(approval),
			Wait: map[string]string{"signal_name": "review", "timeout": wait.String(), "timeout_action": "fail"}},
		{ID: "finalize", Name: "Finalize request", Type: "native", Handler: finalizeID, Timeout: "1s",
			Inputs: map[string]string{"request": "{{steps.prepare.outputs.request}}"}, Outputs: outputDeclarations(outcome)},
		{ID: "close", Name: "Close request", Type: "native", Handler: closeID, Timeout: "1s",
			Inputs: map[string]string{"request": "{{steps.prepare.outputs.request}}"}, Outputs: outputDeclarations(outcome)},
	}
	source.Transitions = []edgeSource{
		{From: "prepare", To: "review"},
		{From: "review", To: "finalize", Condition: "steps.review.outputs.approved == true"},
		{From: "review", To: "close", Condition: "steps.review.outputs.approved == false"},
	}
	return bundle{
		info:     PackageInfo{Components: []string{"close-request@1.0.0", "finalize-request@1.0.0", "prepare-request@1.0.0", "wait-for-review@1.0.0"}},
		inputs:   request,
		signals:  map[string]map[string]string{"review": approval},
		handlers: []core.StepHandler{fixtureHandler{id: prepareID}, fixtureHandler{id: finalizeID, outcome: "approved"}, fixtureHandler{id: closeID, outcome: "rejected"}},
	}, source, nil
}

// The fixture handlers have no application services, credentials, or I/O.
type fixtureHandler struct {
	id      string
	outcome string
}

func (h fixtureHandler) ID() string { return h.id }

func (h fixtureHandler) Execute(ctx core.StepContext) (core.StepResult, error) {
	request, ok := ctx.Inputs["request"].(string)
	if !ok || request == "" {
		return core.StepResult{}, fmt.Errorf("request must be a nonempty string")
	}
	if h.outcome != "" {
		return core.StepResult{Outputs: map[string]any{"outcome": h.outcome}}, nil
	}
	return core.StepResult{Outputs: map[string]any{"request": request}}, nil
}
