package foundation

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/authoring/workspace"
	"github.com/awis/awis/sdk"
)

const lockName = "foundation.lock.json"

type plan struct {
	SchemaVersion int             `json:"schema_version"`
	ID            string          `json:"id"`
	Version       string          `json:"version"`
	Name          string          `json:"name"`
	Inputs        map[string]Port `json:"inputs"`
	Initial       string          `json:"initial"`
	Steps         []step          `json:"steps"`
	Transitions   []transition    `json:"transitions"`
}

type step struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Component string            `json:"component"`
	Inputs    map[string]string `json:"inputs,omitempty"`
}

type transition struct {
	From string     `json:"from"`
	To   string     `json:"to"`
	When *condition `json:"when,omitempty"`
}

type condition struct {
	Output string `json:"output"`
	Equals *bool  `json:"equals"`
}

// Approval comes from trusted host code. Application metadata cannot supply it.
type Approval struct {
	ContractSHA256 string
	Handler        sdk.StepHandler
}

type Trust struct {
	Namespace            string
	ImplementationSHA256 string
	Approvals            map[string]Approval
}

type dependency struct {
	Ref            string `json:"ref"`
	ContractSHA256 string `json:"contract_sha256"`
	HandlerID      string `json:"handler_id"`
}

type Lock struct {
	SchemaVersion int    `json:"schema_version"`
	Namespace     string `json:"namespace"`
	Profile       string `json:"profile"`
	PlanSHA256    string `json:"plan_sha256"`
	authoring.PackageInfo
	Dependencies []dependency `json:"dependencies"`
}

type Package struct {
	lock           Lock
	files          map[string][]byte
	definition     *sdk.WorkflowDefinition
	handlers       []sdk.StepHandler
	plan           plan
	operations     map[string]Operation
	implementation string
}

func (p Package) Info() Lock {
	result := p.lock
	result.Components = slices.Clone(result.Components)
	result.Dependencies = slices.Clone(result.Dependencies)
	return result
}

