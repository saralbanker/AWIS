package authoring

import "maps"

// The engine runs the plan in reverse declaration order, supplying the
// recorded forward outputs (not rendered strings). For now require a single
// chain in execution order, without competing error or success routes.
func (g *resolvedGraph) resolveUndos(spec graphSpec, resolve func(string) (componentBinding, error)) error {
	used := map[string]bool{}
	for _, node := range spec.Steps {
		used[node.Component] = true
	}
	for _, node := range spec.Steps {
		if node.Config.UndoComponent == nil {
			continue
		}
		id := node.ID
		ref := *node.Config.UndoComponent
		forward := g.components[id].component
		if !g.extended || forward.Kind != "native" || forward.Effect != "simulated" || len(forward.Outputs) == 0 {
			return problem("invalid_compensation", "step %s requires a schema 2 simulated native operation with recorded outputs for undo", id)
		}
		if ref == "" || used[ref] {
			return problem("invalid_compensation", "step %s requires a distinct exact undo component, got %q", id, ref)
		}
		if g.undos == nil {
			if !g.orderedChain(spec) {
				return problem("invalid_compensation", "step %s requires a single success chain in step order without branches or error routes", id)
			}
			g.undos = map[string]componentBinding{}
		}
		undo, err := resolve(ref)
		if err != nil {
			return err
		}
		c := undo.component
		// V1 uses the native runner's 30s default, one attempt, and ignores
		// the undo result. Reject a declaration that would imply otherwise.
		if c.Kind != "native" || c.Effect != "simulated" || c.MaxAttempts != 1 || c.Timeout != "30s" || len(c.Outputs) != 0 || !maps.Equal(c.Inputs, forward.Outputs) {
			return problem("invalid_compensation", "step %s undo %s needs the exact forward outputs as inputs, no results, simulated effect, one attempt and the 30s native default", id, ref)
		}
		used[ref] = true
		g.undos[id] = undo
	}
	return nil
}

func (g resolvedGraph) orderedChain(spec graphSpec) bool {
	if spec.Initial != spec.Steps[0].ID || len(g.failures) != 0 || len(spec.Transitions) != len(spec.Steps)-1 {
		return false
	}
	for i := 1; i < len(spec.Steps); i++ {
		edges := g.outgoing[spec.Steps[i-1].ID]
		if len(edges) != 1 || edges[0].When != nil || edges[0].To != spec.Steps[i].ID {
			return false
		}
	}
	return true
}
