package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UranusLin/errand-pay/core/store"
)

// Status is an agent task's lifecycle state.
type Status string

// Task statuses.
const (
	StatusDraft             Status = "draft"
	StatusAwaitingSignature Status = "awaiting_signature"
	StatusRunning           Status = "running"
	StatusWaitingApproval   Status = "waiting_approval"
	StatusSucceeded         Status = "succeeded"
	StatusFailed            Status = "failed"
	StatusCancelled         Status = "cancelled"
	StatusExpired           Status = "expired"
)

// Terminal reports whether no further transition is possible.
func (s Status) Terminal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCancelled, StatusExpired:
		return true
	}
	return false
}

// StepKind classifies a timeline entry.
type StepKind string

// Step kinds.
const (
	StepStatus     StepKind = "status"
	StepThought    StepKind = "thought"
	StepToolCall   StepKind = "tool_call"
	StepToolResult StepKind = "tool_result"
	StepPayment    StepKind = "payment"
	StepError      StepKind = "error"
)

func (k StepKind) valid() bool {
	switch k {
	case StepStatus, StepThought, StepToolCall, StepToolResult, StepPayment, StepError:
		return true
	}
	return false
}

// Errors returned by Store.
var (
	ErrNotFound         = errors.New("agent: not found")
	ErrBadTransition    = errors.New("agent: invalid status transition")
	ErrNoSessionKey     = errors.New("agent: no session key stored")
	ErrChainTaskIDInUse = errors.New("agent: chain task id already used")
	ErrQuoteExists      = errors.New("agent: quote already saved")
	ErrSessionMismatch  = errors.New("agent: stored session address or chain task id differs from the chain's")
	ErrInvalid          = errors.New("agent: invalid argument")
)