// Build validates semantic ports and lowers to the existing compiler,
// which checks graph topology, routes and ancestry.
func Build(manifestRaw, planRaw []byte, trust Trust) (Package, error) {
	catalog, err := Discover(manifestRaw)
	if err != nil {
		return Package{}, err
	}
	if catalog.Namespace != trust.Namespace || !digestRE.MatchString(trust.ImplementationSHA256) {
		return Package{}, problem("untrusted_catalog", "a trusted namespace and implementation identity are required")
	}
	var spec plan
	if err := decode(planRaw, &spec, "invalid_plan"); err != nil {
		return Package{}, err
	}
	if spec.SchemaVersion != 1 || !nameRE.MatchString(spec.ID) || !validVersion(spec.Version) ||
		!validPorts(spec.Inputs, false) || len(spec.Steps) == 0 || len(spec.Steps) > maxSteps || len(spec.Transitions) >= maxSteps {
		return Package{}, problem("invalid_plan", "provide schema version 1, 1–16 steps, at most 15 transitions and string inputs")
	}

	byRef := make(map[string]Operation, len(catalog.Operations))
	for _, operation := range catalog.Operations {
		byRef[operation.Ref] = operation
	}
	bindings := make(map[string]authoring.ApplicationComponent)
	byStep := make(map[string]Operation, len(spec.Steps))
	versions := make(map[string]string)
	for i, s := range spec.Steps {
		c, ok := byRef[s.Component]
		if !ok {
			return Package{}, problem("unresolved_component", "step %d requires an exact reference found in discovery", i+1)
		}
		if prior := versions[c.ID]; prior != "" && prior != c.Version {
			return Package{}, problem("version_conflict", "composition selects multiple versions of %s", c.ID)
		}
		versions[c.ID] = c.Version
		byStep[s.ID] = c
		if _, found := bindings[c.Ref]; found {
			continue
		}
		approval := trust.Approvals[c.Ref]
		if approval.ContractSHA256 != c.SHA256 || approval.Handler == nil {
			return Package{}, problem("untrusted_component", "%s requires approval of this exact contract digest", c.Ref)
		}
		id := catalog.Namespace + "." + c.Ref
		bindings[c.Ref] = authoring.ApplicationComponent{
			Contract: authoring.Component{ID: c.ID, Version: c.Version, Kind: "native", Handler: id,
				Inputs: shapes(c.Inputs), Outputs: shapes(c.Outputs), Effect: c.Effect, Timeout: c.Timeout, MaxAttempts: c.Attempts},
			Handler: boundHandler{id, approval.Handler},
		}
	}

	intent, err := lower(spec)
	if err != nil {
		return Package{}, err
	}
	def, handlers, info, files, err := authoring.CompileApplicationPackage(intent, catalog.Namespace, bindings)
	if err != nil {
		return Package{}, err
	}
	for _, s := range spec.Steps {
		for _, key := range slices.Sorted(maps.Keys(s.Inputs)) {
			// The compiler has already checked the source syntax, port and ancestry.
			parts := strings.Split(s.Inputs[key], ".")
			port := spec.Inputs[parts[len(parts)-1]]
			if len(parts) == 4 {
				port = byStep[parts[1]].Outputs[parts[3]]
			}
			if port != byStep[s.ID].Inputs[key] {
				return Package{}, problem("semantic_mismatch", "step %s input %s requires a port with the declared meaning", s.ID, key)
			}
		}
	}

	canonical, err := json.Marshal(spec)
	if err != nil {
		return Package{}, err
	}
	canonical = append(canonical, '\n')
	files["composition.json"] = canonical
	lock := Lock{SchemaVersion: 1, Namespace: catalog.Namespace, Profile: Profile, PlanSHA256: digest(canonical), PackageInfo: info}
	for _, ref := range info.Components {
		lock.Dependencies = append(lock.Dependencies, dependency{ref, byRef[ref].SHA256, bindings[ref].Contract.Handler})
	}
	lockBytes, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return Package{}, err
	}
	files[lockName] = append(lockBytes, '\n')
	return Package{lock, files, def, handlers, spec, byStep, trust.ImplementationSHA256}, nil
}

type boundHandler struct {
	id string
	sdk.StepHandler
}

func (h boundHandler) ID() string { return h.id }

func shapes(ports map[string]Port) map[string]string {
	result := make(map[string]string, len(ports))
	for name, port := range ports {
		result[name] = port.Type
	}
	return result
}

func lower(spec plan) ([]byte, error) {
	type graph struct {
		Inputs      map[string]string `json:"inputs"`
		Initial     string            `json:"initial"`
		Steps       []step            `json:"steps"`
		Transitions []transition      `json:"transitions,omitempty"`
	}
	return json.Marshal(struct {
		SchemaVersion int    `json:"schema_version"`
		Kind          string `json:"kind"`
		ID            string `json:"id"`
		Version       string `json:"version"`
		Name          string `json:"name"`
		Graph         graph  `json:"graph"`
	}{1, "graph", spec.ID, spec.Version, spec.Name,
		graph{shapes(spec.Inputs), spec.Initial, spec.Steps, spec.Transitions}})
}

// Publish writes the existing compiler artifacts and semantic lock atomically.
func (p Package) Publish(ctx context.Context, ws *workspace.Workspace, directory string) error {
	return ws.Publish(ctx, directory, p.files)
}

// Verify compares required files against regenerated artifacts. Execution uses
// this compiled snapshot, so later file edits cannot affect the run.
func (p Package) Verify(ctx context.Context, ws *workspace.Workspace, directory string) error {
	if p.definition == nil {
		return problem("invalid_package", "a compiled composition is required")
	}
	for _, name := range slices.Sorted(maps.Keys(p.files)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		actual, err := ws.Read(directory + "/" + name)
		if err != nil {
			return err
		}
		if !bytes.Equal(actual, p.files[name]) {
			return problem("invalid_package", "%s differs from the regenerated package", name)
		}
	}
	return nil
}
