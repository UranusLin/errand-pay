package aevumair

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
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
)

// EscrowStatus mirrors Escrow.Status in contracts/src/Escrow.sol.
type EscrowStatus uint8

// Escrow order statuses.
const (
	EscrowNone EscrowStatus = iota
	EscrowFunded
	EscrowFulfilled
	EscrowDisputed
	EscrowReleased
	EscrowRefunded
)

func (s EscrowStatus) String() string {
	switch s {
	case EscrowNone:
		return "none"
	case EscrowFunded:
		return "funded"
	case EscrowFulfilled:
		return "fulfilled"
	case EscrowDisputed:
		return "disputed"
	case EscrowReleased:
		return "released"
	case EscrowRefunded:
		return "refunded"
	}
	return fmt.Sprintf("status(%d)", uint8(s))
}

// EscrowOrder is Escrow.getOrder(orderKey).
type EscrowOrder struct {
	OrderID     common.Hash
	Buyer       common.Address
	Merchant    common.Address
	Amount      *big.Int
	FulfillBy   uint64
	FulfilledAt uint64
	Status      EscrowStatus
	ProofHash   common.Hash
}

// OrderCreated is one Escrow OrderCreated log.
type OrderCreated struct {
	OrderKey  common.Hash
	Buyer     common.Address
	Merchant  common.Address
	OrderID   common.Hash
	Amount    *big.Int
	FulfillBy uint64
	Block     uint64
	TxHash    common.Hash
	LogIndex  uint
}

// Head is the latest block.
type Head struct {
	Number uint64
	Time   uint64 // block timestamp: the clock the contracts compare against
}

// Chain is the seam between the merchant's state machine and the chain. The
// send methods act as the merchant and return the mined transaction hash. A
// deterministic contract error is returned as *chain.RevertError; a receipt
// that did not appear in time is ErrTxTimeout (the transaction may still mine).
type Chain interface {
	Head(ctx context.Context) (Head, error)
	// OrderCreatedLogs returns the OrderCreated logs naming this merchant in
	// [from, to] (at most maxLogRange blocks).
	OrderCreatedLogs(ctx context.Context, from, to uint64) ([]OrderCreated, error)
	// EscrowOrder reads Escrow.getOrder at block (0 = latest). Callers pass a
	// block >= the order's log block so a lagging node cannot answer from
	// before the order existed.
	EscrowOrder(ctx context.Context, orderKey common.Hash, block uint64) (EscrowOrder, error)
	// IsFactoryVault reports whether addr is a vault deployed by our factory.
	IsFactoryVault(ctx context.Context, addr common.Address) (bool, error)
	MarkFulfilled(ctx context.Context, orderKey, proofHash common.Hash) (common.Hash, error)
	Cancel(ctx context.Context, orderKey common.Hash) (common.Hash, error)
	Release(ctx context.Context, orderKey common.Hash) (common.Hash, error)
	DisputeWindow() uint64
	StartBlock() uint64
}

// maxLogRange is the live RPC's eth_getLogs block limit.
const maxLogRange = 1000

// ErrTxTimeout means no receipt was seen within the timeout. The transaction
// may still be mined: callers re-check the escrow state before acting again.
var ErrTxTimeout = errors.New("aevumair: transaction receipt not seen in time")

const (
	maxGasLimit  = 500_000
	minTip       = 1_000_000_000 // 1 gwei
	sendAttempts = 3
)

// EVMOptions tunes EVMChain.
type EVMOptions struct {
	TxTimeout   time.Duration // receipt wait, default 90s
	ReceiptPoll time.Duration // default 1s
	Logger      *slog.Logger
}

// EVMChain implements Chain against core/chain's client with the merchant key.
// Sends are serialised (one transaction at a time per instance).
type EVMChain struct {
	c        *chain.Client
	key      *ecdsa.PrivateKey
	merchant common.Address
	opts     EVMOptions
	escrow   *abi.ABI
	signer   types.Signer
	mu       sync.Mutex
}

var _ Chain = (*EVMChain)(nil)

