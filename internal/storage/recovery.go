package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/awis/awis/internal/core"
)

// UseWorkflowRecoveryAttempt reserves the instance's single recovery attempt
// durably. The conditional insert is atomic across SQLite connections.
func (s *SQLiteStorage) UseWorkflowRecoveryAttempt(ctx context.Context, iid core.InstanceID, worker string, at time.Time) (bool, error) {
	res, err := s.db.db.ExecContext(ctx, `
		INSERT INTO audit_log (timestamp, event_type, actor, payload_summary)
		SELECT ?, 'RecoveryAttempt', ?, ?
		WHERE NOT EXISTS (
			SELECT 1 FROM audit_log
			WHERE event_type = 'RecoveryAttempt' AND payload_summary = ?
		)`, at.UTC().Format(time.RFC3339Nano), worker, string(iid), string(iid))
	if err != nil {
		return false, fmt.Errorf("reserve workflow recovery: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ListWorkflowRecoveryCandidates finds non-running instances with a durable
// failure or an unfinished compensation bracket.
func (s *SQLiteStorage) ListWorkflowRecoveryCandidates(ctx context.Context) ([]core.InstanceID, error) {
	rows, err := s.db.db.QueryContext(ctx, `
		SELECT i.instance_id
		FROM workflow_instances AS i
		LEFT JOIN workflow_definitions AS d ON d.id = i.definition_id AND d.version = i.definition_version
		WHERE i.status = 'compensating'
			OR (i.status = 'failed' AND json_type(d.definition, '$.compensation') = 'object')
			OR (i.status IN ('waiting', 'pending') AND i.cancellation_requested = 1)
			OR (i.status = 'running' AND EXISTS (
				SELECT 1 FROM execution_events AS e WHERE e.instance_id = i.instance_id
				AND e.event_type IN ('WorkflowFailed', 'WorkflowCompensating')
			))
			OR (i.status = 'waiting' AND EXISTS (
				SELECT 1 FROM execution_events AS e WHERE e.instance_id = i.instance_id
				AND e.event_type IN ('StepFailed', 'WorkflowFailed', 'WorkflowCompleted', 'WorkflowCancelled',
				    'WorkflowCompensating', 'WorkflowCompensated', 'WorkflowCompensationFailed')
			))
			OR (i.status = 'waiting' AND EXISTS (
				SELECT 1 FROM execution_events AS e WHERE e.instance_id = i.instance_id
				AND e.event_type = 'StepStarted'
				AND NOT EXISTS (SELECT 1 FROM json_each(i.current_steps) WHERE value = e.step_id)
				AND NOT EXISTS (
					SELECT 1 FROM execution_events AS newer
					WHERE newer.instance_id = i.instance_id AND newer.step_id = e.step_id
					AND newer.sequence_num > e.sequence_num
					AND newer.event_type IN ('StepStarted', 'StepCompleted', 'StepFailed')
				)
			))
		ORDER BY i.instance_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []core.InstanceID
	for rows.Next() {
		var id core.InstanceID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListParkedCancellationRequests discovers requests written by another
// process, including the CLI, while the dispatcher is already running.
func (s *SQLiteStorage) ListParkedCancellationRequests(ctx context.Context) ([]core.InstanceID, error) {
	rows, err := s.db.db.QueryContext(ctx, `SELECT instance_id FROM workflow_instances
		WHERE status IN ('waiting', 'pending') AND cancellation_requested = 1`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []core.InstanceID
	for rows.Next() {
		var id core.InstanceID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ListRecoveryClaims snapshots the first 20 claims for an instance for diagnostics.
func (s *SQLiteStorage) ListRecoveryClaims(ctx context.Context, iid core.InstanceID) ([]map[string]string, error) {
	rows, err := s.db.db.QueryContext(ctx, `
		SELECT step_id, worker_id, claimed_at
		FROM step_claims WHERE instance_id = ? ORDER BY step_id LIMIT 20`, iid)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var claims []map[string]string
	for rows.Next() {
		var step, worker, at string
		if err := rows.Scan(&step, &worker, &at); err != nil {
			return nil, err
		}
		claims = append(claims, map[string]string{"step": step, "worker": worker, "claimed_at": at})
	}
	return claims, rows.Err()
}

// ListRecoveryUndoMarkers returns recorded undo evidence, including expired
// records, for operator diagnostics. It omits cached result contents.
func (s *SQLiteStorage) ListRecoveryUndoMarkers(ctx context.Context, iid core.InstanceID) ([]map[string]string, error) {
	rows, err := s.db.db.QueryContext(ctx, `
		SELECT idempotency_key, expires_at FROM step_results_cache
		WHERE instr(idempotency_key, ?) = 1 OR instr(idempotency_key, ?) = 1
		ORDER BY idempotency_key LIMIT 40`, "undo-start/"+string(iid)+"/", "undo-done/"+string(iid)+"/")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var markers []map[string]string
	for rows.Next() {
		var key, expires string
		if err := rows.Scan(&key, &expires); err != nil {
			return nil, err
		}
		markers = append(markers, map[string]string{"key": key, "expires_at": expires})
	}
	return markers, rows.Err()
}
