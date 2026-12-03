//go:build e2e

package e2e_test

// The main-demo stack: everything `errand serve` and two `aevumair serve`
// processes run in production, built in process against an anvil fork of
// QDay Aevum with the real tUSD8. Only the model (scripted, see
// maindemo_model_test.go) and Duffel (the merchant's own fake catalogue,
// AIR_FAKE_DUFFEL=1) are not real.
//
// Clocks (each assertion names the one it depends on):
//   - chain time: anvil block timestamps. Contracts (expiry, dispute window,
//     approval TTL) and the merchant's quote/fulfil/release decisions use it.
//     Moved only by stack.warp (evm_increaseTime + evm_mine).
//   - merchant clock: aevumair Deps.Now = wall clock + the total warp. The
//     release worker reschedules an order whose window is still open on this
//     clock, so it must jump with the chain or a warped release would wait
//     for wall time to catch up.
//   - wall clock: the agent Service (task expiry, run caps, active time), the
//     API (cookies, SIWE) and vaultops (owner/session op deadlines, max +1 h)
//     keep time.Now, exactly as in serve. The escrow is deployed with a short
//     dispute window so the total warp stays a few minutes and never breaks
//     those wall-clock bounds.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/indexer"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/core/vaultops"
	"github.com/UranusLin/errand-pay/merchants/aevumair"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

const (
	// demoDisputeWindow is the escrow dispute window of the demo deployment in
	// seconds (production: chaintest.DisputeWindow / the deploy script's value).
	demoDisputeWindow = 30
	// demoKeySecret is ERRAND_AGENT_KEY_SECRET for the test (base64 of 32 bytes; test only).
	demoKeySecret = "ZTJlLW1haW4tZGVtby1rZXktc2VjcmV0LTMyYnl0ZXM="
	airName       = "Aevum Air"
	shadyName     = "ShadyFly"
)

// logBuf captures one component's log output (Debug level) for the leak scan
// and for dumping on failure.
type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// offsetClock is wall time plus the total chain warp.
type offsetClock struct{ off atomic.Int64 }

func (c *offsetClock) Now() time.Time { return time.Now().Add(time.Duration(c.off.Load())) }

// merchantProc is one `aevumair serve` process.
type merchantProc struct {
	name string
	key  *ecdsa.PrivateKey
	addr common.Address
	svc  *aevumair.Service
	fake *duffel.Fake
	url  string
}

// agentOpts are the knobs of the agent process that serve reads from config
// (run/draft caps) or leaves at the package defaults (Timing).
type agentOpts struct {
	limits agent.Limits
	timing agent.Timing
	drafts agent.DraftLimits
}

// agentProc is the agent half of one `errand serve` process: the Service, its
// Watch loop and the API handler built around it.
type agentProc struct {
	svc    *agent.Service
	cancel context.CancelFunc
	done   chan struct{}
}

// demoStack is the shared fixture of TestMainDemo.
type demoStack struct {
	t      *testing.T
	ctx    context.Context
	dsn    string
	st     *store.Store
	cfg    config.Config
	rpcURL string
	raw    rawRPC
	eth    *ethclient.Client
	c      *chain.Client
	dep    chain.Deployments
	rl     *relayer.Relayer
	ix     *indexer.Indexer
	vs     agent.VaultState
	kv     *agent.KeyVault
	model  *routerModel
	clock  *offsetClock
	warped time.Duration

	air, shady *merchantProc

	front   *httptest.Server
	handler atomic.Pointer[http.Handler]
	base    string

	agentMu sync.Mutex
	agent   *agentProc

	logs map[string]*logBuf

	fundSlot int // tUSD8 balanceOf mapping slot (-1: use impersonation)
	date     string

	secMu   sync.Mutex
	secrets map[uuid.UUID][]byte // session key bytes captured at confirm, for the leak scan
	seen    []string             // agent API bodies and SSE frames the test received

	happy *happyResult // memoised scenario (a) result for (j)
}

