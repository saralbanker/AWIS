package workflowgen

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
)

// SimulationAdapter writes trusted adapter glue for a rendered package.
// Values and behavior are supplied separately as data to the qualification
// harness. Only validated method, type and field identifiers enter Go source.
func (p *Package) SimulationAdapter() []byte {
	var out bytes.Buffer
	fmt.Fprintln(&out, "package workflow\nimport (\"github.com/awis/awis/sdk\"; \"github.com/awis/awis/internal/qualification\")\ntype simulatedAdapter struct { *qualification.Simulation }")
	for _, st := range p.spec.NativeSteps() {
		name := goName(st.ID)
		fmt.Fprintf(&out, "func (a simulatedAdapter) %s(sc sdk.StepContext, in %sInput) (out %sOutput, err error) {\n", name, name, name)
		fmt.Fprintf(&out, "values, err := a.Call(%q, sc, map[string]any{", st.ID)
		for _, port := range slices.Sorted(maps.Keys(st.Inputs)) {
			fmt.Fprintf(&out, "%q: in.%s,", port, goName(port))
		}
		fmt.Fprintln(&out, "}, false); _ = values; if err != nil { return out, err }")
		for _, port := range slices.Sorted(maps.Keys(st.Outputs)) {
			fmt.Fprintf(&out, "out.%s = values[%q].(%s)\n", goName(port), port, goType(st.Outputs[port]))
		}
		fmt.Fprintln(&out, "return out, nil\n}")
	}
	for _, st := range p.spec.UndoSteps() {
		name := goName(st.ID)
		fmt.Fprintf(&out, "func (a simulatedAdapter) Undo%s(sc sdk.StepContext, out %sOutput) error {\n", name, name)
		fmt.Fprintf(&out, "_, err := a.Call(%q, sc, map[string]any{", st.UndoID())
		for _, port := range slices.Sorted(maps.Keys(st.Outputs)) {
			fmt.Fprintf(&out, "%q: out.%s,", port, goName(port))
		}
		fmt.Fprintln(&out, "}, true); return err\n}")
	}
	return out.Bytes()
}
