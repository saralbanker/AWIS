package authoring

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const maxGraphSteps = 16

type graphSpec struct {
	Inputs      map[string]string `yaml:"inputs,omitempty"`
	Initial     string            `yaml:"initial"`
	Steps       []nodeSpec        `yaml:"steps"`
	Transitions []linkSpec        `yaml:"transitions,omitempty"`
}

type nodeSpec struct {
	ID        string            `yaml:"id"`
	Name      string            `yaml:"name"`
	Component string            `yaml:"component"`
	Inputs    map[string]string `yaml:"inputs,omitempty"`
	Config    nodeConfig        `yaml:"config,omitempty"`
}

type nodeConfig struct {
	WaitTimeout   string  `yaml:"wait_timeout,omitempty"`
	UndoComponent *string `yaml:"undo_component,omitempty"`
}

type linkSpec struct {
	From    string         `yaml:"from"`
	To      string         `yaml:"to"`
	OnError *bool          `yaml:"on_error,omitempty"`
	When    *conditionSpec `yaml:"when,omitempty"`
}

type conditionSpec struct {
	Output string `yaml:"output"`
	Equals *bool  `yaml:"equals"`
}

type resolvedGraph struct {
	extended   bool
	components map[string]componentBinding
	undos      map[string]componentBinding
	incoming   map[string][]linkSpec
	failures   map[string]string
	ancestors  map[string]map[string]bool
	outgoing   map[string][]linkSpec
}

func compile(in intent, resolve func(string) (componentBinding, error)) (bundle, workflowSource, error) {
	var spec graphSpec
	switch {
	case in.Kind == "review" && in.Graph == nil:
		spec = reviewGraph(in.WaitTimeout)
	case in.Kind == "graph" && in.Graph != nil && in.WaitTimeout == "":
		spec = *in.Graph
	default:
		return bundle{}, workflowSource{}, problem("invalid_intent", "use kind review with optional wait_timeout, or kind graph with a graph")
	}
	resolved, err := resolveGraph(spec, resolve, in.SchemaVersion == 2)
	if err != nil {
		return bundle{}, workflowSource{}, err
	}
	return assemble(in, spec, resolved)
}

func resolveGraph(spec graphSpec, resolve func(string) (componentBinding, error), extended bool) (resolvedGraph, error) {
	g := resolvedGraph{extended: extended}
	if len(spec.Steps) == 0 || len(spec.Steps) > maxGraphSteps || len(spec.Inputs) > maxGraphSteps {
		return g, problem("invalid_graph", "graph requires 1–%d steps and at most %d inputs", maxGraphSteps, maxGraphSteps)
	}
	for _, key := range slices.Sorted(maps.Keys(spec.Inputs)) {
		supported := spec.Inputs[key] == "string" || extended && spec.Inputs[key] == "boolean"
		if !fieldName.MatchString(key) || !supported {
			return g, problem("invalid_mapping", "input %q requires a portable field name and a string type (boolean also allowed in schema 2)", key)
		}
	}
	g.components = make(map[string]componentBinding, len(spec.Steps))
	for _, node := range spec.Steps {
		if !identifier.MatchString(node.ID) || len(node.Name) == 0 || len(node.Name) > 100 {
			return g, problem("invalid_graph", "every graph step requires a valid id and name")
		}
		// The runtime uses Variables["inputs"] for workflow inputs.
		if node.ID == "inputs" {
			return g, problem("invalid_graph", "step id inputs is reserved by V1")
		}
		if _, seen := g.components[node.ID]; seen {
			return g, problem("invalid_graph", "duplicate graph step %s", node.ID)
		}
		b, err := resolve(node.Component)
		if err != nil {
			return g, err
		}
		g.components[node.ID] = b
	}
	if err := g.resolveTransitions(spec, extended); err != nil {
		return g, err
	}
	return g, g.resolveUndos(spec, resolve)
}

