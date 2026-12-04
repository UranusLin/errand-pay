package relayer_test

import (
	"context"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
)

// lagNode wraps the real anvil client to reproduce what the live node
// (cdk-erigon, possibly behind a load balancer) does: the confirmed nonce has
// already passed a transaction while eth_getTransactionReceipt, and possibly
// eth_getTransactionByHash, still answer not-found. Hiding is keyed on the
// transaction's nonce so it covers every hash broadcast for that nonce
// (originals, replacements, cancels). It also counts broadcasts and can gate
// watch passes (each pass starts with exactly one NonceAt per sent row).
type lagNode struct {
	*ethclient.Client

	mu        sync.Mutex
	hideRc    map[uint64]int  // nonce -> receipts still to hide (<0: until reveal)
	hideTx    map[uint64]bool // nonce -> also hide eth_getTransactionByHash
	hidden    map[uint64]int  // nonce -> receipts hidden so far
	sends     int
	nonceAtsN int

	arrived, gate chan struct{} // nil unless gated
}

func newLagNode(c *ethclient.Client) *lagNode {
	return &lagNode{Client: c, hideRc: map[uint64]int{}, hideTx: map[uint64]bool{}, hidden: map[uint64]int{}}
}

// hide hides the first n existing receipts (n < 0: all until reveal) of the
// transactions at nonce, and with byHash also their eth_getTransactionByHash.
func (n *lagNode) hide(nonce uint64, receipts int, byHash bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hideRc[nonce], n.hideTx[nonce] = receipts, byHash
}

func (n *lagNode) reveal(nonce uint64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.hideRc, nonce)
	delete(n.hideTx, nonce)
}

func (n *lagNode) hiddenCount(nonce uint64) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hidden[nonce]
}

func (n *lagNode) sendCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sends
}

// gated makes every NonceAt (one per sent row per watch pass) announce itself
// on arrived and then wait for gate.
func (n *lagNode) gated() *lagNode {
	n.arrived, n.gate = make(chan struct{}), make(chan struct{})
	return n
}