// Task is an agent task row. It deliberately has no field for the encrypted
// session key; use Store.SessionKeyEnc for that.
type Task struct {
	ID          uuid.UUID      `json:"id"`
	Owner       common.Address `json:"owner"`
	Vault       common.Address `json:"vault"`
	ChainTaskID *common.Hash   `json:"chainTaskId,omitempty"`
	Prompt      string         `json:"prompt"`
	// Constraints is the model's unreviewed draft while the task is draft; from
	// awaiting_signature on it is the owner-confirmed value (canonical JSON whose
	// keccak256 is the intent's constraintsHash).
	Constraints    json.RawMessage `json:"constraints"`
	Intent         json.RawMessage `json:"intent,omitempty"`
	IntentHash     *common.Hash    `json:"intentHash,omitempty"`
	SessionAddress *common.Address `json:"sessionAddress,omitempty"`
	HasSessionKey  bool            `json:"hasSessionKey"`
	Status         Status          `json:"status"`
	Result         json.RawMessage `json:"result,omitempty"`
	Failure        string          `json:"failure,omitempty"`
	ExpiresAt      *time.Time      `json:"expiresAt,omitempty"`
	RunStartedAt   *time.Time      `json:"runStartedAt,omitempty"`
	RunEndedAt     *time.Time      `json:"runEndedAt,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// Step is one timeline entry.
type Step struct {
	Task      uuid.UUID       `json:"task"`
	Seq       int             `json:"seq"`
	Kind      StepKind        `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"createdAt"`
}

// Quote is a merchant-signed quote received during a task.
type Quote struct {
	QuoteID     string          `json:"quoteId"`
	Merchant    common.Address  `json:"merchant"`
	BaseURL     string          `json:"baseUrl"`
	Cart        json.RawMessage `json:"cart"`
	MerchantSig []byte          `json:"merchantSig"`
	Item        json.RawMessage `json:"item"`
}

// Awaiting carries what MarkAwaitingSignature records once the intent is built.
type Awaiting struct {
	// Constraints is the owner-confirmed constraints JSON (commerce canonical
	// form). It overwrites agent_tasks.constraints, so that column always
	// agrees with the constraintsHash inside the intent the owner signs.
	Constraints    json.RawMessage
	ChainTaskID    common.Hash
	Intent         json.RawMessage
	IntentHash     common.Hash
	SessionAddress common.Address
	SessionKeyEnc  []byte
	ExpiresAt      time.Time
}

// Store persists agent tasks, steps and quotes.
type Store struct {
	db *store.Store
}

// NewStore wraps the shared store.
func NewStore(db *store.Store) *Store { return &Store{db: db} }

const taskCols = `id, owner, vault, task_id, prompt, constraints, intent, intent_hash, session_address,
	session_key_enc IS NOT NULL, status, result, failure, expires_at, run_started_at, run_ended_at, created_at, updated_at`

func scanTask(row pgx.Row) (Task, error) {
	var (
		t                                  Task
		owner, vault, chainID, ihash, addr []byte
		status                             string
	)
	err := row.Scan(&t.ID, &owner, &vault, &chainID, &t.Prompt, &t.Constraints, &t.Intent, &ihash, &addr,
		&t.HasSessionKey, &status, &t.Result, &t.Failure, &t.ExpiresAt, &t.RunStartedAt, &t.RunEndedAt, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, fmt.Errorf("agent: scan task: %w", err)
	}
	t.Owner, t.Vault, t.Status = common.BytesToAddress(owner), common.BytesToAddress(vault), Status(status)
	if chainID != nil {
		h := common.BytesToHash(chainID)
		t.ChainTaskID = &h
	}
	if ihash != nil {
		h := common.BytesToHash(ihash)
		t.IntentHash = &h
	}
	if addr != nil {
		a := common.BytesToAddress(addr)
		t.SessionAddress = &a
	}
	return t, nil
}

// CreateDraft records a new task in status draft and returns its id.
func (s *Store) CreateDraft(ctx context.Context, owner, vault common.Address, prompt string, constraints json.RawMessage) (uuid.UUID, error) {
	if len(constraints) == 0 {
		constraints = json.RawMessage(`{}`)
	}
	id := uuid.New()
	_, err := s.db.Pool().Exec(ctx,
		`INSERT INTO agent_tasks (id, owner, vault, prompt, constraints) VALUES ($1, $2, $3, $4, $5)`,
		id, owner.Bytes(), vault.Bytes(), prompt, constraints)
	if err != nil {
		return uuid.Nil, fmt.Errorf("agent: create draft: %w", err)
	}
	return id, nil
}

// MarkAwaitingSignature records the built intent and the encrypted session key.
// It is allowed from draft and as a re-confirm of awaiting_signature.
//
// It also overwrites the task's constraints with the confirmed ones. It rejects
// (ErrInvalid) missing constraints, an empty ciphertext, a zero session address and a zero
// chain task id.
func (s *Store) MarkAwaitingSignature(ctx context.Context, id uuid.UUID, a Awaiting) error {
	switch {
	case len(a.SessionKeyEnc) == 0:
		return fmt.Errorf("%w: empty session key ciphertext", ErrInvalid)
	case a.SessionAddress == (common.Address{}):
		return fmt.Errorf("%w: zero session address", ErrInvalid)
	case a.ChainTaskID == (common.Hash{}):
		return fmt.Errorf("%w: zero chain task id", ErrInvalid)
	case !json.Valid(a.Constraints) || a.Constraints[0] != '{':
		return fmt.Errorf("%w: confirmed constraints must be a JSON object", ErrInvalid)
	}
	var intent any
	if len(a.Intent) > 0 {
		intent = []byte(a.Intent)
	}
	var expires any
	if !a.ExpiresAt.IsZero() {
		expires = a.ExpiresAt
	}
	tag, err := s.db.Pool().Exec(ctx, `UPDATE agent_tasks SET status = 'awaiting_signature', task_id = $2, intent = $3,
		intent_hash = $4, session_address = $5, session_key_enc = $6, expires_at = $7, constraints = $8, updated_at = now()
		WHERE id = $1 AND status IN ('draft', 'awaiting_signature')`,
		id, a.ChainTaskID.Bytes(), intent, a.IntentHash.Bytes(), a.SessionAddress.Bytes(), a.SessionKeyEnc, expires, []byte(a.Constraints))
	if isUnique(err) {
		return ErrChainTaskIDInUse
	}
	if err != nil {
		return fmt.Errorf("agent: mark awaiting signature: %w", err)
	}
	return s.transitionResult(ctx, tag, id)
}

// MarkRunning moves awaiting_signature to running and stamps run_started_at,
// but only if the stored chain task id and session address equal the ones the
// chain confirmed and a session key is still stored. A mismatch (a re-confirm
// racing the owner's signature) is ErrSessionMismatch: the caller should fail
// the task visibly.
func (s *Store) MarkRunning(ctx context.Context, id uuid.UUID, chainTaskID common.Hash, sessionAddr common.Address) error {
	tag, err := s.db.Pool().Exec(ctx, `UPDATE agent_tasks SET status = 'running', run_started_at = now(), updated_at = now()
		WHERE id = $1 AND status = 'awaiting_signature' AND task_id = $2 AND session_address = $3 AND session_key_enc IS NOT NULL`,
		id, chainTaskID.Bytes(), sessionAddr.Bytes())
	if err != nil {
		return fmt.Errorf("agent: mark running: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var (
		status        string
		tid, addr, kx []byte
	)
	err = s.db.Pool().QueryRow(ctx, `SELECT status, task_id, session_address, session_key_enc FROM agent_tasks WHERE id = $1`, id).
		Scan(&status, &tid, &addr, &kx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("agent: check task: %w", err)
	case Status(status) != StatusAwaitingSignature:
		return ErrBadTransition
	case !bytes.Equal(tid, chainTaskID.Bytes()) || !bytes.Equal(addr, sessionAddr.Bytes()):
		return ErrSessionMismatch
	default:
		return ErrNoSessionKey
	}
}

// transitionResult maps a zero-row update to ErrNotFound or ErrBadTransition.
func (s *Store) transitionResult(ctx context.Context, tag pgconn.CommandTag, id uuid.UUID) error {
	if tag.RowsAffected() == 1 {
		return nil
	}
	var one int
	err := s.db.Pool().QueryRow(ctx, `SELECT 1 FROM agent_tasks WHERE id = $1`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("agent: check task: %w", err)
	}
	return ErrBadTransition
}

// allowedFrom lists the statuses each target may be entered from.
var allowedFrom = map[Status][]string{
	StatusRunning:         {string(StatusWaitingApproval)},
	StatusWaitingApproval: {string(StatusRunning)},
	StatusSucceeded:       {string(StatusRunning), string(StatusWaitingApproval)},
	StatusFailed:          {string(StatusRunning), string(StatusWaitingApproval)},
	StatusCancelled:       {string(StatusRunning), string(StatusWaitingApproval), string(StatusAwaitingSignature), string(StatusDraft)},
	StatusExpired:         {string(StatusRunning), string(StatusWaitingApproval), string(StatusAwaitingSignature), string(StatusDraft)},
}

// SetStatus applies a validated status transition. Entering a terminal status
// clears the session key in the same statement and stamps run_ended_at; failure
// is recorded as the task's failure text (typically for failed) after
// RedactString (500 runes; secrets optional, as for AppendStepWithSecrets).
func (s *Store) SetStatus(ctx context.Context, id uuid.UUID, to Status, failure string, secrets ...[]byte) error {
	failure = RedactString(failure, secrets...)
	from, ok := allowedFrom[to]
	if !ok {
		return ErrBadTransition
	}
	tag, err := s.db.Pool().Exec(ctx, `UPDATE agent_tasks SET status = $2,
		session_key_enc = CASE WHEN $3 THEN NULL ELSE session_key_enc END,
		run_ended_at = CASE WHEN $3 THEN now() ELSE run_ended_at END,
		failure = CASE WHEN $4 <> '' THEN $4 ELSE failure END,
		updated_at = now()
		WHERE id = $1 AND status = ANY($5)`, id, string(to), to.Terminal(), failure, from)
	if err != nil {
		return fmt.Errorf("agent: set status: %w", err)
	}
	return s.transitionResult(ctx, tag, id)
}

// SetResult stores the task's result document after Redact and the 32 KiB cap
// (secrets optional, as for AppendStepWithSecrets). An empty result clears it.
func (s *Store) SetResult(ctx context.Context, id uuid.UUID, result json.RawMessage, secrets ...[]byte) error {
	var stored any
	if len(result) > 0 {
		if !json.Valid(result) {
			return fmt.Errorf("%w: result is not valid JSON", ErrInvalid)
		}
		if body := Redact(result, secrets...); body != nil {
			b, err := capPayload(body)
			if err != nil {
				return fmt.Errorf("agent: marshal result: %w", err)
			}
			stored = b
		}
	}
	tag, err := s.db.Pool().Exec(ctx, `UPDATE agent_tasks SET result = $2, updated_at = now() WHERE id = $1`, id, stored)
	if err != nil {
		return fmt.Errorf("agent: set result: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// WipeSessionKey erases the stored encrypted session key (single UPDATE). It is
// idempotent. On a non-terminal task it leaves the task unable to sign, so
// callers wipe only together with a terminal status (prefer SetStatus, which
// does both atomically).
func (s *Store) WipeSessionKey(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Pool().Exec(ctx, `UPDATE agent_tasks SET session_key_enc = NULL, updated_at = now() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("agent: wipe session key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// KeyReader reads a task's encrypted session key. Runner only: never call it
// from an HTTP handler or hand the result to anything that serialises.
type KeyReader interface {
	SessionKeyEnc(ctx context.Context, id uuid.UUID) ([]byte, error)
}

var _ KeyReader = (*Store)(nil)

// SessionKeyEnc returns the encrypted session key for the runner (see
// KeyReader). It is the only way to read the ciphertext and is never part of a
// Task.
func (s *Store) SessionKeyEnc(ctx context.Context, id uuid.UUID) ([]byte, error) {
	var enc []byte
	err := s.db.Pool().QueryRow(ctx, `SELECT session_key_enc FROM agent_tasks WHERE id = $1`, id).Scan(&enc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("agent: read session key: %w", err)
	}
	if enc == nil {
		return nil, ErrNoSessionKey
	}
	return enc, nil
}

// TaskByID returns the owner's task; another owner's task is ErrNotFound.
func (s *Store) TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (Task, error) {
	return scanTask(s.db.Pool().QueryRow(ctx, `SELECT `+taskCols+` FROM agent_tasks WHERE id = $1 AND owner = $2`, id, owner.Bytes()))
}

// TaskByChainID looks a task up by its on-chain task id.
func (s *Store) TaskByChainID(ctx context.Context, taskID common.Hash) (Task, error) {
	return scanTask(s.db.Pool().QueryRow(ctx, `SELECT `+taskCols+` FROM agent_tasks WHERE task_id = $1`, taskID.Bytes()))
}

// TasksByOwner lists the owner's tasks, newest first (limit 1..200, default 50).
func (s *Store) TasksByOwner(ctx context.Context, owner common.Address, limit int) ([]Task, error) {
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	rows, err := s.db.Pool().Query(ctx, `SELECT `+taskCols+` FROM agent_tasks WHERE owner = $1
		ORDER BY created_at DESC, id LIMIT $2`, owner.Bytes(), limit)
	if err != nil {
		return nil, fmt.Errorf("agent: list tasks: %w", err)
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

// AppendStep records a timeline entry; payload is redacted first.
func (s *Store) AppendStep(ctx context.Context, id uuid.UUID, kind StepKind, payload any) (int, error) {
	return s.AppendStepWithSecrets(ctx, id, kind, payload)
}

// AppendStepWithSecrets is AppendStep plus extra secret byte strings (the
// task's raw session key) whose hex/base64 forms must not reach the table.
//
// seq is assigned under a row lock on the task (SELECT ... FOR UPDATE) with
// COALESCE(MAX(seq),0)+1: concurrent appends to one task serialise, so seq is
// gapless without a counter column that could drift, and appends to different
// tasks do not contend. The payload is capped at 32 KiB by truncating strings.
func (s *Store) AppendStepWithSecrets(ctx context.Context, id uuid.UUID, kind StepKind, payload any, secrets ...[]byte) (int, error) {
	return s.appendStep(ctx, id, kind, payload, false, secrets...)
}

// AppendStepIfLive appends a step only while the task is running or
// waiting_approval (checked under the same row lock as the insert). A task in
// any other status gets no step: ok is false and err nil. The runner uses it
// for its "resumed" marker, which must never land on a finished task, and for
// the write-ahead "submitting" payment step (nothing is signed for a task that
// is no longer live). secrets are redaction secrets, as for
// AppendStepWithSecrets.
func (s *Store) AppendStepIfLive(ctx context.Context, id uuid.UUID, kind StepKind, payload any, secrets ...[]byte) (ok bool, err error) {
	_, err = s.appendStep(ctx, id, kind, payload, true, secrets...)
	if errors.Is(err, errNotLive) {
		return false, nil
	}
	return err == nil, err
}

var errNotLive = errors.New("agent: task is not live")

func (s *Store) appendStep(ctx context.Context, id uuid.UUID, kind StepKind, payload any, liveOnly bool, secrets ...[]byte) (int, error) {
	if !kind.valid() {
		return 0, fmt.Errorf("agent: unknown step kind %q", string(kind))
	}
	body := Redact(payload, secrets...)
	if body == nil {
		body = map[string]any{}
	}
	b, err := capPayload(body)
	if err != nil {
		return 0, fmt.Errorf("agent: marshal step: %w", err)
	}
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("agent: append step: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM agent_tasks WHERE id = $1 FOR NO KEY UPDATE`, id).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("agent: append step: %w", err)
	}
	if liveOnly && Status(status) != StatusRunning && Status(status) != StatusWaitingApproval {
		return 0, errNotLive
	}
	var seq int
	err = tx.QueryRow(ctx, `INSERT INTO agent_steps (task, seq, kind, payload)
		SELECT $1, COALESCE(MAX(seq), 0) + 1, $2, $3 FROM agent_steps WHERE task = $1 RETURNING seq`,
		id, string(kind), b).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("agent: append step: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("agent: append step: %w", err)
	}
	return seq, nil
}

// ListSteps returns steps with seq > afterSeq in order (limit 1..1000, default 200).
func (s *Store) ListSteps(ctx context.Context, id uuid.UUID, afterSeq, limit int) ([]Step, error) {
	if limit <= 0 {
		limit = 200
	}
	limit = min(limit, 1000)
	rows, err := s.db.Pool().Query(ctx, `SELECT task, seq, kind, payload, created_at FROM agent_steps
		WHERE task = $1 AND seq > $2 ORDER BY seq LIMIT $3`, id, afterSeq, limit)
	if err != nil {
		return nil, fmt.Errorf("agent: list steps: %w", err)
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var st Step
		var kind string
		if err := rows.Scan(&st.Task, &st.Seq, &kind, &st.Payload, &st.CreatedAt); err != nil {
			return nil, fmt.Errorf("agent: scan step: %w", err)
		}
		st.Kind = StepKind(kind)
		out = append(out, st)
	}
	return out, rows.Err()
}

// SaveQuote records a merchant quote for the task. A duplicate quote id for the
// same task is ErrQuoteExists (quotes are never overwritten).
func (s *Store) SaveQuote(ctx context.Context, id uuid.UUID, q Quote) error {
	item := q.Item
	if len(item) == 0 {
		item = json.RawMessage(`{}`)
	}
	_, err := s.db.Pool().Exec(ctx, `INSERT INTO agent_quotes (task, quote_id, merchant, base_url, cart, merchant_sig, item)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, q.QuoteID, q.Merchant.Bytes(), q.BaseURL, []byte(q.Cart), q.MerchantSig, []byte(item))
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe) && pe.Code == "23505":
		return ErrQuoteExists
	case errors.As(err, &pe) && pe.Code == "23503":
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("agent: save quote: %w", err)
	}
	return nil
}

// GetQuote returns a quote of this task only.
func (s *Store) GetQuote(ctx context.Context, id uuid.UUID, quoteID string) (Quote, error) {
	var q Quote
	var merchant []byte
	err := s.db.Pool().QueryRow(ctx, `SELECT quote_id, merchant, base_url, cart, merchant_sig, item
		FROM agent_quotes WHERE task = $1 AND quote_id = $2`, id, quoteID).
		Scan(&q.QuoteID, &merchant, &q.BaseURL, &q.Cart, &q.MerchantSig, &q.Item)
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrNotFound
	}
	if err != nil {
		return Quote{}, fmt.Errorf("agent: get quote: %w", err)
	}
	q.Merchant = common.BytesToAddress(merchant)
	return q, nil
}

// CountRunsSince counts the owner's tasks that reached running at or after since.
func (s *Store) CountRunsSince(ctx context.Context, owner common.Address, since time.Time) (int, error) {
	var n int
	err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM agent_tasks WHERE owner = $1 AND run_started_at >= $2`,
		owner.Bytes(), since).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("agent: count runs: %w", err)
	}
	return n, nil
}

// CountRunsSinceAll counts all tasks that reached running at or after since.
func (s *Store) CountRunsSinceAll(ctx context.Context, since time.Time) (int, error) {
	var n int
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM agent_tasks WHERE run_started_at >= $1`, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("agent: count runs: %w", err)
	}
	return n, nil
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
