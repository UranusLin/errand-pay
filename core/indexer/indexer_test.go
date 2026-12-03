package indexer

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/bindings/testbind"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

// Anvil's public dev keys #1 and #2 (no real funds; see chaintest).
const (
	ownerKeyHex    = "59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d"
	merchantKeyHex = "5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a"
)

func usdc(n int64) *big.Int { return new(big.Int).Mul(big.NewInt(n), big.NewInt(1_000_000)) }

type env struct {
	t        *testing.T
	ctx      context.Context
	c        *chain.Client
	st       *store.Store
	idx      *Indexer
	deployer *ecdsa.PrivateKey
	ownerK   *ecdsa.PrivateKey
	merchK   *ecdsa.PrivateKey
	sessK    *ecdsa.PrivateKey
	owner    common.Address
	merchant common.Address
	vaultB   *bindings.AgentVault
	vault    common.Address
	nonce    int64
}

func newEnv(t *testing.T, opts Options) *env {
	t.Helper()
	rpc, key := chaintest.StartAnvil(t)
	st := storetest.New(t)
	dep := chaintest.DeployAll(t, rpc, key)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	c, err := chain.Dial(ctx, config.Config{RPCURL: rpc, ChainID: 44005, DeploymentsPath: chaintest.WriteDeployments(t, dep)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Eth.Close)

	must := func(k *ecdsa.PrivateKey, err error) *ecdsa.PrivateKey {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	e := &env{
		t: t, ctx: ctx, c: c, st: st, deployer: key,
		ownerK: must(crypto.HexToECDSA(ownerKeyHex)),
		merchK: must(crypto.HexToECDSA(merchantKeyHex)),
		sessK:  must(crypto.GenerateKey()),
	}
	e.owner = crypto.PubkeyToAddress(e.ownerK.PublicKey)
	e.merchant = crypto.PubkeyToAddress(e.merchK.PublicKey)
	e.idx = New(c, st, opts)
	return e
}

func (e *env) mine(tx *types.Transaction, err error) {
	e.t.Helper()
	if err != nil {
		if rev := chain.DecodeRevert(revertData(err)); rev.Name != "" {
			e.t.Fatalf("tx failed: %v (revert %s %v)", err, rev.Name, rev.Args)
		}
		e.t.Fatalf("tx failed: %v", err)
	}
	r, err := bind.WaitMined(e.ctx, e.c.Eth, tx)
	if err != nil {
		e.t.Fatal(err)
	}
	if r.Status != types.ReceiptStatusSuccessful {
		e.t.Fatalf("tx %s reverted on chain", tx.Hash())
	}
}

func revertData(err error) []byte {
	var de interface{ ErrorData() any }
	if errors.As(err, &de) {
		if s, ok := de.ErrorData().(string); ok {
			return common.FromHex(s)
		}
	}
	return nil
}

func (e *env) auth(k *ecdsa.PrivateKey) *bind.TransactOpts {
	a := chaintest.Auth(e.t, k)
	a.Context = e.ctx
	return a
}

func (e *env) createVault() {
	e.t.Helper()
	e.mine(e.c.Vaults.CreateVault(e.auth(e.deployer), e.owner))
	addr, deployed, err := e.c.VaultOf(e.ctx, e.owner)
	if err != nil || !deployed {
		e.t.Fatalf("vault not deployed: %v", err)
	}
	e.vault = addr
	e.vaultB, err = e.c.Vault(addr)
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) mint(n int64) {
	e.t.Helper()
	tok, err := testbind.NewMockTUSD8(e.c.Dep.Token, e.c.Eth)
	if err != nil {
		e.t.Fatal(err)
	}
	e.mine(tok.Mint(e.auth(e.deployer), e.vault, usdc(n)))
}

func (e *env) setRules(daily, threshold int64, paused bool) {
	e.t.Helper()
	e.mine(e.vaultB.SetRules(e.auth(e.ownerK), bindings.VaultTypesRules{
		DailyLimit: usdc(daily), AutoApproveThreshold: usdc(threshold), Paused: paused,
	}))
}

func (e *env) latestTime() uint64 {
	e.t.Helper()
	h, err := e.c.Eth.HeaderByNumber(e.ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return h.Time
}

func (e *env) createTask(taskID common.Hash, budget, hot, maxPer int64) (bindings.VaultTypesIntent, common.Hash) {
	e.t.Helper()
	intent := bindings.VaultTypesIntent{
		TaskId: taskID, SessionKey: crypto.PubkeyToAddress(e.sessK.PublicKey),
		Budget: usdc(budget), HotAllowance: usdc(hot), Expiry: e.latestTime() + 3600,
		Merchants: []common.Address{e.merchant}, MaxPerPurchase: usdc(maxPer),
	}
	e.mine(e.vaultB.CreateTask(e.auth(e.ownerK), intent))
	ih, err := e.vaultB.IntentHashOf(&bind.CallOpts{Context: e.ctx}, intent)
	if err != nil {
		e.t.Fatal(err)
	}
	return intent, ih
}

func (e *env) session(taskID, action common.Hash) bindings.AgentVaultSessionAuth {
	e.t.Helper()
	e.nonce++
	deadline := e.latestTime() + 3600
	d, err := eip712.SessionOpDigest(eip712.VaultDomain(chaintest.ChainID, e.vault), taskID, action, big.NewInt(e.nonce), deadline)
	if err != nil {
		e.t.Fatal(err)
	}
	sig, err := eip712.Sign(d, e.sessK)
	if err != nil {
		e.t.Fatal(err)
	}
	return bindings.AgentVaultSessionAuth{TaskId: taskID, Nonce: big.NewInt(e.nonce), Deadline: deadline, Signature: sig}
}

// payCart sends a merchant-signed cart through the vault and returns its orderId.
func (e *env) payCart(taskID, intentHash common.Hash, amount int64) common.Hash {
	e.t.Helper()
	orderID := common.BytesToHash(crypto.Keccak256([]byte(fmt.Sprintf("order-%d", e.nonce+1))))
	now := e.latestTime()
	cart := eip712.Cart{
		TaskID: taskID, IntentHash: intentHash, OrderID: orderID, Merchant: e.merchant,
		Amount: usdc(amount), ItemsHash: common.Hash{1}, FulfillBy: now + 3600, Expiry: now + 3600,
	}
	digest, err := eip712.CartDigest(eip712.VaultDomain(chaintest.ChainID, e.vault), cart)
	if err != nil {
		e.t.Fatal(err)
	}
	merchantSig, err := eip712.Sign(digest, e.merchK)
	if err != nil {
		e.t.Fatal(err)
	}
	a := e.session(taskID, eip712.ActionPayCart(digest))
	e.mine(e.vaultB.PayCart(e.auth(e.deployer), a, bindings.VaultTypesCart{
		TaskId: cart.TaskID, IntentHash: cart.IntentHash, OrderId: cart.OrderID, Merchant: cart.Merchant,
		Amount: cart.Amount, ItemsHash: cart.ItemsHash, FulfillBy: cart.FulfillBy, Expiry: cart.Expiry,
	}, merchantSig))
	return orderID
}

func (e *env) step() {
	e.t.Helper()
	if _, err := e.idx.Step(e.ctx); err != nil {
		e.t.Fatalf("step: %v", err)
	}
}

func (e *env) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.st.Pool().QueryRow(e.ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) eventNames() []string {
	e.t.Helper()
	evs, err := e.st.ListEvents(e.ctx, e.vault, store.EventPos{}, 1000)
	if err != nil {
		e.t.Fatal(err)
	}
	names := make([]string, len(evs))
	for i, ev := range evs {
		names[i] = ev.Name
	}
	return names
}

func eq[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
}

func eqBig(t *testing.T, what string, got *big.Int, want *big.Int) {
	t.Helper()
	if got == nil || got.Cmp(want) != 0 {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
}

func TestIndexer_vaultLifecycle(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	e.createVault()
	e.mint(10_000)
	e.setRules(1000, 50, false)
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))
	taskID := common.Hash{0xaa, 0x01}
	_, ih := e.createTask(taskID, 500, 100, 200)
	orderID1 := e.payCart(taskID, ih, 80) // over the 50 threshold: approval 1
	orderID2 := e.payCart(taskID, ih, 90) // approval 2
	e.step()

	// Mid-run checkpoint: both approvals pending, spent reserved.
	v, err := e.st.VaultByOwner(e.ctx, e.owner)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "vault address", v.Address, e.vault)
	eqBig(t, "daily limit", v.DailyLimit, usdc(1000))
	eqBig(t, "threshold", v.AutoApproveThreshold, usdc(50))
	eq(t, "paused", v.Paused, false)
	tasks, err := e.st.ListTasks(e.ctx, e.vault)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks %v err %v", tasks, err)
	}
	eqBig(t, "spent mid", tasks[0].Spent, usdc(170))
	apps, err := e.st.ListApprovals(e.ctx, e.vault)
	if err != nil || len(apps) != 2 {
		t.Fatalf("approvals %v err %v", apps, err)
	}
	eq(t, "approval 1 status", apps[0].Status, uint8(1))
	eq(t, "approval 2 status", apps[1].Status, uint8(1))

	// Resolve: reject 2, approve 1, fulfil, confirm.
	e.mine(e.vaultB.Reject(e.auth(e.ownerK), big.NewInt(2)))
	e.mine(e.vaultB.Approve(e.auth(e.ownerK), big.NewInt(1)))
	orderKey, err := e.c.Escrow.OrderKeyOf(&bind.CallOpts{Context: e.ctx}, e.vault, orderID1)
	if err != nil {
		t.Fatal(err)
	}
	proof := common.Hash{0xbe, 0xef}
	e.mine(e.c.Escrow.MarkFulfilled(e.auth(e.merchK), orderKey, proof))
	e.step()
	orders, err := e.st.ListOrders(e.ctx, e.vault)
	if err != nil || len(orders) != 1 {
		t.Fatalf("orders %v err %v", orders, err)
	}
	eq(t, "order status", orders[0].Status, "fulfilled")
	e.mine(e.vaultB.ConfirmOrder(e.auth(e.ownerK), orderKey))

	// Channel + close.
	e.mine(e.vaultB.OpenChannel(e.auth(e.deployer), e.session(taskID, mustAction(t, e, 20)), e.merchant, usdc(20), common.Hash{7}))
	e.mine(e.vaultB.CloseTask(e.auth(e.ownerK), taskID))
	e.step()

	apps, _ = e.st.ListApprovals(e.ctx, e.vault)
	eq(t, "approval 1 status", apps[0].Status, uint8(2))
	eq(t, "approval 2 status", apps[1].Status, uint8(3))
	eqBig(t, "approval amount", apps[0].Amount, usdc(80))
	eq(t, "approval order id", apps[1].OrderID, orderID2)
	// createdAt is the ApprovalRequested block time = the contract's createdAt.
	opts := &bind.CallOpts{Context: e.ctx}
	for _, a := range apps {
		ap, err := e.vaultB.GetApproval(opts, new(big.Int).SetUint64(a.ID))
		if err != nil {
			t.Fatal(err)
		}
		if a.CreatedAt == 0 || a.CreatedAt != ap.CreatedAt {
			t.Fatalf("approval %d createdAt = %d, chain %d", a.ID, a.CreatedAt, ap.CreatedAt)
		}
	}

	orders, _ = e.st.ListOrders(e.ctx, e.vault)
	eq(t, "order status", orders[0].Status, "released")
	eq(t, "order key", orders[0].OrderKey, common.Hash(orderKey))
	eq(t, "order merchant", orders[0].Merchant, e.merchant)
	eq(t, "order task", orders[0].TaskID, taskID)
	eqBig(t, "order amount", orders[0].Amount, usdc(80))
	if orders[0].ProofHash == nil || *orders[0].ProofHash != proof {
		t.Fatalf("proof hash = %v", orders[0].ProofHash)
	}
	eo, err := e.c.Escrow.GetOrder(opts, orderKey)
	if err != nil {
		t.Fatal(err)
	}
	if orders[0].FulfilledAt == 0 || orders[0].FulfilledAt != eo.FulfilledAt {
		t.Fatalf("order fulfilledAt = %d, chain %d", orders[0].FulfilledAt, eo.FulfilledAt)
	}

	tasks, _ = e.st.ListTasks(e.ctx, e.vault)
	eq(t, "task status", tasks[0].Status, "closed")
	eq(t, "task session key", tasks[0].SessionKey, crypto.PubkeyToAddress(e.sessK.PublicKey))
	eq(t, "task intent", tasks[0].IntentHash, ih)
	eqBig(t, "task budget", tasks[0].Budget, usdc(500))
	eqBig(t, "spent after reject+channel", tasks[0].Spent, usdc(100)) // 80 order + 20 channel

	chs, err := e.st.ListChannels(e.ctx, e.vault)
	if err != nil || len(chs) != 1 {
		t.Fatalf("channels %v err %v", chs, err)
	}
	eqBig(t, "channel deposit", chs[0].Deposit, usdc(20))
	eq(t, "channel payee", chs[0].Payee, e.merchant)
	eq(t, "channel payer", chs[0].Payer, e.vault)
	if chs[0].TaskID == nil || *chs[0].TaskID != taskID {
		t.Fatalf("channel task = %v", chs[0].TaskID)
	}
	if chs[0].CloseRequestedAt == nil || chs[0].Finalized {
		t.Fatalf("channel close state = %v finalized %v", chs[0].CloseRequestedAt, chs[0].Finalized)
	}

	payees, err := e.st.ListPayees(e.ctx, e.vault)
	if err != nil || len(payees) != 1 || !payees[0].Allowed || payees[0].Payee != e.merchant {
		t.Fatalf("payees %v err %v", payees, err)
	}

	want := []string{
		"RulesUpdated", "VaultCreated", // the vault constructor sets the default rules before the factory event
		"RulesUpdated", "PayeeSet", "TaskCreated",
		"ApprovalRequested", "ApprovalRequested",
		"ApprovalResolved", "ApprovalResolved", "OrderCreated", "CartPaid", "OrderFulfilled", // reject(2), then approve(1)
		"OrderReleased", "Opened", "ChannelOpened", "TaskClosed", "CloseRequested",
	}
	got := e.eventNames()
	if len(got) != len(want) {
		t.Fatalf("events = %v\nwant     %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event[%d] = %s, want %s\nall: %v", i, got[i], want[i], got)
		}
	}

	evs, _ := e.st.ListEvents(e.ctx, e.vault, store.EventPos{}, 3)
	if len(evs) != 3 {
		t.Fatalf("page size = %d", len(evs))
	}
	rest, _ := e.st.ListEvents(e.ctx, e.vault, evs[2].Pos(), 100)
	if len(rest) != len(want)-3 || rest[0].Name != want[3] {
		t.Fatalf("pagination: got %d events starting %s", len(rest), rest[0].Name)
	}
	if evs[1].Name != "VaultCreated" || len(evs[1].Payload) == 0 {
		t.Fatalf("first event = %s payload %s", evs[0].Name, evs[0].Payload)
	}

	cur, ok, err := e.st.IndexCursor(e.ctx)
	if err != nil || !ok {
		t.Fatalf("cursor %v %v", ok, err)
	}
	head, _ := e.c.Eth.BlockNumber(e.ctx)
	eq(t, "cursor", uint64(cur), head)

	e.assertReplayStable()
}

