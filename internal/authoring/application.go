package authoring

import "github.com/awis/awis/internal/core"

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
	b, err := compileApplication(raw, ns, catalog)
	return b.def, b.handlers, b.info, err
}

// CompileApplicationPackage exposes compiler artifacts to internal composition layers.
func CompileApplicationPackage(raw []byte, ns string, catalog map[string]ApplicationComponent) (*core.WorkflowDefinition, []core.StepHandler, PackageInfo, map[string][]byte, error) {
	b, err := compileApplication(raw, ns, catalog)
	return b.def, b.handlers, b.info, b.files, err
}

func compileApplication(raw []byte, ns string, catalog map[string]ApplicationComponent) (bundle, error) {
	if ns == "" || ns == namespace {
		return bundle{}, problem("invalid_namespace", "application namespace must be distinct from the fixture namespace")
	}
	usedHandlers := make(map[string]string)
	return buildWithCatalog(raw, ns, func(ref string) (componentBinding, error) {
		entry, ok := catalog[ref]
		if !ok {
			return componentBinding{}, problem("unresolved_component", "application component reference is not registered")
		}
		c := entry.Contract
		if ref != c.ID+"@"+c.Version || c.ID == "" || c.Version == "" ||
			c.Kind != "native" || entry.Handler == nil || entry.Handler.ID() != c.Handler ||
			c.Handler == "" || c.Timeout == "" || c.MaxAttempts != 1 {
			return componentBinding{}, problem("missing_binding", "application component requires an exact native binding")
		}
		if previous := usedHandlers[c.Handler]; previous != "" && previous != ref {
			return componentBinding{}, problem("missing_binding", "application component versions must have distinct handler IDs")
		}
		usedHandlers[c.Handler] = ref
		return componentBinding{component: c, handler: entry.Handler}, nil
	})
}
