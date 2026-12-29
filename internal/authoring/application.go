package authoring

import (
	"time"

	"github.com/awis/awis/internal/core"
)

// ApplicationComponent pairs an exact component contract with an application-owned
// native handler. Only trusted Go hosts supply application catalogs.
type ApplicationComponent struct {
	Contract Component
	Handler  core.StepHandler
}

// CompileApplication compiles using only the calling host's catalog. The host owns
// the intent, bindings, access checks and side effects. CLI and MCP use the fixture
// catalog through their existing entry points.
func CompileApplication(raw []byte, ns string, catalog map[string]ApplicationComponent) (*core.WorkflowDefinition, []core.StepHandler, PackageInfo, error) {
	if ns == "" || ns == namespace {
		return nil, nil, PackageInfo{}, problem("invalid_namespace", "application namespace must be distinct from the fixture namespace")
	}
	usedHandlers := make(map[string]string)
	b, err := buildWithCatalog(raw, ns, func(ref string, schema int) (componentBinding, error) {
		entry, ok := catalog[ref]
		if !ok {
			return componentBinding{}, problem("unresolved_component", "application component reference is not registered")
		}
		c := entry.Contract
		if ref != c.ID+"@"+c.Version || c.ID == "" || c.Version == "" {
			return componentBinding{}, problem("missing_binding", "application component %q requires an exact id and version", ref)
		}
		if schema == 2 {
			if err := checkApplicationComponent(c); err != nil {
				return componentBinding{}, err
			}
			if c.Kind == "signal" {
				if entry.Handler != nil {
					return componentBinding{}, problem("missing_binding", "signal %q cannot have a native handler", ref)
				}
				return componentBinding{component: c}, nil
			}
		}
		if c.Kind != "native" || entry.Handler == nil || entry.Handler.ID() != c.Handler ||
			c.Handler == "" || c.Timeout == "" || (schema == 1 && c.MaxAttempts != 1) {
			return componentBinding{}, problem("missing_binding", "application component requires an exact native binding")
		}
		if previous := usedHandlers[c.Handler]; previous != "" && previous != ref {
			return componentBinding{}, problem("missing_binding", "application component versions must have distinct handler IDs")
		}
		usedHandlers[c.Handler] = ref
		return componentBinding{component: c, handler: entry.Handler}, nil
	})
	if err != nil {
		return nil, nil, PackageInfo{}, err
	}
	return b.def, b.handlers, b.info, nil
}

// checkApplicationComponent bounds the opt-in graph profile. A native Go
// error is handler_error. Retrying it only makes sense for repetition-safe
// work. The application is responsible for the truth of its effect labels.
func checkApplicationComponent(c Component) error {
	if c.Kind == "signal" {
		if c.Handler != "" || c.MaxAttempts != 1 || c.Timeout != "" || len(c.Inputs) != 0 || len(c.Outputs) == 0 || c.Effect != "none" {
			return problem("missing_binding", "signal %q needs payload outputs, no input, effect or handler, and one attempt", c.ID)
		}
	} else {
		if c.Kind != "native" || (c.Effect != "pure" && c.Effect != "simulated" && c.Effect != "extension") {
			return problem("missing_binding", "component %q requires a native effect or signal contract", c.ID)
		}
		if d, err := time.ParseDuration(c.Timeout); err != nil || d < 10*time.Millisecond || d > time.Minute {
			return problem("invalid_timeout", "step %s requires a native timeout between 10ms and 1m, got %q", c.ID, c.Timeout)
		}
		if c.MaxAttempts < 1 || c.MaxAttempts > 5 || c.MaxAttempts > 1 && c.Effect != "pure" {
			return problem("invalid_retry", "step %s requires 1–5 total attempts and pure behavior for retries, got %d with %s", c.ID, c.MaxAttempts, c.Effect)
		}
	}
	for name, kind := range c.Outputs {
		if !fieldName.MatchString(name) || (kind != "string" && kind != "boolean") {
			return problem("invalid_mapping", "component %s requires portable string or boolean output fields", c.ID)
		}
	}
	return nil
}
