package relayer_test

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/bindings/testbind"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/core/vaultops"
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

// request is a poke() call. Its Vault is derived from key so different keys
// are different payloads (identical in-flight payloads are deduplicated).
func (e *env) request(key string) relayer.Request {
	return relayer.Request{
		Kind: "test", Vault: common.BytesToAddress(crypto.Keccak256([]byte(key))), To: e.target, Data: e.poke,
		IdempotencyKey: key,
	}
}

// samePayload is a poke() call whose payload does not depend on key.
func (e *env) samePayload(key string) relayer.Request {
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
	second, err := r.Submit(context.Background(), e.request("same-key"))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("ids differ: %s vs %s", first.ID, second.ID)
	}
	// Same key, different payload: refused, nothing inserted.
	other := e.request("same-key")
	other.Kind = "different"
	if _, err := r.Submit(context.Background(), other); !errors.Is(err, relayer.ErrIdempotencyConflict) {
		t.Fatalf("different kind: err = %v, want ErrIdempotencyConflict", err)
	}
	other = e.request("same-key")
	other.Data = []byte{0xde, 0xad}
	if _, err := r.Submit(context.Background(), other); !errors.Is(err, relayer.ErrIdempotencyConflict) {
		t.Fatalf("different data: err = %v, want ErrIdempotencyConflict", err)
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

func TestWait_unknownIDIsErrNotFound(t *testing.T) {
	e := setup(t)
	r := e.newRelayer(relayer.Options{})
	if _, err := r.Wait(context.Background(), uuid.New()); !errors.Is(err, relayer.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func decodeRaw(t *testing.T, raw []byte) *types.Transaction {
	t.Helper()
	var tx types.Transaction
	if err := tx.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	return &tx
}

// atLeast125 reports whether next >= prev * 1.25.
func atLeast125(next, prev *big.Int) bool {
	return new(big.Int).Mul(next, big.NewInt(100)).Cmp(new(big.Int).Mul(prev, big.NewInt(125))) >= 0
}

func TestRun_noReceiptResendsThenCancelsAndDrops(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	if err := rpc.Call(nil, "evm_setAutomine", false); err != nil {
		t.Fatal(err)
	}
	r := e.newRelayer(relayer.Options{ReceiptTimeout: 100 * time.Millisecond, MaxResends: 2})
	run(t, r)
	sub, err := r.Submit(ctx, e.request("stuck"))
	if err != nil {
		t.Fatal(err)
	}

	// Observe every attempt (the stored raw tx changes with each resend).
	var attempts []*types.Transaction
	var row store.RelayTx
	eventually(t, "cancel to be sent", func() bool {
		row, _ = e.st.GetRelayTx(ctx, sub.ID)
		if row.RawTx != nil && (len(attempts) == 0 || attempts[len(attempts)-1].Hash() != decodeRaw(t, row.RawTx).Hash()) {
			attempts = append(attempts, decodeRaw(t, row.RawTx))
		}
		return row.CancelStart != nil
	})
	if row.Status != store.StatusSent {
		t.Fatalf("status while cancelling = %s, want sent (never dropped before the nonce is consumed)", row.Status)
	}
	// 1 original + MaxResends replacements + the cancel.
	if len(attempts) < 4 {
		t.Fatalf("saw %d attempts, want >= 4", len(attempts))
	}
	cancel := attempts[len(attempts)-1]
	if *row.CancelStart != 3 || cancel.Nonce() != 0 || cancel.Value().Sign() != 0 || cancel.Gas() != 21000 ||
		cancel.To() == nil || *cancel.To() != r.Address() || len(cancel.Data()) != 0 {
		t.Fatalf("cancel start=%d tx nonce=%d value=%s gas=%d to=%v: want a 0-value 21000-gas self transfer at nonce 0",
			*row.CancelStart, cancel.Nonce(), cancel.Value(), cancel.Gas(), cancel.To())
	}
	// Every attempt bumps both fee fields by >= 25% (nodes require +10%).
	for i := 1; i < len(attempts); i++ {
		if attempts[i].Nonce() != 0 ||
			!atLeast125(attempts[i].GasFeeCap(), attempts[i-1].GasFeeCap()) ||
			!atLeast125(attempts[i].GasTipCap(), attempts[i-1].GasTipCap()) {
			t.Fatalf("attempt %d fees (cap %s tip %s) not >=1.25x attempt %d (cap %s tip %s)", i,
				attempts[i].GasFeeCap(), attempts[i].GasTipCap(), i-1, attempts[i-1].GasFeeCap(), attempts[i-1].GasTipCap())
		}
	}

	// Later work must not take new nonces while the gap is open.
	later, err := r.Submit(ctx, e.request("later"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := e.st.GetRelayTx(ctx, later.ID); got.Status != store.StatusQueued || got.Nonce != nil {
		t.Fatalf("later row = %+v, want queued without nonce while cancelling", got)
	}

	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	res := wait(t, r, sub.ID)
	if res.Status != "dropped" {
		t.Fatalf("result = %+v, want dropped", res)
	}
	if n, _ := e.eth.NonceAt(ctx, r.Address(), nil); n != 1 {
		t.Fatalf("on-chain nonce = %d, want 1 (cancel consumed nonce 0)", n)
	}

	// The queue resumes at the next nonce.
	if err := rpc.Call(nil, "evm_setAutomine", true); err != nil {
		t.Fatal(err)
	}
	if res := wait(t, r, later.ID); res.Status != "mined" {
		t.Fatalf("later result = %+v, want mined", res)
	}
	got, _ := e.st.GetRelayTx(ctx, later.ID)
	if got.Nonce == nil || *got.Nonce != 1 {
		t.Fatalf("later nonce = %v, want 1", got.Nonce)
	}
}

func TestRun_originalMinedAfterReplacementIsMined(t *testing.T) {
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
	var row store.RelayTx
	eventually(t, "replacement to be sent", func() bool {
		row, _ = e.st.GetRelayTx(ctx, sub.ID)
		return row.Resends >= 1
	})
	stopA()
	row, _ = e.st.GetRelayTx(ctx, sub.ID)

	// Evict every replacement, put the ORIGINAL back and mine it.
	for _, h := range row.Hashes[1:] {
		_ = rpc.Call(nil, "anvil_dropTransaction", h) // already-evicted ones error; fine
	}
	// (the node may still hold the original in its pool; that is fine too)
	if err := e.eth.SendTransaction(ctx, original); err != nil && !strings.Contains(err.Error(), "already imported") {
		t.Fatalf("resend original: %v", err)
	}
	if err := rpc.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}

	b := e.newRelayer(relayer.Options{})
	run(t, b)
	res := wait(t, b, sub.ID)
	if res.Status != "mined" || res.TxHash != original.Hash() {
		t.Fatalf("result = %+v, want mined with the original hash %s", res, original.Hash())
	}
}

func TestRun_insufficientFundsRecoversWhenFunded(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rpc := e.eth.Client()
	if err := rpc.Call(nil, "anvil_setBalance", crypto.PubkeyToAddress(e.relayKey.PublicKey), "0x0"); err != nil {
		t.Fatal(err)
	}
	r := e.newRelayer(relayer.Options{ReceiptTimeout: 100 * time.Millisecond, MaxResends: 1})
	run(t, r)
	sub, err := r.Submit(ctx, e.request("broke"))
	if err != nil || sub.Status != "queued" {
		t.Fatalf("Submit = %+v, %v", sub, err)
	}
	eventually(t, "insufficient funds to be recorded", func() bool {
		row, _ := e.st.GetRelayTx(ctx, sub.ID)
		return row.Status == store.StatusSent && strings.Contains(row.ErrorDetail, "insufficient funds")
	})
	// Several receipt timeouts pass without a resend, cancel or drop.
	time.Sleep(450 * time.Millisecond)
	row, _ := e.st.GetRelayTx(ctx, sub.ID)
	if row.Status != store.StatusSent || row.Resends != 0 || row.CancelStart != nil || len(row.Hashes) != 1 {
		t.Fatalf("starved row = status %s resends %d cancel %v hashes %d; want untouched sent row",
			row.Status, row.Resends, row.CancelStart, len(row.Hashes))
	}

	fund := "0x" + new(big.Int).Mul(big.NewInt(100), big.NewInt(1e18)).Text(16)
	if err := rpc.Call(nil, "anvil_setBalance", r.Address(), fund); err != nil {
		t.Fatal(err)
	}
	res := wait(t, r, sub.ID)
	if res.Status != "mined" {
		t.Fatalf("result after funding = %+v, want mined", res)
	}
	row, _ = e.st.GetRelayTx(ctx, sub.ID)
	if row.Nonce == nil || *row.Nonce != 0 || row.Resends != 0 {
		t.Fatalf("row nonce=%v resends=%d, want nonce 0 and no resends", row.Nonce, row.Resends)
	}
}

func TestRun_gasAboveCeilingFailsWithoutNonce(t *testing.T) {
	e := setup(t)
	r := e.newRelayer(relayer.Options{MaxGas: 21_000}) // poke() needs more than this
	sub, err := r.Submit(context.Background(), e.request("big"))
	if err != nil || sub.Status != "queued" {
		t.Fatalf("Submit = %+v, %v; want queued", sub, err)
	}
	stopR := run(t, r)
	res := wait(t, r, sub.ID)
	if res.Status != "failed" || res.ErrorName != "GasLimitTooHigh" {
		t.Fatalf("result = %+v, want failed/GasLimitTooHigh", res)
	}
	row, _ := e.st.GetRelayTx(context.Background(), sub.ID)
	if row.Nonce != nil || row.TxHash != nil {
		t.Fatalf("over-ceiling row must not consume a nonce or send: %+v", row)
	}
	if n, _ := e.st.NextNonce(context.Background()); n != 0 {
		t.Fatalf("next_nonce = %d, want 0", n)
	}
	if n, err := e.eth.NonceAt(context.Background(), r.Address(), nil); err != nil || n != 0 {
		t.Fatalf("on-chain nonce = %d, %v; want 0", n, err)
	}

	// Stop r (and wait for its Run to return) first: a still-running r would
	// poll the next queued row and fail it against its own 21000 ceiling.
	stopR()

	// Under the ceiling the same call goes through.
	r2 := e.newRelayer(relayer.Options{MaxGas: 3_000_000})
	ok, err := r2.Submit(context.Background(), e.request("small"))
	if err != nil {
		t.Fatal(err)
	}
	run(t, r2)
	if got := wait(t, r2, ok.ID); got.Status != "mined" {
		t.Fatalf("under ceiling: %+v, want mined", got)
	}
}

func TestSubmit_inFlightPayloadUnderAnotherKeyReturnsExistingRow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	r := e.newRelayer(relayer.Options{})
	first, err := r.Submit(ctx, e.samePayload("a"))
	if err != nil || first.Status != "queued" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	for _, key := range []string{"b", ""} {
		dup, err := r.Submit(ctx, e.samePayload(key))
		if err != nil || dup.ID != first.ID {
			t.Fatalf("key %q while queued = %+v, %v; want row %s", key, dup, err, first.ID)
		}
	}
	// Concurrent duplicates under fresh keys collapse onto the same row too.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dup, err := r.Submit(ctx, e.samePayload(fmt.Sprintf("c%d", i)))
			if err != nil || dup.ID != first.ID {
				t.Errorf("concurrent %d = %+v, %v", i, dup, err)
			}
		}()
	}
	wg.Wait()
	var n int
	if err := e.st.Pool().QueryRow(ctx, `SELECT count(*) FROM relay_txs`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, %v; want 1", n, err)
	}

	run(t, r)
	if res := wait(t, r, first.ID); res.Status != "mined" {
		t.Fatalf("first = %+v, want mined", res)
	}
	if got, _ := e.eth.NonceAt(ctx, r.Address(), nil); got != 1 {
		t.Fatalf("on-chain nonce = %d, want 1 (one transaction)", got)
	}
	// Once the first is terminal, the same payload is a new submission.
	again, err := r.Submit(ctx, e.samePayload("d"))
	if err != nil || again.ID == first.ID {
		t.Fatalf("after mined = %+v, %v; want a new row", again, err)
	}
	if res := wait(t, r, again.ID); res.Status != "mined" {
		t.Fatalf("again = %+v, want mined", res)
	}
}

// fundedKey returns a new key with 100 ETH on the anvil chain.
func (e *env) fundedKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	fund := "0x" + new(big.Int).Mul(big.NewInt(100), big.NewInt(1e18)).Text(16)
	if err := e.eth.Client().Call(nil, "anvil_setBalance", crypto.PubkeyToAddress(k.PublicKey), fund); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRun_rotatedKeyStartsAtItsOwnNonce(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	a := e.newRelayer(relayer.Options{})
	stopA := run(t, a)
	for _, k := range []string{"a1", "a2"} {
		sub, err := a.Submit(ctx, e.request(k))
		if err != nil {
			t.Fatal(err)
		}
		if res := wait(t, a, sub.ID); res.Status != "mined" {
			t.Fatalf("%s = %+v", k, res)
		}
	}
	stopA()
	if n, _ := e.st.NextNonce(ctx); n != 2 {
		t.Fatalf("next_nonce after a = %d, want 2", n)
	}

	// New key, nothing outstanding: it must start at its own pending nonce (0)
	// and actually mine, not inherit the old account's 2.
	b := relayer.New(e.client, e.st, e.fundedKey(t), relayer.Options{PollInterval: 20 * time.Millisecond})
	if err := b.Bind(ctx); err != nil { // as `errand serve` does before accepting requests
		t.Fatal(err)
	}
	run(t, b)
	sub, err := b.Submit(ctx, e.request("b1"))
	if err != nil {
		t.Fatal(err)
	}
	if res := wait(t, b, sub.ID); res.Status != "mined" {
		t.Fatalf("b1 = %+v, want mined", res)
	}
	row, _ := e.st.GetRelayTx(ctx, sub.ID)
	if row.Nonce == nil || *row.Nonce != 0 {
		t.Fatalf("b1 nonce = %v, want 0", row.Nonce)
	}
	var stored []byte
	if err := e.st.Pool().QueryRow(ctx, `SELECT address FROM relayer_state`).Scan(&stored); err != nil ||
		common.BytesToAddress(stored) != b.Address() {
		t.Fatalf("relayer_state.address = %x, %v; want %s", stored, err, b.Address())
	}
}

func TestRun_keyChangeWithOutstandingRowsIsFatal(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	a := e.newRelayer(relayer.Options{})
	stopA := run(t, a)
	eventually(t, "relayer a bound", func() bool {
		var addr []byte
		_ = e.st.Pool().QueryRow(ctx, `SELECT address FROM relayer_state`).Scan(&addr)
		return addr != nil
	})
	stopA()
	if _, err := a.Submit(ctx, e.request("left-behind")); err != nil {
		t.Fatal(err)
	}
	b := relayer.New(e.client, e.st, e.fundedKey(t), relayer.Options{PollInterval: 20 * time.Millisecond})
	runCtx, cancel := context.WithTimeout(ctx, testWait)
	defer cancel()
	err := b.Run(runCtx)
	if !errors.Is(err, store.ErrRelayerKeyChanged) || !strings.Contains(err.Error(), "1 transactions are outstanding") {
		t.Fatalf("Run = %v; want a key-changed error naming the outstanding count", err)
	}
	if n, _ := e.st.NextNonce(ctx); n != 0 {
		t.Fatalf("next_nonce = %d, want unchanged 0", n)
	}
}

// TestRun_defaultGasCeilingCoversLargestOps checks that the default MaxGas
// (6,000,000) admits the two heaviest sponsored calls: createVault and a
// createTask with vaultops.MaxMerchants merchants relayed via executeOwnerOp.
func TestRun_defaultGasCeilingCoversLargestOps(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	r := e.newRelayer(relayer.Options{}) // MaxGas 0 = the default ceiling
	run(t, r)
	ownerKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	owner := crypto.PubkeyToAddress(ownerKey.PublicKey)
	factory := e.client.Dep.Factory
	fa, err := bindings.AgentVaultFactoryMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	cv, err := fa.Pack("createVault", owner)
	if err != nil {
		t.Fatal(err)
	}
	report := func(name string, to common.Address, data []byte) {
		t.Helper()
		est, err := e.eth.EstimateGas(ctx, ethereum.CallMsg{From: r.Address(), To: &to, Data: data})
		if err != nil {
			t.Fatalf("estimate %s: %v", name, err)
		}
		gas := uint64(float64(est) * 1.2)
		t.Logf("%s: estimate %d, x1.2 = %d (ceiling %d)", name, est, gas, relayer.DefaultMaxGas)
		if gas > relayer.DefaultMaxGas {
			t.Fatalf("%s needs %d gas, above the default ceiling %d", name, gas, relayer.DefaultMaxGas)
		}
	}
	report("createVault", factory, cv)
	sub, err := r.Submit(ctx, relayer.Request{Kind: "createVault", Vault: common.Address{1}, To: factory, Data: cv})
	if err != nil {
		t.Fatal(err)
	}
	if res := wait(t, r, sub.ID); res.Status != "mined" {
		t.Fatalf("createVault under the default ceiling = %+v, want mined", res)
	}
	vault, deployed, err := e.client.VaultOf(ctx, owner)
	if err != nil || !deployed {
		t.Fatalf("vault not deployed: %v", err)
	}

	head, err := e.eth.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	merchants := make([]common.Address, vaultops.MaxMerchants)
	for i := range merchants {
		merchants[i] = common.BigToAddress(big.NewInt(int64(1000 + i)))
	}
	task, err := vaultops.CreateTask(eip712.Intent{
		TaskID: common.HexToHash("0x7a5c"), SessionKey: common.HexToAddress("0x5e55"), Budget: big.NewInt(1_000_000),
		HotAllowance: big.NewInt(0), Expiry: head.Time + 3600, Merchants: merchants, MaxPerPurchase: big.NewInt(1000),
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce, deadline := big.NewInt(1), head.Time+600
	digest, err := eip712.OwnerOpDigest(eip712.VaultDomain(chaintest.ChainID, vault), task, nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := eip712.Sign(digest, ownerKey)
	if err != nil {
		t.Fatal(err)
	}
	va, err := bindings.AgentVaultMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	exec, err := va.Pack("executeOwnerOp", task, nonce, deadline, sig)
	if err != nil {
		t.Fatal(err)
	}
	report("executeOwnerOp(createTask, 64 merchants)", vault, exec)
	sub, err = r.Submit(ctx, relayer.Request{Kind: "ownerOp:createTask", Vault: vault, To: vault, Data: exec})
	if err != nil {
		t.Fatal(err)
	}
	if res := wait(t, r, sub.ID); res.Status != "mined" {
		t.Fatalf("createTask(64 merchants) under the default ceiling = %+v, want mined", res)
	}
}

// Bind runs twice at startup (serve, then Run): INFO only when the binding
// changes (first bind, key rotation), DEBUG for a repeat with the same key.
func TestBind_logsInfoOnlyWhenBindingChanges(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var buf strings.Builder
	var mu sync.Mutex
	log := slog.New(slog.NewTextHandler(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	}), &slog.HandlerOptions{Level: slog.LevelDebug}))
	r := e.newRelayer(relayer.Options{Logger: log})
	for range 2 {
		if err := r.Bind(ctx); err != nil {
			t.Fatal(err)
		}
	}
	b := relayer.New(e.client, e.st, e.fundedKey(t), relayer.Options{Logger: log})
	if err := b.Bind(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	var levels []string
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if strings.Contains(line, `msg="relayer state bound"`) {
			levels = append(levels, strings.Fields(line)[1])
		}
	}
	if want := []string{"level=INFO", "level=DEBUG", "level=INFO"}; fmt.Sprint(levels) != fmt.Sprint(want) {
		t.Fatalf("bind log levels = %v, want %v (first bind, repeat, rotation)", levels, want)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
