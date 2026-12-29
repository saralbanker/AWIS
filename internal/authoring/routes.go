package authoring

import "maps"

// resolveTransitions validates the subset whose predecessors are guaranteed
// to settle before a step runs. The engine's all-parent gate cannot join
// alternatives when the unchosen parent never completes.
func (g *resolvedGraph) resolveTransitions(spec graphSpec, extended bool) error {
	if _, ok := g.components[spec.Initial]; !ok {
		return problem("invalid_graph", "initial step %q is missing", spec.Initial)
	}
	if len(spec.Transitions) > 2*maxGraphSteps {
		return problem("invalid_graph", "at most %d transitions are supported", 2*maxGraphSteps)
	}
	g.incoming = map[string][]linkSpec{}
	g.outgoing = map[string][]linkSpec{}
	g.failures = map[string]string{}
	seen := map[[2]string]bool{}
	for _, link := range spec.Transitions {
		_, from := g.components[link.From]
		_, to := g.components[link.To]
		key := [2]string{link.From, link.To}
		if !from || !to || link.To == spec.Initial || seen[key] {
			return problem("invalid_graph", "route %q to %q must be distinct, use known steps and never enter the initial step", link.From, link.To)
		}
		seen[key] = true
		g.incoming[link.To] = append(g.incoming[link.To], link)
		if link.OnError != nil {
			if !extended || !*link.OnError || link.When != nil || g.failures[link.From] != "" {
				return problem("invalid_graph", "route %s to %s requires schema 2 and one unconditional on_error: true target per origin", link.From, link.To)
			}
			g.failures[link.From] = link.To
		} else {
			g.outgoing[link.From] = append(g.outgoing[link.From], link)
		}
	}
	if err := g.resolveAncestors(spec); err != nil {
		return err
	}
	joins := map[string]string{}
	for _, node := range spec.Steps {
		id := node.ID
		if target := g.failures[id]; target != "" {
			from, to := g.components[id].component, g.components[target].component
			if from.Kind != "native" || from.Effect != "pure" || len(g.outgoing[id]) == 0 || to.Kind != "native" ||
				len(g.incoming[target]) != 1 || len(g.outgoing[target]) != 0 || g.failures[target] != "" {
				return problem("invalid_graph", "error route %s to %s needs a pure native origin with a success path and a dedicated native terminal", id, target)
			}
		}
		links := g.outgoing[id]
		switch {
		case len(links) == 0, len(links) == 1 && links[0].When == nil:
		case len(links) == 2 && g.binaryChoice(id, links):
		case extended && len(links) >= 2 && links[0].When == nil:
			join, err := g.forkJoin(id, links)
			if err != nil {
				return err
			}
			joins[join] = id
		default:
			return problem("invalid_graph", "step %s requires one unconditional route or both outcomes of one boolean output", id)
		}
	}
	for _, node := range spec.Steps {
		if len(g.incoming[node.ID]) > 1 && joins[node.ID] == "" {
			return problem("invalid_graph", "step %s would introduce a join without a matching unconditional fork", node.ID)
		}
	}
	return nil
}

func (g resolvedGraph) binaryChoice(id string, links []linkSpec) bool {
	a, b := links[0].When, links[1].When
	return a != nil && b != nil && a.Output == b.Output && g.components[id].component.Outputs[a.Output] == "boolean" &&
		a.Equals != nil && b.Equals != nil && *a.Equals != *b.Equals
}

// Each arm is a nonempty linear sequence of pure native operations. Its
// first multi-parent successor must be the common join. Branches can run
// concurrently, including a sibling whose result will never be settled.
func (g resolvedGraph) forkJoin(id string, links []linkSpec) (string, error) {
	if len(links) > 4 {
		return "", problem("invalid_graph", "fork %s has %d arms; use 2–4", id, len(links))
	}
	var join string
	for _, arm := range links {
		if arm.When != nil || len(g.incoming[arm.To]) != 1 {
			return "", problem("invalid_graph", "fork %s requires distinct unconditional arms before the join", id)
		}
		at := arm.To
		for len(g.incoming[at]) == 1 {
			c := g.components[at].component
			next := g.outgoing[at]
			if c.Kind != "native" || c.Effect != "pure" || len(next) != 1 || next[0].When != nil || g.failures[at] != "" {
				return "", problem("invalid_graph", "fork %s arm at %s needs a pure native step with one unconditional successor and no error route", id, at)
			}
			at = next[0].To
		}
		if len(g.incoming[at]) != len(links) || join != "" && join != at {
			return "", problem("invalid_graph", "all %d arms of %s must converge at one exclusive all-parent join, got %s", len(links), id, at)
		}
		join = at
	}
	return join, nil
}

// A failed step has no output. Its error handler can read successful
// ancestors, including those on all arms of a validated join.
func (g *resolvedGraph) resolveAncestors(spec graphSpec) error {
	g.ancestors = map[string]map[string]bool{}
	visiting := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if visiting[id] {
			return problem("invalid_graph", "cycle through step %s", id)
		}
		if g.ancestors[id] != nil {
			return nil
		}
		if id != spec.Initial && len(g.incoming[id]) == 0 {
			return problem("invalid_graph", "step %s is unreachable from %s", id, spec.Initial)
		}
		visiting[id] = true
		done := map[string]bool{}
		for _, link := range g.incoming[id] {
			if err := visit(link.From); err != nil {
				return err
			}
			maps.Copy(done, g.ancestors[link.From])
			if link.OnError == nil {
				done[link.From] = true
			}
		}
		visiting[id] = false
		g.ancestors[id] = done
		return nil
	}
	for _, node := range spec.Steps {
		if err := visit(node.ID); err != nil {
			return err
		}
	}
	return nil
}
