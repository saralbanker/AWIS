package workflowgen

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
)

var (
	ErrBase    = errors.New("requirements base mismatch")
	ErrVersion = errors.New("workflow identity conflict")
	ErrChange  = errors.New("invalid change")
)

// A change carries full replacements for selected parts of one exact base.
// Adding, removing or reordering steps uses a complete new specification.
type change struct {
	InputTypes   map[string]string `json:"input_types,omitempty"`
	BaseSHA256   string            `json:"base_sha256"`
	Version      string            `json:"version"`
	Name         *string           `json:"name,omitempty"`
	Inputs       []string          `json:"inputs,omitempty"`
	ReplaceSteps []step            `json:"replace_steps,omitempty"`
	Routes       []route           `json:"routes,omitempty"`
}

// Evolve materializes a self-contained new specification. Always re-enter
// Build so deltas cannot bypass size, compiler or render checks.
func (p *Package) Evolve(raw []byte) ([]byte, *Package, error) {
	var c change
	if err := decodeStrict(raw, &c); err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrChange, err)
	}
	if c.BaseSHA256 != p.RequirementsSHA256 {
		return nil, nil, fmt.Errorf("%w: change expects %q; observed %s. Review the exact base before updating the guard", ErrBase, c.BaseSHA256, p.RequirementsSHA256)
	}
	if c.Version == p.Version || c.Version == "" {
		return nil, nil, fmt.Errorf("%w: choose a distinct version for %s@%s", ErrVersion, p.ID, p.Version)
	}
	s := p.spec
	s.Version = c.Version
	if c.Name != nil {
		s.Name = *c.Name
	}
	if c.Inputs != nil {
		s.Inputs = c.Inputs
	}
	if c.InputTypes != nil {
		s.InputTypes = c.InputTypes
	}
	if s.Inputs == nil {
		s.Inputs = []string{}
	}
	if c.Routes != nil {
		if len(c.Routes) == 0 && len(s.Steps) > 1 {
			return nil, nil, fmt.Errorf("%w: provide the complete route list for %d steps", ErrChange, len(s.Steps))
		}
		s.Routes = c.Routes
	}
	s.Steps = slices.Clone(s.Steps)
	index := map[string]int{}
	for i, old := range s.Steps {
		index[old.ID] = i
	}
	for _, replacement := range c.ReplaceSteps {
		i, ok := index[replacement.ID]
		if !ok {
			return nil, nil, fmt.Errorf("%w: replace_steps requires distinct existing IDs, got %q; use a full specification for graph membership changes", ErrChange, replacement.ID)
		}
		s.Steps[i] = replacement
		delete(index, replacement.ID)
	}
	// Validate explicit empty declarations before omitempty erases them.
	if err := s.validate(); err != nil {
		return nil, nil, fmt.Errorf("proposed requirements: %w: %w", ErrRequirements, err)
	}
	requirements, err := document(s)
	if err != nil {
		return nil, nil, err
	}
	next, err := Build(requirements)
	if err != nil {
		return nil, nil, fmt.Errorf("proposed requirements: %w", err)
	}
	return requirements, next, nil
}

type Impact struct {
	Base       Identity          `json:"base"`
	Next       Report            `json:"next"`
	Changed    []string          `json:"changed,omitempty"`
	Operations []OperationChange `json:"operation_changes,omitempty"`
	Unchanged  []string          `json:"unchanged_steps,omitempty"`
	Review     string            `json:"review"`
}

type OperationChange struct {
	ID      string   `json:"id"`
	Changed []string `json:"changed"`
	Before  *step    `json:"before,omitempty"`
	After   *step    `json:"after,omitempty"`
}

// Compare checks versions and reports declared changes independently of the
// compiler fingerprint. It makes no claims about application semantics.
func (p *Package) Compare(next *Package, dir string) (Impact, error) {
	if p.ID != next.ID || p.Namespace != next.Namespace || p.Version == next.Version {
		return Impact{}, fmt.Errorf("%w: expected %s/%s with a version other than %s; got %s/%s@%s", ErrVersion, p.Namespace, p.ID, p.Version, next.Namespace, next.ID, next.Version)
	}
	r := Impact{Base: p.Identity, Next: next.Report(dir), Review: "Rebind version-specific Go types. Review policy and providers even for unchanged steps. Rebuild and run both versions before admitting retained work."}
	a, b := p.spec, next.spec
	if a.SchemaVersion != b.SchemaVersion {
		r.Changed = append(r.Changed, "schema_version")
	}
	if a.Name != b.Name {
		r.Changed = append(r.Changed, "name")
	}
	if !slices.Equal(a.Inputs, b.Inputs) || !maps.Equal(a.InputTypes, b.InputTypes) {
		r.Changed = append(r.Changed, "workflow_inputs")
	}
	if !slices.EqualFunc(a.Steps, b.Steps, func(a, b step) bool { return a.ID == b.ID }) {
		r.Changed = append(r.Changed, "step_sequence")
	}
	if !reflect.DeepEqual(a.Routes, b.Routes) {
		r.Changed = append(r.Changed, "routes")
	}
	if p.WorkflowSHA256 != next.WorkflowSHA256 {
		r.Changed = append(r.Changed, "workflow_sha256")
	}
	old, newer := map[string]*step{}, map[string]*step{}
	var ids []string
	for i, s := range a.Steps {
		old[s.ID] = &a.Steps[i]
		ids = append(ids, s.ID)
	}
	for i, s := range b.Steps {
		newer[s.ID] = &b.Steps[i]
		if old[s.ID] == nil {
			ids = append(ids, s.ID)
		}
	}
	for _, id := range ids {
		prev, cur := old[id], newer[id]
		changes := stepChanges(prev, cur)
		if len(changes) == 0 {
			r.Unchanged = append(r.Unchanged, id)
		} else {
			r.Operations = append(r.Operations, OperationChange{id, changes, prev, cur})
		}
	}
	return r, nil
}

func stepChanges(old, next *step) []string {
	if old == nil {
		return []string{"added"}
	}
	if next == nil {
		return []string{"removed"}
	}
	var fields []string
	if !reflect.DeepEqual(old.WaitTimeout, next.WaitTimeout) || old.NativeTimeout() != next.NativeTimeout() || old.Attempts() != next.Attempts() {
		fields = append(fields, "execution_policy")
	}
	if !maps.Equal(old.inputKinds, next.inputKinds) {
		fields = append(fields, "input_types")
	}
	if !reflect.DeepEqual(old.Compensate, next.Compensate) {
		fields = append(fields, "compensation")
	}
	if old.Effect != next.Effect {
		fields = append(fields, "effect")
	}
	if !maps.Equal(old.Inputs, next.Inputs) {
		if !slices.Equal(slices.Sorted(maps.Keys(old.Inputs)), slices.Sorted(maps.Keys(next.Inputs))) {
			fields = append(fields, "input_ports")
		}
		fields = append(fields, "selectors")
	}
	if !maps.Equal(old.Outputs, next.Outputs) {
		fields = append(fields, "outputs")
	}
	return fields
}
