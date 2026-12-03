package agent

import (
	"context"
	"fmt"

	"github.com/google/uuid"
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
