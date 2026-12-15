package storage

// Cancellation flag accessors (M06-C2, Finalization B4).
//
// StoragePort's 12 methods are frozen (Blueprint §20). Cancellation needs a
// per-instance request flag that the engine sets and reads; per the M06 spec
// (T6) that flag lives in the pre-existing workflow_instances.cancellation_requested
// column (present since migration 0001) and is exposed via ADDITIVE
// *SQLiteStorage methods — NOT new StoragePort methods. The engine reaches them
// through an internal interface it type-asserts (same pattern as the M03
// RebuildState library method and the T5 trigger store).
//
// Intent survives a process restart. An explicit RebuildState resets this
// non-evented state (EDR-011 §8).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/awis/awis/internal/core"
)

// ErrExecutionDecided indicates that a durable decision refused a forward write.
var ErrExecutionDecided = errors.New("storage: execution already decided")

// noWorkflowDecision is used in the write transaction, including while an
// event's projection is stale. The compensation opener is also a decision.
const noWorkflowDecision = `NOT EXISTS (
	SELECT 1 FROM execution_events AS ev
	WHERE ev.instance_id = workflow_instances.instance_id
	  AND ev.event_type IN ('WorkflowCompleted', 'WorkflowFailed', 'WorkflowCancelled',
	    'WorkflowCompensating', 'WorkflowCompensated', 'WorkflowCompensationFailed')
)`

func (s *SQLiteStorage) SetCancellationIntent(ctx context.Context, instanceID core.InstanceID, reason string, compensate bool) error {
	_, err := s.TrySetCancellationIntent(ctx, instanceID, reason, compensate)
	return err
}

// TrySetCancellationIntent reports whether this call recorded a new intent.
// Its conditional write arbitrates against the guarded event append.
func (s *SQLiteStorage) TrySetCancellationIntent(ctx context.Context, instanceID core.InstanceID, reason string, compensate bool) (bool, error) {
	compInt := 0
	if compensate {
		compInt = 1
	}
	res, err := s.db.db.ExecContext(ctx,
		`UPDATE workflow_instances SET cancellation_requested = 1, cancellation_reason = ?, cancellation_compensate = ?
		WHERE instance_id = ? AND cancellation_requested = 0
		  AND status IN ('pending', 'running', 'waiting') AND `+noWorkflowDecision,
		reason, compInt, string(instanceID),
	)
	if err != nil {
		return false, fmt.Errorf("storage: SetCancellationIntent update: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("storage: SetCancellationIntent rows affected: %w", err)
	}
	if n == 0 {
		_, err := s.CancellationRequested(ctx, instanceID)
		return false, err
	}
	return true, nil
}

type forwardAppendKey struct{}

// GuardForwardAppend asks SQLite to check cancellation and lifecycle events
// within the AppendEvent transaction. The raw event-log port keeps its existing
// semantics. Engine decorators that wrap AppendEvent pass its context through.
func GuardForwardAppend(ctx context.Context) context.Context {
	return context.WithValue(ctx, forwardAppendKey{}, true)
}

func checkForwardAppend(ctx context.Context, tx *sql.Tx, id core.InstanceID) error {
	if ctx.Value(forwardAppendKey{}) == nil {
		return nil
	}
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT cancellation_requested = 0 AND `+noWorkflowDecision+
		` FROM workflow_instances WHERE instance_id = ?`, id).Scan(&allowed)
	if err != nil {
		return fmt.Errorf("storage: append forward event guard: %w", err)
	}
	if !allowed {
		return ErrExecutionDecided
	}
	return nil
}

// SetCancellationRequested sets workflow_instances.cancellation_requested=1 for
// instanceID (Finalization B4 step 1). It does NOT touch status or version:
// cancellation is a request flag consumed by the engine's tick, never a status
// (CONTRA-6 — claims/flags never a status). Returns ErrInstanceNotFound when no
// row exists.
func (s *SQLiteStorage) SetCancellationRequested(ctx context.Context, instanceID core.InstanceID) error {
	return s.SetCancellationIntent(ctx, instanceID, "", false)
}

// CancellationIntent reads the cancellation requested flag, reason, and compensation intent.
func (s *SQLiteStorage) CancellationIntent(ctx context.Context, instanceID core.InstanceID) (reason string, compensate bool, requested bool, err error) {
	var flag, comp int
	var r sql.NullString
	err = s.db.db.QueryRowContext(ctx,
		`SELECT cancellation_requested, cancellation_reason, cancellation_compensate FROM workflow_instances WHERE instance_id = ?`,
		string(instanceID),
	).Scan(&flag, &r, &comp)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, false, fmt.Errorf("%w: %s", ErrInstanceNotFound, instanceID)
		}
		return "", false, false, fmt.Errorf("storage: CancellationIntent query: %w", err)
	}
	return r.String, comp != 0, flag != 0, nil
}

// CancellationRequested reports whether cancellation has been requested for
// instanceID. Returns ErrInstanceNotFound when no row exists.
func (s *SQLiteStorage) CancellationRequested(ctx context.Context, instanceID core.InstanceID) (bool, error) {
	var flag int
	err := s.db.queryRow(ctx,
		`SELECT cancellation_requested FROM workflow_instances WHERE instance_id = ?`,
		string(instanceID),
	).Scan(&flag)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, fmt.Errorf("%w: %s", ErrInstanceNotFound, instanceID)
		}
		return false, fmt.Errorf("storage: CancellationRequested query: %w", err)
	}
	return flag != 0, nil
}