func (s *demoStack) logger(name string) *slog.Logger {
	lb := s.logs[name]
	if lb == nil {
		lb = &logBuf{}
		s.logs[name] = lb
	}
	return slog.New(slog.NewTextHandler(lb, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// defaultAgentOpts mirrors serve: RunsPerDay from config (default 200), draft
// caps from config (defaults 30 / 500), Timing at the package defaults except
// the waits shortened for the suite's runtime (listed as a divergence).
func defaultAgentOpts() agentOpts {
	return agentOpts{
		limits: agent.Limits{RunsPerDay: 200},
		drafts: agent.DraftLimits{PerOwnerDay: 30, GlobalDay: 500},
		timing: agent.Timing{OrderPollEvery: 500 * time.Millisecond, ParkPoll: time.Second, ResyncEvery: 3 * time.Second, ChainLag: 200 * time.Millisecond},
	}
}

func newDemoStack(t *testing.T) *demoStack {
	head := probeRPC(t)
	dsn := storetest.SchemaDSN(t) // skips when Postgres is unreachable
	t0 := time.Now()
	ctx, cancelAll := context.WithCancel(context.Background())
	s := &demoStack{
		t: t, ctx: ctx, dsn: dsn, logs: map[string]*logBuf{}, clock: &offsetClock{}, fundSlot: -2,
		secrets: map[uuid.UUID][]byte{},
		date:    time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02"),
	}
	s.model = newRouterModel()

	var err error
	if s.st, err = store.Open(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.st.Close)
	if err := store.Migrate(ctx, s.st.Pool()); err != nil {
		t.Fatal(err)
	}

	s.rpcURL = chaintest.StartAnvilFork(t, forkRPC, head)
	s.raw = dialRPC(t, s.rpcURL)
	if s.eth, err = ethclient.Dial(s.rpcURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.eth.Close)

	// Contracts against the REAL tUSD8 (as in TestE2E), escrow with a short window.
	deployer := chaintest.AnvilKey()
	token := common.HexToAddress(tUSD8)
	startBlock, err := s.eth.BlockNumber(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth := chaintest.Auth(t, deployer)
	auth.Context = ctx
	wait := func(what string, tx interface{ Hash() common.Hash }, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("deploy %s: %v", what, err)
		}
		eventually(t, 60*time.Second, what+" mined", func() bool {
			rc, err := s.eth.TransactionReceipt(ctx, tx.Hash())
			return err == nil && rc.Status == 1
		})
	}
	chAddr, tx, _, err := bindings.DeployPaymentChannel(auth, s.eth)
	wait("PaymentChannel", tx, err)
	escAddr, tx, _, err := bindings.DeployEscrow(auth, s.eth, token, demoDisputeWindow, addrOf(deployer))
	wait("Escrow", tx, err)
	facAddr, tx, _, err := bindings.DeployAgentVaultFactory(auth, s.eth, token, chAddr, escAddr, bindings.AgentVaultFactoryRules{
		DailyLimit: big.NewInt(1_000_000_000), AutoApproveThreshold: big.NewInt(100_000_000),
	})
	wait("AgentVaultFactory", tx, err)
	s.dep = chain.Deployments{
		ChainID: chaintest.ChainID, Token: token, PaymentChannel: chAddr, Escrow: escAddr, Factory: facAddr,
		StartBlock: startBlock, DisputeWindow: demoDisputeWindow, Arbiter: addrOf(deployer), Deployer: addrOf(deployer),
	}
	depPath := chaintest.WriteDeployments(t, s.dep)
	s.cfg = config.Config{
		RPCURL: s.rpcURL, ChainID: chaintest.ChainID, DeploymentsPath: depPath, DatabaseURL: dsn,
		SessionSecret: "e2e-main-demo-session-secret-0123456789abcdef", Confirmations: 0,
		AgentEnabled: true, AgentKeySecret: demoKeySecret, AgentModel: "scripted", AgentMaxRunsPerDay: 200,
		AgentDraftsPerOwnerDay: 30, AgentDraftsGlobalDay: 500,
	}
	if s.c, err = chain.Dial(ctx, s.cfg); err != nil {
		t.Fatalf("chain.Dial against real tUSD8: %v", err)
	}
	t.Cleanup(s.c.Eth.Close)
	s.vs = agent.NewChainVaultState(s.c)
	if s.kv, err = agent.NewKeyVault(demoKeySecret); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	goRun := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(ctx); err != nil && ctx.Err() == nil {
				t.Errorf("%s: %v", name, err)
			}
		}()
	}

	// Two merchants (same binary, same database as errand, as in the demo).
	s.air = s.startMerchant(airName, "0", goRun)
	s.shady = s.startMerchant(shadyName, "0.15", goRun)

	// errand serve: relayer + indexer (+ the agent and API, started below).
	elog := s.logger("errand")
	s.rl = relayer.New(s.c, s.st, deployer, relayer.Options{PollInterval: 100 * time.Millisecond, ReceiptTimeout: 30 * time.Second, Logger: elog})
	s.ix = indexer.New(s.c, s.st, indexer.Options{Confirmations: 0, PollInterval: 100 * time.Millisecond, Logger: elog})
	if err := s.rl.Bind(ctx); err != nil {
		t.Fatal(err)
	}
	goRun("relayer", s.rl.Run)
	goRun("indexer", s.ix.Run)

	// One stable listener; the handler is swapped when the "process" restarts.
	s.front = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := s.handler.Load()
		if h == nil {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		(*h).ServeHTTP(w, r)
	}))
	s.base = "http://" + s.front.Listener.Addr().String()
	s.cfg.PublicOrigin = s.base
	s.cfg.AirURLs = []string{s.air.url, s.shady.url}
	s.front.Start()
	s.startAgent(t, defaultAgentOpts())

	t.Cleanup(func() {
		s.stopAgent()
		s.front.CloseClientConnections()
		s.front.Close()
		cancelAll()
		wg.Wait()
		if t.Failed() {
			for name, lb := range s.logs {
				out := lb.String()
				if len(out) > 20000 {
					out = "...\n" + out[len(out)-20000:]
				}
				t.Logf("---- %s log (tail) ----\n%s", name, out)
			}
		}
	})
	t.Logf("main-demo stack ready in %s (fork block %d, escrow window %ds, flight date %s)", time.Since(t0).Round(time.Millisecond), head, demoDisputeWindow, s.date)
	return s
}

