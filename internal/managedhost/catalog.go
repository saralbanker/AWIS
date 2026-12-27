package managedhost

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/validate"
	"github.com/awis/awis/sdk"
)

type definitionKey struct {
	id      string
	version sdk.SemVer
}

func (k definitionKey) String() string { return k.id + "@" + string(k.version) }

type approvedVersion struct {
	key          definitionKey
	namespace    string
	raw          []byte
	provenance   []byte
	admit        bool
	steps        map[string]core.Step
	finalSteps   []string
	compensation []core.CompensationStep
}

func qualifyCatalog(cfg Config) (map[definitionKey]*approvedVersion, map[string]sdk.StepHandler, error) {
	if len(cfg.Versions) == 0 {
		return nil, nil, errors.New("at least one approved version is required")
	}
	handlers := make(map[string]sdk.StepHandler, len(cfg.Handlers))
	for _, handler := range cfg.Handlers {
		if nilHandler(handler) {
			return nil, nil, errors.New("nil native handler")
		}
		id := handler.ID()
		if !handlerIdentifier(id) || handlers[id] != nil {
			return nil, nil, fmt.Errorf("empty, invalid, or duplicate native handler ID %q", id)
		}
		handlers[id] = handler
	}

	catalog := make(map[definitionKey]*approvedVersion, len(cfg.Versions))
	used := make(map[string]bool)
	for _, version := range cfg.Versions {
		entry, required, err := qualifyVersion(version)
		if err != nil {
			return nil, nil, fmt.Errorf("%s@%s: %w", version.Definition.ID, version.Definition.Version, err)
		}
		if catalog[entry.key] != nil {
			return nil, nil, fmt.Errorf("duplicate approved definition %s", entry.key)
		}
		for _, id := range required {
			if handlers[id] == nil {
				return nil, nil, fmt.Errorf("%s: missing native handler %q", entry.key, id)
			}
			used[id] = true
		}
		catalog[entry.key] = entry
	}
	for id := range handlers {
		if !used[id] {
			return nil, nil, fmt.Errorf("native handler %q is outside the approved inventory", id)
		}
	}
	return catalog, handlers, nil
}

func qualifyVersion(version Version) (*approvedVersion, []string, error) {
	def := version.Definition
	if def.SchemaVersion != 1 || !identifier(def.ID) || !identifier(def.Namespace) ||
		!identifier(string(def.Version)) {
		return nil, nil, errors.New("unsupported definition schema or incomplete row identity")
	}
	if issues := validate.Validate(def); len(issues) != 0 {
		return nil, nil, fmt.Errorf("invalid workflow definition: %s: %s", issues[0].Code, issues[0].Message)
	}

	required, err := nativeInventory(def)
	if err != nil {
		return nil, nil, err
	}
	expectedHandlers := slices.Clone(version.RequiredHandlers)
	slices.Sort(expectedHandlers)
	if !slices.Equal(required, expectedHandlers) {
		return nil, nil, fmt.Errorf("required handler inventory differs: graph requires %v, release declares %v", required, expectedHandlers)
	}
	if err := verifyIdentity(version.Expected, version.Bound); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(def)
	if err != nil {
		return nil, nil, fmt.Errorf("serialize approved definition: %w", err)
	}
	if err := verifyJSON(raw); err != nil {
		return nil, nil, fmt.Errorf("ambiguous approved definition JSON: %w", err)
	}
	// Work with the same JSON shape the engine will decode and own it
	// independently from the caller's mutable maps and slices.
	var immutable core.WorkflowDefinition
	if err := json.Unmarshal(raw, &immutable); err != nil {
		return nil, nil, fmt.Errorf("read approved definition: %w", err)
	}
	steps := make(map[string]core.Step, len(immutable.Steps))
	for _, step := range immutable.Steps {
		steps[step.ID] = step
	}
	// The manifest is separate from the frozen native serialization.
	provenance, err := json.Marshal(struct {
		Profile  int      `json:"profile"`
		Handlers []string `json:"handlers"`
		Identity Identity `json:"identity"`
	}{Profile: 1, Handlers: required, Identity: version.Expected})
	if err != nil {
		return nil, nil, fmt.Errorf("serialize compatibility record: %w", err)
	}
	entry := &approvedVersion{
		key: definitionKey{id: immutable.ID, version: immutable.Version}, namespace: immutable.Namespace,
		raw: raw, provenance: provenance, admit: version.Admit, steps: steps, finalSteps: immutable.FinalSteps,
	}
	if immutable.Compensation != nil {
		entry.compensation = immutable.Compensation.Steps
	}
	return entry, required, nil
}