// NewEVMChain returns the production Chain.
func NewEVMChain(c *chain.Client, key *ecdsa.PrivateKey, opts EVMOptions) *EVMChain {
	if opts.TxTimeout <= 0 {
		opts.TxTimeout = 90 * time.Second
	}
	if opts.ReceiptPoll <= 0 {
		opts.ReceiptPoll = time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	parsed, err := bindings.EscrowMetaData.GetAbi()
	if err != nil {
		panic(fmt.Sprintf("aevumair: escrow ABI: %v", err)) // generated; cannot happen
	}
	return &EVMChain{
		c: c, key: key, merchant: crypto.PubkeyToAddress(key.PublicKey), opts: opts, escrow: parsed,
		signer: types.LatestSignerForChainID(new(big.Int).SetUint64(c.Dep.ChainID)),
	}
}

// Head returns the latest block number and timestamp.
func (e *EVMChain) Head(ctx context.Context) (Head, error) {
	h, err := e.c.Eth.HeaderByNumber(ctx, nil)
	if err != nil {
		return Head{}, fmt.Errorf("latest header: %w", err)
	}
	return Head{Number: h.Number.Uint64(), Time: h.Time}, nil
}

// OrderCreatedLogs filters by the indexed merchant topic with the binding.
func (e *EVMChain) OrderCreatedLogs(ctx context.Context, from, to uint64) ([]OrderCreated, error) {
	if to < from || to-from+1 > maxLogRange {
		return nil, fmt.Errorf("log range %d..%d exceeds %d blocks", from, to, maxLogRange)
	}
	it, err := e.c.Escrow.FilterOrderCreated(&bind.FilterOpts{Start: from, End: &to, Context: ctx}, nil, nil, []common.Address{e.merchant})
	if err != nil {
		return nil, fmt.Errorf("OrderCreated logs %d..%d: %w", from, to, err)
	}
	defer func() { _ = it.Close() }()
	var out []OrderCreated
	for it.Next() {
		ev := it.Event
		if ev.Raw.Removed {
			continue
		}
		out = append(out, OrderCreated{
			OrderKey: ev.OrderKey, Buyer: ev.Buyer, Merchant: ev.Merchant, OrderID: ev.OrderId,
			Amount: new(big.Int).Set(ev.Amount), FulfillBy: ev.FulfillBy,
			Block: ev.Raw.BlockNumber, TxHash: ev.Raw.TxHash, LogIndex: ev.Raw.Index,
		})
	}
	if err := it.Error(); err != nil {
		return nil, fmt.Errorf("OrderCreated logs %d..%d: %w", from, to, err)
	}
	return out, nil
}

// EscrowOrder reads Escrow.getOrder at block (0 = latest).
func (e *EVMChain) EscrowOrder(ctx context.Context, key common.Hash, block uint64) (EscrowOrder, error) {
	opts := &bind.CallOpts{Context: ctx}
	if block > 0 {
		opts.BlockNumber = new(big.Int).SetUint64(block)
	}
	o, err := e.c.Escrow.GetOrder(opts, key)
	if err != nil {
		return EscrowOrder{}, fmt.Errorf("escrow getOrder: %w", err)
	}
	return EscrowOrder{
		OrderID: o.OrderId, Buyer: o.Buyer, Merchant: o.Merchant, Amount: o.Amount, FulfillBy: o.FulfillBy,
		FulfilledAt: o.FulfilledAt, Status: EscrowStatus(o.Status), ProofHash: o.ProofHash,
	}, nil
}

// IsFactoryVault applies the vaultops check: addr has code, reports an owner,
// and the factory's deployed vault for that owner is addr.
func (e *EVMChain) IsFactoryVault(ctx context.Context, addr common.Address) (bool, error) {
	code, err := e.c.Eth.CodeAt(ctx, addr, nil)
	if err != nil {
		return false, fmt.Errorf("eth_getCode: %w", err)
	}
	if len(code) == 0 {
		return false, nil
	}
	v, err := e.c.Vault(addr)
	if err != nil {
		return false, err
	}
	owner, err := v.Owner(&bind.CallOpts{Context: ctx})
	if err != nil {
		var de interface{ ErrorData() any }
		if errors.As(err, &de) || strings.Contains(err.Error(), "execution reverted") || errors.Is(err, bind.ErrNoCode) {
			return false, nil // not a vault
		}
		if strings.Contains(err.Error(), "abi: ") {
			return false, nil // returned data is not an address
		}
		return false, fmt.Errorf("vault owner(): %w", err)
	}
	want, deployed, err := e.c.VaultOf(ctx, owner)
	if err != nil {
		return false, err
	}
	return deployed && want == addr, nil
}

// DisputeWindow is the escrow's dispute window in seconds.
func (e *EVMChain) DisputeWindow() uint64 { return e.c.Dep.DisputeWindow }

// StartBlock is the deployment block.
func (e *EVMChain) StartBlock() uint64 { return e.c.Dep.StartBlock }

// MarkFulfilled sends Escrow.markFulfilled.
func (e *EVMChain) MarkFulfilled(ctx context.Context, key, proof common.Hash) (common.Hash, error) {
	return e.send(ctx, "markFulfilled", func(o *bind.TransactOpts) (*types.Transaction, error) {
		return e.c.Escrow.MarkFulfilled(o, key, proof)
	}, key, proof)
}

// Cancel sends Escrow.cancel (merchant refund to the buyer).
func (e *EVMChain) Cancel(ctx context.Context, key common.Hash) (common.Hash, error) {
	return e.send(ctx, "cancel", func(o *bind.TransactOpts) (*types.Transaction, error) {
		return e.c.Escrow.Cancel(o, key)
	}, key)
}

// Release sends Escrow.release.
func (e *EVMChain) Release(ctx context.Context, key common.Hash) (common.Hash, error) {
	return e.send(ctx, "release", func(o *bind.TransactOpts) (*types.Transaction, error) {
		return e.c.Escrow.Release(o, key)
	}, key)
}

// revertDataOf extracts revert data from an RPC error (geth-style ErrorData).
func revertDataOf(err error) []byte {
	var de interface{ ErrorData() any }
	if errors.As(err, &de) {
		if s, ok := de.ErrorData().(string); ok {
			return common.FromHex(s)
		}
	}
	return nil
}

// deterministic reports a named contract error: retrying cannot change it
// (the state machine decides what to do).
func deterministic(err error) (*chain.RevertError, bool) {
	var rev *chain.RevertError
	if errors.As(err, &rev) && rev.Name != "" {
		return rev, true
	}
	return nil, false
}

// send signs and sends one escrow call, waits for its receipt and retries (at
// most sendAttempts in total, with backoff) only for errors that can change.
func (e *EVMChain) send(ctx context.Context, method string, build func(*bind.TransactOpts) (*types.Transaction, error), args ...any) (common.Hash, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	data, err := e.escrow.Pack(method, args...)
	if err != nil {
		return common.Hash{}, err
	}
	var last error
	for attempt := 1; attempt <= sendAttempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return common.Hash{}, ctx.Err()
			case <-time.After(time.Duration(attempt-1) * 2 * time.Second):
			}
		}
		h, err := e.sendOnce(ctx, method, data, build)
		if err == nil {
			return h, nil
		}
		if _, ok := deterministic(err); ok || errors.Is(err, ErrTxTimeout) || ctx.Err() != nil {
			return common.Hash{}, err
		}
		e.opts.Logger.Warn("escrow transaction failed, retrying", "method", method, "attempt", attempt, "err", err)
		last = err
	}
	return common.Hash{}, last
}

