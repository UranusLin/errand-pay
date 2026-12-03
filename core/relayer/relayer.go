// Package relayer is the only component that sends transactions. Users and
// agents hold no gas, so every vault action is simulated, queued in Postgres
// and broadcast by a single sender goroutine that owns the nonce sequence.
package relayer

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/store"
)

// Result statuses (mirror the relay_txs status column).
const (
	StatusQueued  = store.StatusQueued
	StatusSent    = store.StatusSent
	StatusMined   = store.StatusMined
	StatusFailed  = store.StatusFailed
	StatusDropped = store.StatusDropped
)

// ErrNotFound is returned (wrapped) by Wait when the id is unknown.
var ErrNotFound = store.ErrNotFound

// ErrIdempotencyConflict is returned by Submit when IdempotencyKey was used
// before with a different (Kind, Vault, To, Data).
var ErrIdempotencyConflict = store.ErrIdempotencyConflict

// detailInsufficient marks error_detail while the relayer account cannot pay
// for gas; such rows are retried every ReceiptTimeout without counting resends.
const detailInsufficient = "broadcast: insufficient funds"

const cancelGas = 21000

const (
	minTip       = 1_000_000_000 // 1 gwei floor for the priority fee
	resendBumpPc = 125           // fees x1.25 on every resend
)

// Request is one contract call to relay.
type Request struct {
	Kind           string
	Vault, To      common.Address
	Data           []byte
	IdempotencyKey string // optional; a repeat returns the existing row
}

// Result is the externally visible state of a relayed call.
type Result struct {
	ID          uuid.UUID
	Status      string
	TxHash      common.Hash
	ErrorName   string
	ErrorDetail string
	BlockNumber uint64
}

// DefaultMaxGas is the per-transaction gas ceiling when Options.MaxGas is 0.
// createVault needs ~3.69M (x1.2 = ~4.43M), the heaviest sponsored call.
const DefaultMaxGas = 6_000_000

// Options tunes the relayer. Zero values select the defaults.
type Options struct {
	// ReceiptTimeout is how long a broadcast may stay without a receipt before
	// it is replaced (default 90s).
	ReceiptTimeout time.Duration
	// PollInterval is the sender loop and Wait polling period (default 1s).
	PollInterval time.Duration
	// MaxResends is how many fee-bumped replacements are tried before the row
	// is marked dropped (default 3).
	MaxResends int
	// GasMultiplier scales eth_estimateGas (default 1.2).
	GasMultiplier float64
	// MaxGas caps the gas limit of one sponsored transaction (the value put in
	// the transaction, i.e. estimate x GasMultiplier). A queued row above it is
	// failed with GasLimitTooHigh before a nonce is assigned. 0 selects
	// DefaultMaxGas; there is no way to run uncapped.
	MaxGas uint64
	// ConsumedChecks is how many consecutive watch passes must find the row's
	// nonce confirmed while none of its hashes is known to the node (no receipt,
	// not found by hash) before the row is failed with NonceConsumed (default 5).
	ConsumedChecks int
	// ConsumedGrace is the minimum time between the first such observation and
	// marking the row NonceConsumed (default 30s). Both conditions must hold.
	ConsumedGrace time.Duration
	// Now is the clock used for receipt timeouts and ConsumedGrace (default
	// time.Now).
	Now func() time.Time
	// Backend overrides the chain calls the relayer makes (default: the
	// chain.Client's ethclient). It exists so tests can inject node behaviour
	// such as receipt lag.
	Backend Backend
	// Logger receives operational logs (default slog.Default()).
	Logger *slog.Logger
	// BindRetry is the first pause after a transient RPC error while Run
	// binds the relayer state (default 1s; doubling, capped at 30s).
	BindRetry time.Duration
}

