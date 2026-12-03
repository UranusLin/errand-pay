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
//
// Where this graph differs from `errand serve` / `aevumair serve` (everything
// else is the same code: the agent comes from agent/wire.Build, the function
// serve calls, with only the Model overridden):
//
//	| knob                         | serve (default)          | here                    | why                                  |
//	|------------------------------|--------------------------|-------------------------|--------------------------------------|
//	| model                        | Anthropic                | routerModel (scripted)  | no real LLM                          |
//	| Duffel                       | sandbox                  | AIR_FAKE_DUFFEL=1       | no real Duffel                       |
//	| ERRAND_CONFIRMATIONS         | 2                        | 0                       | automine: no empty blocks            |
//	| AIR_CONFIRMATIONS            | 2                        | 0                       | same                                 |
//	| indexer / relayer poll       | 2 s / relayer default    | 100 ms                  | runtime                              |
//	| relayer ReceiptTimeout       | 90 s (default)           | 30 s                    | runtime                              |
//	| AIR_POLL_INTERVAL            | 2 s                      | 200 ms                  | runtime                              |
//	| AIR_TX_TIMEOUT, ReceiptPoll  | 90 s, 1 s                | 30 s, 100 ms            | runtime (ReceiptPoll not configurable)|
//	| Timing.OrderPollEvery        | 3 s                      | 500 ms                  | runtime                              |
//	| Timing.ParkPoll/ResyncEvery  | 15 s / 60 s              | 1 s / 3 s               | runtime                              |
//	| Timing.ChainLag              | 500 ms                   | 200 ms                  | runtime                              |
//	| Timing.WaitTimeout           | 120 s                    | 3 s in scenario h only  | reach the "pending" pay result       |
//	| caps (runs/drafts)           | config                   | per step in scenario i  | tiny limits                          |
//	| escrow dispute window        | 600 s (deployments)      | 30 s                    | keep the warp small (see clocks)     |
//	| merchant Deps.Now            | time.Now                 | wall + warp             | see clocks                           |
//	| instance lock (errand)       | held                     | not taken               | one process per schema anyway        |
//	| HTTP server                  | api.NewServer timeouts   | httptest + handler swap | restart on one stable address        |
//	| restart                      | whole process            | agent Service + API     | relayer/indexer keep running         |
//	| logs                         | Info                     | Debug, captured         | leak scan                            |

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/hex"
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
	"github.com/UranusLin/errand-pay/agent/wire"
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
	// tooMany counts the merchant handler's 429 answers by path (observed
	// around the real handler, which is unchanged).
	tmMu    sync.Mutex
	tooMany map[string]int
	first   map[string]time.Time // first 429 per path
	okAfter map[string]time.Time // first 2xx per path after its first 429
}

// firstOn returns when path was first answered 429 and when it was next answered 2xx.
func (m *merchantProc) firstOn(path string) (first429, okAfter time.Time) {
	m.tmMu.Lock()
	defer m.tmMu.Unlock()
	return m.first[path], m.okAfter[path]
}

