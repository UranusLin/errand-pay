package agent_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/bindings/testbind"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// End-to-end runner tests against a real vault on anvil with the real vaultops
// service and relayer; the model is scripted and the merchants are fakes that
// sign real carts. Skipped without anvil or Postgres.

const anvilOwnerHex = "59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d" // anvil dev key #1

type anvilEnv struct {
	t      *testing.T
	ctx    context.Context
	c      *chain.Client
	vault  common.Address
	vaultB *bindings.AgentVault
	svc    *agent.Service
	st     *agent.Store
	model  *agent.ScriptedModel
	id     uuid.UUID
	logs   *syncBuf
	a, x   *fakeMerchant
	key    []byte
}

func (e *anvilEnv) mine(tx *types.Transaction, err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatalf("tx: %v", err)
	}
	r, err := bind.WaitMined(e.ctx, e.c.Eth, tx.Hash())
	if err != nil || r.Status != types.ReceiptStatusSuccessful {
		e.t.Fatalf("tx %s failed: %v", tx.Hash(), err)
	}
}

func newAnvilEnv(t *testing.T, steps []step) *anvilEnv {
	t.Helper()
	rpc, deployer := chaintest.StartAnvil(t)
	core := storetest.New(t)
	dep := chaintest.DeployAll(t, rpc, deployer)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	c, err := chain.Dial(ctx, config.Config{RPCURL: rpc, ChainID: chaintest.ChainID, DeploymentsPath: chaintest.WriteDeployments(t, dep)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Eth.Close)
	e := &anvilEnv{t: t, ctx: ctx, c: c, st: agent.NewStore(core), logs: &syncBuf{}}
	owner, err := crypto.HexToECDSA(anvilOwnerHex)
	if err != nil {
		t.Fatal(err)
	}
	ownerAddr := crypto.PubkeyToAddress(owner.PublicKey)
	auth := func(k any) *bind.TransactOpts {
		a := chaintest.Auth(t, deployer)
		if k != nil {
			a = chaintest.Auth(t, owner)
		}
		a.Context = ctx
		return a
	}
	e.mine(c.Vaults.CreateVault(auth(nil), ownerAddr))
	if e.vault, _, err = c.VaultOf(ctx, ownerAddr); err != nil {
		t.Fatal(err)
	}
	if e.vaultB, err = c.Vault(e.vault); err != nil {
		t.Fatal(err)
	}
	tok, err := testbind.NewMockTUSD8(dep.Token, c.Eth)
	if err != nil {
		t.Fatal(err)
	}
	e.mine(tok.Mint(auth(nil), e.vault, big.NewInt(1000_000_000)))
	e.mine(e.vaultB.SetRules(auth(1), bindings.VaultTypesRules{DailyLimit: big.NewInt(100_000_000), AutoApproveThreshold: big.NewInt(50_000_000)}))
	e.a, e.x = newMerchant(t, "Aevum Air"), newMerchant(t, "Shady Air")
	e.a.items = []commerce.FlightItem{flight("off_a1", "105.00")}
	e.x.items = []commerce.FlightItem{flight("off_x1", "99.00")}
	bookedOrders(e.a)
	e.mine(e.vaultB.SetPayee(auth(1), e.a.addr, true)) // Shady Air is NOT a payee

	// The agent task, created on chain by the owner with the stored session key.
	kv := newKeyVault(t)
	canon, _ := runCons.CanonicalJSON()
	id, err := e.st.CreateDraft(ctx, ownerAddr, e.vault, "book TPE-NRT", canon)
	if err != nil {
		t.Fatal(err)
	}
	e.id = id
	sess, enc, err := kv.Generate(id)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := kv.Open(id, enc)
	e.key = crypto.FromECDSA(k)
	head, err := c.Eth.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	expiry := head.Time + 3600
	taskID := common.Hash{0xee, 0x01}
	intent := eip712.Intent{
		TaskID: taskID, SessionKey: sess, Budget: big.NewInt(3_000_000), HotAllowance: new(big.Int), Expiry: expiry,
		Merchants: []common.Address{e.a.addr, e.x.addr}, MaxPerPurchase: big.NewInt(2_000_000), ConstraintsHash: runCons.Hash(),
	}
	e.mine(e.vaultB.CreateTask(auth(1), bindings.VaultTypesIntent{
		TaskId: taskID, SessionKey: sess, Budget: intent.Budget,
		HotAllowance: intent.HotAllowance, Expiry: expiry, Merchants: intent.Merchants, MaxPerPurchase: intent.MaxPerPurchase, ConstraintsHash: intent.ConstraintsHash,
	}))
	ih, err := eip712.IntentStructHash(intent)
	if err != nil {
		t.Fatal(err)
	}
	if onchain, _ := e.vaultB.IntentHashOf(&bind.CallOpts{Context: ctx}, bindings.VaultTypesIntent{
		TaskId: taskID, SessionKey: sess, Budget: intent.Budget,
		HotAllowance: intent.HotAllowance, Expiry: expiry, Merchants: intent.Merchants, MaxPerPurchase: intent.MaxPerPurchase, ConstraintsHash: intent.ConstraintsHash,
	}); common.Hash(onchain) != ih {
		t.Fatal("intent hash differs from the vault's")
	}
	rec, _ := json.Marshal(agent.IntentRecord{
		Intent: agent.IntentFields{
			TaskID: taskID, SessionKey: sess, Budget: "3000000", HotAllowance: "0", Expiry: expiry,
			Merchants: intent.Merchants, MaxPerPurchase: "2000000", ConstraintsHash: runCons.Hash(),
		},
		Input: agent.ConfirmInput{Constraints: runCons, BudgetUSD: "300.00", MaxPerPurchaseUSD: "200.00", Merchants: intent.Merchants, ExpiryMinutes: 60, AllowBlockedDemo: true},
		Rate:  "0.01",
	})
	if err := e.st.MarkAwaitingSignature(ctx, id, agent.Awaiting{
		Constraints: canon, ChainTaskID: taskID, Intent: rec, IntentHash: ih,
		SessionAddress: sess, SessionKeyEnc: enc, ExpiresAt: time.Unix(int64(expiry), 0),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkRunning(ctx, id, taskID, sess); err != nil {
		t.Fatal(err)
	}

	// Real relayer + vaultops.
	relayKey, _ := crypto.GenerateKey()
	fund := "0x" + new(big.Int).Mul(big.NewInt(100), big.NewInt(1e18)).Text(16)
	if err := c.Eth.Client().Call(nil, "anvil_setBalance", crypto.PubkeyToAddress(relayKey.PublicKey), fund); err != nil {
		t.Fatal(err)
	}
	rl := relayer.New(c, core, relayKey, relayer.Options{PollInterval: 20 * time.Millisecond})
	if err := rl.Bind(ctx); err != nil {
		t.Fatal(err)
	}
	rctx, rcancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { _ = rl.Run(rctx); close(done) }()
	t.Cleanup(func() { rcancel(); <-done })

	vs := agent.NewChainVaultState(c)
	air := &fakeAir{byURL: map[string]*fakeMerchant{"http://aevum": e.a, "http://shady": e.x}, headFn: func() uint64 {
		h, _ := vs.HeadTime(ctx)
		return h
	}}
	e.model = agent.NewScriptedModel(steps...)
	svc, err := agent.NewService(agent.Deps{
		Tasks: e.st, Keys: kv, Model: e.model, Ops: &fakeOps{},
		Merchants: fakeDir{list: []agent.MerchantInfo{
			{Name: "Aevum Air", Address: e.a.addr, BaseURL: "http://aevum", Rate: "0.01"},
			{Name: "Shady Air", Address: e.x.addr, BaseURL: "http://shady", Rate: "0.01"},
		}},
		Chain: fakeChain{vault: e.vault, deployed: true}, Payees: fakePayees{},
		Log: slog.New(slog.NewTextHandler(e.logs, nil)),
		Runner: &agent.RunnerDeps{
			Store: e.st, Keys: kv, Air: air, Relay: vaultops.New(c, rl), Relayer: rl, Vault: vs,
			ChainID: chaintest.ChainID, Timing: agent.Timing{OrderPollEvery: 10 * time.Millisecond, ChainLag: 50 * time.Millisecond},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Shutdown(context.Background()) })
	e.svc = svc
	return e
}

func (e *anvilEnv) run() agent.Task {
	e.t.Helper()
	if err := e.svc.Start(e.ctx, e.id); err != nil {
		e.t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(e.ctx, time.Minute)
	defer cancel()
	if err := e.svc.WaitRun(wctx, e.id); err != nil {
		e.t.Fatal(err)
	}
	tk, err := e.st.TaskForRun(e.ctx, e.id)
	if err != nil {
		e.t.Fatal(err)
	}
	if tk.HasSessionKey {
		e.t.Fatal("session key not wiped")
	}
	return tk
}

func TestAnvil_runPaysThroughVaultAndBooks(t *testing.T) {
	e := newAnvilEnv(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), orderOf(), finish("booked")})
	tk := e.run()
	if tk.Status != agent.StatusSucceeded {
		t.Fatalf("status %s failure %q", tk.Status, tk.Failure)
	}
	var res agent.TaskResult
	if err := json.Unmarshal(tk.Result, &res); err != nil {
		t.Fatal(err)
	}
	o, err := e.c.Escrow.GetOrder(&bind.CallOpts{Context: e.ctx}, common.HexToHash(res.OrderKey))
	if err != nil || o.Status != 1 || o.Buyer != e.vault || o.Merchant != e.a.addr || o.Amount.Cmp(big.NewInt(1_050_000)) != 0 {
		t.Fatalf("escrow order = %+v (%v)", o, err)
	}
	task, err := e.vaultB.GetTask(&bind.CallOpts{Context: e.ctx}, common.Hash{0xee, 0x01})
	if err != nil || task.Spent.Cmp(big.NewInt(1_050_000)) != 0 {
		t.Fatalf("task spent = %v (%v)", task.Spent, err)
	}
	for _, s := range mustSteps(t, e.st, e.id) {
		scanForKey(t, "step", string(s.Payload), e.key)
	}
	scanForKey(t, "logs", e.logs.String(), e.key)
}

func TestAnvil_nonAllowlistedMerchantBlockedByVault(t *testing.T) {
	e := newAnvilEnv(t, []step{search("Shady Air"), quote("Shady Air", "off_x1"), pay("q_off_x1"), pay("q_off_x1"), finish("gave_up")})
	tk := e.run()
	if tk.Status != agent.StatusFailed {
		t.Fatalf("status %s", tk.Status)
	}
	var pr map[string]any
	if err := json.Unmarshal([]byte(lastResult(t, e.model, 3).Text), &pr); err != nil || pr["status"] != "rejected" || pr["errorName"] != "NotAllowedPayee" {
		t.Fatalf("pay result = %v (%v)", pr, err)
	}
	if b := lastResult(t, e.model, 4); !b.IsError || !strings.Contains(b.Text, "quote_blocked") {
		t.Fatalf("retry = %s", b.Text)
	}
	var blocked bool
	for _, s := range mustSteps(t, e.st, e.id) {
		if s.Kind == agent.StepPayment && strings.Contains(string(s.Payload), `"blocked": true`) && strings.Contains(string(s.Payload), "NotAllowedPayee") {
			blocked = true
		}
	}
	if !blocked {
		t.Fatal("no blocked payment step")
	}
	task, err := e.vaultB.GetTask(&bind.CallOpts{Context: e.ctx}, common.Hash{0xee, 0x01})
	if err != nil || task.Spent.Sign() != 0 {
		t.Fatalf("task spent = %v (%v)", task.Spent, err)
	}
}

func mustSteps(t *testing.T, st *agent.Store, id uuid.UUID) []agent.Step {
	t.Helper()
	steps, err := st.ListSteps(context.Background(), id, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return steps
}
