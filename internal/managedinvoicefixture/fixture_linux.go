// Package managedinvoicefixture assembles the two private simulated invoice comparators.
package managedinvoicefixture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/awis/awis/internal/managedhost"
	"github.com/awis/awis/sdk"
)

// Binding is an application-selected compiled definition and its concrete handlers.
type Binding struct {
	Definition *sdk.WorkflowDefinition
	Handlers   []sdk.StepHandler
}

// Open runs the controlled local fixture. The launcher approves the exact
// executable and controls the private scratch directory. The fixture has no
// runtime policy overrides, external providers or writable data schema.
func Open(ctx context.Context, path, arm string, retained []Binding, admitV1 bool) (*managedhost.Host, error) {
	approved := os.Getenv("AWIS_INVOICE_FIXTURE_EXECUTABLE")
	decoded, err := hex.DecodeString(approved)
	if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != approved {
		return nil, errors.New("invoice fixture requires the launcher-approved executable SHA-256")
	}
	file, err := os.Open("/proc/self/exe")
	if err != nil {
		return nil, fmt.Errorf("read invoice executable identity: %w", err)
	}
	defer func() { _ = file.Close() }()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return nil, fmt.Errorf("hash invoice executable: %w", err)
	}
	actual := hex.EncodeToString(digest.Sum(nil))
	cfg := managedhost.Config{
		Path:      path,
		Ownership: managedhost.Ownership{UID: os.Geteuid(), DedicatedUID: true},
	}
	for _, binding := range retained {
		expected := managedhost.Identity{
			Executable:     approved,
			Adapter:        arm + "/simulated-invoice/" + string(binding.Definition.Version),
			SemanticConfig: "invoice-frozen-policy/checked-half-up-v1",
			Dependencies:   "compiled-go-closure/" + approved,
			DataSchema:     "invoice-in-memory-stores/v1",
		}
		bound := expected
		bound.Executable = actual
		bound.Dependencies = "compiled-go-closure/" + actual
		version := managedhost.Version{
			Definition: *binding.Definition, Expected: expected, Bound: bound,
			Admit: admitV1 || binding.Definition.Version != "1.0.0",
		}
		for _, handler := range binding.Handlers {
			version.RequiredHandlers = append(version.RequiredHandlers, handler.ID())
		}
		cfg.Versions = append(cfg.Versions, version)
		cfg.Handlers = append(cfg.Handlers, binding.Handlers...)
	}
	return managedhost.Open(ctx, cfg)
}