func mustAction(t *testing.T, e *env, deposit int64) common.Hash {
	t.Helper()
	h, err := eip712.ActionOpenChannel(e.merchant, usdc(deposit), common.Hash{7})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestIndexer_idempotentReplay(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	e.createVault()
	e.setRules(1000, 50, true)
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))
	e.step()

	tables := []string{"events", "vaults", "payees", "tasks", "approvals", "orders", "channels"}
	before := map[string]int{}
	for _, tb := range tables {
		before[tb] = e.count(tb)
	}
	if before["events"] == 0 || before["vaults"] != 1 || before["payees"] != 1 {
		t.Fatalf("unexpected initial counts %v", before)
	}
	sub, unsub := e.idx.Subscribe()
	defer unsub()

	if _, err := e.st.Pool().Exec(e.ctx, `UPDATE cursor SET block = 0`); err != nil {
		t.Fatal(err)
	}
	adv, err := e.idx.Step(e.ctx)
	if err != nil || !adv {
		t.Fatalf("replay step adv=%v err=%v", adv, err)
	}
	for _, tb := range tables {
		eq(t, "rows in "+tb, e.count(tb), before[tb])
	}
	v, err := e.st.GetVault(e.ctx, e.vault)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "paused after replay", v.Paused, true)
	select {
	case ev, ok := <-sub:
		t.Fatalf("replay re-published %v %v", ev.Name, ok)
	default:
	}
}

