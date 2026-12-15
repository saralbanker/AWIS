// Package workflowhost compiles and runs workflows with trusted, application-owned
// Go handlers. The caller owns authorization, handler effects, and their
// idempotency policies.
package workflowhost

import (
	"context"
	"fmt"
	"time"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/engine"
	"github.com/awis/awis/internal/runner/native"
	"github.com/awis/awis/internal/storage"
	"github.com/awis/awis/sdk"
)

// Component describes an exact version of an application component.
type Component = authoring.Component

// Binding pairs a native component with the handler supplied by the host.
type Binding = authoring.ApplicationComponent

// PackageInfo identifies the compiled workflow and its exact component versions.
type PackageInfo = authoring.PackageInfo

// Compile resolves an intent against the caller's trusted catalog.
func Compile(intent []byte, namespace string, catalog map[string]Binding) (*sdk.WorkflowDefinition, []sdk.StepHandler, PackageInfo, error) {
	return authoring.CompileApplication(intent, namespace, catalog)
}

// Host runs native workflows in one SQLite database. Run one execution worker
// per database. Supply the same exact handler bindings when reopening it.
type Host struct {
	db    *storage.DB
	store *storage.SQLiteStorage
	run   *engine.Engine
}

// Open opens a host. Use ":memory:" for an ephemeral run, or a database path
// to retain workflow definitions, instances and events.
func Open(path string, handlers ...sdk.StepHandler) (*Host, error) {
	runner := native.New()
	registered := make(map[string]bool)
	for _, handler := range handlers {
		if handler == nil || handler.ID() == "" {
			return nil, fmt.Errorf("workflowhost: handler ID is required")
		}
		id := handler.ID()
		if registered[id] {
			return nil, fmt.Errorf("workflowhost: duplicate handler %q", id)
		}
		registered[id] = true
		runner.Register(handler)
	}
	db, err := storage.Open(path, time.Now)
	if err != nil {
		return nil, err
	}
	store := storage.NewSQLiteStorage(db, time.Now)
	run := engine.New(store, map[core.StepType]engine.Runner{core.StepTypeNative: runner}, engine.Config{}, nil)
	return &Host{db: db, store: store, run: run}, nil
}

// Close closes the database after execution stops.
func (h *Host) Close() error { return h.db.Close() }

// Register stores an immutable definition. Supply its handlers at Open.
func (h *Host) Register(ctx context.Context, def sdk.WorkflowDefinition) error {
	return h.store.RegisterWorkflow(ctx, def)
}

// Submit starts exactly the definition identified by namespace, ID and version.
// The caller is responsible for deciding who may submit it.
func (h *Host) Submit(ctx context.Context, namespace, id string, version sdk.SemVer, inputs map[string]any) (sdk.InstanceID, error) {
	return h.run.SubmitExact(ctx, namespace, id, version, inputs)
}

// Tick advances the worker through one cycle.
func (h *Host) Tick(ctx context.Context) error { return h.run.Tick(ctx) }

// Run drives the worker until the context is cancelled and in-flight work drains.
func (h *Host) Run(ctx context.Context) error { return h.run.Run(ctx) }

// Instance reads the current projection.
func (h *Host) Instance(ctx context.Context, id sdk.InstanceID) (sdk.WorkflowInstance, error) {
	return h.store.GetInstance(ctx, id)
}

// Events reads the durable execution history.
func (h *Host) Events(ctx context.Context, id sdk.InstanceID) ([]sdk.ExecutionEvent, error) {
	return h.store.ReadEvents(ctx, id, 0)
}

// Signal publishes a signal to an instance in this host's database.
func (h *Host) Signal(ctx context.Context, id sdk.InstanceID, name string, payload map[string]any) error {
	return h.run.Signal(ctx, id, name, payload)
}

// Cancel requests cancellation. When compensate is true, the worker runs the
// definition's compensation plan as it finalizes the cancellation.
func (h *Host) Cancel(ctx context.Context, id sdk.InstanceID, reason string, compensate bool) error {
	return h.run.Cancel(ctx, id, reason, compensate)
}