func (o Options) withDefaults() Options {
	if o.ReceiptTimeout <= 0 {
		o.ReceiptTimeout = 90 * time.Second
	}
	if o.PollInterval <= 0 {
		o.PollInterval = time.Second
	}
	if o.MaxResends <= 0 {
		o.MaxResends = 3
	}
	if o.GasMultiplier <= 0 {
		o.GasMultiplier = 1.2
	}
	if o.MaxGas == 0 {
		o.MaxGas = DefaultMaxGas
	}
	if o.ConsumedChecks <= 0 {
		o.ConsumedChecks = 5
	}
	if o.ConsumedGrace <= 0 {
		o.ConsumedGrace = 30 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.BindRetry <= 0 {
		o.BindRetry = time.Second
	}
	return o
}

// Backend is the subset of the node API the relayer uses. *ethclient.Client
// implements it.
type Backend interface {
	ChainID(ctx context.Context) (*big.Int, error)
	NonceAt(ctx context.Context, account common.Address, blockNumber *big.Int) (uint64, error)
	PendingNonceAt(ctx context.Context, account common.Address) (uint64, error)
	HeaderByNumber(ctx context.Context, number *big.Int) (*types.Header, error)
	SuggestGasTipCap(ctx context.Context) (*big.Int, error)
	EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error)
	CallContract(ctx context.Context, msg ethereum.CallMsg, blockNumber *big.Int) ([]byte, error)
	SendTransaction(ctx context.Context, tx *types.Transaction) error
	TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error)
	TransactionByHash(ctx context.Context, hash common.Hash) (tx *types.Transaction, isPending bool, err error)
}

// Relayer simulates, queues, signs, sends and watches transactions.
type Relayer struct {
	eth  Backend
	st   *store.Store
	key  *ecdsa.PrivateKey
	addr common.Address
	opts Options
	log  *slog.Logger

	wake chan struct{} // nudges the sender after Submit

	// lag tracks sent rows whose nonce is confirmed on chain but for which no
	// receipt was found yet (see watchConsumed). Only the Run goroutine touches
	// it; it is lost on restart, which only restarts the count (safe direction).
	lag map[uuid.UUID]*lagState

	mu      sync.Mutex
	changed chan struct{} // closed and replaced whenever a row changes state
}

// New creates a Relayer. key is the gas-paying account; it is never logged.
func New(c *chain.Client, s *store.Store, key *ecdsa.PrivateKey, opts Options) *Relayer {
	opts = opts.withDefaults()
	eth := opts.Backend
	if eth == nil {
		eth = c.Eth
	}
	return &Relayer{
		eth: eth, st: s, key: key,
		addr:    crypto.PubkeyToAddress(key.PublicKey),
		opts:    opts,
		log:     opts.Logger.With("component", "relayer", "relayer", crypto.PubkeyToAddress(key.PublicKey).Hex()),
		wake:    make(chan struct{}, 1),
		changed: make(chan struct{}),
		lag:     map[uuid.UUID]*lagState{},
	}
}

// Address is the relayer's account.
func (r *Relayer) Address() common.Address { return r.addr }

func (r *Relayer) notify() {
	r.mu.Lock()
	close(r.changed)
	r.changed = make(chan struct{})
	r.mu.Unlock()
}

func (r *Relayer) changes() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changed
}

func toResult(t store.RelayTx) Result {
	res := Result{ID: t.ID, Status: t.Status, ErrorName: t.ErrorName, ErrorDetail: t.ErrorDetail}
	if t.TxHash != nil {
		res.TxHash = *t.TxHash
	}
	if t.BlockNumber != nil {
		res.BlockNumber = *t.BlockNumber
	}
	return res
}