func TestIndexer_discoversVaultInSameBatch(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	// Nothing is indexed yet: the vault and its first events share one batch.
	e.createVault()
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))
	e.setRules(500, 10, false)
	e.step()

	payees, err := e.st.ListPayees(e.ctx, e.vault)
	if err != nil || len(payees) != 1 {
		t.Fatalf("payees %v err %v", payees, err)
	}
	v, err := e.st.GetVault(e.ctx, e.vault)
	if err != nil {
		t.Fatal(err)
	}
	eqBig(t, "daily limit", v.DailyLimit, usdc(500))
	names := e.eventNames()
	if len(names) != 4 || names[1] != "VaultCreated" || names[2] != "PayeeSet" || names[3] != "RulesUpdated" {
		t.Fatalf("events = %v", names)
	}
}

func TestIndexer_pausedViaSetRules(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	e.createVault()
	e.setRules(1000, 50, true) // flips paused: RulesUpdated + Paused
	e.step()
	v, _ := e.st.GetVault(e.ctx, e.vault)
	eq(t, "paused after setRules", v.Paused, true)

	e.setRules(2000, 60, true) // no change: RulesUpdated only
	e.step()
	v, _ = e.st.GetVault(e.ctx, e.vault)
	eq(t, "paused still", v.Paused, true)
	eqBig(t, "daily limit", v.DailyLimit, usdc(2000))

	e.mine(e.vaultB.SetPaused(e.auth(e.ownerK), false)) // always emits Paused
	e.step()
	v, _ = e.st.GetVault(e.ctx, e.vault)
	eq(t, "paused after setPaused", v.Paused, false)

	paused := 0
	for _, n := range e.eventNames() {
		if n == "Paused" {
			paused++
		}
	}
	eq(t, "Paused events", paused, 2)
}