func (n *lagNode) NonceAt(ctx context.Context, a common.Address, block *big.Int) (uint64, error) {
	n.mu.Lock()
	n.nonceAtsN++
	n.mu.Unlock()
	if n.gate != nil {
		select {
		case n.arrived <- struct{}{}:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
		select {
		case <-n.gate:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	return n.Client.NonceAt(ctx, a, block)
}

func (n *lagNode) SendTransaction(ctx context.Context, tx *types.Transaction) error {
	n.mu.Lock()
	n.sends++
	n.mu.Unlock()
	return n.Client.SendTransaction(ctx, tx)
}

func (n *lagNode) TransactionReceipt(ctx context.Context, h common.Hash) (*types.Receipt, error) {
	rc, err := n.Client.TransactionReceipt(ctx, h)
	if err != nil {
		return rc, err
	}
	tx, _, err := n.Client.TransactionByHash(ctx, h)
	if err != nil {
		return nil, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if left, ok := n.hideRc[tx.Nonce()]; ok && left != 0 {
		if left > 0 {
			n.hideRc[tx.Nonce()] = left - 1
		}
		n.hidden[tx.Nonce()]++
		return nil, ethereum.NotFound
	}
	return rc, nil
}

func (n *lagNode) TransactionByHash(ctx context.Context, h common.Hash) (*types.Transaction, bool, error) {
	tx, pending, err := n.Client.TransactionByHash(ctx, h)
	if err != nil {
		return tx, pending, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hideTx[tx.Nonce()] {
		return nil, false, ethereum.NotFound
	}
	return tx, pending, nil
}

// fakeClock is a settable clock for ConsumedGrace and receipt timeouts.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Now()} }

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

func (c *fakeClock) Advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

// assertMinedAs checks a mined result against the real (unhidden) receipt.
func (e *env) assertMinedAs(t *testing.T, res relayer.Result, want common.Hash) {
	t.Helper()
	if res.Status != relayer.StatusMined || res.TxHash != want {
		t.Fatalf("result = %+v, want mined with hash %s", res, want)
	}
	rc, err := e.eth.TransactionReceipt(context.Background(), want)
	if err != nil {
		t.Fatal(err)
	}
	row, _ := e.st.GetRelayTx(context.Background(), res.ID)
	if row.BlockNumber == nil || *row.BlockNumber != rc.BlockNumber.Uint64() || row.GasUsed == nil || *row.GasUsed != rc.GasUsed {
		t.Fatalf("row block=%v gas=%v, want block %d gas %d", row.BlockNumber, row.GasUsed, rc.BlockNumber, rc.GasUsed)
	}
}

// (a) The receipt lags the confirmed nonce for several passes: the row ends
// mined, never failed. With byHash the node also does not know the tx by hash
// during the lag (load-balanced RPC); the count is reached but the grace
// period (frozen clock) is not, so it still must not be NonceConsumed.
func TestLag_receiptAfterNonceConfirmedEndsMined(t *testing.T) {
	for _, byHash := range []bool{false, true} {
		t.Run(map[bool]string{false: "known-by-hash", true: "unknown-by-hash"}[byHash], func(t *testing.T) {
			e := setup(t)
			node := newLagNode(e.eth)
			const lag = 5
			node.hide(0, lag, byHash)
			clk := newFakeClock()
			r := e.newRelayer(relayer.Options{Backend: node, Now: clk.Now, ConsumedChecks: 2})
			run(t, r)
			sub, err := r.Submit(context.Background(), e.request("lag"))
			if err != nil {
				t.Fatal(err)
			}
			res := wait(t, r, sub.ID)
			row, _ := e.st.GetRelayTx(context.Background(), sub.ID)
			e.assertMinedAs(t, res, row.Hashes[0])
			if got := node.hiddenCount(0); got != lag {
				t.Fatalf("receipt hidden %d times, want %d (lag path not exercised)", got, lag)
			}
		})
	}
}

// (b) Same lag on a transaction that reverted on chain: failed with the
// decoded custom error, not NonceConsumed.
func TestLag_revertedReceiptAfterLagIsFailedWithName(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	a := e.newRelayer(relayer.Options{})
	stopA := run(t, a)
	sub, err := a.Submit(ctx, e.request("flip"))
	if err != nil || sub.Status != "queued" {
		t.Fatalf("Submit = %+v, %v; want queued", sub, err)
	}
	eventually(t, "row to become sent", func() bool {
		row, _ := e.st.GetRelayTx(ctx, sub.ID)
		return row.Status == store.StatusSent
	})
	stopA()
	sent, _ := e.st.GetRelayTx(ctx, sub.ID)
	if err := rpc.Call(nil, "anvil_dropTransaction", *sent.TxHash); err != nil {
		t.Fatal(err)
	}
	if _, err := e.flip.Flip(chaintest.Auth(t, e.deployer)); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}

	node := newLagNode(e.eth)
	const lag = 5
	node.hide(0, lag, true)
	clk := newFakeClock()
	b := e.newRelayer(relayer.Options{Backend: node, Now: clk.Now, ConsumedChecks: 2})
	run(t, b)
	res := wait(t, b, sub.ID)
	if res.Status != relayer.StatusFailed || res.ErrorName != "Flipped" || res.TxHash != *sent.TxHash || res.BlockNumber == 0 {
		t.Fatalf("result = %+v, want failed/Flipped with hash %s and a block", res, sent.TxHash)
	}
	if got := node.hiddenCount(0); got != lag {
		t.Fatalf("receipt hidden %d times, want %d", got, lag)
	}
}

// (c) Lag on a row with replacements where the ORIGINAL mined: that hash is
// recorded.
func TestLag_withReplacementsRecordsTheHashThatMined(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	a := e.newRelayer(relayer.Options{ReceiptTimeout: 400 * time.Millisecond})
	stopA := run(t, a)
	sub, err := a.Submit(ctx, e.request("orig"))
	if err != nil {
		t.Fatal(err)
	}
	var original *types.Transaction
	eventually(t, "original to be sent", func() bool {
		row, _ := e.st.GetRelayTx(ctx, sub.ID)
		if row.Status == store.StatusSent && row.Resends == 0 && row.RawTx != nil {
			original = decodeRaw(t, row.RawTx)
		}
		return original != nil
	})
	eventually(t, "replacement to be sent", func() bool {
		row, _ := e.st.GetRelayTx(ctx, sub.ID)
		return row.Resends >= 1
	})
	stopA()
	row, _ := e.st.GetRelayTx(ctx, sub.ID)
	if len(row.Hashes) < 2 {
		t.Fatalf("hashes = %d, want a replacement", len(row.Hashes))
	}
	for _, h := range row.Hashes[1:] {
		_ = rpc.Call(nil, "anvil_dropTransaction", h)
	}
	if err := e.eth.SendTransaction(ctx, original); err != nil && !strings.Contains(err.Error(), "already imported") {
		t.Fatalf("resend original: %v", err)
	}
	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}

	node := newLagNode(e.eth)
	const lag = 5
	node.hide(0, lag, false)
	b := e.newRelayer(relayer.Options{Backend: node, Now: newFakeClock().Now, ConsumedChecks: 2})
	run(t, b)
	e.assertMinedAs(t, wait(t, b, sub.ID), original.Hash())
	if got := node.hiddenCount(0); got != lag {
		t.Fatalf("receipt hidden %d times, want %d", got, lag)
	}
}

// foreignConsumed leaves a sent row at nonce 0 whose own transaction was
// dropped from the pool while a foreign transaction from the relayer key
// consumed nonce 0 on chain.
func foreignConsumed(t *testing.T) (*env, uuid.UUID) {
	t.Helper()
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	a := e.newRelayer(relayer.Options{})
	stopA := run(t, a)
	sub, err := a.Submit(ctx, e.request("victim"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "row to become sent", func() bool {
		row, _ := e.st.GetRelayTx(ctx, sub.ID)
		return row.Status == store.StatusSent
	})
	stopA() // before dropping, or its watcher would rebroadcast
	sent, _ := e.st.GetRelayTx(ctx, sub.ID)
	if err := rpc.Call(nil, "anvil_dropTransaction", *sent.TxHash); err != nil {
		t.Fatal(err)
	}
	to := common.Address{0xf0}
	foreign, err := types.SignNewTx(e.relayKey, types.LatestSignerForChainID(big.NewInt(chaintest.ChainID)), &types.DynamicFeeTx{
		ChainID: big.NewInt(chaintest.ChainID), Nonce: 0, GasTipCap: big.NewInt(1e9), GasFeeCap: big.NewInt(100e9),
		Gas: 21000, To: &to, Value: big.NewInt(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.eth.SendTransaction(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}
	if n, err := e.eth.NonceAt(ctx, a.Address(), nil); err != nil || n != 1 {
		t.Fatalf("on-chain nonce = %d, %v; want 1 (foreign tx consumed 0)", n, err)
	}
	return e, sub.ID
}

// passer drives a gated relayer one watch pass at a time.
type passer struct {
	t    *testing.T
	node *lagNode
}

// start waits until the first pass is about to read the nonce.
func (p passer) start() { p.t.Helper(); p.recv() }

// pass lets the waiting pass run and returns once the next one is waiting,
// i.e. after the released pass has completed.
func (p passer) pass() {
	p.t.Helper()
	select {
	case p.node.gate <- struct{}{}:
	case <-time.After(testWait):
		p.t.Fatal("relayer pass not waiting")
	}
	p.recv()
}

func (p passer) recv() {
	p.t.Helper()
	select {
	case <-p.node.arrived:
	case <-time.After(testWait):
		p.t.Fatal("next relayer pass did not start")
	}
}

func (e *env) status(t *testing.T, id uuid.UUID) store.RelayTx {
	t.Helper()
	row, err := e.st.GetRelayTx(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// (d) A genuinely foreign transaction consumed the nonce: NonceConsumed only
// once BOTH ConsumedChecks passes and ConsumedGrace have elapsed.
func TestLag_foreignTxConsumedNonceNeedsChecksAndGrace(t *testing.T) {
	const checks, grace = 3, 30 * time.Second

	t.Run("checks-before-grace", func(t *testing.T) {
		e, id := foreignConsumed(t)
		node := newLagNode(e.eth).gated()
		clk := newFakeClock()
		r := e.newRelayer(relayer.Options{Backend: node, Now: clk.Now, ConsumedChecks: checks, ConsumedGrace: grace})
		run(t, r)
		p := passer{t, node}
		p.start()
		for i := range 2 * checks {
			p.pass()
			if row := e.status(t, id); row.Status != store.StatusSent {
				t.Fatalf("pass %d (grace not elapsed): status %s/%s, want sent", i+1, row.Status, row.ErrorName)
			}
		}
		clk.Advance(grace - time.Second)
		p.pass()
		if row := e.status(t, id); row.Status != store.StatusSent {
			t.Fatalf("just before grace: status %s/%s, want sent", row.Status, row.ErrorName)
		}
		clk.Advance(time.Second)
		p.node.gate <- struct{}{} // final pass; the row leaves `sent`, no further pass reads the nonce
		res := wait(t, r, id)
		if res.Status != relayer.StatusFailed || res.ErrorName != "NonceConsumed" {
			t.Fatalf("result = %+v, want failed/NonceConsumed", res)
		}
	})

	t.Run("grace-before-checks", func(t *testing.T) {
		e, id := foreignConsumed(t)
		node := newLagNode(e.eth).gated()
		clk := newFakeClock()
		r := e.newRelayer(relayer.Options{Backend: node, Now: clk.Now, ConsumedChecks: checks, ConsumedGrace: grace})
		run(t, r)
		p := passer{t, node}
		p.start()
		p.pass() // first observation
		if row := e.status(t, id); row.Status != store.StatusSent {
			t.Fatalf("pass 1: status %s/%s, want sent", row.Status, row.ErrorName)
		}
		clk.Advance(10 * grace)
		// Passes 2..checks-1: grace long elapsed, count not reached yet.
		for i := 2; i < checks; i++ {
			p.pass()
			if row := e.status(t, id); row.Status != store.StatusSent {
				t.Fatalf("pass %d of %d (grace elapsed): status %s/%s, want sent", i, checks, row.Status, row.ErrorName)
			}
		}
		p.node.gate <- struct{}{} // pass number `checks`
		res := wait(t, r, id)
		if res.Status != relayer.StatusFailed || res.ErrorName != "NonceConsumed" {
			t.Fatalf("result = %+v, want failed/NonceConsumed", res)
		}
	})
}

// (e) A row whose cancel mined but whose receipt lags must not keep the
// "cancel in flight, hand out no nonces" gap closed: its nonce is consumed, so
// a later row gets the next nonce and mines meanwhile.
func TestLag_laggingCancelledRowDoesNotBlockNewNonces(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	node := newLagNode(e.eth)
	r := e.newRelayer(relayer.Options{Backend: node, ReceiptTimeout: 100 * time.Millisecond, MaxResends: 1})
	run(t, r)
	stuck, err := r.Submit(ctx, e.request("stuck"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "cancel to be sent", func() bool { return e.status(t, stuck.ID).CancelStart != nil })
	node.hide(0, -1, false)
	if err := rpc.Call(nil, "evm_mine"); err != nil { // the latest cancel consumes nonce 0
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}
	later, err := r.Submit(ctx, e.request("later"))
	if err != nil {
		t.Fatal(err)
	}
	if res := wait(t, r, later.ID); res.Status != relayer.StatusMined {
		t.Fatalf("later = %+v, want mined while the cancelled row's receipt lags", res)
	}
	if row := e.status(t, later.ID); row.Nonce == nil || *row.Nonce != 1 {
		t.Fatalf("later nonce = %v, want 1", row.Nonce)
	}
	if row := e.status(t, stuck.ID); row.Status != store.StatusSent {
		t.Fatalf("lagging row = %s/%s, want still sent", row.Status, row.ErrorName)
	}
	if node.hiddenCount(0) == 0 {
		t.Fatal("receipt never hidden; lag path not exercised")
	}
	node.reveal(0)
	if res := wait(t, r, stuck.ID); res.Status != relayer.StatusDropped {
		t.Fatalf("stuck = %+v, want dropped once its cancel receipt shows", res)
	}
}

// (f) A row in the lagging state never triggers a rebroadcast, resend or
// cancel, even long past ReceiptTimeout.
func TestLag_noBroadcastWhileReceiptPending(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	node := newLagNode(e.eth).gated()
	node.hide(0, -1, true)
	clk := newFakeClock()
	r := e.newRelayer(relayer.Options{
		Backend: node, Now: clk.Now, ReceiptTimeout: time.Second, MaxResends: 1,
		ConsumedChecks: 2, ConsumedGrace: time.Hour,
	})
	run(t, r)
	sub, err := r.Submit(ctx, e.request("quiet"))
	if err != nil {
		t.Fatal(err)
	}
	p := passer{t, node}
	p.start() // the row is sent; the first watch pass is waiting
	eventually(t, "tx to mine", func() bool {
		n, err := e.eth.NonceAt(ctx, r.Address(), nil)
		return err == nil && n == 1
	})
	base := node.sendCount()
	if base != 1 {
		t.Fatalf("sends before lag = %d, want 1", base)
	}
	clk.Advance(time.Minute) // far past ReceiptTimeout: a normal row would resend, then cancel
	for range 6 {
		p.pass()
		clk.Advance(time.Minute)
	}
	row := e.status(t, sub.ID)
	if row.Status != store.StatusSent || row.Resends != 0 || row.CancelStart != nil || len(row.Hashes) != 1 {
		t.Fatalf("lagging row = status %s/%s resends %d cancel %v hashes %d; want untouched sent row",
			row.Status, row.ErrorName, row.Resends, row.CancelStart, len(row.Hashes))
	}
	if got := node.sendCount(); got != base {
		t.Fatalf("broadcasts during lag = %d, want 0", got-base)
	}
	node.reveal(0)
	node.gate <- struct{}{}
	e.assertMinedAs(t, wait(t, r, sub.ID), row.Hashes[0])
	if got := node.sendCount(); got != base {
		t.Fatalf("broadcasts = %d, want %d", got, base)
	}
}

// A lagging row (nonce consumed) is not the head: the next row, whose nonce is
// not confirmed, escalates when its receipt times out.
func TestLag_laggingRowDoesNotHoldTheHeadSlot(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	node := newLagNode(e.eth)
	node.hide(0, -1, false)
	r := e.newRelayer(relayer.Options{Backend: node, ReceiptTimeout: 200 * time.Millisecond})
	run(t, r)
	a, err := r.Submit(ctx, e.request("a"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "a's receipt to be hidden", func() bool { return node.hiddenCount(0) > 0 })
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	b, err := r.Submit(ctx, e.request("b"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "b to be resent while a lags", func() bool { return e.status(t, b.ID).Resends >= 1 })
	if row := e.status(t, a.ID); row.Status != store.StatusSent || row.Resends != 0 {
		t.Fatalf("a = %s resends %d, want lagging sent row without resends", row.Status, row.Resends)
	}
	if err := rpc.Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	node.reveal(0)
	for _, id := range []uuid.UUID{a.ID, b.ID} {
		if res := wait(t, r, id); res.Status != relayer.StatusMined {
			t.Fatalf("%s = %+v, want mined", id, res)
		}
	}
}

// Seeing any hash of the row (here: by hash, while the receipt still lags)
// resets the unknown streak, so passes on both sides of it do not add up to
// NonceConsumed.
func TestLag_seenHashResetsConsumedCount(t *testing.T) {
	const checks, grace = 3, 30 * time.Second
	e := setup(t)
	ctx := context.Background()
	node := newLagNode(e.eth).gated()
	node.hide(0, -1, true)
	clk := newFakeClock()
	r := e.newRelayer(relayer.Options{Backend: node, Now: clk.Now, ConsumedChecks: checks, ConsumedGrace: grace})
	run(t, r)
	sub, err := r.Submit(ctx, e.request("flicker"))
	if err != nil {
		t.Fatal(err)
	}
	p := passer{t, node}
	p.start()
	eventually(t, "tx to mine", func() bool {
		n, err := e.eth.NonceAt(ctx, r.Address(), nil)
		return err == nil && n == 1
	})
	for range checks - 1 { // unknown streak of checks-1
		p.pass()
	}
	node.hide(0, -1, false) // one backend knows the tx by hash: streak resets
	p.pass()
	node.hide(0, -1, true)
	clk.Advance(2 * grace)
	for range checks - 1 { // a new streak, again short of checks
		p.pass()
		if row := e.status(t, sub.ID); row.Status != store.StatusSent {
			t.Fatalf("status %s/%s, want sent (streak must restart after the tx was seen)", row.Status, row.ErrorName)
		}
	}
	node.reveal(0)
	node.gate <- struct{}{}
	if res := wait(t, r, sub.ID); res.Status != relayer.StatusMined {
		t.Fatalf("result = %+v, want mined", res)
	}
}