// Submit simulates the call from the relayer account. A revert is recorded as
// a failed row (no nonce is consumed). Otherwise the call is queued for the
// sender. A repeated non-empty IdempotencyKey returns the existing row without
// simulating again, and so does a payload identical to a row that is still
// queued or sent, whatever its key. Errors are returned only for infrastructure problems; the
// call itself failing is reported through Result.
func (r *Relayer) Submit(ctx context.Context, req Request) (Result, error) {
	if req.IdempotencyKey != "" {
		existing, err := r.st.RelayTxByKey(ctx, req.IdempotencyKey)
		if err == nil {
			if existing.PayloadHash != (store.RelayTx{Kind: req.Kind, Vault: req.Vault, To: req.To, Data: req.Data}).ComputePayloadHash() {
				return Result{}, ErrIdempotencyConflict
			}
			return toResult(existing), nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return Result{}, fmt.Errorf("lookup idempotency key: %w", err)
		}
	}

	row := store.RelayTx{
		Kind: req.Kind, Vault: req.Vault, To: req.To, Data: req.Data,
		IdempotencyKey: req.IdempotencyKey, Status: StatusQueued,
	}
	// The same payload still in flight (under any key) is that row: a second
	// broadcast would only revert on chain and burn gas. InsertRelayTx repeats
	// this check race-free through a partial unique index.
	if inflight, err := r.st.InFlightByPayload(ctx, row.ComputePayloadHash()); err == nil {
		return toResult(inflight), nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return Result{}, fmt.Errorf("lookup in-flight payload: %w", err)
	}
	_, err := r.eth.CallContract(ctx, ethereum.CallMsg{From: r.addr, To: &req.To, Data: req.Data}, nil)
	if err != nil {
		data, isRevert := revertData(err)
		if !isRevert {
			return Result{}, fmt.Errorf("simulate: %w", err)
		}
		rev := chain.DecodeRevert(data)
		row.Status, row.ErrorName, row.ErrorDetail = StatusFailed, rev.Name, rev.Error()
	}
	saved, err := r.st.InsertRelayTx(ctx, row)
	if errors.Is(err, store.ErrIdempotencyConflict) {
		return Result{}, ErrIdempotencyConflict
	}
	if err != nil {
		return Result{}, fmt.Errorf("enqueue: %w", err)
	}
	if saved.Status == StatusQueued {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
	return toResult(saved), nil
}

// Lookup returns the row stored under idempotencyKey (wrapped ErrNotFound when
// there is none). It never submits anything.
func (r *Relayer) Lookup(ctx context.Context, idempotencyKey string) (Result, error) {
	row, err := r.st.RelayTxByKey(ctx, idempotencyKey)
	if err != nil {
		return Result{}, err
	}
	return toResult(row), nil
}

// Wait blocks until the row is mined, failed or dropped, or ctx ends.
func (r *Relayer) Wait(ctx context.Context, id uuid.UUID) (Result, error) {
	timer := time.NewTimer(r.opts.PollInterval)
	defer timer.Stop()
	for {
		changed := r.changes() // grab before reading so no update is missed
		row, err := r.st.GetRelayTx(ctx, id)
		if err != nil {
			return Result{}, err
		}
		switch row.Status {
		case StatusMined, StatusFailed, StatusDropped:
			return toResult(row), nil
		}
		timer.Reset(r.opts.PollInterval)
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-changed:
		case <-timer.C:
		}
	}
}

// Bind ties the nonce state in the database to this relayer's account (see
// store.BindRelayer). Run calls it; `errand serve` also calls it before the
// HTTP API accepts requests, so a key change is judged on the rows left by the
// previous process only. Calling it again with the same key is harmless.
func (r *Relayer) Bind(ctx context.Context) error {
	pending, err := r.eth.PendingNonceAt(ctx, r.addr)
	if err != nil {
		return &rpcError{fmt.Errorf("pending nonce: %w", err)}
	}
	bound, err := r.st.BindRelayer(ctx, r.addr, pending)
	if err != nil {
		return fmt.Errorf("init relayer state: %w", err)
	}
	if bound.Previous != nil && *bound.Previous != r.addr {
		r.log.Warn("relayer key changed; next_nonce reset to the new account's pending nonce",
			"previous", bound.Previous.Hex(), "next_nonce", bound.NextNonce)
	}
	// serve binds before the API starts and Run binds again: log at INFO only
	// when the binding changed (first bind of the database or key rotation).
	level := slog.LevelDebug
	if bound.Previous == nil || *bound.Previous != r.addr {
		level = slog.LevelInfo
	}
	r.log.Log(ctx, level, "relayer state bound", "next_nonce", bound.NextNonce, "node_pending_nonce", pending)
	return nil
}

// rpcError marks a node call failure in Bind (transient: Run retries it).
type rpcError struct{ err error }

func (e *rpcError) Error() string { return e.err.Error() }
func (e *rpcError) Unwrap() error { return e.err }