func TestIndexer_batchHalvesOnLogsError(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0, BatchSize: 64})
	e.createVault()
	e.setRules(1000, 50, false)
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))

	var failures atomic.Int32
	orig := e.idx.filterLogs
	e.idx.filterLogs = func(ctx context.Context, q ethereum.FilterQuery) ([]types.Log, error) {
		if q.ToBlock.Uint64()-q.FromBlock.Uint64() >= 2 { // reject ranges wider than 4 blocks
			failures.Add(1)
			return nil, errors.New("query returned more than 10000 results")
		}
		return orig(ctx, q)
	}
	e.step()
	if failures.Load() == 0 {
		t.Fatal("expected the wide range to be rejected at least once")
	}
	if got := len(e.eventNames()); got != 4 {
		t.Fatalf("indexed %d vault events, want 4", got)
	}
	if got := e.idx.batchSize(); got >= 64 {
		t.Fatalf("batch size %d jumped back to the configured 64 instead of growing gradually", got)
	}
}

func TestIndexer_defaultBatchIsAevumGetLogsLimit(t *testing.T) {
	eq(t, "default batch", New(nil, nil, Options{}).batchSize(), uint64(1000))
}

func TestIndexer_batchGrowsBackGradually(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0, BatchSize: 8})
	if err := e.c.Eth.Client().Call(nil, "anvil_mine", "0x28"); err != nil { // 40 empty blocks
		t.Fatal(err)
	}
	var (
		mu     sync.Mutex
		ranges [][2]uint64
		calls  int
	)
	orig := e.idx.filterLogs
	e.idx.filterLogs = func(ctx context.Context, q ethereum.FilterQuery) ([]types.Log, error) {
		mu.Lock()
		r := [2]uint64{q.FromBlock.Uint64(), q.ToBlock.Uint64()}
		if n := len(ranges); n == 0 || ranges[n-1] != r { // a VaultCreated re-query repeats the range
			ranges = append(ranges, r)
		}
		calls++
		fail := calls <= 2
		mu.Unlock()
		if fail {
			return nil, errors.New("block range is too large")
		}
		return orig(ctx, q)
	}
	e.step()
	var widths []uint64
	for _, r := range ranges {
		widths = append(widths, r[1]-r[0]+1)
	}
	if len(widths) < 5 || fmt.Sprint(widths[:5]) != fmt.Sprint([]uint64{8, 4, 2, 4, 8}) {
		t.Fatalf("batch widths = %v, want 8 4 2 (two halvings) then 4 8 (doubling back)", widths)
	}
}