// startMerchant mirrors cmd/aevumair serve with AIR_* from a map instead of
// the environment.
func (s *demoStack) startMerchant(name, markdown string, goRun func(string, func(context.Context) error)) *merchantProc {
	t := s.t
	key := newKey(t)
	var ok any
	s.raw.call(t, &ok, "anvil_setBalance", addrOf(key), "0x56bc75e2d63100000") // 100 native for merchant txs
	env := map[string]string{
		"AIR_NAME": name, "AIR_MERCHANT_PK": hex.EncodeToString(crypto.FromECDSA(key)), "AIR_DATABASE_URL": s.dsn,
		"AIR_RPC_URL": s.rpcURL, "AIR_DEPLOYMENTS": s.cfg.DeploymentsPath, "ERRAND_CHAIN_ID": fmt.Sprint(chaintest.ChainID),
		"AIR_FAKE_DUFFEL": "1", "AIR_PRICE_MARKDOWN": markdown, "DEMO_USD_RATE": "0.01",
		// Divergences from the live defaults (README): automine has no empty
		// blocks, so 2 confirmations would never arrive; faster polling for runtime.
		"AIR_CONFIRMATIONS": "0", "AIR_POLL_INTERVAL": "200ms", "AIR_TX_TIMEOUT": "30s",
	}
	cfg, err := aevumair.LoadConfigFrom(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err != nil {
		t.Fatalf("%s config: %v", name, err)
	}
	log := cfg.RedactLogger(s.logger(name)).With("merchant", cfg.Name)
	lock, err := store.AcquireInstanceLock(s.ctx, cfg.DatabaseURL, aevumair.InstanceLockKey(cfg.Merchant))
	if err != nil {
		t.Fatalf("%s lock: %v", name, err)
	}
	t.Cleanup(lock.Release)
	c, err := chain.Dial(s.ctx, config.Config{RPCURL: cfg.RPCURL, ChainID: cfg.ChainID, DeploymentsPath: cfg.DeploymentsPath})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Eth.Close)
	if err := aevumair.Migrate(s.ctx, s.st.Pool()); err != nil {
		t.Fatal(err)
	}
	fake := aevumair.NewFakeCatalogue(time.Now())
	ch := aevumair.NewEVMChain(c, cfg.MerchantKey, aevumair.EVMOptions{TxTimeout: cfg.TxTimeout, ReceiptPoll: 100 * time.Millisecond, Logger: log})
	svc, err := aevumair.New(aevumair.Deps{Config: cfg, DB: s.st.Pool(), Duffel: fake, Chain: ch, Now: s.clock.Now, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	t.Cleanup(srv.Close)
	goRun(name+" fulfil", svc.RunFulfil)
	goRun(name+" release", svc.RunRelease)
	goRun(name+" sweep", svc.RunSweep)
	return &merchantProc{name: name, key: key, addr: cfg.Merchant, svc: svc, fake: fake, url: srv.URL}
}

// demoAdapter is cmd/errand's agentAdapter (unexported in package main),
// copied verbatim: it joins the Service, the Store and the directory into api.Agent.
type demoAdapter struct {
	*agent.Service
	store *agent.Store
	dir   agent.MerchantDirectory
}

func (a demoAdapter) TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (agent.Task, error) {
	return a.store.TaskByID(ctx, owner, id)
}

func (a demoAdapter) TasksByOwner(ctx context.Context, owner common.Address, limit int) ([]agent.Task, error) {
	return a.store.TasksByOwner(ctx, owner, limit)
}

func (a demoAdapter) ListSteps(ctx context.Context, id uuid.UUID, after, limit int) ([]agent.Step, error) {
	return a.store.ListSteps(ctx, id, after, limit)
}

func (a demoAdapter) Merchants(ctx context.Context) ([]agent.MerchantInfo, []string) {
	return a.dir.List(ctx)
}

func (a demoAdapter) DemoRate() string { return agent.DefaultRate }

// startAgent builds the agent and the API the way cmd/errand buildAgent and
// serve do, then runs Resume and Watch. The previous agent must be stopped.
func (s *demoStack) startAgent(t *testing.T, o agentOpts) {
	t.Helper()
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	if s.agent != nil {
		t.Fatal("startAgent: an agent is already running")
	}
	log := s.logger("errand")
	kv, err := agent.NewKeyVault(s.cfg.AgentKeySecret)
	if err != nil {
		t.Fatal(err)
	}
	astore := agent.NewStore(s.st)
	ops := vaultops.New(s.c, s.rl)
	dir := agent.NewHTTPDirectory(s.cfg.AirURLs)
	svc, err := agent.NewService(agent.Deps{
		Tasks: astore, Keys: kv, Model: s.model, Merchants: dir, Ops: ops, Chain: s.c, Payees: s.st, Log: log,
		Runner: &agent.RunnerDeps{
			Store: astore, Keys: kv, Air: agent.NewHTTPAirClient(nil), Relay: ops, Relayer: s.rl,
			Vault: agent.NewChainVaultState(s.c), Events: s.ix, ChainID: s.cfg.ChainID,
			Limits: o.limits, Timing: o.timing,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.SetDraftLimits(o.drafts)
	handler, err := api.New(api.Deps{
		Config: s.cfg, RelayerAddress: s.rl.Address(), Vaults: vaultops.New(s.c, s.rl), Store: s.st,
		Chain: api.ChainReader{C: s.c}, Events: s.ix, Logger: log,
		Agent: demoAdapter{Service: svc, store: astore, dir: dir},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(s.ctx)
	if err := svc.Resume(ctx); err != nil {
		log.Error("agent resume failed; Watch will retry", "err", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := svc.Watch(ctx); err != nil && !errors.Is(err, context.Canceled) {
			s.t.Errorf("agent watch: %v", err)
		}
	}()
	s.handler.Store(&handler)
	s.agent = &agentProc{svc: svc, cancel: cancel, done: done}
}

// stopAgent is serve's shutdown of the agent half: Watch stops, then
// Shutdown cancels every run without changing statuses.
func (s *demoStack) stopAgent() {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	a := s.agent
	if a == nil {
		return
	}
	s.handler.Store(nil)
	a.cancel()
	<-a.done
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := a.svc.Shutdown(ctx); err != nil {
		s.t.Errorf("agent shutdown: %v", err)
	}
	s.agent = nil
}

// restartAgent simulates a process restart of errand serve's agent with opts.
func (s *demoStack) restartAgent(t *testing.T, o agentOpts) {
	t.Helper()
	s.stopAgent()
	s.startAgent(t, o)
}

// ---------------------------------------------------------------- chain helpers

func (s *demoStack) tokenBalance(t testing.TB, a common.Address) *big.Int {
	t.Helper()
	b, err := s.c.Token.BalanceOf(&bind.CallOpts{Context: s.ctx}, a)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fund gives a tUSD8 balance by writing the token's balance slot (found once
// by probing) or, failing that, by an impersonated transfer from the faucet.
func (s *demoStack) fund(t testing.TB, to common.Address, amount *big.Int) {
	t.Helper()
	token := s.dep.Token
	setStorage := func(slot, val common.Hash) {
		var ok bool
		s.raw.call(t, &ok, "anvil_setStorageAt", token, slot, val)
	}
	if s.fundSlot == -2 {
		s.fundSlot = -1
		probe := newKey(t)
		sentinel := common.BigToHash(big.NewInt(123_456_789))
		for slot := 0; slot <= 20; slot++ {
			key := mappingSlot(addrOf(probe), slot)
			setStorage(key, sentinel)
			if s.tokenBalance(t, addrOf(probe)).Cmp(sentinel.Big()) == 0 {
				setStorage(key, common.Hash{})
				s.fundSlot = slot
				break
			}
			setStorage(key, common.Hash{})
		}
	}
	before := s.tokenBalance(t, to)
	want := new(big.Int).Add(before, amount)
	if s.fundSlot >= 0 {
		setStorage(mappingSlot(to, s.fundSlot), common.BigToHash(want))
	} else {
		holder := common.HexToAddress(tokenFaucet)
		var ok any
		s.raw.call(t, &ok, "anvil_impersonateAccount", holder)
		s.raw.call(t, &ok, "anvil_setBalance", holder, "0x56bc75e2d63100000")
		data, err := erc20Transfer.Pack("transfer", to, amount)
		if err != nil {
			t.Fatal(err)
		}
		var txh common.Hash
		s.raw.call(t, &txh, "eth_sendTransaction", map[string]any{"from": holder, "to": token, "data": hexutil.Bytes(data)})
		eventually(t, 30*time.Second, "impersonated transfer mined", func() bool {
			rc, err := s.eth.TransactionReceipt(s.ctx, txh)
			return err == nil && rc.Status == 1
		})
	}
	if got := s.tokenBalance(t, to); got.Cmp(want) != 0 {
		t.Fatalf("funded balance %s, want %s", got, want)
	}
}

// warp moves chain time by d (evm_increaseTime + evm_mine) and the merchant
// clock by the same amount.
func (s *demoStack) warp(t testing.TB, d time.Duration) {
	t.Helper()
	var out any
	s.raw.call(t, &out, "evm_increaseTime", int64(d/time.Second))
	s.raw.call(t, &out, "evm_mine")
	s.clock.off.Add(int64(d))
	s.warped += d
}

// setAutomine switches anvil's automine; on true it also mines a block so
// pending transactions land.
func (s *demoStack) setAutomine(t testing.TB, on bool) {
	t.Helper()
	var out any
	s.raw.call(t, &out, "evm_setAutomine", on)
	if on {
		s.raw.call(t, &out, "evm_mine")
	}
}

// cartPaidCount counts CartPaid events of a vault task on chain.
func (s *demoStack) cartPaidCount(t testing.TB, vault common.Address, chainTask common.Hash) int {
	t.Helper()
	vb, err := s.c.Vault(vault)
	if err != nil {
		t.Fatal(err)
	}
	it, err := vb.FilterCartPaid(&bind.FilterOpts{Start: s.dep.StartBlock, Context: s.ctx}, [][32]byte{chainTask}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = it.Close() }()
	n := 0
	for it.Next() {
		n++
	}
	return n
}

// ordersCreated counts escrow OrderCreated events with buyer vault (and merchant, if set).
func (s *demoStack) ordersCreated(t testing.TB, vault common.Address, merchant *common.Address) int {
	t.Helper()
	var ms []common.Address
	if merchant != nil {
		ms = []common.Address{*merchant}
	}
	it, err := s.c.Escrow.FilterOrderCreated(&bind.FilterOpts{Start: s.dep.StartBlock, Context: s.ctx}, nil, []common.Address{vault}, ms)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = it.Close() }()
	n := 0
	for it.Next() {
		n++
	}
	return n
}

// payCartRelays counts relay rows of the vault's payCart session ops.
func (s *demoStack) payCartRelays(t testing.TB, vault common.Address) int {
	t.Helper()
	var n int
	if err := s.st.Pool().QueryRow(s.ctx, `SELECT count(*) FROM relay_txs WHERE kind = 'sessionOp:payCart' AND vault = $1`, vault.Bytes()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ---------------------------------------------------------------- leak scan

// keyForms is every encoding of a session key the scan looks for (same set
// as the agent's own redaction matcher and its test helper keyForms).
func keyForms(raw []byte) []string {
	h := hex.EncodeToString(raw)
	forms := []string{h} // compared lower-cased: covers upper case and 0x-prefixed too
	if tr := strings.TrimLeft(h, "0"); tr != h && len(tr) >= 16 {
		forms = append(forms, tr)
	}
	return forms
}

func keyFormsCaseSensitive(raw []byte) []string {
	out := []string{string(raw), new(big.Int).SetBytes(raw).String()}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		out = append(out, enc.EncodeToString(raw))
	}
	return out
}

// leakIn reports which form of raw text contains ("" when none).
func leakIn(text string, raw []byte) string {
	lc := strings.ToLower(text)
	for _, f := range keyForms(raw) {
		if strings.Contains(lc, f) {
			return "hex"
		}
	}
	for _, f := range keyFormsCaseSensitive(raw) {
		if strings.Contains(text, f) {
			return "raw/base64/decimal"
		}
	}
	return ""
}

func (s *demoStack) remember(texts ...string) {
	s.secMu.Lock()
	defer s.secMu.Unlock()
	s.seen = append(s.seen, texts...)
}

// scanLeaks is check (f): terminal tasks hold no session key and no stored
// text, API body, SSE frame or service log contains a captured session key.
func (s *demoStack) scanLeaks(t *testing.T) {
	t.Helper()
	ctx := s.ctx
	var bad int
	if err := s.st.Pool().QueryRow(ctx, `SELECT count(*) FROM agent_tasks
		WHERE status IN ('succeeded','failed','cancelled','expired') AND session_key_enc IS NOT NULL`).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	if bad != 0 {
		t.Errorf("(f) %d terminal task(s) still hold session_key_enc", bad)
	}
	var corpus []struct{ where, text string }
	add := func(where, text string) { corpus = append(corpus, struct{ where, text string }{where, text}) }
	rows, err := s.st.Pool().Query(ctx, `SELECT task::text, seq, payload::text FROM agent_steps`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var task, payload string
		var seq int
		if err := rows.Scan(&task, &seq, &payload); err != nil {
			t.Fatal(err)
		}
		add(fmt.Sprintf("agent_steps %s/%d", task, seq), payload)
	}
	rows.Close()
	rows, err = s.st.Pool().Query(ctx, `SELECT id::text, failure, coalesce(result::text,''), prompt, constraints::text, coalesce(intent::text,'') FROM agent_tasks`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, failure, result, prompt, cons, intent string
		if err := rows.Scan(&id, &failure, &result, &prompt, &cons, &intent); err != nil {
			t.Fatal(err)
		}
		add("agent_tasks "+id, failure+"\n"+result+"\n"+prompt+"\n"+cons+"\n"+intent)
	}
	rows.Close()
	rows, err = s.st.Pool().Query(ctx, `SELECT task::text, cart::text, item::text FROM agent_quotes`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var task, cart, item string
		if err := rows.Scan(&task, &cart, &item); err != nil {
			t.Fatal(err)
		}
		add("agent_quotes "+task, cart+"\n"+item)
	}
	rows.Close()
	for name, lb := range s.logs {
		add("log "+name, lb.String())
	}
	s.secMu.Lock()
	for i, b := range s.seen {
		add(fmt.Sprintf("api/sse body #%d", i), b)
	}
	secrets := make(map[uuid.UUID][]byte, len(s.secrets))
	for k, v := range s.secrets {
		secrets[k] = v
	}
	s.secMu.Unlock()
	if len(secrets) == 0 {
		return
	}
	for task, raw := range secrets {
		for _, c := range corpus {
			if form := leakIn(c.text, raw); form != "" {
				t.Errorf("(f) session key of task %s found (%s) in %s", task, form, c.where)
			}
		}
	}
	t.Logf("(f) scanned %d texts for %d session keys: clean=%v", len(corpus), len(secrets), !t.Failed())
}

// ---------------------------------------------------------------- misc

func b64(raw []byte, variant int) string {
	return []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding}[variant].EncodeToString(raw)
}

func mustJSON(t testing.TB, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