// Run is the single sender loop. On start it binds relayer_state to this
// account (store.BindRelayer: raises next_nonce to the node's pending nonce,
// resets it after a key change, and fails if the key changed while rows of the
// old account are outstanding), then repeatedly watches `sent` rows (including ones left by a
// previous process) and sends `queued` ones. It returns nil when ctx ends.
func (r *Relayer) Run(ctx context.Context) error {
	// A transient RPC error (the node's pending nonce) is retried with
	// backoff; a store error or a key change with outstanding rows ends Run.
	for wait := r.opts.BindRetry; ; wait = min(wait*2, 30*time.Second) {
		err := r.Bind(ctx)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		var re *rpcError
		if !errors.As(err, &re) {
			return err
		}
		r.log.Warn("relayer bind failed; retrying", "err", err, "in", wait)
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
	}

	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.wake:
		case <-timer.C:
		}
		for ctx.Err() == nil {
			progress, err := r.step(ctx)
			if err != nil && ctx.Err() == nil {
				r.log.Error("relayer step failed", "err", err)
			}
			if err != nil || !progress {
				break
			}
		}
		timer.Reset(r.opts.PollInterval)
	}
}

// step does one pass: watch sent rows, then send at most the queued backlog.
// It reports whether any row changed state.
func (r *Relayer) step(ctx context.Context) (bool, error) {
	progress := false
	sent, err := r.st.ListSent(ctx)
	if err != nil {
		return false, fmt.Errorf("list sent: %w", err)
	}
	cancelling, head := false, true
	for _, row := range sent {
		changed, consumed, err := r.watch(ctx, row, head)
		if err != nil {
			r.log.Warn("watch failed", "id", row.ID, "err", err)
		}
		progress = progress || changed
		// A row whose nonce is confirmed on chain (receipt pending) is neither
		// the head (nothing to escalate) nor a gap. consumed is false only when
		// the confirmed nonce could not be read or has not passed the row's:
		// the conservative direction.
		if !consumed {
			head = false
			cancelling = cancelling || row.CancelStart != nil
		}
	}
	// While a cancel is in flight its nonce is an open gap: hand out no new nonces.
	for ctx.Err() == nil && !cancelling {
		row, err := r.st.NextQueued(ctx)
		if err != nil {
			return progress, fmt.Errorf("next queued: %w", err)
		}
		if row == nil {
			break
		}
		if err := r.send(ctx, *row); err != nil {
			return progress, err
		}
		progress = true
	}
	return progress, nil
}

// send estimates, assigns a nonce, signs and broadcasts one queued row.
func (r *Relayer) send(ctx context.Context, row store.RelayTx) error {
	to := row.To
	msg := ethereum.CallMsg{From: r.addr, To: &to, Data: row.Data}
	est, err := r.eth.EstimateGas(ctx, msg)
	if err != nil {
		data, isRevert := revertData(err)
		if !isRevert {
			return fmt.Errorf("estimate gas: %w", err) // transient; row stays queued
		}
		rev := chain.DecodeRevert(data)
		r.log.Warn("estimate reverted, failing row", "id", row.ID, "err", rev)
		if err := r.st.FailQueued(ctx, row.ID, rev.Name, rev.Error()); err != nil {
			return err
		}
		r.notify()
		return nil
	}
	gas := uint64(float64(est) * r.opts.GasMultiplier)
	if gas > r.opts.MaxGas {
		detail := fmt.Sprintf("gas limit %d exceeds the per-transaction ceiling %d", gas, r.opts.MaxGas)
		r.log.Warn("gas above ceiling, failing row", "id", row.ID, "kind", row.Kind, "gas", gas, "max_gas", r.opts.MaxGas)
		if err := r.st.FailQueued(ctx, row.ID, "GasLimitTooHigh", detail); err != nil {
			return err
		}
		r.notify()
		return nil
	}
	tip, feeCap, err := r.fees(ctx)
	if err != nil {
		return err
	}
	chainID, err := r.eth.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("chain id: %w", err)
	}
	signer := types.LatestSignerForChainID(chainID)

	var rawTx *types.Transaction
	saved, _, err := r.st.SignAndMarkSent(ctx, row.ID, r.opts.Now(), func(nonce uint64) (store.SignedTx, error) {
		tx, err := types.SignNewTx(r.key, signer, &types.DynamicFeeTx{
			ChainID: chainID, Nonce: nonce, GasTipCap: tip, GasFeeCap: feeCap,
			Gas: gas, To: &to, Data: row.Data,
		})
		if err != nil {
			return store.SignedTx{}, err
		}
		raw, err := tx.MarshalBinary()
		if err != nil {
			return store.SignedTx{}, err
		}
		rawTx = tx
		return store.SignedTx{Hash: tx.Hash(), Raw: raw}, nil
	})
	if errors.Is(err, store.ErrNotQueued) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("assign nonce: %w", err)
	}
	r.log.Info("tx signed", "id", saved.ID, "nonce", *saved.Nonce, "hash", rawTx.Hash())
	r.broadcast(ctx, saved.ID, rawTx)
	r.notify()
	return nil
}