func TestIndexer_contextCancelDoesNotHalve(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0, BatchSize: 64})
	if err := e.c.Eth.Client().Call(nil, "anvil_mine", "0x2"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(e.ctx)
	e.idx.filterLogs = func(ctx context.Context, _ ethereum.FilterQuery) ([]types.Log, error) {
		cancel()
		return nil, fmt.Errorf("post: %w", ctx.Err())
	}
	if _, err := e.idx.Step(ctx); err == nil {
		t.Fatal("Step after cancel returned nil error")
	}
	eq(t, "size after cancelled getLogs", e.idx.batchSize(), uint64(64))
}

func TestIndexer_subscribeOrderAndOverflow(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0, SubscriberBuffer: 2})
	slow, unsubSlow := e.idx.Subscribe()
	defer unsubSlow()

	e.createVault()
	e.setRules(1000, 50, false)
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))
	e.step() // 4 vault events > buffer of 2

	var got []string
	for ev := range slow { // closed on overflow after delivering the buffered events
		got = append(got, ev.Name)
	}
	if len(got) != 2 {
		t.Fatalf("slow subscriber got %v, want exactly its 2 buffered events before close", got)
	}

	big, unsub := (&Indexer{}).Subscribe()
	unsub()
	if _, ok := <-big; ok {
		t.Fatal("channel should be closed after unsubscribe")
	}
}

func TestIndexer_runFollowsHeadAndStopsOnCancel(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0, BatchSize: 2, PollInterval: 20 * time.Millisecond})
	sub, unsub := e.idx.Subscribe()
	defer unsub()
	ctx, cancel := context.WithCancel(e.ctx)
	done := make(chan error, 1)
	go func() { done <- e.idx.Run(ctx) }()

	e.createVault()
	e.setRules(1000, 50, false)
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))

	var last string
	deadline := time.After(20 * time.Second)
	for last != "PayeeSet" {
		select {
		case ev, ok := <-sub:
			if !ok {
				t.Fatal("subscription closed")
			}
			last = ev.Name
		case <-deadline:
			t.Fatalf("timed out; last event %q", last)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v on cancel", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if got := e.count("events"); got != 4 {
		t.Fatalf("events = %d, want 4", got)
	}
}