func (m *merchantProc) count429(path string) int {
	m.tmMu.Lock()
	defer m.tmMu.Unlock()
	return m.tooMany[path]
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(c int) { r.code = c; r.ResponseWriter.WriteHeader(c) }

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// agentOpts are the knobs of the agent process that serve reads from config
// (run/draft caps) or leaves at the package defaults (Timing).
type agentOpts struct {
	limits  agent.Limits      // zero fields keep the configured values (wire.Build)
	timing  agent.Timing      // zero fields keep the package defaults
	drafts  agent.DraftLimits // zero fields keep the configured values
	airURLs []string          // ERRAND_AIR_URLS; nil = the two demo merchants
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

	logs    map[string]*logBuf
	svcLogs map[string]*slog.Logger // the logger instances handed to each service (canary self-test)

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

// defaultAgentOpts is serve's configuration (caps from s.cfg) with the waits
// shortened for the suite's runtime (see the divergence table above).
func defaultAgentOpts() agentOpts {
	return agentOpts{
		timing: agent.Timing{OrderPollEvery: 500 * time.Millisecond, ParkPoll: time.Second, ResyncEvery: 3 * time.Second, ChainLag: 200 * time.Millisecond},
	}
}

func newDemoStack(t *testing.T) *demoStack {
	requireDeps(t)
	head := forkBlock(t, probeRPC(t))
	dsn := storetest.SchemaDSN(t) // skips when Postgres is unreachable (E2E_REQUIRE=1 fails first)
	t0 := time.Now()
	ctx, cancelAll := context.WithCancel(context.Background())
	s := &demoStack{
		t: t, ctx: ctx, dsn: dsn, logs: map[string]*logBuf{}, svcLogs: map[string]*slog.Logger{}, clock: &offsetClock{}, fundSlot: -2,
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
		// The config.Load defaults for everything else serve reads.
		MaxGas: 6_000_000, IndexerBatch: 1000, DemoRate: "0.01",
		AgentEnabled: true, AgentKeySecret: demoKeySecret, AgentModel: "scripted", AgentMaxRunsPerDay: 200,
		AgentRunsPerHour: 5, AgentDraftsPerOwnerDay: 30, AgentDraftsGlobalDay: 500,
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
	s.air = s.startMerchant(ctx, t, airName, map[string]string{"AIR_PRICE_MARKDOWN": "0"}, goRun)
	s.shady = s.startMerchant(ctx, t, shadyName, map[string]string{"AIR_PRICE_MARKDOWN": "0.15"}, goRun)

	// errand serve: relayer + indexer (+ the agent and API, started below).
	elog := s.logger("errand")
	s.svcLogs["errand"] = elog
	s.rl = relayer.New(s.c, s.st, deployer, relayer.Options{MaxGas: s.cfg.MaxGas, PollInterval: 100 * time.Millisecond, ReceiptTimeout: 30 * time.Second, Logger: elog})
	s.ix = indexer.New(s.c, s.st, indexer.Options{Confirmations: 0, PollInterval: 100 * time.Millisecond, BatchSize: s.cfg.IndexerBatch, Logger: elog})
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
// the environment; extra overrides the demo settings. Its workers stop with ctx.
func (s *demoStack) startMerchant(ctx context.Context, t *testing.T, name string, extra map[string]string, goRun func(string, func(context.Context) error)) *merchantProc {
	t.Helper()
	key := newKey(t)
	var ok any
	s.raw.call(t, &ok, "anvil_setBalance", addrOf(key), "0x56bc75e2d63100000") // 100 native for merchant txs
	env := map[string]string{
		"AIR_NAME": name, "AIR_MERCHANT_PK": hex.EncodeToString(crypto.FromECDSA(key)), "AIR_DATABASE_URL": s.dsn,
		"AIR_RPC_URL": s.rpcURL, "AIR_DEPLOYMENTS": s.cfg.DeploymentsPath, "ERRAND_CHAIN_ID": fmt.Sprint(chaintest.ChainID),
		"AIR_FAKE_DUFFEL": "1", "DEMO_USD_RATE": "0.01",
		// Divergences from the live defaults (README): automine has no empty
		// blocks, so 2 confirmations would never arrive; faster polling for runtime.
		"AIR_CONFIRMATIONS": "0", "AIR_POLL_INTERVAL": "200ms", "AIR_TX_TIMEOUT": "30s",
	}
	for k, v := range extra {
		env[k] = v
	}
	cfg, err := aevumair.LoadConfigFrom(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err != nil {
		t.Fatalf("%s config: %v", name, err)
	}
	log := cfg.RedactLogger(s.logger(name)).With("merchant", cfg.Name)
	s.svcLogs[name] = log
	lock, err := store.AcquireInstanceLock(ctx, cfg.DatabaseURL, aevumair.InstanceLockKey(cfg.Merchant))
	if err != nil {
		t.Fatalf("%s lock: %v", name, err)
	}
	t.Cleanup(lock.Release)
	c, err := chain.Dial(ctx, config.Config{RPCURL: cfg.RPCURL, ChainID: cfg.ChainID, DeploymentsPath: cfg.DeploymentsPath})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Eth.Close)
	if err := aevumair.Migrate(ctx, s.st.Pool()); err != nil {
		t.Fatal(err)
	}
	fake := aevumair.NewFakeCatalogue(time.Now())
	ch := aevumair.NewEVMChain(c, cfg.MerchantKey, aevumair.EVMOptions{TxTimeout: cfg.TxTimeout, ReceiptPoll: 100 * time.Millisecond, Logger: log})
	svc, err := aevumair.New(aevumair.Deps{Config: cfg, DB: s.st.Pool(), Duffel: fake, Chain: ch, Now: s.clock.Now, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	mp := &merchantProc{
		name: name, key: key, addr: cfg.Merchant, svc: svc, fake: fake,
		tooMany: map[string]int{}, first: map[string]time.Time{}, okAfter: map[string]time.Time{},
	}
	h := svc.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		h.ServeHTTP(rec, r)
		now := time.Now()
		mp.tmMu.Lock()
		defer mp.tmMu.Unlock()
		switch {
		case rec.code == http.StatusTooManyRequests:
			mp.tooMany[r.URL.Path]++
			if mp.first[r.URL.Path].IsZero() {
				mp.first[r.URL.Path] = now
			}
		case rec.code < 300 && !mp.first[r.URL.Path].IsZero() && mp.okAfter[r.URL.Path].IsZero():
			mp.okAfter[r.URL.Path] = now
		}
	}))
	t.Cleanup(srv.Close)
	mp.url = srv.URL
	goRun(name+" fulfil", svc.RunFulfil)
	goRun(name+" release", svc.RunRelease)
	goRun(name+" sweep", svc.RunSweep)
	return mp
}

// startAgent builds the agent with agent/wire.Build (what serve calls; only
// the Model is overridden) and the API as serve does, then runs Resume and
// Watch. The previous agent must be stopped.
func (s *demoStack) startAgent(t *testing.T, o agentOpts) {
	t.Helper()
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	if s.agent != nil {
		t.Fatal("startAgent: an agent is already running")
	}
	log := s.logger("errand")
	s.svcLogs["agent"] = log
	cfg := s.cfg
	if o.airURLs != nil {
		cfg.AirURLs = o.airURLs
	}
	rt, err := wire.Build(s.ctx, wire.Deps{
		Config: cfg, Log: log, Chain: s.c, Store: s.st, Relayer: s.rl, Indexer: s.ix,
		Model: s.model, Limits: o.limits, Timing: o.timing, DraftLimits: o.drafts,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := rt.Service
	handler, err := api.New(api.Deps{
		Config: cfg, RelayerAddress: s.rl.Address(), Vaults: vaultops.New(s.c, s.rl), Store: s.st,
		Chain: api.ChainReader{C: s.c}, Events: s.ix, Logger: log, DisputeWindow: s.c.Dep.DisputeWindow,
		Agent: rt.API,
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

type corpusEntry struct{ where, text string }

// corpus is every text the leak scan reads: stored steps, task fields,
// quotes, relay rows, every service log buffer and every agent API body and
// SSE line the test received.
func (s *demoStack) corpus(t *testing.T) []corpusEntry {
	t.Helper()
	ctx := s.ctx
	var out []corpusEntry
	add := func(where, text string) { out = append(out, corpusEntry{where, text}) }
	query := func(label, q string) {
		rows, err := s.st.Pool().Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, text string
			if err := rows.Scan(&id, &text); err != nil {
				t.Fatal(err)
			}
			add(label+" "+id, text)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	query("agent_steps", `SELECT task::text || '/' || seq, payload::text FROM agent_steps`)
	query("agent_tasks", `SELECT id::text, concat_ws(E'\n', failure, result::text, prompt, constraints::text, intent::text) FROM agent_tasks`)
	query("agent_quotes", `SELECT task::text || '/' || quote_id, cart::text || E'\n' || item::text FROM agent_quotes`)
	query("relay_txs", `SELECT id::text, concat_ws(E'\n', kind, encode(data, 'hex'), error_name, error_detail, encode(raw_tx, 'hex'), idempotency_key) FROM relay_txs`)
	for name, lb := range s.logs {
		add("log "+name, lb.String())
	}
	s.secMu.Lock()
	for i, b := range s.seen {
		add(fmt.Sprintf("api/sse body #%d", i), b)
	}
	s.secMu.Unlock()
	return out
}

// scanLeaks is check (f): terminal tasks hold no session key, every task that
// got a session key had it captured by the test (else the scan would be
// vacuous for it), and no scanned text contains any captured key.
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
	s.secMu.Lock()
	secrets := make(map[uuid.UUID][]byte, len(s.secrets))
	for k, v := range s.secrets {
		secrets[k] = v
	}
	s.secMu.Unlock()
	rows, err := s.st.Pool().Query(ctx, `SELECT id FROM agent_tasks WHERE session_address IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	confirmed := 0
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		confirmed++
		if secrets[id] == nil {
			t.Errorf("(f) task %s was confirmed (has a session key) but the test never captured its key: the scan cannot check it", id)
		}
	}
	rows.Close()
	corpus := s.corpus(t)
	for task, raw := range secrets {
		for _, c := range corpus {
			if form := leakIn(c.text, raw); form != "" {
				t.Errorf("(f) session key of task %s found (%s) in %s", task, form, c.where)
			}
		}
	}
	t.Logf("(f) scanned %d texts for %d session keys (%d confirmed tasks): clean=%v", len(corpus), len(secrets), confirmed, !t.Failed())
}

// ---------------------------------------------------------------- misc

func b64(raw []byte, variant int) string {
	return []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding}[variant].EncodeToString(raw)
}