// broadcast sends tx; failures other than benign duplicates are recorded in
// error_detail and retried by watch (the row is already durable as `sent`).
func (r *Relayer) broadcast(ctx context.Context, id uuid.UUID, tx *types.Transaction) {
	err := r.eth.SendTransaction(ctx, tx)
	if err == nil || benignSendError(err) {
		return
	}
	if ctx.Err() != nil {
		return
	}
	if isInsufficientFunds(err) {
		r.log.Error("relayer account has insufficient funds; fund it and the queue resumes by itself",
			"relayer", r.addr.Hex(), "id", id, "err", err)
		_ = r.st.SetDetail(ctx, id, detailInsufficient+": "+err.Error())
		return
	}
	r.log.Warn("broadcast failed; will retry", "id", id, "hash", tx.Hash(), "err", err)
	_ = r.st.SetDetail(ctx, id, "broadcast: "+err.Error())
}

// benignSendError reports errors meaning the node already has (or has had) the
// transaction. Whether it really mined is decided by looking up receipts.
func benignSendError(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "already known") || strings.Contains(m, "nonce too low") ||
		strings.Contains(m, "known transaction")
}

func isInsufficientFunds(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "insufficient funds")
}

// fees returns tip and fee cap: cap = 2*baseFee + tip, tip floored at 1 gwei.
func (r *Relayer) fees(ctx context.Context) (tip, feeCap *big.Int, err error) {
	head, err := r.eth.HeaderByNumber(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("latest header: %w", err)
	}
	if head.BaseFee == nil {
		return nil, nil, errors.New("chain does not report a base fee (EIP-1559 required)")
	}
	tip, err = r.eth.SuggestGasTipCap(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("max priority fee: %w", err)
	}
	if tip.Cmp(big.NewInt(minTip)) < 0 {
		tip = big.NewInt(minTip)
	}
	feeCap = new(big.Int).Add(new(big.Int).Mul(head.BaseFee, big.NewInt(2)), tip)
	return tip, feeCap, nil
}

func bump(v *big.Int) *big.Int {
	out := new(big.Int).Mul(v, big.NewInt(resendBumpPc))
	out.Div(out, big.NewInt(100))
	return out.Add(out, big.NewInt(1))
}

// lagState is the in-memory record of a row whose nonce is confirmed while
// none of its receipts is visible yet.
type lagState struct {
	unknown   int       // consecutive passes on which no hash of the row was known to the node
	firstSeen time.Time // first pass of the current `unknown` streak
	logged    bool      // "receipt pending" was logged for this row
}