// snapshot renders every projection table of the env's vault plus table sizes,
// so two snapshots can be compared byte for byte.
func (e *env) snapshot() string {
	e.t.Helper()
	v, err := e.st.GetVault(e.ctx, e.vault)
	if err != nil {
		e.t.Fatal(err)
	}
	parts := []any{v}
	for _, f := range []func() (any, error){
		func() (any, error) { return e.st.ListPayees(e.ctx, e.vault) },
		func() (any, error) { return e.st.ListTasks(e.ctx, e.vault) },
		func() (any, error) { return e.st.ListApprovals(e.ctx, e.vault) },
		func() (any, error) { return e.st.ListOrders(e.ctx, e.vault) },
		func() (any, error) { return e.st.ListChannels(e.ctx, e.vault) },
		func() (any, error) { return e.st.ListEvents(e.ctx, e.vault, store.EventPos{}, 10000) },
	} {
		r, err := f()
		if err != nil {
			e.t.Fatal(err)
		}
		parts = append(parts, r)
	}
	for _, tb := range []string{"events", "vaults", "payees", "tasks", "approvals", "orders", "channels"} {
		parts = append(parts, e.count(tb))
	}
	b, err := json.Marshal(parts)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(b)
}

// assertReplayStable re-indexes already stored events and requires every
// projection to stay exactly as it was and no event to be re-published.
// Re-applying an old event must never overwrite newer state, e.g. a task's spent
// refreshed at an earlier block, so the first replay deliberately stops a few
// blocks short of the head, in small batches; the second one replays everything.
func (e *env) assertReplayStable() {
	e.t.Helper()
	before := e.snapshot()
	sub, unsub := e.idx.Subscribe()
	defer unsub()
	e.idx.opts.BatchSize = 3
	for _, confirmations := range []uint64{3, 0} {
		e.idx.opts.Confirmations, e.idx.size = confirmations, 3
		if _, err := e.st.Pool().Exec(e.ctx, `UPDATE cursor SET block = 0`); err != nil {
			e.t.Fatal(err)
		}
		adv, err := e.idx.Step(e.ctx)
		if err != nil || !adv {
			e.t.Fatalf("replay (confirmations %d) adv=%v err=%v", confirmations, adv, err)
		}
		if after := e.snapshot(); after != before {
			e.t.Fatalf("replay (confirmations %d) changed state\nbefore: %s\nafter:  %s", confirmations, before, after)
		}
	}
	select {
	case ev, ok := <-sub:
		e.t.Fatalf("replay re-published %v (open=%v)", ev.Name, ok)
	default:
	}
}

