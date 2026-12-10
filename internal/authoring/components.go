package authoring

import (
	"fmt"
	"maps"
	"slices"

	"github.com/awis/awis/internal/core"
)

// Component describes a built-in capability and its fixture contract.
type Component struct {
	ID            string            `json:"id"`
	Version       string            `json:"version"`
	Kind          string            `json:"kind"`
	Handler       string            `json:"handler,omitempty"`
	Inputs        map[string]string `json:"inputs"`
	Outputs       map[string]string `json:"outputs"`
	Configuration map[string]string `json:"configuration,omitempty"`
	Effect        string            `json:"effect"`
	Timeout       string            `json:"timeout"`
	MaxAttempts   int               `json:"max_attempts"`
	Fixture       string            `json:"fixture"`
}

type componentBinding struct {
	component Component
	handler   core.StepHandler
}

const (
	prepareID  = "awis.fixture.prepare-request"
	finalizeID = "awis.fixture.finalize-request"
	closeID    = "awis.fixture.close-request"

	prepareRef  = "prepare-request@1.0.0"
	finalizeRef = "finalize-request@1.0.0"
	closeRef    = "close-request@1.0.0"
	waitRef     = "wait-for-review@1.0.0"
)

var catalog = map[string]componentBinding{
	prepareRef: nativeBinding("prepare-request", fixtureHandler{id: prepareID}, map[string]string{"request": "string"}),
	finalizeRef: nativeBinding("finalize-request", fixtureHandler{id: finalizeID, outcome: "approved"},
		map[string]string{"outcome": "string"}),
	closeRef: nativeBinding("close-request", fixtureHandler{id: closeID, outcome: "rejected"},
		map[string]string{"outcome": "string"}),
	waitRef: {
		component: Component{
			ID: "wait-for-review", Version: "1.0.0", Kind: "signal",
			Inputs: map[string]string{}, Outputs: map[string]string{"approved": "boolean"},
			Configuration: map[string]string{"wait_timeout": "duration 1s–1m, default 3s"},
			Effect:        "none", Timeout: "1s–1m", MaxAttempts: 1,
			Fixture: "Supply a boolean approved payload for the step or omit it to test timeout.",
		},
	},
}

func nativeBinding(id string, handler fixtureHandler, outputs map[string]string) componentBinding {
	return componentBinding{
		component: Component{
			ID: id, Version: "1.0.0", Kind: "native", Handler: handler.ID(),
			Inputs: map[string]string{"request": "string"}, Outputs: outputs,
			Effect: "none", Timeout: "1s", MaxAttempts: 1, Fixture: "Built-in in-process fixture handler.",
		},
		handler: handler,
	}
}

func (b componentBinding) description() Component {
	c := b.component
	c.Inputs = maps.Clone(c.Inputs)
	c.Outputs = maps.Clone(c.Outputs)
	c.Configuration = maps.Clone(c.Configuration)
	return c
}

// Discover lists the trusted local catalog in exact-reference order.
func Discover() []Component {
	result := make([]Component, 0, len(catalog))
	for _, ref := range slices.Sorted(maps.Keys(catalog)) {
		result = append(result, catalog[ref].description())
	}
	return result
}

// Inspect describes one exact component reference.
func Inspect(ref string) (Component, error) {
	binding, err := resolveComponent(ref)
	if err != nil {
		return Component{}, err
	}
	return binding.description(), nil
}

func resolveComponent(ref string) (componentBinding, error) {
	b, ok := catalog[ref]
	if !ok {
		return componentBinding{}, problem("unresolved_component", "component reference must match an exact local catalog version")
	}
	c := b.component
	native := c.Kind == "native" && b.handler != nil && b.handler.ID() == c.Handler
	signal := c.Kind == "signal" && b.handler == nil && c.Handler == ""
	if c.Effect != "none" || (!native && !signal) {
		return componentBinding{}, problem("missing_binding", "component has no trusted fixture binding")
	}
	return b, nil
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
