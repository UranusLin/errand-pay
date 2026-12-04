package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Runner-only Store queries. They live in their own file so store.go (Task 4)
// stays untouched; they reuse its column list and scanner.

// TaskForRun returns a task by id without owner scoping. Runner and watcher
// only: never call it from an HTTP handler.
func (s *Store) TaskForRun(ctx context.Context, id uuid.UUID) (Task, error) {
	return scanTask(s.db.Pool().QueryRow(ctx, `SELECT `+taskCols+` FROM agent_tasks WHERE id = $1`, id))
}

// TasksInStatus lists tasks in any of the given statuses, oldest first (at
// most 1000; the watcher only asks for live statuses).
func (s *Store) TasksInStatus(ctx context.Context, statuses ...Status) ([]Task, error) {
	names := make([]string, len(statuses))
	for i, st := range statuses {
		names[i] = string(st)
	}
	rows, err := s.db.Pool().Query(ctx, `SELECT `+taskCols+` FROM agent_tasks WHERE status = ANY($1)
		ORDER BY created_at, id LIMIT 1000`, names)
	if err != nil {
		return nil, fmt.Errorf("agent: list tasks by status: %w", err)
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// FailUnstarted moves an awaiting_signature task straight to failed (the
// general transition table does not allow it: only a run can fail). It is used
// when the chain created the task with a session key other than the stored one,
// so the run must never start. The key is wiped in the same statement (the
// table's CHECK requires it) and the failure text is redacted like SetStatus.
func (s *Store) FailUnstarted(ctx context.Context, id uuid.UUID, failure string, secrets ...[]byte) error {
	failure = RedactString(failure, secrets...)
	tag, err := s.db.Pool().Exec(ctx, `UPDATE agent_tasks SET status = 'failed', session_key_enc = NULL,
		run_ended_at = now(), failure = $2, updated_at = now()
		WHERE id = $1 AND status = 'awaiting_signature'`, id, failure)
	if err != nil {
		return fmt.Errorf("agent: fail unstarted task: %w", err)
	}
	return s.transitionResult(ctx, tag, id)
}

// UnstartedEndedTasks lists tasks that ended (cancelled or expired)
// without ever running, that have an on-chain task id, whose expiry is at or
// after since and that have no "chain_task_open" status step yet. These are the
// tasks whose on-chain createTask may have landed after they ended here (at
// most 200, oldest first).
func (s *Store) UnstartedEndedTasks(ctx context.Context, since time.Time) ([]Task, error) {
	rows, err := s.db.Pool().Query(ctx, `SELECT `+taskCols+` FROM agent_tasks t
		WHERE status IN ('cancelled', 'expired') AND task_id IS NOT NULL AND run_started_at IS NULL
		AND expires_at >= $1
		AND NOT EXISTS (SELECT 1 FROM agent_steps s WHERE s.task = t.id AND s.kind = 'status' AND s.payload->>'event' = $2)
		ORDER BY created_at, id LIMIT 200`, since, EventChainTaskOpen)
	if err != nil {
		return nil, fmt.Errorf("agent: list unstarted ended tasks: %w", err)
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AppendStatusOnce appends a status step with payload unless the task already
// has a status step with the same event (checked under the task's row lock,
// so concurrent callers write it once). ok reports whether it was written.
func (s *Store) AppendStatusOnce(ctx context.Context, id uuid.UUID, event string, payload any) (ok bool, err error) {
	body := Redact(payload)
	b, err := capPayload(body)
	if err != nil {
		return false, fmt.Errorf("agent: marshal step: %w", err)
	}
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("agent: append step: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var locked uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM agent_tasks WHERE id = $1 FOR NO KEY UPDATE`, id).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, fmt.Errorf("agent: append step: %w", err)
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_steps WHERE task = $1 AND kind = 'status' AND payload->>'event' = $2)`,
		id, event).Scan(&exists); err != nil {
		return false, fmt.Errorf("agent: append step: %w", err)
	}
	if exists {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO agent_steps (task, seq, kind, payload)
		SELECT $1, COALESCE(MAX(seq), 0) + 1, 'status', $2 FROM agent_steps WHERE task = $1`, id, b); err != nil {
		return false, fmt.Errorf("agent: append step: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("agent: append step: %w", err)
	}
	return true, nil
}

// SetStatusWithStep is SetStatus plus a timeline step, in one transaction:
// the step is written only when the status transition is (a terminal write
// that loses to another terminal status leaves no step behind). The step is
// redacted like AppendStepWithSecrets.
func (s *Store) SetStatusWithStep(ctx context.Context, id uuid.UUID, to Status, failure string, kind StepKind, payload any, secrets ...[]byte) error {
	failure = RedactString(failure, secrets...)
	from, ok := allowedFrom[to]
	if !ok {
		return ErrBadTransition
	}
	if !kind.valid() {
		return fmt.Errorf("agent: unknown step kind %q", string(kind))
	}
	body := Redact(payload, secrets...)
	if body == nil {
		body = map[string]any{}
	}
	b, err := capPayload(body)
	if err != nil {
		return fmt.Errorf("agent: marshal step: %w", err)
	}
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("agent: set status: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE agent_tasks SET status = $2,
		session_key_enc = CASE WHEN $3 THEN NULL ELSE session_key_enc END,
		run_ended_at = CASE WHEN $3 THEN now() ELSE run_ended_at END,
		failure = CASE WHEN $4 <> '' THEN $4 ELSE failure END,
		updated_at = now()
		WHERE id = $1 AND status = ANY($5)`, id, string(to), to.Terminal(), failure, from)
	if err != nil {
		return fmt.Errorf("agent: set status: %w", err)
	}
	if tag.RowsAffected() != 1 {
		_ = tx.Rollback(ctx)
		return s.transitionResult(ctx, tag, id)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO agent_steps (task, seq, kind, payload)
		SELECT $1, COALESCE(MAX(seq), 0) + 1, $2, $3 FROM agent_steps WHERE task = $1`, id, string(kind), b); err != nil {
		return fmt.Errorf("agent: append step: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("agent: set status: %w", err)
	}
	return nil
}