func (e *env) token() *testbind.MockTUSD8 {
	e.t.Helper()
	tok, err := testbind.NewMockTUSD8(e.c.Dep.Token, e.c.Eth)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// nullVaultEvents lists events stored without a vault, as "address-kind:name".
func (e *env) nullVaultEvents() []string {
	e.t.Helper()
	rows, err := e.st.Pool().Query(e.ctx, `SELECT address, name FROM events WHERE vault IS NULL ORDER BY block, log_index`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a []byte
		var n string
		if err := rows.Scan(&a, &n); err != nil {
			e.t.Fatal(err)
		}
		switch common.BytesToAddress(a) {
		case e.c.Dep.Escrow:
			n = "escrow:" + n
		case e.c.Dep.PaymentChannel:
			n = "channel:" + n
		default:
			n = "other:" + n
		}
		out = append(out, n)
	}
	return out
}

func TestIndexer_otherHandlersAndForeignEvents(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	dep := e.c.Dep
	e.createVault()
	e.mint(10_000)
	e.setRules(1000, 50, false)
	e.mine(e.vaultB.SetPayee(e.auth(e.ownerK), e.merchant, true))
	task1, task2 := common.Hash{0xaa, 0x01}, common.Hash{0xaa, 0x02}
	_, ih := e.createTask(task1, 500, 100, 200)
	e.createTask(task2, 100, 0, 50)
	opts := &bind.CallOpts{Context: e.ctx}

	// Foreign order and channel: payer/buyer is the deployer, not one of our vaults.
	deployer := crypto.PubkeyToAddress(e.deployer.PublicKey)
	tok := e.token()
	e.mine(tok.Mint(e.auth(e.deployer), deployer, usdc(100)))
	e.mine(tok.Approve(e.auth(e.deployer), dep.Escrow, usdc(50)))
	e.mine(tok.Approve(e.auth(e.deployer), dep.PaymentChannel, usdc(50)))
	foreignOrder := common.Hash{0xf0}
	e.mine(e.c.Escrow.CreateOrder(e.auth(e.deployer), foreignOrder, e.merchant, usdc(10), e.latestTime()+3600))
	foreignKey, err := e.c.Escrow.OrderKeyOf(opts, deployer, foreignOrder)
	if err != nil {
		t.Fatal(err)
	}
	e.mine(e.c.Escrow.MarkFulfilled(e.auth(e.merchK), foreignKey, common.Hash{0xf1}))
	e.mine(e.c.Channel.Open(e.auth(e.deployer), e.merchant, dep.Token, usdc(10), common.Hash{0xf2}, common.Address{}))

	// Disputed, then refunded order of our vault.
	orderA := e.payCart(task1, ih, 30) // under the threshold: funded at once
	keyA, err := e.c.Escrow.OrderKeyOf(opts, e.vault, orderA)
	if err != nil {
		t.Fatal(err)
	}
	e.mine(e.c.Escrow.MarkFulfilled(e.auth(e.merchK), keyA, common.Hash{0xa1}))
	e.mine(e.vaultB.DisputeOrder(e.auth(e.ownerK), keyA))
	e.step()
	orders, err := e.st.ListOrders(e.ctx, e.vault)
	if err != nil || len(orders) != 1 {
		t.Fatalf("orders %v err %v (foreign orders must not be projected)", orders, err)
	}
	eq(t, "order status", orders[0].Status, "disputed")
	e.mine(e.c.Escrow.Resolve(e.auth(e.deployer), keyA, true)) // arbiter refunds the buyer
	e.step()
	orders, _ = e.st.ListOrders(e.ctx, e.vault)
	eq(t, "order status", orders[0].Status, "refunded")

	// HotFunded, Withdrawn, TaskRevoked.
	e.mine(e.vaultB.FundHot(e.auth(e.deployer), e.session(task1, mustHash(t)(eip712.ActionFundHot(usdc(10)))), usdc(10)))
	e.mine(e.vaultB.Withdraw(e.auth(e.ownerK), e.owner, usdc(5)))
	e.mine(e.vaultB.RevokeTask(e.auth(e.ownerK), task2))

	// Channel: open, top up, settle, close with a final voucher.
	e.mine(e.vaultB.OpenChannel(e.auth(e.deployer), e.session(task1, mustAction(t, e, 40)), e.merchant, usdc(40), common.Hash{7}))
	chans, err := e.vaultB.TaskChannels(opts, task1)
	if err != nil || len(chans) != 1 {
		t.Fatalf("task channels %v err %v", chans, err)
	}
	chID := common.Hash(chans[0])
	e.mine(e.vaultB.TopUpChannel(e.auth(e.deployer), e.session(task1, mustHash(t)(eip712.ActionTopUpChannel(chID, usdc(10)))), chID, usdc(10)))
	voucher := func(cum int64) []byte {
		d, err := eip712.VoucherDigest(eip712.ChannelDomain(chaintest.ChainID, dep.PaymentChannel), chID, usdc(cum))
		if err != nil {
			t.Fatal(err)
		}
		sig, err := eip712.Sign(d, e.sessK)
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}
	e.mine(e.c.Channel.Settle(e.auth(e.merchK), chID, usdc(15), voucher(15)))
	e.step()
	chs, _ := e.st.ListChannels(e.ctx, e.vault)
	if len(chs) != 1 {
		t.Fatalf("channels %v", chs)
	}
	eqBig(t, "deposit after top-up", chs[0].Deposit, usdc(50))
	eqBig(t, "settled", chs[0].Settled, usdc(15))
	eq(t, "finalized", chs[0].Finalized, false)
	e.mine(e.c.Channel.Close(e.auth(e.merchK), chID, usdc(20), voucher(20)))

	// Unknown topic from our escrow and a log from an unrelated address go through the indexer.
	otherAddr := common.Address{0x0b, 0xad}
	orig := e.idx.filterLogs
	e.idx.filterLogs = func(ctx context.Context, q ethereum.FilterQuery) ([]types.Log, error) {
		logs, err := orig(ctx, q)
		for _, a := range q.Addresses {
			if a == dep.Escrow {
				bn := q.ToBlock.Uint64()
				logs = append(logs,
					types.Log{Address: dep.Escrow, Topics: []common.Hash{{0xde, 0xad}}, Data: []byte{9}, BlockNumber: bn, TxHash: common.Hash{0x01}, Index: 9000},
					types.Log{Address: otherAddr, Topics: []common.Hash{{0xbe, 0xef}}, BlockNumber: bn, TxHash: common.Hash{0x02}, Index: 9001})
			}
		}
		return logs, err
	}
	e.step()
	e.idx.filterLogs = orig

	chs, _ = e.st.ListChannels(e.ctx, e.vault)
	eqBig(t, "settled", chs[0].Settled, usdc(20))
	eqBig(t, "deposit", chs[0].Deposit, usdc(50))
	eq(t, "finalized", chs[0].Finalized, true)
	if chs[0].CloseRequestedAt != nil {
		t.Fatalf("close_requested_at = %d, want NULL", *chs[0].CloseRequestedAt)
	}

	tasks, _ := e.st.ListTasks(e.ctx, e.vault)
	if len(tasks) != 2 {
		t.Fatalf("tasks %v", tasks)
	}
	eq(t, "task1 status", tasks[0].Status, "open")
	eqBig(t, "task1 spent (order 30 + hot 10 + channel 40 + top-up 10)", tasks[0].Spent, usdc(90))
	onchain, err := e.vaultB.GetTask(opts, task1)
	if err != nil {
		t.Fatal(err)
	}
	eqBig(t, "task1 spent vs chain", tasks[0].Spent, onchain.Spent)
	eq(t, "task2 status", tasks[1].Status, "revoked")

	names := e.eventNames()
	for _, want := range []string{"OrderDisputed", "OrderRefunded", "HotFunded", "Withdrawn", "TaskRevoked", "ToppedUp", "Settled", "Closed"} {
		found := false
		for _, n := range names {
			found = found || n == want
		}
		if !found {
			t.Fatalf("event %s missing from vault events %v", want, names)
		}
	}

	// Foreign events are stored without a vault; foreign rows are not projected.
	got := e.nullVaultEvents()
	want := []string{"escrow:OrderCreated", "escrow:OrderFulfilled", "channel:Opened", "escrow:unknown", "other:unknown"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("vault-less events = %v, want %v", got, want)
	}
	var foreignChannels, foreignOrders int
	if err := e.st.Pool().QueryRow(e.ctx, `SELECT count(*) FROM channels WHERE vault IS NULL AND payer = $1`, deployer.Bytes()).Scan(&foreignChannels); err != nil {
		t.Fatal(err)
	}
	eq(t, "foreign channel rows (vault NULL)", foreignChannels, 1)
	if err := e.st.Pool().QueryRow(e.ctx, `SELECT count(*) FROM orders WHERE buyer = $1`, deployer.Bytes()).Scan(&foreignOrders); err != nil {
		t.Fatal(err)
	}
	eq(t, "foreign order rows", foreignOrders, 0)

	e.assertReplayStable()
}

func mustHash(t *testing.T) func(common.Hash, error) common.Hash {
	return func(h common.Hash, err error) common.Hash {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
}

// A projection that asks for a field the decoded event lacks must not write
// zero values: the savepoint is rolled back and the caller stores the log as
// "unknown" instead (projector.apply).
func TestProjector_missingFieldRollsBack(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	e.createVault()
	e.step()

	tx, err := e.st.Pool().Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	p := newProjector(e.ctx, tx, e.idx, map[common.Address]bool{e.vault: true})
	lg := types.Log{Address: e.vault, TxHash: common.Hash{0x77}, Index: 1, BlockNumber: 1}
	d := decoded{name: "PayeeSet", args: map[string]any{}, payload: json.RawMessage(`{}`), missing: new([]string)}
	_, _, err = p.applyDecoded(kindVault, lg, d, time.Now())
	var mf *errMissingField
	if !errors.As(err, &mf) || len(mf.fields) != 2 {
		t.Fatalf("err = %v, want errMissingField for payee and allowed", err)
	}
	var n int
	if err := tx.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM events WHERE tx_hash = $1) + (SELECT count(*) FROM payees)`, lg.TxHash.Bytes()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	eq(t, "rows left by the rolled back event", n, 0)

	// apply() demotes it to "unknown" and keeps going.
	ev, isNew, err := p.applyDecoded(kindVault, lg, unknownLog(lg, mf.Error()), time.Now())
	if err != nil || !isNew || ev.Name != unknownEvent {
		t.Fatalf("unknown fallback ev=%v new=%v err=%v", ev.Name, isNew, err)
	}
}

func TestProjector_unqueriedAddressIsNotAVault(t *testing.T) {
	e := newEnv(t, Options{Confirmations: 0})
	tx, err := e.st.Pool().Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	p := newProjector(e.ctx, tx, e.idx, map[common.Address]bool{})
	if _, ok := p.kindOf(common.Address{0x42}); ok {
		t.Fatal("an address the batch did not query was classified")
	}
	if k, ok := p.kindOf(e.c.Dep.Escrow); !ok || k != kindEscrow {
		t.Fatalf("escrow kind = %v %v", k, ok)
	}
}