func nativeInventory(def core.WorkflowDefinition) ([]string, error) {
	for _, trigger := range def.Triggers {
		if trigger.Type != core.TriggerTypeManual || len(trigger.Config) != 0 {
			return nil, fmt.Errorf("%w: trigger %q", ErrOutsideScope, trigger.Type)
		}
	}
	if len(def.Steps) == 0 || len(def.FinalSteps) == 0 {
		return nil, errors.New("workflow requires native steps and a final step")
	}
	steps := make(map[string]core.Step, len(def.Steps))
	handlers := make(map[string]bool)
	for _, step := range def.Steps {
		if step.Type != core.StepTypeNative || step.Intelligence != nil || step.WaitSignal != nil {
			return nil, fmt.Errorf("%w: step %q is not exclusively native", ErrOutsideScope, step.ID)
		}
		if step.Retry != nil && step.Retry.Attempts > 1 {
			return nil, fmt.Errorf("%w: step %q can repeat an effect", ErrOutsideScope, step.ID)
		}
		if !identifier(step.ID) || step.ID == "inputs" || !handlerIdentifier(string(step.Handler)) {
			return nil, fmt.Errorf("invalid native step ID or binding on %q", step.ID)
		}
		handlers[string(step.Handler)] = true
		steps[step.ID] = step
	}
	for _, final := range def.FinalSteps {
		if steps[final].Fallback != "" {
			return nil, fmt.Errorf("%w: final step %q has a fallback", ErrOutsideScope, final)
		}
	}
	undo := make(map[string]core.HandlerRef)
	if def.Compensation != nil {
		if len(def.Compensation.Steps) == 0 {
			return nil, errors.New("compensation plan has no undo steps")
		}
		for _, action := range def.Compensation.Steps {
			if action.Retry != nil && action.Retry.Attempts > 1 {
				return nil, fmt.Errorf("%w: undo for %q can repeat an effect", ErrOutsideScope, action.StepID)
			}
			if _, ok := steps[action.StepID]; !ok || !handlerIdentifier(string(action.UndoHandler)) ||
				undo[action.StepID] != "" {
				return nil, fmt.Errorf("invalid or duplicate compensation binding for step %q", action.StepID)
			}
			handlers[string(action.UndoHandler)] = true
			undo[action.StepID] = action.UndoHandler
		}
	}
	for _, step := range def.Steps {
		if step.Compensation != nil && step.Compensation.Handler != undo[step.ID] {
			return nil, fmt.Errorf("step %q compensation reference differs from its executable plan", step.ID)
		}
	}
	return slices.Sorted(maps.Keys(handlers)), nil
}

func identifier(value string) bool {
	return handlerIdentifier(value) && !strings.ContainsRune(value, '/')
}

func handlerIdentifier(value string) bool {
	return strings.TrimSpace(value) == value && value != "" && !strings.ContainsAny(value, "\x00\r\n")
}

func verifyIdentity(expected, bound Identity) error {
	for _, item := range []struct{ label, expected, bound string }{
		{"executable", expected.Executable, bound.Executable},
		{"adapter", expected.Adapter, bound.Adapter},
		{"semantic configuration", expected.SemanticConfig, bound.SemanticConfig},
		{"dependencies", expected.Dependencies, bound.Dependencies},
		{"data schema", expected.DataSchema, bound.DataSchema},
	} {
		if strings.TrimSpace(item.expected) == "" || item.expected != item.bound {
			return fmt.Errorf("%s identity is missing or differs from the trusted release", item.label)
		}
	}
	return nil
}

func nilHandler(handler sdk.StepHandler) bool {
	if handler == nil {
		return true
	}
	v := reflect.ValueOf(handler)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