func (e *EVMChain) sendOnce(ctx context.Context, method string, data []byte, build func(*bind.TransactOpts) (*types.Transaction, error)) (common.Hash, error) {
	to := e.c.Dep.Escrow
	msg := ethereum.CallMsg{From: e.merchant, To: &to, Data: data}
	est, err := e.c.Eth.EstimateGas(ctx, msg)
	if err != nil {
		if rev := chain.DecodeRevert(revertDataOf(err)); rev.Name != "" {
			return common.Hash{}, rev
		}
		return common.Hash{}, fmt.Errorf("%s: estimate gas: %w", method, err)
	}
	gas := min(est*12/10, maxGasLimit)
	tip, err := e.c.Eth.SuggestGasTipCap(ctx)
	if err != nil {
		return common.Hash{}, fmt.Errorf("%s: gas tip: %w", method, err)
	}
	if tip.Cmp(big.NewInt(minTip)) < 0 {
		tip = big.NewInt(minTip)
	}
	head, err := e.c.Eth.HeaderByNumber(ctx, nil)
	if err != nil {
		return common.Hash{}, fmt.Errorf("%s: latest header: %w", method, err)
	}
	feeCap := new(big.Int).Set(tip)
	if head.BaseFee != nil {
		feeCap.Add(feeCap, new(big.Int).Mul(head.BaseFee, big.NewInt(2)))
	}
	nonce, err := e.c.Eth.PendingNonceAt(ctx, e.merchant)
	if err != nil {
		return common.Hash{}, fmt.Errorf("%s: pending nonce: %w", method, err)
	}
	opts := &bind.TransactOpts{
		From: e.merchant, Nonce: new(big.Int).SetUint64(nonce), GasTipCap: tip, GasFeeCap: feeCap, GasLimit: gas,
		Context: ctx, NoSend: true,
		Signer: func(a common.Address, tx *types.Transaction) (*types.Transaction, error) {
			if a != e.merchant {
				return nil, bind.ErrNotAuthorized
			}
			return types.SignTx(tx, e.signer, e.key)
		},
	}
	tx, err := build(opts)
	if err != nil {
		return common.Hash{}, fmt.Errorf("%s: build: %w", method, err)
	}
	if err := e.c.Eth.SendTransaction(ctx, tx); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already known") {
		if rev := chain.DecodeRevert(revertDataOf(err)); rev.Name != "" {
			return common.Hash{}, rev
		}
		return common.Hash{}, fmt.Errorf("%s: send: %w", method, err)
	}
	e.opts.Logger.Info("escrow transaction sent", "method", method, "tx", tx.Hash().Hex(), "nonce", nonce)
	rcpt, err := e.waitReceipt(ctx, tx.Hash())
	if err != nil {
		return common.Hash{}, err
	}
	if rcpt.Status == types.ReceiptStatusSuccessful {
		return tx.Hash(), nil
	}
	// Status 0: replay the call at that block to decode the reason.
	_, cerr := e.c.Eth.CallContract(ctx, msg, rcpt.BlockNumber)
	rev := chain.DecodeRevert(revertDataOf(cerr))
	e.opts.Logger.Warn("escrow transaction reverted", "method", method, "tx", tx.Hash().Hex(), "revert", rev.Error())
	if rev.Name != "" {
		return common.Hash{}, rev
	}
	return common.Hash{}, fmt.Errorf("%s: transaction %s reverted: %w", method, tx.Hash().Hex(), rev)
}