// watch advances one `sent` row. head is true for the lowest-nonce sent row
// whose nonce is not yet confirmed: only it escalates (resend, cancel),
// because later nonces cannot mine before it does. It reports whether the row
// changed state and whether its nonce is confirmed consumed on chain.
//
// A row only reaches a terminal status once its nonce is consumed on chain.
// After MaxResends fee bumps without a receipt a cancel transaction (0-value
// self-transfer, same nonce) is sent, and bumped every ReceiptTimeout; all
// hashes of the row are watched, whichever mines first decides the outcome:
// original/replacement -> mined or failed, cancel -> dropped.
func (r *Relayer) watch(ctx context.Context, row store.RelayTx, head bool) (changed, consumed bool, err error) {
	if row.Nonce == nil || len(row.Hashes) == 0 {
		return false, false, errors.New("sent row without nonce/hash")
	}
	// The confirmed nonce is read before the receipts, but a receipt may still
	// be missing after the nonce passed ours (receipt indexing lag on the node,
	// or a load-balanced RPC whose backends are out of sync): that case is
	// handled by watchConsumed and is never terminal by itself.
	confirmed, err := r.eth.NonceAt(ctx, r.addr, nil)
	if err != nil {
		return false, false, fmt.Errorf("nonce at: %w", err)
	}
	consumed = confirmed > *row.Nonce
	for i := len(row.Hashes) - 1; i >= 0; i-- { // newest first
		rc, err := r.eth.TransactionReceipt(ctx, row.Hashes[i])
		if errors.Is(err, ethereum.NotFound) {
			continue
		}
		if err != nil {
			return false, consumed, fmt.Errorf("receipt: %w", err)
		}
		delete(r.lag, row.ID)
		if row.CancelStart != nil && i >= *row.CancelStart {
			r.log.Error("relay tx dropped: cancel transaction consumed its nonce, action not executed",
				"id", row.ID, "nonce", *row.Nonce, "cancel_hash", rc.TxHash)
			defer r.notify()
			return true, true, r.st.MarkDropped(ctx, row.ID, rc.TxHash, rc.GasUsed, rc.BlockNumber.Uint64())
		}
		return true, true, r.finalize(ctx, row, rc)
	}
	if consumed {
		terminal, err := r.watchConsumed(ctx, row)
		return terminal, true, err
	}
	if st := r.lag[row.ID]; st != nil { // the node reports the nonce unconfirmed again
		st.unknown = 0
	}

	var cur types.Transaction
	if err := cur.UnmarshalBinary(row.RawTx); err != nil {
		return false, false, fmt.Errorf("decode stored tx: %w", err)
	}
	starved := strings.HasPrefix(row.ErrorDetail, detailInsufficient)
	timedOut := row.SentAt != nil && r.opts.Now().Sub(*row.SentAt) >= r.opts.ReceiptTimeout
	if !timedOut {
		if !starved {
			if _, _, err := r.eth.TransactionByHash(ctx, cur.Hash()); errors.Is(err, ethereum.NotFound) {
				r.log.Warn("node does not know sent tx, rebroadcasting", "id", row.ID, "hash", cur.Hash())
				r.broadcast(ctx, row.ID, &cur)
			}
		}
		return false, false, nil
	}
	if !head {
		return false, false, nil
	}
	if starved {
		// Out of gas money is not the transaction's fault: retry the same tx
		// once per ReceiptTimeout, without counting resends or cancelling.
		if err := r.st.TouchSent(ctx, row.ID, r.opts.Now(), ""); err != nil {
			return false, false, err
		}
		r.broadcast(ctx, row.ID, &cur)
		return false, false, nil
	}

	signer := types.LatestSignerForChainID(cur.ChainId())
	cancelling := row.CancelStart != nil
	var next *types.Transaction
	if cancelling || row.Resends >= r.opts.MaxResends {
		to := r.addr
		next, err = types.SignNewTx(r.key, signer, &types.DynamicFeeTx{
			ChainID: cur.ChainId(), Nonce: cur.Nonce(), GasTipCap: bump(cur.GasTipCap()), GasFeeCap: bump(cur.GasFeeCap()),
			Gas: cancelGas, To: &to,
		})
	} else {
		next, err = types.SignNewTx(r.key, signer, &types.DynamicFeeTx{
			ChainID: cur.ChainId(), Nonce: cur.Nonce(), GasTipCap: bump(cur.GasTipCap()), GasFeeCap: bump(cur.GasFeeCap()),
			Gas: cur.Gas(), To: cur.To(), Data: cur.Data(),
		})
	}
	if err != nil {
		return false, false, err
	}
	raw, err := next.MarshalBinary()
	if err != nil {
		return false, false, err
	}
	signed := store.SignedTx{Hash: next.Hash(), Raw: raw}
	switch {
	case cancelling:
		err = r.st.ReplaceSent(ctx, row.ID, signed, row.Resends+1, r.opts.Now())
		r.log.Warn("cancel not mined in time, bumping fees", "id", row.ID, "nonce", *row.Nonce, "hash", next.Hash())
	case row.Resends >= r.opts.MaxResends:
		err = r.st.StartCancel(ctx, row.ID, signed, r.opts.Now())
		r.log.Error("ALERT no receipt after all resends; cancelling nonce so the queue does not stall",
			"id", row.ID, "nonce", *row.Nonce, "resends", row.Resends, "cancel_hash", next.Hash())
	default:
		err = r.st.ReplaceSent(ctx, row.ID, signed, row.Resends+1, r.opts.Now())
		r.log.Warn("no receipt in time, resending with higher fees",
			"id", row.ID, "nonce", *row.Nonce, "attempt", row.Resends+1, "hash", next.Hash())
	}
	if err != nil {
		return false, false, err
	}
	r.broadcast(ctx, row.ID, next)
	return true, false, nil
}

