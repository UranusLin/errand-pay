package indexer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/store"
)

// Options configures an Indexer. Zero values take the documented defaults.
type Options struct {
	// Confirmations is how many blocks behind the head the indexer stays.
	Confirmations uint64
	// PollInterval is the idle wait between polls (default 2s).
	PollInterval time.Duration
	// BatchSize is the maximum block range per eth_getLogs call (default 1000,
	// the most QDay Aevum's eth_getLogs accepts).
	BatchSize uint64
	// SubscriberBuffer is the per-subscriber channel capacity (default 1024).
	SubscriberBuffer int
	Logger           *slog.Logger
}

const (
	defaultBatchSize    = 1000
	defaultPollInterval = 2 * time.Second
	defaultSubBuffer    = 1024
	maxBackoff          = 10 * time.Second
)

// Indexer follows the chain and projects contract events into Postgres.
type Indexer struct {
	c    *chain.Client
	s    *store.Store
	opts Options
	dec  *decoder
	log  *slog.Logger

	// filterLogs is eth_getLogs; replaced in tests.
	filterLogs func(context.Context, ethereum.FilterQuery) ([]types.Log, error)

	stepMu sync.Mutex // serialises Step
	size   uint64     // current batch size (shrinks on eth_getLogs errors)

	subMu sync.Mutex
	subs  map[chan store.Event]struct{}
}