// waitReceipt polls for the receipt. On cdk-erigon the account nonce can move
// before the receipt is queryable, so the nonce is never used to conclude
// anything: only a receipt ends the wait, and the timeout returns ErrTxTimeout.
func (e *EVMChain) waitReceipt(ctx context.Context, h common.Hash) (*types.Receipt, error) {
	deadline := time.NewTimer(e.opts.TxTimeout)
	defer deadline.Stop()
	tick := time.NewTicker(e.opts.ReceiptPoll)
	defer tick.Stop()
	for {
		r, err := e.c.Eth.TransactionReceipt(ctx, h)
		if err == nil && r != nil {
			return r, nil
		}
		if err != nil && !errors.Is(err, ethereum.NotFound) {
			e.opts.Logger.Debug("receipt lookup failed", "tx", h.Hex(), "err", err)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %s: %w", ErrTxTimeout, h.Hex(), ctx.Err())
		case <-deadline.C:
			return nil, fmt.Errorf("%w: %s", ErrTxTimeout, h.Hex())
		case <-tick.C:
		}
	}
}

// orderKeyOf is Escrow.orderKeyOf: keccak256(abi.encode(buyer, orderId)).
func orderKeyOf(buyer common.Address, orderID common.Hash) common.Hash {
	return crypto.Keccak256Hash(common.LeftPadBytes(buyer[:], 32), orderID[:])
}
