// Package managedhost assembles an application-owned SQLite workflow host with
// one lifecycle owner and an inert startup gate. Its supported profile is
// manual admission and native Go execution.
package managedhost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/engine"
	"github.com/awis/awis/internal/runner/native"
	"github.com/awis/awis/internal/storage"
	"github.com/awis/awis/sdk"
)

var (
	ErrOwned        = errors.New("managedhost: database directory already has an owner")
	ErrNotReady     = errors.New("managedhost: host is not ready")
	ErrNotAdmitted  = errors.New("managedhost: version is not admitted")
	ErrOutsideScope = errors.New("managedhost: operation is outside the manual native profile")
)

// Ownership is a deployment attestation. The service UID must be dedicated to
// approved managed host processes, all of which use the directory lease. The
// operator controls the filesystem, mounts and privileged accounts. Raw
// same-UID and privileged database access are outside this deployment boundary.
type Ownership struct {
	UID          int
	DedicatedUID bool
}

// Identity identifies one version's compatible executable behavior. Values
// come from the application's release records and measured assembly. Adapter
// includes the effect and idempotency implementation. SemanticConfig identifies
// immutable settings that affect behavior. Dependencies and DataSchema cover
// the relevant versions of runtime dependencies and data contracts.
type Identity struct {
	Executable     string
	Adapter        string
	SemanticConfig string
	Dependencies   string
	DataSchema     string
}

// Version describes an immutable approved definition and its binding contract.
// Expected comes from the trusted release record. Bound attests the executable
// and behavior actually assembled by the application. One ID can be shared
// across versions only when its actual implementation is compatible with each.
type Version struct {
	Definition       sdk.WorkflowDefinition
	RequiredHandlers []string
	Expected         Identity
	Bound            Identity
	Admit            bool
}

type Config struct {
	Path      string
	Ownership Ownership
	Versions  []Version
	Handlers  []sdk.StepHandler
}

// Host exposes only the operations checked by the managed lifecycle.
type Host struct {
	operations gate
	handlers   gate
	closeOnce  sync.Once
	closeErr   error

	db      *storage.DB
	lease   *owner
	store   *storage.SQLiteStorage
	run     *engine.Engine
	catalog map[definitionKey]*approvedVersion
}

// Open returns a ready host only after startup qualification commits. The
// directory lease covers file creation, inspection, execution, and closing.
func Open(ctx context.Context, cfg Config) (_ *Host, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	catalog, handlers, err := qualifyCatalog(cfg)
	if err != nil {
		return nil, fmt.Errorf("managedhost: catalog: %w", err)
	}

	h := &Host{catalog: catalog}
	h.lease, err = takeOwnership(cfg.Path, cfg.Ownership)
	if err != nil {
		return nil, fmt.Errorf("managedhost: ownership: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, h.Close())
		}
	}()

	h.db, err = storage.OpenManagedSQLite(ctx, cfg.Path, func(ctx context.Context, tx *sql.Tx) error {
		return qualifyDatabase(ctx, tx, catalog)
	})
	if err != nil {
		return nil, fmt.Errorf("managedhost: startup: %w", err)
	}

	runner := native.New()
	for id, handler := range handlers {
		runner.Register(trackedHandler{StepHandler: handler, id: id, gate: &h.handlers})
	}
	h.store = storage.NewSQLiteStorage(h.db, nil)
	h.run = engine.New(h.store, map[core.StepType]engine.Runner{core.StepTypeNative: runner}, engine.Config{}, nil)
	h.handlers.ready = true
	h.operations.ready = true
	return h, nil
}

func (h *Host) Submit(ctx context.Context, namespace, id string, version sdk.SemVer, inputs map[string]any) (sdk.InstanceID, error) {
	if !h.operations.enter() {
		return "", ErrNotReady
	}
	defer h.operations.leave()
	entry := h.catalog[definitionKey{id: id, version: version}]
	if entry == nil || entry.namespace != namespace || !entry.admit {
		return "", fmt.Errorf("%w: %s/%s@%s", ErrNotAdmitted, namespace, id, version)
	}
	return h.run.SubmitExact(ctx, namespace, id, version, inputs)
}

func (h *Host) Tick(ctx context.Context) error {
	if !h.operations.enter() {
		return ErrNotReady
	}
	defer h.operations.leave()
	return h.run.Tick(ctx)
}

func (h *Host) Signal(_ context.Context, _ sdk.InstanceID, _ string, _ map[string]any) error {
	if !h.operations.enter() {
		return ErrNotReady
	}
	defer h.operations.leave()
	return fmt.Errorf("%w: signals require a signal workflow", ErrOutsideScope)
}

func (h *Host) Cancel(ctx context.Context, id sdk.InstanceID, reason string, compensate bool) error {
	if !h.operations.enter() {
		return ErrNotReady
	}
	defer h.operations.leave()
	return h.run.Cancel(ctx, id, reason, compensate)
}

func (h *Host) Instance(ctx context.Context, id sdk.InstanceID) (sdk.WorkflowInstance, error) {
	if !h.operations.enter() {
		return sdk.WorkflowInstance{}, ErrNotReady
	}
	defer h.operations.leave()
	return h.store.GetInstance(ctx, id)
}

func (h *Host) Events(ctx context.Context, id sdk.InstanceID) ([]sdk.ExecutionEvent, error) {
	if !h.operations.enter() {
		return nil, ErrNotReady
	}
	defer h.operations.leave()
	return h.store.ReadEvents(ctx, id, 0)
}

// Close refuses new operations and waits for current operations and native
// handlers to return before closing SQLite and releasing ownership. The
// application must keep handler-owned effects inside the handler's lifetime.
func (h *Host) Close() error {
	h.closeOnce.Do(func() {
		h.operations.stop()
		h.handlers.stop()
		if h.db != nil {
			h.closeErr = h.db.Close()
		}
		if h.lease != nil {
			h.closeErr = errors.Join(h.closeErr, h.lease.close())
		}
	})
	return h.closeErr
}

type gate struct {
	mutex  sync.Mutex
	active sync.WaitGroup
	ready  bool
}

func (g *gate) enter() bool {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	if !g.ready {
		return false
	}
	g.active.Add(1)
	return true
}

func (g *gate) leave() { g.active.Done() }

func (g *gate) stop() {
	g.mutex.Lock()
	g.ready = false
	g.mutex.Unlock()
	g.active.Wait()
}

// NativeRunner can return a timeout while Execute is still running. Track the
// handler itself, including that tail, so Close cannot hand off ownership early.
type trackedHandler struct {
	sdk.StepHandler
	id   string
	gate *gate
}

func (h trackedHandler) ID() string { return h.id }

func (h trackedHandler) Execute(ctx sdk.StepContext) (sdk.StepResult, error) {
	if !h.gate.enter() {
		return sdk.StepResult{}, ErrNotReady
	}
	defer h.gate.leave()
	return h.StepHandler.Execute(ctx)
}
