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
	WaitTimeout string `yaml:"wait_timeout,omitempty"`
}

type linkSpec struct {
	From string         `yaml:"from"`
	To   string         `yaml:"to"`
	When *conditionSpec `yaml:"when,omitempty"`
}

type conditionSpec struct {
	Output string `yaml:"output"`
	Equals *bool  `yaml:"equals"`
}

type resolvedGraph struct {
	components map[string]componentBinding
	parent     map[string]string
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
	resolved, err := resolveGraph(spec, resolve)
	if err != nil {
		return bundle{}, workflowSource{}, err
	}
	return assemble(in, spec, resolved)
}

func resolveGraph(spec graphSpec, resolve func(string) (componentBinding, error)) (resolvedGraph, error) {
	var g resolvedGraph
	if len(spec.Steps) == 0 || len(spec.Steps) > maxGraphSteps || len(spec.Inputs) > maxGraphSteps {
		return g, problem("invalid_graph", "graph requires 1–%d steps and at most %d inputs", maxGraphSteps, maxGraphSteps)
	}
	for _, key := range slices.Sorted(maps.Keys(spec.Inputs)) {
		if !fieldName.MatchString(key) || spec.Inputs[key] != "string" {
			return g, problem("invalid_mapping", "workflow inputs require portable names and string type")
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
	return g, g.resolveTransitions(spec)
}

func (g *resolvedGraph) resolveTransitions(spec graphSpec) error {
	if len(spec.Transitions) != len(spec.Steps)-1 {
		return problem("invalid_graph", "fixture graph requires one incoming transition per non-initial step")
	}
	if _, ok := g.components[spec.Initial]; !ok {
		return problem("invalid_graph", "initial step is missing")
	}
	g.parent = make(map[string]string, len(spec.Transitions))
	g.outgoing = make(map[string][]linkSpec, len(spec.Transitions))
	for _, link := range spec.Transitions {
		_, hasFrom := g.components[link.From]
		_, hasTo := g.components[link.To]
		if !hasFrom || !hasTo || link.To == spec.Initial || g.parent[link.To] != "" {
			return problem("invalid_graph", "a transition has an unknown endpoint or would introduce a join")
		}
		g.parent[link.To] = link.From
		g.outgoing[link.From] = append(g.outgoing[link.From], link)
	}

	for _, node := range spec.Steps {
		if err := g.checkRoutes(node.ID); err != nil {
			return err
		}
		current := node.ID
		for i := 0; i < len(spec.Steps) && current != spec.Initial; i++ {
			current = g.parent[current]
		}
		if current != spec.Initial {
			return problem("invalid_graph", "step %s is unreachable or cyclic", node.ID)
		}
	}
	return nil
}

func (g resolvedGraph) checkRoutes(id string) error {
	links := g.outgoing[id]
	if len(links) == 0 || (len(links) == 1 && links[0].When == nil) {
		return nil
	}
	if len(links) == 2 && links[0].When != nil && links[1].When != nil {
		a, b := links[0].When, links[1].When
		if a.Output == b.Output && g.components[id].component.Outputs[a.Output] == "boolean" &&
			a.Equals != nil && b.Equals != nil && *a.Equals != *b.Equals {
			return nil
		}
	}
	return problem("invalid_graph", "step %s requires one unconditional route or both outcomes of one boolean output", id)
}

func (g resolvedGraph) sourceType(spec graphSpec, step, source string) string {
	parts := strings.Split(source, ".")
	if len(parts) == 3 && parts[0] == "workflow" && parts[1] == "inputs" {
		return spec.Inputs[parts[2]]
	}
	if len(parts) == 4 && parts[0] == "steps" && parts[2] == "outputs" {
		for parent := g.parent[step]; parent != ""; parent = g.parent[parent] {
			if parent == parts[1] {
				return g.components[parent].component.Outputs[parts[3]]
			}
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
		refs[node.Component] = true
	}

	for _, link := range spec.Transitions {
		edge := edgeSource{From: link.From, To: link.To}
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
		// V1 renders templates as strings. A boolean output can supply a
		// transition condition, but must not be passed as a typed input.
		if component.Inputs[port] != "string" || g.sourceType(spec, node.ID, source) != "string" {
			return step, problem("invalid_mapping", "step %s input %s requires a matching workflow input or ancestor string output, got %q", node.ID, port, source)
		}
		step.Inputs[port] = "{{" + source + "}}"
	}

	if component.Kind == "signal" {
		wait, err := normalizeTimeout(node.Config.WaitTimeout)
		if err != nil {
			return step, err
		}
		step.Wait = map[string]string{"signal_name": node.ID, "timeout": wait.String(), "timeout_action": "fail"}
	} else {
		if node.Config.WaitTimeout != "" {
			return step, problem("invalid_graph", "only signal steps accept wait_timeout")
		}
		step.Timeout = component.Timeout
	}
	return step, nil
}
