package relayer_test

import (
	"context"
	"crypto/ecdsa"
	"math/big"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings/testbind"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

const testWait = 30 * time.Second

type env struct {
	eth      *ethclient.Client
	deployer *ecdsa.PrivateKey
	relayKey *ecdsa.PrivateKey
	client   *chain.Client
	st       *store.Store
	target   common.Address // FlipRevert
	flip     *testbind.FlipRevert
	poke     []byte // calldata for poke()
}

func setup(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t) // skips when Postgres is unreachable
	rpc, deployer := chaintest.StartAnvil(t)
	dep := chaintest.DeployAll(t, rpc, deployer)
	c, err := chain.Dial(context.Background(), config.Config{
		RPCURL: rpc, ChainID: chaintest.ChainID, DeploymentsPath: chaintest.WriteDeployments(t, dep),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Eth.Close)

	e := &env{eth: c.Eth, deployer: deployer, client: c, st: st}
	if e.relayKey, err = crypto.GenerateKey(); err != nil {
		t.Fatal(err)
	}
	relayAddr := crypto.PubkeyToAddress(e.relayKey.PublicKey)
	fund := "0x" + new(big.Int).Mul(big.NewInt(100), big.NewInt(1e18)).Text(16)
	if err := c.Eth.Client().Call(nil, "anvil_setBalance", relayAddr, fund); err != nil {
		t.Fatal(err)
	}

	addr, tx, flip, err := testbind.DeployFlipRevert(chaintest.Auth(t, deployer), c.Eth)
	if err != nil {
		t.Fatal(err)
	}
	e.mined(t, tx)
	e.target, e.flip = addr, flip
	parsed, err := testbind.FlipRevertMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	chain.RegisterErrors(parsed) // Flipped() is a test-only error
	if e.poke, err = parsed.Pack("poke"); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) mined(t *testing.T, tx *types.Transaction) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	for {
		r, err := e.eth.TransactionReceipt(ctx, tx.Hash())
		if err == nil {
			if r.Status != 1 {
				t.Fatalf("tx %s reverted", tx.Hash())
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("tx %s not mined: %v", tx.Hash(), err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (e *env) newRelayer(opts relayer.Options) *relayer.Relayer {
	if opts.PollInterval == 0 {
		opts.PollInterval = 20 * time.Millisecond
	}
	return relayer.New(e.client, e.st, e.relayKey, opts)
}

func (e *env) request(key string) relayer.Request {
	return relayer.Request{Kind: "test", Vault: common.Address{0xaa}, To: e.target, Data: e.poke, IdempotencyKey: key}
}

// run starts r.Run and stops it (and waits for it to return) on cleanup.
func run(t *testing.T, r *relayer.Relayer) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("Run returned %v", err)
				}
			case <-time.After(testWait):
				t.Error("Run did not return after cancel")
			}
		})
	}
	t.Cleanup(stop)
	return stop
}