func (g resolvedGraph) sourceType(spec graphSpec, step, source string) string {
	parts := strings.Split(source, ".")
	if len(parts) == 3 && parts[0] == "workflow" && parts[1] == "inputs" {
		return spec.Inputs[parts[2]]
	}
	if len(parts) == 4 && parts[0] == "steps" && parts[2] == "outputs" {
		if g.ancestors[step][parts[1]] {
			return g.components[parts[1]].component.Outputs[parts[3]]
		}
	}
	return ""
}

func assemble(in intent, spec graphSpec, g resolvedGraph) (bundle, workflowSource, error) {
	workflow := workflowHeader(in)
	workflow.Initial = spec.Initial
	b := bundle{inputs: spec.Inputs, signals: make(map[string]map[string]string)}
	refs, bindings := map[string]bool{}, map[string]bool{}
	for _, node := range spec.Steps {
		binding := g.components[node.ID]
		step, err := compileStep(spec, g, node, binding.component)
		if err != nil {
			return bundle{}, workflowSource{}, err
		}
		workflow.Steps = append(workflow.Steps, step)
		if len(g.outgoing[node.ID]) == 0 {
			workflow.Finals = append(workflow.Finals, node.ID)
		}
		if step.Wait != nil {
			b.signals[node.ID] = binding.component.Outputs
		} else if !bindings[step.Handler] {
			b.handlers = append(b.handlers, binding.handler)
			bindings[step.Handler] = true
		}
		if undo, ok := g.undos[node.ID]; ok {
			if workflow.Compensation == nil {
				workflow.Compensation = &compensationSource{}
			}
			workflow.Compensation.Steps = append(workflow.Compensation.Steps, undoSource{StepID: node.ID, Handler: undo.component.Handler})
			b.handlers = append(b.handlers, undo.handler)
			refs[*node.Config.UndoComponent] = true
		}
		refs[node.Component] = true
	}

	for _, link := range spec.Transitions {
		edge := edgeSource{From: link.From, To: link.To, OnError: link.OnError != nil}
		if link.When != nil {
			edge.Condition = fmt.Sprintf("steps.%s.outputs.%s == %t", link.From, link.When.Output, *link.When.Equals)
		}
		workflow.Transitions = append(workflow.Transitions, edge)
	}
	b.info.Components = slices.Sorted(maps.Keys(refs))
	return b, workflow, nil
}

func compileStep(spec graphSpec, g resolvedGraph, node nodeSpec, component Component) (stepSource, error) {
	step := stepSource{
		ID: node.ID, Name: node.Name, Type: component.Kind, Handler: component.Handler,
		Outputs: outputDeclarations(component.Outputs),
	}
	if len(node.Inputs) != len(component.Inputs) {
		return step, problem("invalid_mapping", "step %s requires exactly the declared component inputs", node.ID)
	}
	step.Inputs = make(map[string]string, len(node.Inputs))
	for _, port := range slices.Sorted(maps.Keys(component.Inputs)) {
		source := node.Inputs[port]
		// The frozen template evaluator produces text. Schema 2 allows the
		// application binding to decode canonical boolean text at its boundary.
		kind := component.Inputs[port]
		supported := kind == "string" || (g.extended && kind == "boolean")
		if !supported || !fieldName.MatchString(port) || g.sourceType(spec, node.ID, source) != kind {
			return step, problem("invalid_mapping", "step %s input %s requires a matching workflow input or ancestor %s output, got %q", node.ID, port, kind, source)
		}
		step.Inputs[port] = "{{" + source + "}}"
	}

	if component.Kind == "signal" {
		wait, err := normalizeTimeout(node.Config.WaitTimeout)
		if err != nil {
			return step, fmt.Errorf("step %s wait_timeout %q: %w", node.ID, node.Config.WaitTimeout, err)
		}
		step.Wait = map[string]string{"signal_name": node.ID, "timeout": wait.String(), "timeout_action": "fail"}
	} else {
		if node.Config.WaitTimeout != "" {
			return step, problem("invalid_graph", "only signal steps accept wait_timeout")
		}
		step.Timeout = component.Timeout
		if component.MaxAttempts > 1 {
			step.Retry = &retrySource{Attempts: component.MaxAttempts, Backoff: "immediate", RetryableErrors: []string{"handler_error"}}
		}
	}
	return step, nil
}
