package agent

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// ---- seams -----------------------------------------------------------------

// RunStore is the part of Store the runner and watcher use. *Store implements it.
type RunStore interface {
	KeyReader
	TaskForRun(ctx context.Context, id uuid.UUID) (Task, error)
	TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (Task, error)
	TaskByChainID(ctx context.Context, taskID common.Hash) (Task, error)
	TasksInStatus(ctx context.Context, statuses ...Status) ([]Task, error)
	MarkRunning(ctx context.Context, id uuid.UUID, chainTaskID common.Hash, sessionAddr common.Address) error
	FailUnstarted(ctx context.Context, id uuid.UUID, failure string, secrets ...[]byte) error
	SetStatus(ctx context.Context, id uuid.UUID, to Status, failure string, secrets ...[]byte) error
	SetStatusWithStep(ctx context.Context, id uuid.UUID, to Status, failure string, kind StepKind, payload any, secrets ...[]byte) error
	SetResult(ctx context.Context, id uuid.UUID, result json.RawMessage, secrets ...[]byte) error
	AppendStepWithSecrets(ctx context.Context, id uuid.UUID, kind StepKind, payload any, secrets ...[]byte) (int, error)
	AppendStepIfLive(ctx context.Context, id uuid.UUID, kind StepKind, payload any, secrets ...[]byte) (bool, error)
	ListSteps(ctx context.Context, id uuid.UUID, afterSeq, limit int) ([]Step, error)
	UnstartedEndedTasks(ctx context.Context, since time.Time) ([]Task, error)
	AppendStatusOnce(ctx context.Context, id uuid.UUID, event string, payload any) (bool, error)
	SaveQuote(ctx context.Context, id uuid.UUID, q Quote) error
	GetQuote(ctx context.Context, id uuid.UUID, quoteID string) (Quote, error)
	CountRunsSince(ctx context.Context, owner common.Address, since time.Time) (int, error)
	CountRunsSinceAll(ctx context.Context, since time.Time) (int, error)
}

var _ RunStore = (*Store)(nil)

// KeyOpener decrypts a task's session key. *KeyVault implements it.
type KeyOpener interface {
	Open(task uuid.UUID, enc []byte) (*ecdsa.PrivateKey, error)
}

// SessionRelay relays a session-key operation in-process. *vaultops.Service implements it.
type SessionRelay interface {
	RelaySessionOp(ctx context.Context, req vaultops.SessionOpRequest) (relayer.Result, error)
}

// RelayTracker follows relayed transactions. *relayer.Relayer implements it.
type RelayTracker interface {
	Wait(ctx context.Context, id uuid.UUID) (relayer.Result, error)
	// Lookup returns the row stored under an idempotency key (wrapped
	// relayer.ErrNotFound when there is none).
	Lookup(ctx context.Context, idempotencyKey string) (relayer.Result, error)
}

// EventSource delivers committed indexer events. *indexer.Indexer implements it.
type EventSource interface {
	Subscribe() (<-chan store.Event, func())
}

// OnchainTask is vault.getTask.
type OnchainTask struct {
	SessionKey     common.Address
	Budget         *big.Int
	Spent          *big.Int
	MaxPerPurchase *big.Int
	Expiry         uint64
	IntentHash     common.Hash
	Closed         bool
}

// VaultRules is vault.rules.
type VaultRules struct {
	DailyLimit           *big.Int
	AutoApproveThreshold *big.Int
	Paused               bool
}

// Approval statuses (the vault's ApprovalStatus enum).
const (
	ApprovalNone     uint8 = 0
	ApprovalPending  uint8 = 1
	ApprovalApproved uint8 = 2
	ApprovalRejected uint8 = 3
	ApprovalExpired  uint8 = 4
)

// ApprovalTTL is the vault's APPROVAL_TTL.
const ApprovalTTL = 24 * time.Hour

// OnchainApproval is vault.getApproval.
type OnchainApproval struct {
	TaskID    common.Hash
	OrderID   common.Hash
	Merchant  common.Address
	Amount    *big.Int
	CreatedAt uint64
	Status    uint8
}

// EscrowOrderState is the part of escrow.getOrder the runner reads.
type EscrowOrderState struct {
	Buyer    common.Address
	Merchant common.Address
	Amount   *big.Int
	Status   uint8 // 0 None, 1 Funded, 2 Fulfilled, 3 Disputed, 4 Released, 5 Refunded
}

// VaultState is the chain truth the runner reads. NewChainVaultState adapts *chain.Client.
type VaultState interface {
	HeadTime(ctx context.Context) (uint64, error)
	Task(ctx context.Context, vault common.Address, taskID common.Hash) (OnchainTask, error)
	Rules(ctx context.Context, vault common.Address) (VaultRules, error)
	RemainingToday(ctx context.Context, vault common.Address) (*big.Int, error)
	IsPayee(ctx context.Context, vault, who common.Address) (bool, error)
	Approval(ctx context.Context, vault common.Address, id uint64) (OnchainApproval, error)
	// EscrowOrder reads the escrow order at atBlock (0 = latest).
	EscrowOrder(ctx context.Context, orderKey common.Hash, atBlock uint64) (EscrowOrderState, error)
	// ApprovalRequested returns the id of the vault's ApprovalRequested event in
	// the receipt of tx, if any.
	ApprovalRequested(ctx context.Context, vault common.Address, tx common.Hash) (id uint64, ok bool, err error)
}

// Timing are the runner's waits; zero fields take the defaults.
type Timing struct {
	WaitTimeout    time.Duration // bound of relayer.Wait in pay (120 s)
	OrderPollFor   time.Duration // order_status waits up to this for a change (60 s)
	OrderPollEvery time.Duration // order_status first poll interval (3 s); it doubles after each poll
	OrderPollMax   time.Duration // order_status poll interval cap (5 x OrderPollEvery: 15 s by default)
	ParkPoll       time.Duration // a parked run re-reads its approval this often (15 s)
	ResyncEvery    time.Duration // Watch reconciles with the database this often (60 s)
	CancelWait     time.Duration // Cancel waits this long for the goroutine (10 s)
	ChainLag       time.Duration // pause between chain reads that tolerate node lag (500 ms)
	// SubmitRecheck is how long after an error inside the relayer submit a
	// "no row" lookup must be repeated before the payment counts as not
	// submitted (5 s; the relayer may still be committing the row).
	SubmitRecheck time.Duration
	// DirectoryRetry is the pause between merchant directory reads at a
	// first run start while a task merchant is missing (2 s; 3 reads).
	DirectoryRetry time.Duration
}