// New builds an Indexer. It panics only if the embedded ABIs are unparsable,
// which the generated bindings rule out.
func New(c *chain.Client, s *store.Store, opts Options) *Indexer {
	if opts.BatchSize == 0 {
		opts.BatchSize = defaultBatchSize
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = defaultPollInterval
	}
	if opts.SubscriberBuffer <= 0 {
		opts.SubscriberBuffer = defaultSubBuffer
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	dec, err := newDecoder()
	if err != nil {
		panic(err)
	}
	i := &Indexer{c: c, s: s, opts: opts, dec: dec, log: opts.Logger, size: opts.BatchSize}
	if c != nil {
		i.filterLogs = c.Eth.FilterLogs
	}
	return i
}

// batchSize reports the current eth_getLogs range (tests).
func (i *Indexer) batchSize() uint64 { return i.size }

// Run indexes until ctx is cancelled and then returns nil. Transient RPC and
// database errors are logged and retried with exponential backoff capped at 10s;
// nothing the indexer meets is currently treated as unrecoverable.
func (i *Indexer) Run(ctx context.Context) error {
	var backoff time.Duration
	for {
		advanced, err := i.Step(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			backoff = min(max(backoff*2, 500*time.Millisecond), maxBackoff)
			i.log.Warn("indexer step failed, retrying", "err", err, "backoff", backoff)
			if !sleep(ctx, backoff) {
				return nil
			}
			continue
		}
		backoff = 0
		if !advanced && !sleep(ctx, i.opts.PollInterval) {
			return nil
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// logsError marks failures of eth_getLogs, the only ones answered by halving the
// batch.
type logsError struct{ err error }

func (e *logsError) Error() string { return "eth_getLogs: " + e.err.Error() }
func (e *logsError) Unwrap() error { return e.err }

// Step indexes every block in (cursor, head - Confirmations] once and reports
// whether the cursor moved. Each batch commits atomically with its cursor.
func (i *Indexer) Step(ctx context.Context) (advanced bool, err error) {
	i.stepMu.Lock()
	defer i.stepMu.Unlock()

	head, err := i.c.Eth.BlockNumber(ctx)
	if err != nil {
		return false, fmt.Errorf("head block: %w", err)
	}
	if head < i.opts.Confirmations {
		return false, nil
	}
	target := int64(head - i.opts.Confirmations)
	cur, ok, err := i.s.IndexCursor(ctx)
	if err != nil {
		return false, err
	}
	if !ok {
		cur = int64(i.c.Dep.StartBlock) - 1
	}
	for cur < target {
		if err := ctx.Err(); err != nil {
			return advanced, err
		}
		to := min(cur+int64(i.size), target)
		events, err := i.processBatch(ctx, cur+1, to)
		if err != nil {
			var le *logsError
			if errors.As(err, &le) && i.size > 1 && !cancelled(ctx, err) {
				i.size = max(i.size/2, 1)
				i.log.Warn("eth_getLogs failed, halving batch", "err", le.err, "batch", i.size)
				continue
			}
			return advanced, err
		}
		// Grow back gradually: a range the node just refused is likely to be
		// refused again if we jump straight back to the configured size.
		i.size = min(i.size*2, i.opts.BatchSize)
		cur, advanced = to, true
		i.publish(events)
	}
	return advanced, nil
}

// cancelled reports an error caused by ctx ending (or an RPC deadline), which
// says nothing about the block range.
func cancelled(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func (i *Indexer) fetch(ctx context.Context, addrs []common.Address, from, to int64) ([]types.Log, error) {
	logs, err := i.filterLogs(ctx, ethereum.FilterQuery{
		FromBlock: bigInt(from), ToBlock: bigInt(to), Addresses: addrs,
	})
	if err != nil {
		return nil, &logsError{err}
	}
	return logs, nil
}

func (i *Indexer) knownVaults(ctx context.Context) ([]common.Address, error) {
	rows, err := i.s.Pool().Query(ctx, `SELECT address FROM vaults`)
	if err != nil {
		return nil, fmt.Errorf("load vaults: %w", err)
	}
	defer rows.Close()
	var out []common.Address
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, common.BytesToAddress(b))
	}
	return out, rows.Err()
}

// collect gathers the batch's logs ordered by (block, logIndex). A VaultCreated
// in the range triggers a second query of the same range for the new vaults so
// their first events are not missed.
func (i *Indexer) collect(ctx context.Context, from, to int64) ([]types.Log, map[common.Address]bool, error) {
	known, err := i.knownVaults(ctx)
	if err != nil {
		return nil, nil, err
	}
	dep := i.c.Dep
	addrs := append([]common.Address{dep.Factory, dep.Escrow, dep.PaymentChannel}, known...)
	logs, err := i.fetch(ctx, addrs, from, to)
	if err != nil {
		return nil, nil, err
	}

	seen := make(map[common.Address]bool, len(known))
	for _, k := range known {
		seen[k] = true
	}
	var fresh []common.Address
	for _, lg := range logs {
		if lg.Address != dep.Factory {
			continue
		}
		d := i.dec.decode(kindFactory, lg)
		if v := d.addr("vault"); d.name == "VaultCreated" && !seen[v] {
			seen[v] = true
			fresh = append(fresh, v)
		}
	}
	if len(fresh) > 0 {
		more, err := i.fetch(ctx, fresh, from, to)
		if err != nil {
			return nil, nil, err
		}
		logs = append(logs, more...)
	}
	sort.SliceStable(logs, func(a, b int) bool {
		if logs[a].BlockNumber != logs[b].BlockNumber {
			return logs[a].BlockNumber < logs[b].BlockNumber
		}
		return logs[a].Index < logs[b].Index
	})
	return logs, seen, nil
}

func (i *Indexer) blockTimes(ctx context.Context, logs []types.Log) (map[uint64]time.Time, error) {
	times := map[uint64]time.Time{}
	for _, lg := range logs {
		if _, ok := times[lg.BlockNumber]; ok {
			continue
		}
		h, err := i.c.Eth.HeaderByNumber(ctx, bigInt(int64(lg.BlockNumber)))
		if err != nil {
			return nil, fmt.Errorf("block %d header: %w", lg.BlockNumber, err)
		}
		times[lg.BlockNumber] = time.Unix(int64(h.Time), 0).UTC()
	}
	return times, nil
}

// processBatch indexes blocks [from, to] in one DB transaction and returns the
// events it newly stored (for subscribers).
func (i *Indexer) processBatch(ctx context.Context, from, to int64) ([]store.Event, error) {
	logs, vaults, err := i.collect(ctx, from, to)
	if err != nil {
		return nil, err
	}
	times, err := i.blockTimes(ctx, logs)
	if err != nil {
		return nil, err
	}

	tx, err := i.s.Pool().BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	p := newProjector(ctx, tx, i, vaults)
	var events []store.Event
	for _, lg := range logs {
		ev, isNew, err := p.apply(lg, times[lg.BlockNumber])
		if err != nil {
			return nil, err
		}
		if isNew {
			events = append(events, ev)
		}
	}
	if err := p.refresh(to); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO cursor (id, block) VALUES (1, $1)
		ON CONFLICT (id) DO UPDATE SET block = EXCLUDED.block`, to); err != nil {
		return nil, fmt.Errorf("write cursor: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return events, nil
}

// Subscribe returns a channel carrying every event stored after the call, in
// (block, logIndex) order, delivered only once its batch has committed. Events
// replayed over already-stored logs are not re-published.
//
// A slow subscriber never blocks the indexer: when its buffer (Options.
// SubscriberBuffer) is full the indexer closes its channel. A consumer that sees
// the channel close without having called the returned func must resync from the
// database (store.ListEvents after the last position it handled) and subscribe
// again. The returned func unsubscribes and closes the channel; it is idempotent.
func (i *Indexer) Subscribe() (<-chan store.Event, func()) {
	buf := i.opts.SubscriberBuffer
	if buf <= 0 {
		buf = defaultSubBuffer
	}
	ch := make(chan store.Event, buf)
	i.subMu.Lock()
	if i.subs == nil {
		i.subs = map[chan store.Event]struct{}{}
	}
	i.subs[ch] = struct{}{}
	i.subMu.Unlock()
	return ch, func() {
		i.subMu.Lock()
		defer i.subMu.Unlock()
		if _, ok := i.subs[ch]; ok {
			delete(i.subs, ch)
			close(ch)
		}
	}
}

func (i *Indexer) publish(events []store.Event) {
	if len(events) == 0 {
		return
	}
	i.subMu.Lock()
	defer i.subMu.Unlock()
	for ch := range i.subs {
		for _, ev := range events {
			select {
			case ch <- ev:
			default:
				delete(i.subs, ch)
				close(ch)
			}
			if _, ok := i.subs[ch]; !ok {
				break
			}
		}
	}
}

func callOpts(ctx context.Context, block int64) *bind.CallOpts {
	return &bind.CallOpts{Context: ctx, BlockNumber: bigInt(block)}
}