func wait(t *testing.T, r *relayer.Relayer, id uuid.UUID) relayer.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	res, err := r.Wait(ctx, id)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	return res
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSubmit_simulationRevert_noNonceUsed(t *testing.T) {
	e := setup(t)
	tx, err := e.flip.Flip(chaintest.Auth(t, e.deployer))
	if err != nil {
		t.Fatal(err)
	}
	e.mined(t, tx)

	r := e.newRelayer(relayer.Options{})
	res, err := r.Submit(context.Background(), e.request("k1"))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if res.Status != "failed" || res.ErrorName != "Flipped" {
		t.Fatalf("result = %+v, want failed/Flipped", res)
	}
	row, err := e.st.GetRelayTx(context.Background(), res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Nonce != nil || row.Status != store.StatusFailed {
		t.Fatalf("row nonce=%v status=%s, want no nonce and failed", row.Nonce, row.Status)
	}
	if n, _ := e.st.NextNonce(context.Background()); n != 0 {
		t.Fatalf("next_nonce = %d, want 0 (no nonce consumed)", n)
	}
	// Nothing was sent: starting the sender must not move the on-chain nonce.
	run(t, r)
	if got := wait(t, r, res.ID); got.Status != "failed" {
		t.Fatalf("Wait on failed row = %+v", got)
	}
	if n, err := e.eth.NonceAt(context.Background(), r.Address(), nil); err != nil || n != 0 {
		t.Fatalf("on-chain nonce = %d, %v; want 0", n, err)
	}
}

func TestSubmit_idempotent(t *testing.T) {
	e := setup(t)
	r := e.newRelayer(relayer.Options{})
	first, err := r.Submit(context.Background(), e.request("same-key"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "queued" {
		t.Fatalf("first status = %s, want queued", first.Status)
	}
	other := e.request("same-key")
	other.Kind = "different"
	second, err := r.Submit(context.Background(), other)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("ids differ: %s vs %s", first.ID, second.ID)
	}
	var n int
	if err := e.st.Pool().QueryRow(context.Background(), `SELECT count(*) FROM relay_txs`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("row count = %d, %v; want 1", n, err)
	}
	// Still idempotent after the row is mined.
	run(t, r)
	if res := wait(t, r, first.ID); res.Status != "mined" {
		t.Fatalf("status = %s, want mined", res.Status)
	}
	third, err := r.Submit(context.Background(), e.request("same-key"))
	if err != nil || third.ID != first.ID || third.Status != "mined" {
		t.Fatalf("third = %+v, %v", third, err)
	}
}

func TestRun_concurrentSubmitsUseConsecutiveNonces(t *testing.T) {
	e := setup(t)
	r := e.newRelayer(relayer.Options{})
	run(t, r)

	const n = 20
	results := make([]relayer.Result, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), testWait)
			defer cancel()
			sub, err := r.Submit(ctx, e.request(uuid.NewString()))
			if err != nil {
				t.Errorf("Submit %d: %v", i, err)
				return
			}
			if results[i], err = r.Wait(ctx, sub.ID); err != nil {
				t.Errorf("Wait %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	for i, res := range results {
		if res.Status != "mined" || res.BlockNumber == 0 || res.TxHash == (common.Hash{}) {
			t.Fatalf("result %d = %+v, want mined with hash and block", i, res)
		}
	}

	rows, err := e.st.Pool().Query(context.Background(), `SELECT nonce FROM relay_txs ORDER BY nonce`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var nonces []int
	for rows.Next() {
		var nonce int
		if err := rows.Scan(&nonce); err != nil {
			t.Fatal(err)
		}
		nonces = append(nonces, nonce)
	}
	if !sort.IntsAreSorted(nonces) || len(nonces) != n {
		t.Fatalf("nonces = %v", nonces)
	}
	for i, nonce := range nonces {
		if nonce != i {
			t.Fatalf("nonces not contiguous from 0: %v", nonces)
		}
	}
	if got, _ := e.eth.NonceAt(context.Background(), r.Address(), nil); got != n {
		t.Fatalf("on-chain nonce = %d, want %d", got, n)
	}
}

func TestRun_revertedTxIsFailedWithName(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	// Hold transactions in the pool so we control exactly what each block holds.
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}

	// Simulation and gas estimation both pass: the flag is not flipped yet.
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

	// Flip the flag in a block that does NOT contain the relayer's tx: evict
	// the pending relay tx, mine flip() alone, then let the relayer rebroadcast.
	if err := rpc.Call(nil, "anvil_dropTransaction", *sent.TxHash); err != nil {
		t.Fatal(err)
	}
	if _, err := e.flip.Flip(chaintest.Auth(t, e.deployer)); err != nil {
		t.Fatal(err)
	}
	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	if flipped, err := e.flip.Flipped(nil); err != nil || !flipped {
		t.Fatalf("flipped = %v, %v; want true", flipped, err)
	}
	if err := rpc.Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}

	b := e.newRelayer(relayer.Options{})
	run(t, b)
	res := wait(t, b, sub.ID)
	if res.Status != "failed" || res.ErrorName != "Flipped" {
		t.Fatalf("result = %+v, want failed/Flipped", res)
	}
	if res.TxHash != *sent.TxHash || res.BlockNumber == 0 {
		t.Fatalf("a reverted mined tx must keep its hash and block: %+v", res)
	}
	row, _ := e.st.GetRelayTx(ctx, sub.ID)
	if row.Nonce == nil || *row.Nonce != 0 || row.GasUsed == nil {
		t.Fatalf("row = %+v, want nonce 0 and gas_used", row)
	}
}

func TestRun_estimateRevertFailsWithoutNonce(t *testing.T) {
	e := setup(t)
	r := e.newRelayer(relayer.Options{})

	// Sender not running yet: Submit's simulation passes (flag not flipped) ...
	sub, err := r.Submit(context.Background(), e.request("flip"))
	if err != nil || sub.Status != "queued" {
		t.Fatalf("Submit = %+v, %v; want queued", sub, err)
	}
	// ... then the flag flips before the relayer broadcasts.
	tx, err := e.flip.Flip(chaintest.Auth(t, e.deployer))
	if err != nil {
		t.Fatal(err)
	}
	e.mined(t, tx)

	run(t, r)
	res := wait(t, r, sub.ID)
	if res.Status != "failed" || res.ErrorName != "Flipped" {
		t.Fatalf("result = %+v, want failed/Flipped", res)
	}
	row, _ := e.st.GetRelayTx(context.Background(), sub.ID)
	if row.Nonce != nil || row.TxHash != nil {
		t.Fatalf("estimate-time revert must not consume a nonce or send: %+v", row)
	}
	if n, _ := e.st.NextNonce(context.Background()); n != 0 {
		t.Fatalf("next_nonce = %d, want 0", n)
	}
}

func TestRun_restartResumesSentRow(t *testing.T) {
	e := setup(t)
	// Hold transactions in the mempool so the first relayer leaves a `sent` row.
	if err := e.eth.Client().Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	a := e.newRelayer(relayer.Options{})
	stopA := run(t, a)
	sub, err := a.Submit(ctx, e.request("resume"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "row to become sent", func() bool {
		row, err := e.st.GetRelayTx(ctx, sub.ID)
		return err == nil && row.Status == store.StatusSent
	})
	stopA()
	sent, _ := e.st.GetRelayTx(ctx, sub.ID)
	if sent.Nonce == nil || *sent.Nonce != 0 {
		t.Fatalf("sent row nonce = %v, want 0", sent.Nonce)
	}

	// A fresh relayer on the same store picks the row up and watches it.
	b := e.newRelayer(relayer.Options{})
	run(t, b)
	if err := e.eth.Client().Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	res := wait(t, b, sub.ID)
	if res.Status != "mined" || res.TxHash != *sent.TxHash {
		t.Fatalf("result = %+v, want mined with original hash %s", res, sent.TxHash)
	}

	// The nonce sequence continues, no reuse and no gap.
	if err := e.eth.Client().Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}
	next, err := b.Submit(ctx, e.request("after"))
	if err != nil {
		t.Fatal(err)
	}
	if res := wait(t, b, next.ID); res.Status != "mined" {
		t.Fatalf("second result = %+v", res)
	}
	row, _ := e.st.GetRelayTx(ctx, next.ID)
	if row.Nonce == nil || *row.Nonce != 1 {
		t.Fatalf("second nonce = %v, want 1", row.Nonce)
	}
}

func TestRun_rebroadcastsRowUnknownToNode(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// Simulate a crash between the DB commit and the broadcast: the row is
	// `sent` with a signed tx, but the node never saw it.
	if err := e.eth.Client().Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	a := e.newRelayer(relayer.Options{})
	stopA := run(t, a)
	sub, err := a.Submit(ctx, e.request("lost"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "row to become sent", func() bool {
		row, _ := e.st.GetRelayTx(ctx, sub.ID)
		return row.Status == store.StatusSent
	})
	stopA()
	// Wipe the node's mempool by restarting its view: drop the pending tx.
	if err := e.eth.Client().Call(nil, "anvil_dropAllTransactions"); err != nil {
		t.Fatal(err)
	}
	if err := e.eth.Client().Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}
	b := e.newRelayer(relayer.Options{})
	run(t, b)
	if res := wait(t, b, sub.ID); res.Status != "mined" {
		t.Fatalf("result = %+v, want mined after rebroadcast", res)
	}
}

func TestRun_noReceiptResendsThenDrops(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if err := e.eth.Client().Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	r := e.newRelayer(relayer.Options{ReceiptTimeout: 100 * time.Millisecond, MaxResends: 2})
	run(t, r)
	sub, err := r.Submit(ctx, e.request("stuck"))
	if err != nil {
		t.Fatal(err)
	}
	res := wait(t, r, sub.ID)
	if res.Status != "dropped" {
		t.Fatalf("result = %+v, want dropped", res)
	}
	row, _ := e.st.GetRelayTx(ctx, sub.ID)
	if row.Resends != 2 || len(row.Hashes) != 3 {
		t.Fatalf("resends=%d hashes=%d, want 2 and 3", row.Resends, len(row.Hashes))
	}
	// Replacement fees must rise each time.
	var prev *big.Int
	for _, h := range row.Hashes[1:] {
		tx, _, err := e.eth.TransactionByHash(ctx, h)
		if err != nil {
			continue // replaced txs may already be evicted from the pool
		}
		if prev != nil && tx.GasFeeCap().Cmp(prev) <= 0 {
			t.Fatalf("fee cap did not increase: %s <= %s", tx.GasFeeCap(), prev)
		}
		prev = tx.GasFeeCap()
	}
}