func (t Timing) withDefaults() Timing {
	def := func(v *time.Duration, d time.Duration) {
		if *v <= 0 {
			*v = d
		}
	}
	def(&t.WaitTimeout, 120*time.Second)
	def(&t.OrderPollFor, 60*time.Second)
	def(&t.OrderPollEvery, 3*time.Second)
	def(&t.OrderPollMax, 5*t.OrderPollEvery)
	def(&t.ParkPoll, 15*time.Second)
	def(&t.ResyncEvery, 60*time.Second)
	def(&t.CancelWait, 10*time.Second)
	def(&t.ChainLag, 500*time.Millisecond)
	def(&t.SubmitRecheck, 5*time.Second)
	def(&t.DirectoryRetry, 2*time.Second)
	return t
}

// RunnerDeps are the runner's collaborators (Deps.Runner). All are required
// except Events (Watch needs it) and the tuning fields.
type RunnerDeps struct {
	Store   RunStore
	Keys    KeyOpener
	Air     AirClient
	Relay   SessionRelay
	Relayer RelayTracker
	Vault   VaultState
	Events  EventSource
	ChainID uint64
	Limits  Limits
	Timing  Timing
	Effort  string // output_config.effort for runner turns (default "medium")
	// MaxTokens per model turn (default 8192; thinking counts toward it).
	MaxTokens int
	// Sleep waits d or until ctx ends (default: a timer). Tests inject it.
	Sleep func(ctx context.Context, d time.Duration) error
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ---- service-level runner state ----------------------------------------------

type runnerState struct {
	d    RunnerDeps
	lim  Limits
	tm   Timing
	base context.Context
	stop context.CancelFunc

	mu      sync.Mutex
	startMu sync.Mutex // serialises CheckRunCaps + MarkRunning in beginRun
	runs    map[uuid.UUID]*runHandle
	parked  map[approvalKey]*runHandle
	wg      sync.WaitGroup
}

type approvalKey struct {
	vault common.Address
	id    uint64
}

type runHandle struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
	wake   chan struct{}
}

// Reasons a run's context is cancelled from outside; the canceller writes the status.
var (
	errStopOwner    = errors.New("cancelled by the owner")
	errStopChain    = errors.New("task closed on chain")
	errStopShutdown = errors.New("service shutting down")
)

// beforeFinishWrite is a test hook (nil in production): it runs after a run
// decided its end and before the terminal status is written.
var beforeFinishWrite func(context.Context)

// maxRestarts caps CONSECUTIVE resumes with no progress in between (only
// status steps written since the previous resume; a resume while parked on an
// approval counts as progress), so a run that keeps
// crashing the process is not restarted forever; ordinary restarts with
// progress between them do not count.
const maxRestarts = 3

// ErrNotRunnable means Start was called for a task that is not running or waiting_approval.
var ErrNotRunnable = errors.New("agent: task is not in a runnable status")

func newRunnerState(d RunnerDeps) (*runnerState, error) {
	var missing []string
	for name, v := range map[string]any{
		"Store": d.Store, "Keys": d.Keys, "Air": d.Air, "Relay": d.Relay, "Relayer": d.Relayer, "Vault": d.Vault,
	} {
		if v == nil {
			missing = append(missing, name)
		}
	}
	if d.ChainID == 0 {
		missing = append(missing, "ChainID")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("agent: runner deps missing: %s", strings.Join(missing, ", "))
	}
	if d.Effort == "" {
		d.Effort = "medium"
	}
	if d.MaxTokens <= 0 {
		d.MaxTokens = 8192
	}
	if d.Sleep == nil {
		d.Sleep = sleepCtx
	}
	base, stop := context.WithCancel(context.Background())
	return &runnerState{
		d: d, lim: d.Limits.withDefaults(), tm: d.Timing.withDefaults(), base: base, stop: stop,
		runs: map[uuid.UUID]*runHandle{}, parked: map[approvalKey]*runHandle{},
	}, nil
}

// Start runs the task's agent in its own goroutine. The task must be running
// or waiting_approval (Watch marks it running when TaskCreated is indexed); a
// task that already has a goroutine is left alone. A restarted run rebuilds
// its state from the stored steps.
func (s *Service) Start(ctx context.Context, taskID uuid.UUID) error {
	if s.r == nil {
		return ErrRunnerDisabled
	}
	task, err := s.r.d.Store.TaskForRun(ctx, taskID)
	if err != nil {
		return err
	}
	if task.Status != StatusRunning && task.Status != StatusWaitingApproval {
		return fmt.Errorf("%w: %s", ErrNotRunnable, task.Status)
	}
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	if _, ok := s.r.runs[taskID]; ok {
		return nil
	}
	if s.r.base.Err() != nil {
		return errStopShutdown
	}
	rctx, cancel := context.WithCancelCause(s.r.base)
	h := &runHandle{cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1)}
	s.r.runs[taskID] = h
	s.r.wg.Add(1)
	go func() {
		defer s.r.wg.Done()
		defer close(h.done)
		defer s.forget(taskID, h)
		defer cancel(nil)
		s.runTask(rctx, h, taskID)
	}()
	return nil
}

func (s *Service) forget(id uuid.UUID, h *runHandle) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	if s.r.runs[id] == h {
		delete(s.r.runs, id)
	}
	for k, v := range s.r.parked {
		if v == h {
			delete(s.r.parked, k)
		}
	}
}