// watchConsumed handles a row whose nonce is confirmed on chain while none of
// its hashes has a visible receipt. That alone is not terminal: the node may
// not have indexed the receipt yet. The row stays `sent` and is never
// rebroadcast, bumped or cancelled (its nonce is used). It is failed with
// NonceConsumed only on positive evidence that none of its own transactions
// mined: every hash unknown to the node (not found by hash, no receipt) on at
// least ConsumedChecks consecutive passes spanning at least ConsumedGrace.
func (r *Relayer) watchConsumed(ctx context.Context, row store.RelayTx) (bool, error) {
	st := r.lag[row.ID]
	if st == nil {
		st = &lagState{}
		r.lag[row.ID] = st
	}
	known := false
	for _, h := range row.Hashes {
		_, _, err := r.eth.TransactionByHash(ctx, h)
		if errors.Is(err, ethereum.NotFound) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("transaction by hash: %w", err) // neither counts nor resets
		}
		known = true // mined (receipt not indexed yet) or still pending: ours, wait
		break
	}
	if !st.logged {
		st.logged = true
		r.log.Info("receipt pending after nonce confirmed", "id", row.ID, "nonce", *row.Nonce, "known_to_node", known)
	}
	if known {
		st.unknown = 0
		return false, nil
	}
	now := r.opts.Now()
	if st.unknown == 0 {
		st.firstSeen = now
	}
	st.unknown++
	if st.unknown < r.opts.ConsumedChecks || now.Sub(st.firstSeen) < r.opts.ConsumedGrace {
		return false, nil
	}
	delete(r.lag, row.ID)
	r.log.Error("nonce consumed by a transaction that is not ours", "id", row.ID, "nonce", *row.Nonce,
		"checks", st.unknown, "since", now.Sub(st.firstSeen))
	err := r.st.MarkTerminal(ctx, row.ID, StatusFailed, "NonceConsumed",
		"nonce was used by a transaction other than this relay tx")
	r.notify()
	return true, err
}

func (r *Relayer) finalize(ctx context.Context, row store.RelayTx, rc *types.Receipt) error {
	block := rc.BlockNumber.Uint64()
	defer r.notify()
	if rc.Status == types.ReceiptStatusSuccessful {
		return r.st.MarkMined(ctx, row.ID, rc.TxHash, rc.GasUsed, block)
	}
	name, detail := "", "reverted (reason unavailable)"
	to := row.To
	_, err := r.eth.CallContract(ctx, ethereum.CallMsg{From: r.addr, To: &to, Data: row.Data}, rc.BlockNumber)
	if err != nil {
		if data, isRevert := revertData(err); isRevert {
			rev := chain.DecodeRevert(data)
			name, detail = rev.Name, rev.Error()
		}
	}
	return r.st.MarkFailedMined(ctx, row.ID, rc.TxHash, rc.GasUsed, block, name, detail)
}

// revertData extracts revert bytes from an eth_call/eth_estimateGas error.
// The bool is false when err is not an execution revert (e.g. network error).
func revertData(err error) ([]byte, bool) {
	var de rpc.DataError
	if errors.As(err, &de) {
		if s, ok := de.ErrorData().(string); ok {
			if b, derr := hexutil.Decode(s); derr == nil {
				return b, true
			}
		}
	}
	var re rpc.Error
	if errors.As(err, &re) && re.ErrorCode() == 3 {
		return nil, true
	}
	if strings.Contains(strings.ToLower(err.Error()), "execution reverted") {
		return nil, true
	}
	return nil, false
}