// WaitRun blocks until the task's goroutine (if any) has exited or ctx ends.
func (s *Service) WaitRun(ctx context.Context, taskID uuid.UUID) error {
	if s.r == nil {
		return ErrRunnerDisabled
	}
	s.r.mu.Lock()
	h := s.r.runs[taskID]
	s.r.mu.Unlock()
	if h == nil {
		return nil
	}
	select {
	case <-h.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Shutdown stops every run goroutine without changing task statuses (they are
// resumed by Resume on the next start) and waits for them or ctx.
func (s *Service) Shutdown(ctx context.Context) error {
	if s.r == nil {
		return nil
	}
	s.r.mu.Lock()
	for _, h := range s.r.runs {
		h.cancel(errStopShutdown)
	}
	s.r.mu.Unlock()
	s.r.stop()
	done := make(chan struct{})
	go func() { s.r.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// stopRun cancels a task's goroutine with cause and waits (bounded) for it.
func (s *Service) stopRun(id uuid.UUID, cause error) {
	s.r.mu.Lock()
	h := s.r.runs[id]
	s.r.mu.Unlock()
	if h == nil {
		return
	}
	h.cancel(cause)
	t := time.NewTimer(s.r.tm.CancelWait)
	defer t.Stop()
	select {
	case <-h.done:
	case <-t.C:
		s.d.Log.Warn("agent run did not stop in time", "task", id)
	}
}

// ---- one run ---------------------------------------------------------------

type runMerchant struct {
	Name        string
	Address     common.Address
	BaseURL     string
	Allowlisted bool
}

type run struct {
	s   *Service
	h   *runHandle
	log *slog.Logger

	task       Task
	rec        IntentRecord
	cons       commerce.Constraints
	chainTask  common.Hash
	intentHash common.Hash
	rate       string
	merchants  []runMerchant

	// Key custody: the private key lives only inside sign's closure; secret is
	// its raw bytes, used solely as a redaction secret for every write.
	sign   func(common.Hash) ([]byte, error)
	secret []byte

	st          runState
	activeStart time.Time
}

// runEnd ends a run with a terminal status.
type runEnd struct {
	status  Status
	failure string
	result  json.RawMessage
}

func (e *runEnd) Error() string { return "run ended: " + string(e.status) + " " + e.failure }

func endFailed(format string, args ...any) error {
	return &runEnd{status: StatusFailed, failure: fmt.Sprintf(format, args...)}
}

// errNotLiveTask ends a run whose task was ended by another writer (found
// when the write-ahead payment step is refused): nothing more is written.
var errNotLiveTask = errors.New("agent: the task is no longer live")

// errKeyOpen: the stored session key could not be decrypted.
var errKeyOpen = errors.New("agent: session key could not be opened")

const failKeyOpen = "the session key could not be opened; create a new task"

// errStore marks an infrastructure failure of our own store: the goroutine
// stops and the run is resumed later from its steps.
type errStore struct{ err error }

func (e *errStore) Error() string { return "agent store: " + e.err.Error() }
func (e *errStore) Unwrap() error { return e.err }

func (s *Service) runTask(ctx context.Context, h *runHandle, id uuid.UUID) {
	log := s.d.Log.With("task", id)
	var rn *run
	defer func() {
		if p := recover(); p != nil {
			s.recoverRun(ctx, id, rn, p, log)
		}
		if rn != nil {
			rn.wipe()
		}
	}()
	s.markResume(ctx, id)
	var err error
	rn, err = s.loadRun(ctx, h, id, log)
	if errors.Is(err, errKeyOpen) {
		// Typically ERRAND_AGENT_KEY_SECRET changed since the task was
		// created: no run of it can sign again. Fail it, keeping any payment.
		log.Error("agent session key could not be opened; was ERRAND_AGENT_KEY_SECRET changed since the task was created? The task fails")
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := s.endStopped(wctx, id, StatusFailed, failKeyOpen); err != nil && !errors.Is(err, ErrBadTransition) {
			log.Error("agent: store terminal status", "err", err)
		}
		return
	}
	if err != nil {
		var end *runEnd
		if errors.As(err, &end) && rn != nil {
			rn.finish(ctx, err)
			return
		}
		if errors.As(err, &end) {
			// Failed before the key was opened: no secret to pass.
			s.writeEnd(ctx, id, nil, end, log)
			return
		}
		if ctx.Err() == nil {
			log.Error("agent run could not start", "err", err)
		}
		return
	}
	rn.finish(ctx, rn.execute(ctx))
}

// recoverRun ends a run whose goroutine panicked: failed with a constant
// text (plus the payment to follow up, if any), key wiped by SetStatus. The
// stack is logged once, server-side.
func (s *Service) recoverRun(ctx context.Context, id uuid.UUID, rn *run, p any, log *slog.Logger) {
	defer func() {
		if p2 := recover(); p2 != nil {
			log.Error("agent run recovery failed", "panicType", fmt.Sprintf("%T", p2))
			if rn != nil {
				rn.wipe()
			}
		}
	}()
	var secret []byte
	if rn != nil {
		secret = rn.secret
	}
	// Only the panic's type and the stack's frames are logged: an arbitrary
	// panic value could carry key material in a form redaction cannot see.
	log.Error("agent run panicked", "panicType", fmt.Sprintf("%T", p), "stack", sanitizeStack(debug.Stack()))
	end := &runEnd{status: StatusFailed, failure: "internal error"}
	st := stepStatus{Event: "failed"}
	if rn != nil {
		end.failure += rn.paymentNote()
		st.Payment = rn.paymentRef()
	}
	st.Message = end.failure
	if rn != nil {
		_ = rn.step(ctx, StepStatus, st)
	}
	s.writeEnd(ctx, id, secret, end, log)
}

// maxStackLog caps a logged stack; the top frames (the panicking one
// included) are kept.
const maxStackLog = 4 << 10

// sanitizeStack keeps a stack's function names and file:line positions but
// drops every argument list (raw argument words could hold key bytes) and
// caps the result at 4 KiB.
func sanitizeStack(b []byte) string {
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "\t") || !strings.HasSuffix(l, ")") {
			continue
		}
		if j := strings.LastIndexByte(l, '('); j > 0 {
			lines[i] = l[:j] + "(...)"
		}
	}
	out := strings.Join(lines, "\n")
	if len(out) > maxStackLog {
		out = out[:maxStackLog]
	}
	return out
}

// markResume writes the "resumed" marker for a run that already has steps,
// before any fallible loading, so a crash while loading still counts toward
// the restart cap.
func (s *Service) markResume(ctx context.Context, id uuid.UUID) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	steps, err := s.r.d.Store.ListSteps(wctx, id, 0, 1)
	if err != nil || len(steps) == 0 {
		return
	}
	// Only on a live task: a run that lost a race with a cancel or a terminal
	// write must not leave a stray "resumed" step on the finished task.
	_, _ = s.r.d.Store.AppendStepIfLive(wctx, id, StepStatus, stepStatus{Event: "resumed"})
}

// paymentNote tells the owner about a payment that exists or is in flight
// (empty when there is none), so a failed run still links to it.
//
// The three texts are a contract (the web parses them; prefer the structured
// payment field of the terminal status step):
//
//	; a payment was made (order 0x<64 hex>): check the order
//	; a payment is in flight (relay tx <uuid>): check it before paying again
//	; a payment is waiting for approval (approval <n>, relay tx <uuid>)
//
// While a submission is not yet matched to a relay row ("submitting" or
// "unknown"), <uuid> is the word "pending" (the structured payment field
// carries the idempotency key).
func (rn *run) paymentNote() string { return rn.st.paymentNote() }

func (s *runState) paymentNote() string {
	ref := s.paymentRef()
	if ref == nil {
		return ""
	}
	switch ref.State {
	case "paid":
		return fmt.Sprintf("; a payment was made (order %s): check the order", ref.OrderKey)
	case "needs_approval":
		return fmt.Sprintf("; a payment is waiting for approval (approval %d, relay tx %s)", ref.ApprovalID, ref.relay())
	default:
		return fmt.Sprintf("; a payment is in flight (relay tx %s): check it before paying again", ref.relay())
	}
}

// stepPaymentRef is the structured payment fact of a terminal status step.
type stepPaymentRef struct {
	State          string `json:"state"` // paid | in_flight | needs_approval
	OrderKey       string `json:"orderKey,omitempty"`
	RelayTxID      string `json:"relayTxId,omitempty"`
	ApprovalID     uint64 `json:"approvalId,omitempty"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

func (r *stepPaymentRef) relay() string {
	if r.RelayTxID == "" {
		return "pending"
	}
	return r.RelayTxID
}

// paymentRef describes the run's payment, or nil when there is none.
func (rn *run) paymentRef() *stepPaymentRef { return rn.st.paymentRef() }

func (s *runState) paymentRef() *stepPaymentRef {
	if p := s.paid; p != nil {
		return &stepPaymentRef{State: "paid", OrderKey: p.OrderKey.Hex()}
	}
	q := s.unresolvedQuote()
	if q == "" {
		return nil
	}
	ps := s.pays[q]
	ref := &stepPaymentRef{State: "in_flight", IdempotencyKey: ps.Key}
	if ps.RelayID != uuid.Nil {
		ref.RelayTxID = ps.RelayID.String()
	}
	if ps.Status == "needs_approval" && s.pending != nil {
		ref.State, ref.ApprovalID = "needs_approval", s.pending.ApprovalID
	}
	return ref
}

// storedState replays a task's stored steps into a run state, for writers
// that have no live run (the canceller after the run stopped, a run that
// cannot open its key). Steps hold no key material.
func (s *Service) storedState(ctx context.Context, id uuid.UUID) (runState, error) {
	st := newRunState()
	after := 0
	for {
		steps, err := s.r.d.Store.ListSteps(ctx, id, after, 1000)
		if err != nil {
			return runState{}, err
		}
		for _, x := range steps {
			st.replay(x)
			after = x.Seq
		}
		if len(steps) < 1000 {
			return st, nil
		}
	}
}

// approvalRejectHint tells the owner how to release a pending approval's
// reservation that no run will resolve any more.
const approvalRejectHint = "Reject it from the Approvals page to release the reserved budget."

// endStopped writes the terminal status of a task whose run was stopped from
// outside (or never got its key). Without a payment it is a plain status
// write with base as the failure text. With one, the failure text is base
// plus the payment note (and, for a pending approval, how to release it), and
// a terminal status step with the structured payment is written in the same
// transaction (nothing is written when another terminal status won).
func (s *Service) endStopped(ctx context.Context, id uuid.UUID, to Status, base string) error {
	st, err := s.storedState(ctx, id)
	if err != nil {
		return err
	}
	ref := st.paymentRef()
	if ref == nil {
		return s.r.d.Store.SetStatus(ctx, id, to, base)
	}
	failure := base + st.paymentNote()
	if ref.State == "needs_approval" {
		failure += ". " + approvalRejectHint
	}
	event := map[Status]string{StatusFailed: "failed", StatusCancelled: "cancelled", StatusExpired: "expired"}[to]
	return s.r.d.Store.SetStatusWithStep(ctx, id, to, failure, StepStatus, stepStatus{Event: event, Message: failure, Payment: ref})
}

// loadRun reads the task, opens the session key and rebuilds the run state.
func (s *Service) loadRun(ctx context.Context, h *runHandle, id uuid.UUID, log *slog.Logger) (*run, error) {
	d := s.r.d
	task, err := d.Store.TaskForRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != StatusRunning && task.Status != StatusWaitingApproval {
		return nil, fmt.Errorf("%w: %s", ErrNotRunnable, task.Status)
	}
	if task.ChainTaskID == nil || task.IntentHash == nil || task.SessionAddress == nil {
		return nil, endFailed("the task record is incomplete; create a new task")
	}
	rec, err := ParseIntentRecord(task.Intent)
	if err != nil {
		return nil, endFailed("the task's intent could not be read; create a new task")
	}
	if in, err := rec.Intent.EIP712(); err != nil {
		return nil, endFailed("the task's intent could not be read; create a new task")
	} else if h, err := eip712.IntentStructHash(in); err != nil || h != *task.IntentHash {
		return nil, endFailed("the task's stored intent does not match its intent hash; create a new task")
	}
	cons, err := commerce.ParseConstraints(task.Constraints)
	if err != nil || cons.Validate() != nil || cons.Hash() != rec.Intent.ConstraintsHash {
		return nil, endFailed("the task's confirmed constraints do not match its intent; create a new task")
	}
	rn := &run{
		s: s, h: h, log: log, task: task, rec: rec, cons: cons,
		chainTask: *task.ChainTaskID, intentHash: *task.IntentHash, rate: rec.Rate,
	}
	if rn.rate == "" {
		rn.rate = s.d.Rate
	}
	enc, err := d.Store.SessionKeyEnc(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNoSessionKey) {
			return nil, endFailed("the task's session key is gone; create a new task")
		}
		return nil, err
	}
	key, err := d.Keys.Open(id, enc)
	if err != nil {
		return nil, errKeyOpen
	}
	rn.secret = crypto.FromECDSA(key) // 32 bytes, left-padded
	rn.sign = func(digest common.Hash) ([]byte, error) { return eip712.Sign(digest, key) }
	if crypto.PubkeyToAddress(key.PublicKey) != *task.SessionAddress {
		return rn, endFailed("the stored session key does not match the task; create a new task")
	}
	rn.activeStart = s.d.Now()
	if err := rn.rebuild(ctx); err != nil {
		return rn, err
	}
	if rn.st.resumes > maxRestarts {
		return rn, endFailed("the run was restarted %d times in a row without progress and is stopped; create a new task%s", maxRestarts, rn.paymentNote())
	}
	if err := rn.resolveMerchants(ctx); err != nil {
		return rn, err
	}
	return rn, nil
}

func (rn *run) wipe() {
	for i := range rn.secret {
		rn.secret[i] = 0
	}
	rn.sign = nil
}

// step appends a timeline entry, always passing the raw key as a redaction secret.
func (rn *run) step(ctx context.Context, kind StepKind, payload any) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if _, err := rn.s.r.d.Store.AppendStepWithSecrets(wctx, rn.task.ID, kind, payload, rn.secret); err != nil {
		return &errStore{err}
	}
	return nil
}

// finish writes the terminal status for err (nil means the loop returned
// without an end, which cannot happen) unless the run was stopped from outside.
func (rn *run) finish(ctx context.Context, err error) {
	if err == nil {
		return
	}
	var done *runEnd
	booked := errors.As(err, &done) && done.status == StatusSucceeded
	if beforeFinishWrite != nil {
		beforeFinishWrite(ctx)
	}
	if cause := context.Cause(ctx); cause != nil && ctx.Err() != nil && !booked {
		// Stopped from outside (owner cancel, chain close, shutdown): the
		// canceller owns the status; shutdown leaves the run for Resume. A
		// verified booking is the exception: it is written even then, and as
		// the first terminal write it wins over a cancel that arrives after.
		return
	}
	var se *errStore
	if errors.As(err, &se) {
		rn.log.Error("agent run stopped: store unavailable", "err", se.err)
		return
	}
	if errors.Is(err, errNotLiveTask) {
		// Another writer ended the task (its terminal status stands).
		rn.log.Info("agent run stopped: the task is no longer live")
		return
	}
	var end *runEnd
	if !errors.As(err, &end) {
		var ce *capError
		if errors.As(err, &ce) {
			end = &runEnd{status: StatusFailed, failure: ce.msg}
			_ = rn.step(ctx, StepStatus, stepStatus{Event: "cap", Message: ce.msg})
		} else {
			rn.log.Error("agent run failed", "err", err)
			end = &runEnd{status: StatusFailed, failure: "the run stopped because of an internal error"}
		}
	}
	event := map[Status]string{StatusSucceeded: "succeeded", StatusFailed: "failed", StatusExpired: "expired", StatusCancelled: "cancelled"}[end.status]
	_ = rn.step(ctx, StepStatus, stepStatus{Event: event, Message: end.failure, Payment: rn.paymentRef()})
	rn.s.writeEnd(ctx, rn.task.ID, rn.secret, end, rn.log)
}

// writeEnd writes a run's terminal status. The first terminal write wins
// (SetStatus refuses a second one with ErrBadTransition); the result document
// is written only when our status write won, so a task cancelled first never
// shows a result.
func (s *Service) writeEnd(ctx context.Context, id uuid.UUID, secret []byte, end *runEnd, log *slog.Logger) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var secrets [][]byte
	if secret != nil {
		secrets = append(secrets, secret)
	}
	if err := s.r.d.Store.SetStatus(wctx, id, end.status, end.failure, secrets...); err != nil {
		if !errors.Is(err, ErrBadTransition) {
			log.Error("agent: store terminal status", "err", err)
		}
		return
	}
	if len(end.result) > 0 {
		if err := s.r.d.Store.SetResult(wctx, id, end.result, secrets...); err != nil {
			log.Error("agent: store result", "err", err)
		}
	}
}

// tick adds the active time since the last tick to the counters.
func (rn *run) tick() {
	now := rn.s.d.Now()
	if d := now.Sub(rn.activeStart); d > 0 {
		rn.st.c.ActiveMs += d.Milliseconds()
	}
	rn.activeStart = now
}

func (rn *run) expired() bool {
	return rn.task.ExpiresAt != nil && !rn.s.d.Now().Before(*rn.task.ExpiresAt)
}

// execute is the run: re-attach and park first if a payment is in flight, then the model loop.
func (rn *run) execute(ctx context.Context) error {
	resumed := rn.st.started
	if !resumed {
		if err := rn.step(ctx, StepStatus, stepStatus{Event: "run_started", Merchants: rn.stepMerchants()}); err != nil {
			return err
		}
		rn.st.started = true
	}
	if rn.task.Status == StatusWaitingApproval && rn.st.pending == nil {
		// The status says parked but no approval was recorded (crash between
		// the two writes): the payment step tells, so this cannot persist.
		if err := rn.s.r.d.Store.SetStatus(ctx, rn.task.ID, StatusRunning, "", rn.secret); err != nil && !errors.Is(err, ErrBadTransition) {
			return &errStore{err}
		}
	}
	var note string
	if resumed {
		// A payment submitted (or about to be) before the interruption is
		// resolved before anything else.
		if qid := rn.st.unresolvedQuote(); qid != "" {
			var out toolOutcome
			switch ps := rn.st.pays[qid]; {
			case ps.Status == "submitted" && ps.RelayID != uuid.Nil:
				out = rn.payAttach(ctx, qid)
			case ps.Status == "submitting" || ps.Status == "unknown":
				out, _ = rn.resolveSubmission(ctx, qid)
			}
			if out.end != nil {
				return out.end
			}
		}
		if rn.st.pending != nil {
			out := rn.park(ctx)
			if out.end != nil {
				return out.end
			}
		}
		note = rn.summary()
	}
	return rn.loop(ctx, note)
}

// loop is the model conversation. note, when set, starts a fresh conversation
// after a restart (old assistant turns are not replayed: their thinking blocks
// were never persisted).
func (rn *run) loop(ctx context.Context, note string) error {
	d := rn.s.r.d
	system, err := rn.systemPrompt()
	if err != nil {
		return endFailed("the task could not be described to the model")
	}
	first := firstUserMessage
	if note != "" {
		first = note
	}
	msgs := []Message{{Role: "user", Content: []Block{{Type: "text", Text: first}}}}
	tools := RunnerTools()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rn.tick()
		if rn.expired() {
			return &runEnd{status: StatusExpired, failure: "the task expired before the flight was booked"}
		}
		if err := rn.capCheck(counters.beforeTurn); err != nil {
			return err
		}
		if rn.inGrace() && !rn.st.graceNoted {
			rn.st.graceNoted = true
			if err := rn.step(ctx, StepStatus, stepStatus{Event: "grace", Message: "the run reached a limit after a payment; it may only conclude now"}); err != nil {
				return err
			}
		}
		remaining := rn.limits().MaxActive - time.Duration(rn.st.c.ActiveMs)*time.Millisecond
		mctx, cancel := context.WithTimeout(ctx, remaining)
		resp, err := rn.s.d.Model.Complete(mctx, ModelRequest{
			System: system, Messages: msgs, Tools: tools, MaxTokens: d.MaxTokens,
			DisableParallelTools: true, Effort: d.Effort,
		})
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rn.st.c.Turns++
		rn.st.c.InputTokens += resp.InputTokens
		rn.st.c.OutputTokens += resp.OutputTokens
		rn.tick()
		if err != nil {
			if mctx.Err() != nil && errors.Is(mctx.Err(), context.DeadlineExceeded) {
				return rn.capCheck(func(counters, Limits) error {
					return capErr("stopped: the run reached its limit of %s of active time", rn.limits().MaxActive)
				})
			}
			rn.log.Warn("agent model call failed", "err", err)
			_ = rn.step(ctx, StepError, stepError{Code: "model_unavailable", Message: "the model could not be reached"})
			return endFailed("the model was unavailable")
		}
		if err := rn.step(ctx, StepThought, rn.thought(resp)); err != nil {
			return err
		}
		if err := rn.capCheck(counters.afterResponse); err != nil {
			return err
		}
		msgs = append(msgs, Message{Role: "assistant", Content: resp.Content})
		switch resp.StopReason {
		case "tool_use":
			var uses []Block
			for _, b := range resp.Content {
				if b.Type == "tool_use" {
					uses = append(uses, b)
				}
			}
			if len(uses) == 0 {
				return endFailed("the model asked for a tool without naming one")
			}
			results := make([]Block, 0, len(uses))
			out := rn.execTool(ctx, uses[0])
			if out.end != nil {
				return out.end
			}
			results = append(results, out.block(uses[0].ToolUseID))
			for _, extra := range uses[1:] {
				results = append(results, toolErrorBlock(extra.ToolUseID, "one_call_per_turn",
					"only one tool call per turn is executed; call it again in a later turn"))
			}
			msgs = append(msgs, Message{Role: "user", Content: results})
		case "end_turn", "stop_sequence":
			rn.st.reminders++
			if err := rn.step(ctx, StepStatus, stepStatus{Event: "no_finish", Message: "the model ended its turn without calling finish"}); err != nil {
				return err
			}
			if rn.st.reminders >= 2 {
				return endFailed("the agent stopped twice without calling finish")
			}
			msgs = append(msgs, Message{Role: "user", Content: []Block{{Type: "text", Text: finishReminder}}})
		case "max_tokens":
			return endFailed("the model's answer was cut off (max_tokens)")
		case "refusal":
			return endFailed("the model declined to continue this task")
		default:
			// pause_turn only occurs with server-side tools, which the runner
			// never sends; anything else is unexpected.
			return endFailed("the model stopped for an unexpected reason (%s)", clip(resp.StopReason, 40))
		}
	}
}

func (rn *run) thought(resp ModelResponse) stepThought {
	var text []string
	thinking := 0
	for _, b := range resp.Content {
		switch b.Type {
		case "text":
			text = append(text, b.Text)
		case "thinking", "redacted_thinking":
			thinking++ // content is never stored
		}
	}
	return stepThought{
		Turn: rn.st.c.Turns, Text: clip(strings.Join(text, "\n"), maxThoughtRunes), ThinkingBlocks: thinking,
		InputTokens: resp.InputTokens, OutputTokens: resp.OutputTokens, ActiveMs: rn.st.c.ActiveMs,
		StopReason: clip(resp.StopReason, 40),
	}
}

func (rn *run) systemPrompt() (string, error) {
	budget, ok1 := new(big.Int).SetString(rn.rec.Intent.Budget, 10)
	maxPer, ok2 := new(big.Int).SetString(rn.rec.Intent.MaxPerPurchase, 10)
	if !ok1 || !ok2 {
		return "", errors.New("intent amounts")
	}
	in := promptInput{
		Constraints: rn.cons, BudgetUSD: rn.rec.Input.BudgetUSD, BudgetBase: formatTUSD8(budget),
		MaxPerUSD: rn.rec.Input.MaxPerPurchaseUSD, MaxPerBase: formatTUSD8(maxPer), Rate: rn.rate,
		ExpiresAt:   time.Unix(int64(rn.rec.Intent.Expiry), 0),
		BlockedDemo: rn.rec.Input.AllowBlockedDemo,
	}
	for _, m := range rn.merchants {
		in.Merchants = append(in.Merchants, promptMerchant{Name: m.Name, Allowlisted: m.Allowlisted})
	}
	return systemPrompt(in)
}

// resolveMerchants maps the intent's merchant addresses to directory entries
// (name and base URL from operator configuration) and their allowlist state on
// chain. A first start records the snapshot in the run_started step; a resume
// keeps the recorded names.
func (rn *run) resolveMerchants(ctx context.Context) error {
	byAddr := map[common.Address]MerchantInfo{}
	missing := func() bool {
		for _, a := range rn.rec.Intent.Merchants {
			if _, ok := byAddr[a]; !ok {
				return true
			}
		}
		return false
	}
	for try := 1; ; try++ {
		offered, _ := rn.s.d.Merchants.List(ctx)
		for _, m := range offered {
			byAddr[m.Address] = m
		}
		// A first start snapshots the merchants: a transient /air/info
		// failure must not drop one for the whole run.
		if rn.st.started || !missing() || try >= directoryTries {
			break
		}
		if err := rn.s.r.d.Sleep(ctx, rn.s.r.tm.DirectoryRetry); err != nil {
			return err
		}
	}
	names := map[string]bool{}
	for _, addr := range rn.rec.Intent.Merchants {
		name := ""
		if snap, ok := rn.st.snapshot[addr]; ok {
			name = snap.Name
		}
		info, ok := byAddr[addr]
		if !ok && name == "" {
			continue // not offered right now and never seen: skip it
		}
		if name == "" {
			name = info.Name
		}
		if names[name] {
			// Same display name as another task merchant: keep both, told
			// apart by the short address (recorded in run_started, so a
			// resume keeps it).
			hx := addr.Hex()
			name = fmt.Sprintf("%s (%s…%s)", name, hx[:6], hx[len(hx)-4:])
		}
		names[name] = true
		allowed, err := rn.s.r.d.Vault.IsPayee(ctx, rn.task.Vault, addr)
		if err != nil {
			allowed = rn.st.snapshot[addr].Allowlisted
		}
		rn.merchants = append(rn.merchants, runMerchant{Name: name, Address: addr, BaseURL: info.BaseURL, Allowlisted: allowed})
	}
	if len(rn.merchants) == 0 {
		return endFailed("none of the task's merchants is reachable")
	}
	return nil
}

// directoryTries bounds the merchant directory reads at a first run start.
const directoryTries = 3

func (rn *run) stepMerchants() []stepMerchant {
	out := make([]stepMerchant, len(rn.merchants))
	for i, m := range rn.merchants {
		out[i] = stepMerchant{Name: m.Name, Address: m.Address, Allowlisted: m.Allowlisted}
	}
	return out
}

func (rn *run) merchantByName(name string) (runMerchant, bool) {
	for _, m := range rn.merchants {
		if m.Name == name {
			return m, true
		}
	}
	return runMerchant{}, false
}

func (rn *run) merchantByAddr(a common.Address) (runMerchant, bool) {
	for _, m := range rn.merchants {
		if m.Address == a {
			return m, true
		}
	}
	return runMerchant{}, false
}

// ---- step payloads (the dashboard renders these) ------------------------------

const (
	maxThoughtRunes = 2000
	maxSummaryRunes = 300
)

type stepMerchant struct {
	Name        string         `json:"name"`
	Address     common.Address `json:"address"`
	Allowlisted bool           `json:"allowlisted"`
}

type stepStatus struct {
	Event      string         `json:"event"`
	Message    string         `json:"message,omitempty"`
	Merchants  []stepMerchant `json:"merchants,omitempty"`
	ApprovalID uint64         `json:"approvalId,omitempty"`
	Approved   *bool          `json:"approved,omitempty"`
	// Payment is set on terminal status steps when a payment exists.
	Payment *stepPaymentRef `json:"payment,omitempty"`
	// ChainTaskOpen is set on the chain_task_open event: the on-chain task
	// exists and is open although this task ended without running.
	ChainTaskOpen bool `json:"chainTaskOpen,omitempty"`
}

type stepThought struct {
	Turn           int    `json:"turn"`
	Text           string `json:"text"`
	ThinkingBlocks int    `json:"thinkingBlocks"`
	InputTokens    int    `json:"inputTokens"`
	OutputTokens   int    `json:"outputTokens"`
	ActiveMs       int64  `json:"activeMs"`
	StopReason     string `json:"stopReason"`
}

type stepToolCall struct {
	Turn int    `json:"turn"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Args any    `json:"args"`
	// Invalid marks input that failed validation (the tool did not run).
	Invalid bool `json:"invalid,omitempty"`
}

type stepToolResult struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	OK       bool            `json:"ok"`
	Code     string          `json:"code,omitempty"`
	Summary  string          `json:"summary"`
	Data     json.RawMessage `json:"data,omitempty"`
	ActiveMs int64           `json:"activeMs"`
}

type stepPayment struct {
	QuoteID  string `json:"quoteId"`
	Merchant string `json:"merchant"` // display name
	// MerchantAddress and AmountBaseUnits come from the signed cart, so the
	// console can match an approval (merchant, amount) to this payment.
	MerchantAddress string `json:"merchantAddress,omitempty"`
	AmountBaseUnits string `json:"amountBaseUnits,omitempty"`
	Display         string `json:"display"`
	Attempt         int    `json:"attempt"`
	RelayTxID       string `json:"relayTxId,omitempty"`
	// Status: submitting (write-ahead, nothing known yet) | submitted (relay
	// row known) | unknown (relay lookup failed) | paid | needs_approval |
	// declined | rejected | not_submitted (relayer confirmed no row).
	// Unresolved: submitting, submitted, unknown, needs_approval.
	Status         string `json:"status"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	OrderKey       string `json:"orderKey,omitempty"`
	ApprovalID     uint64 `json:"approvalId,omitempty"`
	TxHash         string `json:"txHash,omitempty"`
	Blocked        bool   `json:"blocked,omitempty"`
	ErrorName      string `json:"errorName,omitempty"`
	Reason         string `json:"reason,omitempty"`
	CreatedAt      uint64 `json:"approvalCreatedAt,omitempty"`
	// UncertainAt (unix ms, service clock) marks an "unknown" payment whose
	// submit failed inside the relayer: a "no row" answer is trusted only
	// Timing.SubmitRecheck after it.
	UncertainAt int64 `json:"uncertainAt,omitempty"`
}

type stepError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ---- persisted run state ---------------------------------------------------------

type offerNote struct {
	Merchant string
	OfferID  string
	Flight   string
	PriceUSD string
	Amount   *big.Int // base units shown to the model (nil for steps written before this field)
	Display  string
}

type quoteNote struct {
	Merchant string
	Display  string
}

type payState struct {
	UncertainAt int64  // see stepPayment.UncertainAt
	Key         string // idempotency key of the latest attempt
	Attempt     int
	RelayID     uuid.UUID
	Status      string
	Blocked     bool
	ErrorName   string
}

type paidOrder struct {
	QuoteID  string
	Merchant string
	OrderKey common.Hash
	TxHash   common.Hash
}

type pendingApproval struct {
	QuoteID    string
	ApprovalID uint64
	CreatedAt  uint64
	TxHash     common.Hash
}

type orderNote struct {
	Status string
	Ref    string
}

type runState struct {
	started    bool
	graceNoted bool
	resumes    int
	c          counters
	reminders  int
	snapshot   map[common.Address]stepMerchant
	offers     map[string]map[string]offerNote // merchant name -> offer id -> what the model was shown
	offerList  []offerNote
	quotes     map[string]quoteNote
	quoteIDs   []string
	pays       map[string]*payState
	paid       *paidOrder
	pending    *pendingApproval
	orders     map[common.Hash]orderNote
}

func newRunState() runState {
	return runState{
		snapshot: map[common.Address]stepMerchant{}, offers: map[string]map[string]offerNote{},
		quotes: map[string]quoteNote{}, pays: map[string]*payState{}, orders: map[common.Hash]orderNote{},
	}
}

// unresolvedQuote returns the quote whose payment is in flight: about to be
// submitted (write-ahead), submitted but not classified from chain truth,
// waiting for the owner's approval, or in an unknown submission state. At
// most one exists per run.
func (s *runState) unresolvedQuote() string {
	for q, p := range s.pays {
		switch p.Status {
		case "submitting", "submitted", "needs_approval", "unknown":
			return q
		}
	}
	return ""
}

func (s *runState) addOffer(merchant string, o offerNote) {
	if s.offers[merchant] == nil {
		s.offers[merchant] = map[string]offerNote{}
	}
	if _, seen := s.offers[merchant][o.OfferID]; !seen {
		s.offerList = append(s.offerList, o)
	}
	s.offers[merchant][o.OfferID] = o // the latest search shows the current price
}

func (s *runState) addQuote(id string, n quoteNote) {
	if _, ok := s.quotes[id]; !ok {
		s.quoteIDs = append(s.quoteIDs, id)
	}
	s.quotes[id] = n
}

func (s *runState) pay(q string) *payState {
	if s.pays[q] == nil {
		s.pays[q] = &payState{}
	}
	return s.pays[q]
}

// applyPayment updates the state from a payment step (live and on rebuild).
func (s *runState) applyPayment(p stepPayment) {
	ps := s.pay(p.QuoteID)
	if p.Attempt > ps.Attempt {
		ps.Attempt = p.Attempt
	}
	if p.RelayTxID != "" {
		if id, err := uuid.Parse(p.RelayTxID); err == nil {
			ps.RelayID = id
		}
	}
	if p.IdempotencyKey != "" {
		ps.Key = p.IdempotencyKey
	}
	ps.Status = p.Status
	ps.ErrorName = p.ErrorName
	switch {
	case p.Status != "unknown":
		ps.UncertainAt = 0
	case p.UncertainAt != 0:
		ps.UncertainAt = p.UncertainAt
	}
	if p.Blocked {
		ps.Blocked = true
	}
	switch p.Status {
	case "paid":
		s.pending = nil
		s.paid = &paidOrder{QuoteID: p.QuoteID, Merchant: p.Merchant, OrderKey: common.HexToHash(p.OrderKey), TxHash: common.HexToHash(p.TxHash)}
	case "needs_approval":
		s.pending = &pendingApproval{QuoteID: p.QuoteID, ApprovalID: p.ApprovalID, CreatedAt: p.CreatedAt, TxHash: common.HexToHash(p.TxHash)}
	case "declined":
		s.pending = nil
	}
}

// rebuild replays the stored steps into the run state (counters, offers,
// quotes, payments, orders). Nothing in a step holds key material.
func (rn *run) rebuild(ctx context.Context) error {
	rn.st = newRunState()
	after := 0
	for {
		steps, err := rn.s.r.d.Store.ListSteps(ctx, rn.task.ID, after, 1000)
		if err != nil {
			return &errStore{err}
		}
		for _, st := range steps {
			rn.st.replay(st)
			after = st.Seq
		}
		if len(steps) < 1000 {
			return nil
		}
	}
}

func (s *runState) replay(st Step) {
	if st.Kind != StepStatus {
		s.resumes = 0 // progress since the last resume
	}
	switch st.Kind {
	case StepStatus:
		var p stepStatus
		if json.Unmarshal(st.Payload, &p) != nil {
			return
		}
		switch p.Event {
		case "run_started":
			s.started = true
			for _, m := range p.Merchants {
				s.snapshot[m.Address] = m
			}
		case "no_finish":
			s.reminders++
		case "resumed":
			// A run parked on the owner's approval makes no steps while it
			// waits, so a restart then (a deploy) is progress, not a crash
			// loop: only resumes with no approval pending count.
			if s.pending == nil {
				s.resumes++
			}
		}
	case StepThought:
		var p stepThought
		if json.Unmarshal(st.Payload, &p) != nil {
			return
		}
		s.c.Turns++
		s.c.InputTokens += p.InputTokens
		s.c.OutputTokens += p.OutputTokens
		s.c.ActiveMs = max(s.c.ActiveMs, p.ActiveMs)
	case StepToolCall:
		var p stepToolCall
		if json.Unmarshal(st.Payload, &p) != nil {
			return
		}
		s.c.ToolCalls++
		if p.Name == ToolSearchFlights && !p.Invalid {
			s.c.Searches++
		}
	case StepToolResult:
		var p stepToolResult
		if json.Unmarshal(st.Payload, &p) != nil {
			return
		}
		s.c.ActiveMs = max(s.c.ActiveMs, p.ActiveMs)
		if !p.OK {
			return
		}
		switch p.Name {
		case ToolSearchFlights:
			var r searchResult
			if json.Unmarshal(p.Data, &r) == nil {
				for _, o := range r.Offers {
					s.addOffer(r.Merchant, o.note(r.Merchant))
				}
			}
		case ToolGetQuote:
			var r quoteResult
			if json.Unmarshal(p.Data, &r) == nil && r.QuoteID != "" {
				s.addQuote(r.QuoteID, quoteNote{Merchant: r.Merchant, Display: r.Display})
			}
		case ToolOrderStatus:
			var r orderResult
			if json.Unmarshal(p.Data, &r) == nil {
				s.orders[common.HexToHash(r.OrderKey)] = orderNote{Status: r.Status, Ref: r.BookingReference}
			}
		}
	case StepPayment:
		var p stepPayment
		if json.Unmarshal(st.Payload, &p) != nil || p.QuoteID == "" {
			return
		}
		s.applyPayment(p)
	}
}

// summary is the first user message of a resumed conversation.
func (rn *run) summary() string {
	var b strings.Builder
	b.WriteString("Resuming this task after an interruption; earlier turns are not shown. So far:\n")
	n := 0
	for _, o := range rn.st.offerList {
		if latest, ok := rn.st.offers[o.Merchant][o.OfferID]; ok {
			o = latest // the latest price shown (the one get_quote binds to)
		}
		fmt.Fprintf(&b, "- Offer %q from %q: %s, $%s\n", o.OfferID, o.Merchant, o.Flight, o.PriceUSD)
		n++
	}
	if n == 0 {
		b.WriteString("- No search results yet.\n")
	}
	for _, q := range rn.st.quoteIDs {
		note := rn.st.quotes[q]
		line := fmt.Sprintf("- Quote %q from %q: %s", q, note.Merchant, note.Display)
		if p := rn.st.pays[q]; p != nil {
			switch {
			case p.Blocked:
				line += fmt.Sprintf("; payment blocked by the vault (%s): do not retry this quote", p.ErrorName)
			case p.Status == "paid":
				line += "; paid"
			case p.Status == "declined":
				line += "; the owner declined this purchase"
			case p.Status == "rejected":
				line += fmt.Sprintf("; payment rejected (%s)", p.ErrorName)
			case p.Status != "":
				line += "; payment status: " + p.Status
			}
		}
		b.WriteString(line + "\n")
	}
	if p := rn.st.paid; p != nil {
		fmt.Fprintf(&b, "- A payment succeeded: quote %q, orderKey %s. Do not pay again.\n", p.QuoteID, p.OrderKey.Hex())
		if o, ok := rn.st.orders[p.OrderKey]; ok {
			fmt.Fprintf(&b, "- Last merchant status of that order: %s", o.Status)
			if o.Ref != "" {
				fmt.Fprintf(&b, ", booking reference %s", o.Ref)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("Continue with the tools; call finish when the flight is booked or you cannot proceed.")
	return b.String()
}

// ---- small helpers ----------------------------------------------------------

// clip removes control characters and caps s at n runes.
func clip(s string, n int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if r < 0x20 && r != '\n' || r == 0x7f {
			continue
		}
		if count >= n {
			b.WriteString("…")
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

// formatTUSD8 renders base units (6 decimals) with 2 to 6 fractional digits.
func formatTUSD8(base *big.Int) string {
	if base == nil || base.Sign() < 0 {
		return "?"
	}
	s := base.String()
	if len(s) <= 6 {
		s = strings.Repeat("0", 7-len(s)) + s
	}
	whole, frac := s[:len(s)-6], strings.TrimRight(s[len(s)-6:], "0")
	for len(frac) < 2 {
		frac += "0"
	}
	return whole + "." + frac
}
