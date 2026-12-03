//go:build e2e

// Package e2e_test drives the real Errand stack (relayer, indexer, HTTP API) against
// an anvil fork of QDay Aevum testnet, with the real tUSD8 token. It only ever READS
// from the public RPC (through anvil's fork); every transaction goes to the local fork.
//
// Run with `task db:up && task go:e2e`.
package e2e_test

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5"

	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/indexer"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

const (
	forkRPC = "https://rpc-test.qday.info"
	// tUSD8 is the real QDay Aevum test stablecoin (proxy, 6 decimals, EIP-712 domain "tUSD8"/"2").
	tUSD8 = "0x456569838f1d43009A91ebA4263147Afd7233483"
	// tokenFaucet holds tUSD8 on the live chain (fallback funding source via impersonation).
	tokenFaucet = "0x4551B2a3dE4F43e6613E23edf798Ab4FB0211564"

	fundAmount = 1_000_000_000 // 1000 tUSD8
)

// fixture is the shared state of the ordered subtests.
type fixture struct {
	parent *testing.T // the top-level test: owns long-lived resources (SSE readers)
	deps   api.Deps
	st     *store.Store
	cfg    config.Config
	rpcURL string
	raw    rawRPC
	eth    *ethclient.Client
	c      *chain.Client
	dep    chain.Deployments
	rl     *relayer.Relayer
	base   string // test server origin

	ownerKey, attackerKey, sessKey, merchantKey, merchant2Key *ecdsa.PrivateKey
	owner, merchant, merchant2                                common.Address

	owner1, attacker *apiClient

	vault    common.Address
	vaultB   *bindings.AgentVault
	chainNow uint64 // fork block timestamp at start of the run

	taskID common.Hash
	intent eip712.Intent
	sse    *sseReader

	fundMethod string
	txIDs      map[string]string          // op name -> relay tx id
	relayBody  map[string]json.RawMessage // op name -> body POSTed to /v1/vault/ops
	relayKey   map[string]string          // op name -> Idempotency-Key used
	opSig      map[string][]byte

	order1ID, order2ID common.Hash
	approvalID         uint64

	passed map[string]bool
}

// testLogWriter forwards slog output to t.Log.
type testLogWriter struct {
	mu sync.Mutex
	t  *testing.T
}

func (w *testLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// startServer serves a fresh api.New (own limiters) over the shared real
// dependencies and returns its origin. mut tweaks the config (daily caps, ...).
// The server is closed when the test ends.
func (f *fixture) startServer(t *testing.T, mut func(*config.Config)) string {
	t.Helper()
	// The origin is only known once the listener exists: build the server unstarted.
	srv := httptest.NewUnstartedServer(nil)
	origin := "http://" + srv.Listener.Addr().String()
	d := f.deps
	d.Config = f.cfg
	d.Config.PublicOrigin = origin
	if mut != nil {
		mut(&d.Config)
	}
	handler, err := api.New(d)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = handler
	srv.Start()
	f.parent.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return origin
}

// bind points the shared API clients at the running (sub)test t. Helpers on the
// clients call t.Fatal; with a parent's t that would FailNow the parent from a
// child goroutine and abort the whole binary instead of failing one subtest.
func (f *fixture) bind(t *testing.T) {
	f.owner1.t, f.attacker.t = t, t
}

// sub runs a nested subtest with the clients bound to it and rebinds them to
// the enclosing test afterwards, so none is left pointing at a finished t.
func (f *fixture) sub(t *testing.T, name string, fn func(*testing.T)) {
	t.Helper()
	t.Run(name, func(st *testing.T) {
		f.bind(st)
		fn(st)
	})
	f.bind(t)
}

// openSSE opens a stream for c; the reader is closed when the whole test ends.
func (f *fixture) openSSE(t *testing.T, c *apiClient, lastEventID string) *sseReader {
	t.Helper()
	c.t = t
	s := c.openSSE(lastEventID)
	f.parent.Cleanup(s.close)
	return s
}

// probeRPC does an eth_chainId + eth_blockNumber with a 5s timeout.
// skipOrFail skips the test when a prerequisite is missing, or fails it when
// E2E_REQUIRE=1 (CI / pre-demo gate: a missing fork must never read as green).
func skipOrFail(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("E2E_REQUIRE") == "1" {
		t.Fatalf("E2E_REQUIRE=1: "+format, args...)
	}
	t.Skipf(format, args...)
}

// requireDeps, under E2E_REQUIRE=1, fails at once when anvil or Postgres is
// missing (the helpers that start them would otherwise skip).
func requireDeps(t *testing.T) {
	t.Helper()
	if os.Getenv("E2E_REQUIRE") != "1" {
		return
	}
	if _, err := exec.LookPath("anvil"); err != nil {
		t.Fatalf("E2E_REQUIRE=1: anvil not on PATH: %v", err)
	}
	dsn := os.Getenv("ERRAND_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://errand:errand@localhost:55432/errand?sslmode=disable" // storetest's default
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("E2E_REQUIRE=1: Postgres unreachable (task db:up): %v", err)
	}
	_ = conn.Close(ctx)
}

// forkBlock applies E2E_FORK_BLOCK (fork at a fixed block) to the probed head.
func forkBlock(t *testing.T, head uint64) uint64 {
	t.Helper()
	v := os.Getenv("E2E_FORK_BLOCK")
	if v == "" {
		return head
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil || n == 0 || n > head {
		t.Fatalf("E2E_FORK_BLOCK=%q must be a block number between 1 and the current head %d", v, head)
	}
	return n
}

func probeRPC(t *testing.T) uint64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	call := func(method string) string {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, forkRPC,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":[]}`))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			skipOrFail(t, "e2e needs network access to %s (%s probe failed: %v)", forkRPC, method, err)
		}
		defer func() { _ = res.Body.Close() }()
		var out struct {
			Result string `json:"result"`
		}
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Result == "" {
			skipOrFail(t, "e2e needs a working %s (%s returned HTTP %d, err=%v)", forkRPC, method, res.StatusCode, err)
		}
		return out.Result
	}
	if id := call("eth_chainId"); id != "0xabe5" { // 44005
		skipOrFail(t, "%s reports chain id %s, want 0xabe5 (44005)", forkRPC, id)
	}
	head, err := hexutil.DecodeUint64(call("eth_blockNumber"))
	if err != nil {
		skipOrFail(t, "%s eth_blockNumber unparsable: %v", forkRPC, err)
	}
	return head
}

func TestE2E(t *testing.T) {
	requireDeps(t)
	head := probeRPC(t)
	st := storetest.New(t) // skips with a clear message when Postgres (task db:up) is unreachable

	f := &fixture{
		parent: t,
		txIDs:  map[string]string{}, relayBody: map[string]json.RawMessage{}, relayKey: map[string]string{},
		opSig: map[string][]byte{}, passed: map[string]bool{},
	}
	t0 := time.Now()
	head = forkBlock(t, head)
	t.Logf("forking at block %d", head)
	f.rpcURL = chaintest.StartAnvilFork(t, forkRPC, head)
	t.Logf("anvil fork of %s at block %d ready in %s", forkRPC, head, time.Since(t0).Round(time.Millisecond))
	f.raw = dialRPC(t, f.rpcURL)
	var err error
	if f.eth, err = ethclient.Dial(f.rpcURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.eth.Close)
	ctx := context.Background()

	// --- deploy the three contracts against the REAL tUSD8 ---
	deployer := chaintest.AnvilKey() // anvil dev key: funded with native gas by anvil, doubles as relayer key
	token := common.HexToAddress(tUSD8)
	startBlock, err := f.eth.BlockNumber(ctx)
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
			rc, err := f.eth.TransactionReceipt(ctx, tx.Hash())
			return err == nil && rc.Status == 1
		})
	}
	chAddr, tx, _, err := bindings.DeployPaymentChannel(auth, f.eth)
	wait("PaymentChannel", tx, err)
	escAddr, tx, _, err := bindings.DeployEscrow(auth, f.eth, token, chaintest.DisputeWindow, addrOf(deployer))
	wait("Escrow", tx, err)
	facAddr, tx, _, err := bindings.DeployAgentVaultFactory(auth, f.eth, token, chAddr, escAddr, bindings.AgentVaultFactoryRules{
		DailyLimit: big.NewInt(1_000_000_000), AutoApproveThreshold: big.NewInt(100_000_000),
	})
	wait("AgentVaultFactory", tx, err)
	f.dep = chain.Deployments{
		ChainID: chaintest.ChainID, Token: token, PaymentChannel: chAddr, Escrow: escAddr, Factory: facAddr,
		StartBlock: startBlock, DisputeWindow: chaintest.DisputeWindow, Arbiter: addrOf(deployer), Deployer: addrOf(deployer),
	}
	cfg := config.Config{
		RPCURL: f.rpcURL, ChainID: chaintest.ChainID, DeploymentsPath: chaintest.WriteDeployments(t, f.dep),
		SessionSecret: "e2e-session-secret-0123456789abcdef-0123456789", Confirmations: 0,
	}
	f.c, err = chain.Dial(ctx, cfg) // decimals + DOMAIN_SEPARATOR checks run against the real token
	if err != nil {
		t.Fatalf("chain.Dial against real tUSD8: %v", err)
	}
	t.Cleanup(f.c.Eth.Close)
	hdr, err := f.eth.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.chainNow = hdr.Time
	if skew := int64(f.chainNow) - time.Now().Unix(); skew > 300 || skew < -300 {
		t.Logf("NOTE: fork block time differs from wall clock by %ds (session-op deadlines use wall clock)", skew)
	}

	// --- real components, in process ---
	logger := slog.New(slog.NewTextHandler(&testLogWriter{t: t}, &slog.HandlerOptions{Level: slog.LevelWarn}))
	rl := relayer.New(f.c, st, deployer, relayer.Options{
		PollInterval: 100 * time.Millisecond, ReceiptTimeout: 30 * time.Second, Logger: logger,
	})
	f.rl = rl
	ix := indexer.New(f.c, st, indexer.Options{Confirmations: 0, PollInterval: 100 * time.Millisecond, Logger: logger})
	runCtx, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for name, run := range map[string]func(context.Context) error{"relayer": rl.Run, "indexer": ix.Run} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(runCtx); err != nil {
				t.Errorf("%s.Run: %v", name, err)
			}
		}()
	}
	f.cfg = cfg
	f.st = st
	f.deps = api.Deps{
		RelayerAddress: rl.Address(), Vaults: vaultops.New(f.c, rl), Store: st,
		Chain: api.ChainReader{C: f.c}, Events: ix, Logger: logger,
	}
	f.base = f.startServer(t, nil)
	t.Cleanup(func() {
		stop()
		wg.Wait()
	})

	f.ownerKey, f.attackerKey, f.sessKey, f.merchantKey, f.merchant2Key = newKey(t), newKey(t), newKey(t), newKey(t), newKey(t)
	f.owner, f.merchant, f.merchant2 = addrOf(f.ownerKey), addrOf(f.merchantKey), addrOf(f.merchant2Key)
	f.owner1, f.attacker = newAPIClient(t, f.base), newAPIClient(t, f.base)

	steps := []struct {
		name string
		deps []string
		fn   func(*testing.T)
	}{
		{"01_siwe_login", nil, f.testLogin},
		{"02_create_vault", []string{"01_siwe_login"}, f.testCreateVault},
		{"03_fund_vault", []string{"02_create_vault"}, f.testFundVault},
		{"04_owner_ops", []string{"03_fund_vault"}, f.testOwnerOps},
		{"05_pay_cart_auto_approved", []string{"04_owner_ops"}, f.testPayCartAuto},
		{"06_pay_cart_needs_approval", []string{"05_pay_cart_auto_approved"}, f.testPayCartApproval},
		{"07_blocked_attempts", []string{"06_pay_cart_needs_approval"}, f.testBlocked},
		{"08_cross_owner", []string{"04_owner_ops"}, f.testCrossOwner},
		{"08b_replay_used_op", []string{"04_owner_ops"}, f.testReplayUsedOp},
		{"09_idempotency", []string{"04_owner_ops"}, f.testIdempotency},
		{"10_sse", []string{"06_pay_cart_needs_approval"}, f.testSSE},
		{"11_sse_starts_live_without_history", []string{"04_owner_ops"}, f.testSSEStartsLive},
		{"12_healthz", []string{"02_create_vault"}, f.testHealthz},
		{"13_owner_rate_limit", []string{"02_create_vault"}, f.testOwnerRateLimit},
		{"14_daily_caps", []string{"04_owner_ops"}, f.testDailyCaps},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			for _, d := range s.deps {
				if !f.passed[d] {
					t.Skipf("skipped: depends on %s which did not pass", d)
				}
			}
			defer func() { f.passed[s.name] = !t.Failed() && !t.Skipped() }()
			f.bind(t)
			s.fn(t)
		})
	}
	t.Logf("total e2e time %s", time.Since(t0).Round(time.Millisecond))
}

// ---------------------------------------------------------------- 1. login

func (f *fixture) testLogin(t *testing.T) {
	c := f.owner1
	// no cookie yet
	if r := c.get("/v1/vault"); r.Status != 401 {
		t.Fatalf("GET /v1/vault without session: %s, want 401", r)
	}
	nonce := c.fetchNonce()
	r := c.loginRaw(f.ownerKey, nonce, chaintest.ChainID)
	if r.Status != 200 {
		t.Fatalf("verify: %s", r)
	}
	var sc string
	for _, h := range r.Header.Values("Set-Cookie") {
		if strings.HasPrefix(h, "errand_session=") {
			sc = h
		}
	}
	if sc == "" || !strings.Contains(sc, "HttpOnly") {
		t.Fatalf("no HttpOnly errand_session cookie in %v", r.Header.Values("Set-Cookie"))
	}
	// the nonce is single use
	if r := c.loginRaw(f.ownerKey, nonce, chaintest.ChainID); r.Status != 401 {
		t.Fatalf("nonce reuse: %s, want 401", r)
	}
	// wrong chain id in the message is rejected
	if r := c.loginRaw(f.ownerKey, c.fetchNonce(), 1); r.Status != 401 {
		t.Fatalf("wrong chain id: %s, want 401", r)
	}
	// the cookie works: vault does not exist yet, so single-resource read is 404
	if r := c.get("/v1/vault"); r.Status != 404 {
		t.Fatalf("GET /v1/vault before creation: %s, want 404", r)
	}
	f.attacker.login(f.attackerKey, chaintest.ChainID)
}

// ---------------------------------------------------------------- 2. vault

func (f *fixture) testCreateVault(t *testing.T) {
	c := f.owner1
	want, deployed, err := f.c.VaultOf(context.Background(), f.owner)
	if err != nil || deployed {
		t.Fatalf("factory vaultOf: %v deployed=%v", err, deployed)
	}
	r := c.post("/v1/vault", "{}", nil)
	if r.Status != 200 {
		t.Fatalf("POST /v1/vault: %s", r)
	}
	var out struct {
		Vault string
		Tx    *txResp
	}
	r.decode(t, &out)
	if !strings.EqualFold(out.Vault, want.Hex()) || out.Tx == nil {
		t.Fatalf("POST /v1/vault returned %s; want vault %s and a tx", r, want)
	}
	c.waitTx(out.Tx.ID)
	f.vault = want
	if f.vaultB, err = f.c.Vault(want); err != nil {
		t.Fatal(err)
	}
	if _, deployed, _ = f.c.VaultOf(context.Background(), f.owner); !deployed {
		t.Fatal("factory says vault not deployed after mined tx")
	}
	var v struct{ Vault, Owner, Balance, DailyLimit string }
	eventually(t, 30*time.Second, "GET /v1/vault indexed", func() bool {
		r := c.get("/v1/vault")
		if r.Status != 200 {
			return false
		}
		r.decode(t, &v)
		return true
	})
	if !strings.EqualFold(v.Vault, want.Hex()) || !strings.EqualFold(v.Owner, f.owner.Hex()) {
		t.Fatalf("GET /v1/vault = %+v, want vault %s owner %s", v, want, f.owner)
	}
	// a second POST is a no-op: already deployed
	r = c.post("/v1/vault", "{}", nil)
	var again struct {
		Vault string
		Tx    *txResp
	}
	r.decode(t, &again)
	if r.Status != 200 || again.Tx != nil || !strings.EqualFold(again.Vault, want.Hex()) {
		t.Fatalf("second POST /v1/vault: %s, want 200 with tx null", r)
	}
}

// ---------------------------------------------------------------- 3. funding

func (f *fixture) testFundVault(t *testing.T) {
	ctx := context.Background()
	token := f.dep.Token
	bal := func(a common.Address) *big.Int {
		b, err := f.c.Token.BalanceOf(&bind.CallOpts{Context: ctx}, a)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	storageAt := func(slot common.Hash) common.Hash {
		var out common.Hash
		f.raw.call(t, &out, "eth_getStorageAt", token, slot, "latest")
		return out
	}
	setStorage := func(slot, val common.Hash) {
		var ok bool
		f.raw.call(t, &ok, "anvil_setStorageAt", token, slot, val)
	}
	if b := bal(f.vault); b.Sign() != 0 {
		t.Fatalf("fresh vault already has %s tUSD8", b)
	}
	want := big.NewInt(fundAmount)
	sentinel := common.BigToHash(big.NewInt(123_456_789))
	found := -1
	for slot := 0; slot <= 20; slot++ {
		key := mappingSlot(f.vault, slot)
		orig := storageAt(key)
		setStorage(key, sentinel)
		if bal(f.vault).Cmp(sentinel.Big()) == 0 {
			setStorage(key, common.BigToHash(want))
			found = slot
			break
		}
		setStorage(key, orig)
	}
	if found >= 0 {
		f.fundMethod = fmt.Sprintf("anvil_setStorageAt, balanceOf mapping at slot %d", found)
	} else {
		// Non-trivial storage layout: take tokens from a real holder via impersonation.
		holder := common.HexToAddress(tokenFaucet)
		if bal(holder).Cmp(want) < 0 {
			t.Fatalf("no balance slot in 0..20 and faucet %s holds only %s", holder, bal(holder))
		}
		var ok any
		f.raw.call(t, &ok, "anvil_impersonateAccount", holder)
		f.raw.call(t, &ok, "anvil_setBalance", holder, "0x56bc75e2d63100000")
		data, err := erc20Transfer.Pack("transfer", f.vault, want)
		if err != nil {
			t.Fatal(err)
		}
		var txh common.Hash
		f.raw.call(t, &txh, "eth_sendTransaction", map[string]any{"from": holder, "to": token, "data": hexutil.Bytes(data)})
		eventually(t, 30*time.Second, "impersonated transfer mined", func() bool {
			rc, err := f.eth.TransactionReceipt(ctx, txh)
			return err == nil && rc.Status == 1
		})
		f.fundMethod = "anvil_impersonateAccount on the token faucet + transfer"
	}
	if got := bal(f.vault); got.Cmp(want) != 0 {
		t.Fatalf("vault balanceOf = %s after funding via %s, want %s", got, f.fundMethod, want)
	}
	t.Logf("funded vault with %s via %s", want, f.fundMethod)
	// the API reports the on-chain balance
	var v struct{ Balance string }
	f.owner1.get("/v1/vault").decode(t, &v)
	if v.Balance != want.String() {
		t.Fatalf("GET /v1/vault balance = %s, want %s", v.Balance, want)
	}
	// owner and session key hold no native gas, which is the point of the relayer
	for name, k := range map[string]*ecdsa.PrivateKey{"owner": f.ownerKey, "session key": f.sessKey} {
		if b, err := f.eth.BalanceAt(ctx, addrOf(k), nil); err != nil || b.Sign() != 0 {
			t.Fatalf("%s native balance = %v (err %v), want 0", name, b, err)
		}
	}
}

// ---------------------------------------------------------------- owner ops

// prepareOp calls /v1/vault/ops/prepare and asserts that the three independent
// digests agree: Go eip712.OwnerOpDigest, go-ethereum apitypes over the returned
// typedData, and the vault's own getOwnerOpDigest.
func (f *fixture) prepareOp(t *testing.T, c *apiClient, op string, params any) prepareResp {
	t.Helper()
	r := c.post("/v1/vault/ops/prepare", map[string]any{"op": op, "params": params}, nil)
	if r.Status != 200 {
		t.Fatalf("prepare %s: %s", op, r)
	}
	var p prepareResp
	r.decode(t, &p)
	f.assertDigests(t, op, p)
	return p
}

func (f *fixture) assertDigests(t *testing.T, op string, p prepareResp) common.Hash {
	t.Helper()
	data, err := hexutil.Decode(p.Data)
	if err != nil {
		t.Fatalf("prepare %s: data: %v", op, err)
	}
	nonce, ok := new(big.Int).SetString(p.Nonce, 10)
	if !ok {
		t.Fatalf("prepare %s: nonce %q", op, p.Nonce)
	}
	var deadline uint64
	if _, err := fmt.Sscanf(p.Deadline, "%d", &deadline); err != nil {
		t.Fatalf("prepare %s: deadline %q", op, p.Deadline)
	}
	goDigest, err := eip712.OwnerOpDigest(eip712.VaultDomain(chaintest.ChainID, f.vault), data, nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	tdDigest := typedDataDigest(t, p.TypedData)
	chainDigest, err := f.vaultB.GetOwnerOpDigest(&bind.CallOpts{Context: context.Background()}, crypto.Keccak256Hash(data), nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	if goDigest != tdDigest || goDigest != common.Hash(chainDigest) {
		t.Fatalf("%s digest mismatch: eip712.OwnerOpDigest=%s apitypes(typedData)=%s vault.getOwnerOpDigest=%s",
			op, goDigest, tdDigest, common.Hash(chainDigest))
	}
	return goDigest
}

// relayOp signs a prepared op and POSTs it. It returns the response and the body.
func (f *fixture) relayOp(t *testing.T, c *apiClient, key *ecdsa.PrivateKey, p prepareResp, idemKey string) (resp, json.RawMessage, []byte) {
	t.Helper()
	data, _ := hexutil.Decode(p.Data)
	nonce, _ := new(big.Int).SetString(p.Nonce, 10)
	var deadline uint64
	_, _ = fmt.Sscanf(p.Deadline, "%d", &deadline)
	digest, err := eip712.OwnerOpDigest(eip712.VaultDomain(chaintest.ChainID, f.vault), data, nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := eip712.Sign(digest, key)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"data": p.Data, "nonce": p.Nonce, "deadline": p.Deadline, "signature": hexSig(sig)})
	if err != nil {
		t.Fatal(err)
	}
	return c.post("/v1/vault/ops", body, map[string]string{"Idempotency-Key": idemKey}), body, sig
}

// ownerOp runs prepare, sign, relay and waits until mined; the tx id is recorded under op.
func (f *fixture) ownerOp(t *testing.T, op string, params any) txResp {
	t.Helper()
	p := f.prepareOp(t, f.owner1, op, params)
	key := "e2e-" + op
	r, body, sig := f.relayOp(t, f.owner1, f.ownerKey, p, key)
	if r.Status != 200 {
		t.Fatalf("relay %s: %s", op, r)
	}
	var tx txResp
	r.decode(t, &tx)
	f.txIDs[op], f.relayBody[op], f.relayKey[op], f.opSig[op] = tx.ID, body, key, sig
	got := f.owner1.waitTx(tx.ID)
	if got.Kind != "ownerOp:"+op {
		t.Fatalf("tx kind = %q, want ownerOp:%s", got.Kind, op)
	}
	if got.TxHash == nil {
		t.Fatalf("mined tx %s has no hash", tx.ID)
	}
	return got
}

func (f *fixture) testOwnerOps(t *testing.T) {
	ctx := context.Background()
	opts := &bind.CallOpts{Context: ctx}
	// The stream is opened before createTask (and everything after the vault exists is replayable).
	f.sse = f.openSSE(t, f.owner1, "")

	f.ownerOp(t, "setRules", map[string]any{"dailyLimit": "100000000", "autoApproveThreshold": "5000000", "paused": false})
	rules, err := f.vaultB.Rules(opts)
	if err != nil || rules.DailyLimit.Int64() != 100e6 || rules.AutoApproveThreshold.Int64() != 5e6 || rules.Paused {
		t.Fatalf("on-chain rules = %+v (err %v)", rules, err)
	}
	eventually(t, 30*time.Second, "GET /v1/vault shows new rules", func() bool {
		var v struct{ DailyLimit, AutoApproveThreshold string }
		f.owner1.get("/v1/vault").decode(t, &v)
		return v.DailyLimit == "100000000" && v.AutoApproveThreshold == "5000000"
	})

	f.ownerOp(t, "setPayee", map[string]any{"payee": f.merchant.Hex(), "allowed": true})
	if ok, err := f.vaultB.IsPayee(opts, f.merchant); err != nil || !ok {
		t.Fatalf("isPayee(merchant) = %v, %v", ok, err)
	}

	f.taskID = randHash(t)
	f.intent = eip712.Intent{
		TaskID: f.taskID, SessionKey: addrOf(f.sessKey), Budget: big.NewInt(20e6), HotAllowance: big.NewInt(1e6),
		Expiry: f.chainNow + 3600, Merchants: []common.Address{f.merchant}, MaxPerPurchase: big.NewInt(10e6),
		ConstraintsHash: crypto.Keccak256Hash([]byte("errand-e2e-constraints-v1")),
	}
	f.ownerOp(t, "createTask", map[string]any{
		"taskId": f.taskID.Hex(), "sessionKey": addrOf(f.sessKey).Hex(), "budget": "20000000", "hotAllowance": "1000000",
		"expiry": fmt.Sprint(f.intent.Expiry), "merchants": []string{f.merchant.Hex()}, "maxPerPurchase": "10000000",
		"constraintsHash": f.intent.ConstraintsHash.Hex(),
	})
	goHash, err := eip712.IntentStructHash(f.intent)
	if err != nil {
		t.Fatal(err)
	}
	chainHash, err := f.vaultB.IntentHashOf(opts, bindings.VaultTypesIntent{
		TaskId: f.intent.TaskID, SessionKey: f.intent.SessionKey, Budget: f.intent.Budget, HotAllowance: f.intent.HotAllowance,
		Expiry: f.intent.Expiry, Merchants: f.intent.Merchants, MaxPerPurchase: f.intent.MaxPerPurchase,
		ConstraintsHash: f.intent.ConstraintsHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	if goHash != common.Hash(chainHash) {
		t.Fatalf("intent hash: eip712.IntentStructHash=%s vault.intentHashOf=%s", goHash, common.Hash(chainHash))
	}
	task, err := f.vaultB.GetTask(opts, f.taskID)
	if err != nil || task.SessionKey != addrOf(f.sessKey) || task.Budget.Int64() != 20e6 || common.Hash(task.IntentHash) != goHash {
		t.Fatalf("on-chain task = %+v (err %v)", task, err)
	}
	// The indexer + API serve the task.
	var tv struct{ TaskID, SessionKey, Budget, Spent, IntentHash, Status string }
	eventually(t, 30*time.Second, "GET /v1/tasks/{taskId} indexed", func() bool {
		r := f.owner1.get("/v1/tasks/" + f.taskID.Hex())
		if r.Status != 200 {
			return false
		}
		r.decode(t, &tv)
		return true
	})
	if tv.Budget != "20000000" || tv.Spent != "0" || !strings.EqualFold(tv.IntentHash, goHash.Hex()) || tv.Status != "open" ||
		!strings.EqualFold(tv.SessionKey, addrOf(f.sessKey).Hex()) {
		t.Fatalf("GET /v1/tasks/{id} = %+v", tv)
	}
	var payees struct {
		Items []struct {
			Payee   string
			Allowed bool
		}
	}
	eventually(t, 30*time.Second, "GET /v1/payees shows merchant", func() bool {
		f.owner1.get("/v1/payees").decode(t, &payees)
		for _, p := range payees.Items {
			if strings.EqualFold(p.Payee, f.merchant.Hex()) && p.Allowed {
				return true
			}
		}
		return false
	})
}

// ---------------------------------------------------------------- session ops

// newCart builds a cart for the fixture task.
func (f *fixture) newCart(t *testing.T, merchant common.Address, amount int64) eip712.Cart {
	t.Helper()
	ih, err := eip712.IntentStructHash(f.intent)
	if err != nil {
		t.Fatal(err)
	}
	return eip712.Cart{
		TaskID: f.taskID, IntentHash: ih, OrderID: randHash(t), Merchant: merchant, Amount: big.NewInt(amount),
		ItemsHash: randHash(t), FulfillBy: f.chainNow + 24*3600, Expiry: f.chainNow + 1800,
	}
}

// payCart builds and POSTs a session op payCart. merchantKey signs the cart and
// sessionKey signs the session op. Both digests are checked against the chain.
func (f *fixture) payCart(t *testing.T, cart eip712.Cart, merchantKey, sessionKey *ecdsa.PrivateKey, mut ...func(map[string]any)) resp {
	t.Helper()
	dom := eip712.VaultDomain(chaintest.ChainID, f.vault)
	cartDigest, err := eip712.CartDigest(dom, cart)
	if err != nil {
		t.Fatal(err)
	}
	chainCart, err := f.vaultB.CartHashOf(&bind.CallOpts{Context: context.Background()}, bindings.VaultTypesCart{
		TaskId: cart.TaskID, IntentHash: cart.IntentHash, OrderId: cart.OrderID, Merchant: cart.Merchant,
		Amount: cart.Amount, ItemsHash: cart.ItemsHash, FulfillBy: cart.FulfillBy, Expiry: cart.Expiry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cartDigest != common.Hash(chainCart) {
		t.Fatalf("cart digest: eip712.CartDigest=%s vault.cartHashOf=%s", cartDigest, common.Hash(chainCart))
	}
	merchantSig, err := eip712.Sign(cartDigest, merchantKey)
	if err != nil {
		t.Fatal(err)
	}
	nonce := randNonce(t)
	deadline := uint64(time.Now().Add(10 * time.Minute).Unix())
	digest, err := eip712.SessionOpDigest(dom, cart.TaskID, eip712.ActionPayCart(cartDigest), nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := eip712.Sign(digest, sessionKey)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"vault": f.vault.Hex(), "taskId": cart.TaskID.Hex(), "nonce": nonce.String(), "deadline": fmt.Sprint(deadline),
		"signature": hexSig(sig),
		"action": map[string]any{
			"type": "payCart", "merchantSig": hexSig(merchantSig),
			"cart": map[string]any{
				"taskId": cart.TaskID.Hex(), "intentHash": cart.IntentHash.Hex(), "orderId": cart.OrderID.Hex(),
				"merchant": cart.Merchant.Hex(), "amount": cart.Amount.String(), "itemsHash": cart.ItemsHash.Hex(),
				"fulfillBy": fmt.Sprint(cart.FulfillBy), "expiry": fmt.Sprint(cart.Expiry),
			},
		},
	}
	for _, m := range mut {
		m(body)
	}
	// session ops carry no cookie: use a bare client
	return newAPIClient(t, f.base).post("/v1/session/ops", body, nil)
}

func (f *fixture) escrowBalance(t *testing.T) *big.Int {
	t.Helper()
	b, err := f.c.Token.BalanceOf(&bind.CallOpts{Context: context.Background()}, f.dep.Escrow)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f *fixture) onChainSpent(t *testing.T) *big.Int {
	t.Helper()
	task, err := f.vaultB.GetTask(&bind.CallOpts{Context: context.Background()}, f.taskID)
	if err != nil {
		t.Fatal(err)
	}
	return task.Spent
}

type orderItem struct{ OrderKey, OrderID, TaskID, Merchant, Amount, Status string }

func (f *fixture) findOrder(t *testing.T, orderID common.Hash) (orderItem, bool) {
	t.Helper()
	var out struct{ Items []orderItem }
	f.owner1.get("/v1/orders").decode(t, &out)
	for _, o := range out.Items {
		if strings.EqualFold(o.OrderID, orderID.Hex()) {
			return o, true
		}
	}
	return orderItem{}, false
}

func (f *fixture) testPayCartAuto(t *testing.T) {
	escBefore := f.escrowBalance(t)
	cart := f.newCart(t, f.merchant, 3e6)
	f.order1ID = cart.OrderID
	r := f.payCart(t, cart, f.merchantKey, f.sessKey)
	if r.Status != 200 {
		t.Fatalf("payCart 3e6: %s", r)
	}
	var tx txResp
	r.decode(t, &tx)
	waitSessionTx(t, f.base, tx.ID) // the agent polls without a cookie
	// An owner op's id is not visible on the session endpoint.
	if g := newAPIClient(t, f.base).get("/v1/session/txs/" + f.txIDs["setRules"]); g.Status != 404 {
		t.Fatalf("GET /v1/session/txs/{owner op}: %s, want 404", g)
	}
	if got, want := new(big.Int).Sub(f.escrowBalance(t), escBefore), big.NewInt(3e6); got.Cmp(want) != 0 {
		t.Fatalf("escrow balance delta = %s, want %s", got, want)
	}
	if s := f.onChainSpent(t); s.Int64() != 3e6 {
		t.Fatalf("on-chain task spent = %s, want 3000000", s)
	}
	var o orderItem
	eventually(t, 30*time.Second, "order indexed", func() bool {
		var ok bool
		o, ok = f.findOrder(t, cart.OrderID)
		return ok
	})
	if o.Status != "created" || o.Amount != "3000000" || !strings.EqualFold(o.Merchant, f.merchant.Hex()) ||
		!strings.EqualFold(o.TaskID, f.taskID.Hex()) {
		t.Fatalf("order = %+v, want created / 3000000 / merchant / task", o)
	}
	eventually(t, 30*time.Second, "GET /v1/tasks/{id} spent == 3000000", func() bool {
		var tv struct{ Spent string }
		f.owner1.get("/v1/tasks/"+f.taskID.Hex()).decode(t, &tv)
		return tv.Spent == "3000000"
	})
}

type approvalItem struct {
	ID                                uint64
	TaskID, OrderID, Merchant, Amount string
	Status                            string
}

func (f *fixture) approvals(t *testing.T, status string) []approvalItem {
	t.Helper()
	var out struct{ Items []approvalItem }
	r := f.owner1.get("/v1/approvals?status=" + status)
	if r.Status != 200 {
		t.Fatalf("GET /v1/approvals: %s", r)
	}
	r.decode(t, &out)
	return out.Items
}

func (f *fixture) testPayCartApproval(t *testing.T) {
	escBefore := f.escrowBalance(t)
	cart := f.newCart(t, f.merchant, 8e6)
	f.order2ID = cart.OrderID
	r := f.payCart(t, cart, f.merchantKey, f.sessKey)
	if r.Status != 200 {
		t.Fatalf("payCart 8e6: %s", r)
	}
	var tx txResp
	r.decode(t, &tx)
	waitSessionTx(t, f.base, tx.ID)

	var pending approvalItem
	eventually(t, 30*time.Second, "pending approval indexed", func() bool {
		for _, a := range f.approvals(t, "pending") {
			if strings.EqualFold(a.OrderID, cart.OrderID.Hex()) {
				pending = a
				return true
			}
		}
		return false
	})
	if pending.Amount != "8000000" || !strings.EqualFold(pending.Merchant, f.merchant.Hex()) || pending.Status != "pending" {
		t.Fatalf("pending approval = %+v", pending)
	}
	if got := f.escrowBalance(t); got.Cmp(escBefore) != 0 {
		t.Fatalf("escrow balance moved %s -> %s while approval is pending", escBefore, got)
	}
	if o, ok := f.findOrder(t, cart.OrderID); ok {
		t.Fatalf("order exists before approval: %+v", o)
	}
	f.approvalID = pending.ID

	f.ownerOp(t, "approve", map[string]any{"id": fmt.Sprint(pending.ID)})
	if got, want := new(big.Int).Sub(f.escrowBalance(t), escBefore), big.NewInt(8e6); got.Cmp(want) != 0 {
		t.Fatalf("escrow delta after approve = %s, want %s", got, want)
	}
	var o orderItem
	eventually(t, 30*time.Second, "order created after approval", func() bool {
		var ok bool
		o, ok = f.findOrder(t, cart.OrderID)
		return ok
	})
	if o.Status != "created" || o.Amount != "8000000" {
		t.Fatalf("order after approve = %+v", o)
	}
	eventually(t, 30*time.Second, "approval status approved", func() bool {
		for _, a := range f.approvals(t, "approved") {
			if a.ID == pending.ID {
				return true
			}
		}
		return false
	})
	want := f.onChainSpent(t)
	eventually(t, 30*time.Second, "API task spent == chain spent", func() bool {
		var tv struct{ Spent string }
		f.owner1.get("/v1/tasks/"+f.taskID.Hex()).decode(t, &tv)
		return tv.Spent == want.String()
	})
	if want.Int64() != 11e6 {
		t.Fatalf("on-chain spent after both carts = %s, want 11000000", want)
	}
}

func (f *fixture) relayerNonce(t *testing.T) uint64 {
	t.Helper()
	n, err := f.eth.PendingNonceAt(context.Background(), f.rl.Address())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) testBlocked(t *testing.T) {
	escBefore := f.escrowBalance(t)
	nonceBefore := f.relayerNonce(t)

	f.sub(t, "non_allowlisted_merchant", func(t *testing.T) {
		cart := f.newCart(t, f.merchant2, 1e6)
		r := f.payCart(t, cart, f.merchant2Key, f.sessKey)
		var p problemResp
		_ = json.Unmarshal(r.Body, &p)
		if r.Status != 422 || p.ErrorName != "NotAllowedPayee" ||
			!strings.HasPrefix(r.Header.Get("Content-Type"), "application/problem+json") {
			t.Fatalf("payCart to non-allowlisted merchant: %s (content-type %q), want 422 problem+json errorName=NotAllowedPayee",
				r, r.Header.Get("Content-Type"))
		}
		if p.TxID != "" {
			if g := newAPIClient(t, f.base).get("/v1/session/txs/" + p.TxID); g.Status == 200 {
				var tx txResp
				g.decode(t, &tx)
				if tx.Status == "mined" || tx.TxHash != nil {
					t.Fatalf("blocked cart produced a mined tx: %+v", tx)
				}
			}
		}
	})
	f.sub(t, "wrong_session_key", func(t *testing.T) {
		cart := f.newCart(t, f.merchant, 1e6)
		r := f.payCart(t, cart, f.merchantKey, f.attackerKey) // session signature from the wrong key
		var p problemResp
		_ = json.Unmarshal(r.Body, &p)
		if r.Status != 403 || p.Title != "ErrBadSigner" || p.Type != "urn:errand:problem:bad-signer" {
			t.Fatalf("payCart signed by wrong session key: %s, want 403 ErrBadSigner (urn:errand:problem:bad-signer)", r)
		}
	})
	f.sub(t, "unrecoverable_signature", func(t *testing.T) {
		cart := f.newCart(t, f.merchant, 1e6)
		r := f.payCart(t, cart, f.merchantKey, f.sessKey, func(b map[string]any) { b["signature"] = hexSig(make([]byte, 65)) })
		if r.Status != 400 {
			t.Fatalf("payCart with an unrecoverable signature: %s, want 400", r)
		}
	})
	f.sub(t, "nothing_relayed", func(t *testing.T) {
		if got := f.relayerNonce(t); got != nonceBefore {
			t.Fatalf("relayer account nonce moved %d -> %d: a blocked op was relayed", nonceBefore, got)
		}
		if got := f.escrowBalance(t); got.Cmp(escBefore) != 0 {
			t.Fatalf("escrow balance moved %s -> %s", escBefore, got)
		}
	})
}

// ---------------------------------------------------------------- cross-owner

func (f *fixture) testCrossOwner(t *testing.T) {
	a := f.attacker
	// the attacker needs a vault of its own so that rejections come from the signer check
	r := a.post("/v1/vault", "{}", nil)
	if r.Status != 200 {
		t.Fatalf("attacker POST /v1/vault: %s", r)
	}
	var cv struct{ Tx *txResp }
	r.decode(t, &cv)
	if cv.Tx != nil {
		a.waitTx(cv.Tx.ID)
	}

	for name, id := range f.txIDs {
		if g := a.get("/v1/txs/" + id); g.Status != 404 {
			t.Fatalf("attacker GET /v1/txs/{%s tx}: %s, want 404", name, g)
		}
	}
	if g := a.get("/v1/txs/" + "00000000-0000-0000-0000-000000000000"); g.Status != 404 {
		t.Fatalf("attacker GET unknown tx: %s, want 404", g)
	}
	// replay of the owner's signed, already used op by the attacker
	before := f.relayerNonce(t)
	rr := a.post("/v1/vault/ops", f.relayBody["setPayee"], map[string]string{"Idempotency-Key": "attacker-replay"})
	if rr.Status != 403 {
		t.Fatalf("attacker replays owner's signed setPayee: %s, want 403 (ErrBadSigner)", rr)
	}
	if got := f.relayerNonce(t); got != before {
		t.Fatalf("relayer nonce moved %d -> %d on a rejected cross-owner op", before, got)
	}
	// the owner's own tasks are invisible to the attacker
	var tasks struct{ Items []struct{ TaskID string } }
	g := a.get("/v1/tasks")
	if g.Status != 200 {
		t.Fatalf("attacker GET /v1/tasks: %s", g)
	}
	g.decode(t, &tasks)
	for _, it := range tasks.Items {
		if strings.EqualFold(it.TaskID, f.taskID.Hex()) {
			t.Fatalf("attacker sees owner's task %s", it.TaskID)
		}
	}
	if g := a.get("/v1/tasks/" + f.taskID.Hex()); g.Status != 404 {
		t.Fatalf("attacker GET /v1/tasks/{owner task}: %s, want 404", g)
	}
	for _, path := range []string{"/v1/orders", "/v1/approvals", "/v1/payees"} {
		var out struct{ Items []json.RawMessage }
		g := a.get(path)
		g.decode(t, &out)
		if g.Status != 200 || len(out.Items) != 0 || strings.Contains(strings.ToLower(string(g.Body)), strings.ToLower(f.merchant.Hex())) {
			t.Fatalf("attacker GET %s must be an empty list without owner data: %s", path, g)
		}
	}
}

// testReplayUsedOp: the owner re-posting an already executed signed op under a
// fresh Idempotency-Key must be rejected by the contract simulation (NonceUsed).
func (f *fixture) testReplayUsedOp(t *testing.T) {
	before := f.relayerNonce(t)
	r := f.owner1.post("/v1/vault/ops", f.relayBody["setPayee"], map[string]string{"Idempotency-Key": "owner-replay-fresh-key"})
	var p problemResp
	_ = json.Unmarshal(r.Body, &p)
	if r.Status != 422 || p.ErrorName != "NonceUsed" {
		t.Fatalf("owner replays used signed op: %s, want 422 errorName NonceUsed", r)
	}
	if got := f.relayerNonce(t); got != before {
		t.Fatalf("relayer nonce moved %d -> %d on a replayed used op", before, got)
	}
}

// ---------------------------------------------------------------- idempotency

func (f *fixture) testIdempotency(t *testing.T) {
	before := f.relayerNonce(t)
	r := f.owner1.post("/v1/vault/ops", f.relayBody["setPayee"], map[string]string{"Idempotency-Key": f.relayKey["setPayee"]})
	if r.Status != 200 {
		t.Fatalf("replayed relay: %s", r)
	}
	var tx txResp
	r.decode(t, &tx)
	if tx.ID != f.txIDs["setPayee"] {
		t.Fatalf("replay returned tx %s, want the original %s", tx.ID, f.txIDs["setPayee"])
	}
	if got := f.relayerNonce(t); got != before {
		t.Fatalf("relayer nonce moved %d -> %d on an idempotent replay", before, got)
	}
	// same key, different payload
	p := f.prepareOp(t, f.owner1, "setPaused", map[string]any{"paused": false})
	r2, _, _ := f.relayOp(t, f.owner1, f.ownerKey, p, f.relayKey["setPayee"])
	if r2.Status != 409 {
		t.Fatalf("same key, different body: %s, want 409", r2)
	}
	if got := f.relayerNonce(t); got != before {
		t.Fatalf("relayer nonce moved %d -> %d on a conflicting replay", before, got)
	}
}

// ---------------------------------------------------------------- SSE

func (f *fixture) testSSE(t *testing.T) {
	order := []string{"TaskCreated", "CartPaid", "ApprovalRequested", "ApprovalResolved"}
	// names in order as a subsequence
	inOrder := func(evs []sseEvent) bool {
		i := 0
		for _, e := range evs {
			if i < len(order) && e.Name == order[i] {
				i++
			}
		}
		return i == len(order)
	}
	var evs []sseEvent
	eventually(t, 30*time.Second, "SSE received TaskCreated, CartPaid, ApprovalRequested, ApprovalResolved in order", func() bool {
		evs = f.sse.snapshot()
		return inOrder(evs)
	})
	names := make([]string, len(evs))
	for i, e := range evs {
		names[i] = e.Name
		if i > 0 && !idLess(evs[i-1].ID, e.ID) {
			t.Fatalf("event ids not strictly increasing: %s (%s) then %s (%s)", evs[i-1].ID, evs[i-1].Name, e.ID, e.Name)
		}
		var d struct{ ID, Name string }
		if err := json.Unmarshal(e.Data, &d); err != nil || d.ID != e.ID || d.Name != e.Name {
			t.Fatalf("event %d: data %s does not match id/event lines (%s/%s)", i, e.Data, e.ID, e.Name)
		}
	}
	t.Logf("SSE events: %v", names)
	if err := f.sse.streamErr(); err != nil {
		t.Fatalf("stream error: %v", err)
	}

	var created string
	createdIdx := -1
	for i, e := range evs {
		if e.Name == "TaskCreated" {
			created, createdIdx = e.ID, i
			break
		}
	}
	want := evs[createdIdx+1:]
	// the REST event log agrees with the stream (same ids, same order)
	var rest struct{ Items []struct{ ID, Name string } }
	f.owner1.get("/v1/events?after="+created+"&limit=500").decode(t, &rest)
	if len(rest.Items) < len(want) {
		t.Fatalf("GET /v1/events after %s has %d items, stream saw %d", created, len(rest.Items), len(want))
	}
	for i, w := range want {
		if rest.Items[i].ID != w.ID || rest.Items[i].Name != w.Name {
			t.Fatalf("GET /v1/events[%d] = %s/%s, stream saw %s/%s", i, rest.Items[i].ID, rest.Items[i].Name, w.ID, w.Name)
		}
	}

	// reconnect with Last-Event-ID = TaskCreated: replay starts right after it, no duplicates
	re := f.openSSE(t, f.owner1, created)
	var got []sseEvent
	eventually(t, 30*time.Second, "replay delivers the missed events", func() bool {
		got = re.snapshot()
		return len(got) >= len(want)
	})
	// quiescence: after one more API round-trip nothing extra (e.g. a duplicate) has arrived
	_ = f.owner1.get("/v1/events?limit=1")
	if got := re.snapshot(); len(got) != len(want) {
		t.Fatalf("replay delivered %d events, want exactly %d", len(got), len(want))
	}
	ids := map[string]bool{}
	for i, e := range got {
		if ids[e.ID] {
			t.Fatalf("replay delivered %s twice", e.ID)
		}
		ids[e.ID] = true
		if i < len(want) && (e.ID != want[i].ID || e.Name != want[i].Name) {
			t.Fatalf("replay[%d] = %s/%s, want %s/%s", i, e.ID, e.Name, want[i].ID, want[i].Name)
		}
		if i > 0 && !idLess(got[i-1].ID, e.ID) {
			t.Fatalf("replay ids not increasing at %d: %s then %s", i, got[i-1].ID, e.ID)
		}
	}
	if len(got) > 0 && got[0].ID == created {
		t.Fatal("replay repeated the Last-Event-ID event itself")
	}
	// bad Last-Event-ID is a 400
	if r := f.owner1.do(http.MethodGet, "/v1/stream", nil, map[string]string{"Last-Event-ID": "nonsense"}); r.Status != 400 {
		t.Fatalf("bad Last-Event-ID: %s, want 400", r)
	}
	// the stream is owner-scoped: no cookie, no stream
	if r := newAPIClient(t, f.base).get("/v1/stream"); r.Status != 401 {
		t.Fatalf("stream without cookie: %s, want 401", r)
	}
}

// testSSEStartsLive: docs/api.md says a stream opened without Last-Event-ID
// "starts live"; events already committed at connect time must not be sent.
// KNOWN PRODUCT BUG (see task-8 report): api/sse.go uses LogIndex math.MaxUint32
// as the baseline and core/store/index.go ListEvents does int32(after.LogIndex),
// which wraps to -1, so every event of the cursor block is replayed.
func (f *fixture) testSSEStartsLive(t *testing.T) {
	c := newAPIClient(t, f.base)
	// relay runs one owner op to mined under its own idempotency key.
	relay := func(key string) {
		t.Helper()
		p := f.prepareOp(t, f.owner1, "setPayee", map[string]any{"payee": f.merchant.Hex(), "allowed": true})
		r, _, _ := f.relayOp(t, f.owner1, f.ownerKey, p, key)
		if r.Status != 200 {
			t.Fatalf("op %s: %s", key, r)
		}
		var tx txResp
		r.decode(t, &tx)
		f.owner1.waitTx(tx.ID)
	}
	// Make the indexer cursor block contain an event of the owner's vault.
	relay("e2e-sse-live-history")
	var cursor uint64
	eventually(t, 30*time.Second, "indexer cursor block holds the owner's latest event", func() bool {
		var h struct {
			Head    uint64
			Indexed *uint64
		}
		c.get("/healthz").decode(t, &h)
		if h.Indexed == nil || *h.Indexed < h.Head {
			return false
		}
		var ev struct{ Items []struct{ Block uint64 } }
		f.owner1.get("/v1/events?limit=500").decode(t, &ev)
		if len(ev.Items) == 0 || ev.Items[len(ev.Items)-1].Block != *h.Indexed {
			return false
		}
		cursor = *h.Indexed
		return true
	})

	s := f.openSSE(t, f.owner1, "")
	relay("e2e-sse-live-trigger") // one new event; wait until it is delivered live
	eventually(t, 30*time.Second, "stream delivers an event newer than the cursor", func() bool {
		for _, e := range s.snapshot() {
			if b, _, ok := parseEventID(e.ID); ok && b > cursor {
				return true
			}
		}
		return false
	})
	var stale []string
	for _, e := range s.snapshot() {
		if b, _, ok := parseEventID(e.ID); ok && b <= cursor {
			stale = append(stale, e.ID+" "+e.Name)
		}
	}
	if len(stale) > 0 {
		t.Errorf("stream without Last-Event-ID replayed history committed at or before the cursor (block %d): %v", cursor, stale)
	}
}

// ---------------------------------------------------------------- healthz

func (f *fixture) testHealthz(t *testing.T) {
	c := newAPIClient(t, f.base)
	var h struct {
		ChainID uint64
		Head    uint64
		Indexed *uint64
		Relayer string
	}
	eventually(t, 30*time.Second, "healthz: indexed within 1 block of head", func() bool {
		r := c.get("/healthz")
		if r.Status != 200 {
			t.Fatalf("GET /healthz: %s", r)
		}
		h.Indexed = nil
		r.decode(t, &h)
		return h.Indexed != nil && int64(h.Head)-int64(*h.Indexed) <= 1
	})
	if h.ChainID != chaintest.ChainID || !strings.EqualFold(h.Relayer, f.rl.Address().Hex()) {
		t.Fatalf("healthz = %+v, want chainId %d relayer %s", h, chaintest.ChainID, f.rl.Address())
	}
	if strings.Contains(string(c.get("/healthz").Body), "ac0974bec39a") {
		t.Fatal("healthz leaks key material")
	}
}

// ---------------------------------------------------------------- limits

// signPrepared signs a prepare response for vault with key and returns the relay body.
func signPrepared(t *testing.T, vault common.Address, key *ecdsa.PrivateKey, p prepareResp) []byte {
	t.Helper()
	data, err := hexutil.Decode(p.Data)
	if err != nil {
		t.Fatal(err)
	}
	nonce, _ := new(big.Int).SetString(p.Nonce, 10)
	var deadline uint64
	if _, err := fmt.Sscanf(p.Deadline, "%d", &deadline); err != nil {
		t.Fatal(err)
	}
	digest, err := eip712.OwnerOpDigest(eip712.VaultDomain(chaintest.ChainID, vault), data, nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := eip712.Sign(digest, key)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"data": p.Data, "nonce": p.Nonce, "deadline": p.Deadline, "signature": hexSig(sig)})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func prepareRaw(t *testing.T, c *apiClient, op string, params any) prepareResp {
	t.Helper()
	r := c.post("/v1/vault/ops/prepare", map[string]any{"op": op, "params": params}, nil)
	if r.Status != 200 {
		t.Fatalf("prepare %s: %s", op, r)
	}
	var p prepareResp
	r.decode(t, &p)
	return p
}

// ownerLimitedType is the problem type of the per-owner limiter (the per-IP
// and per-task limiters have their own types).
const ownerLimitedType = "urn:errand:problem:rate-limited-owner"

// testOwnerRateLimit: owner POSTs that reach the relayer are limited per owner
// (bucket of 20, refill 1 per 3 s, shared by POST /v1/vault and POST
// /v1/vault/ops). It runs on a dedicated server (fresh per-IP and per-owner
// buckets) with a dedicated owner, so other subtests cannot interfere.
func (f *fixture) testOwnerRateLimit(t *testing.T) {
	base := f.startServer(t, nil)
	key := newKey(t)
	c := newAPIClient(t, base)
	c.login(key, chaintest.ChainID)
	consumed := 0 // owner-bucket tokens spent deliberately so far

	r := c.post("/v1/vault", "{}", nil)
	consumed++
	var cv struct {
		Vault string
		Tx    *txResp
	}
	r.decode(t, &cv)
	if r.Status != 200 || cv.Tx == nil {
		t.Fatalf("POST /v1/vault: %s", r)
	}
	c.waitTx(cv.Tx.ID)
	vault := common.HexToAddress(cv.Vault)

	// the first relay executes; every later replay of it is rejected by simulation (NonceUsed)
	bodyA := signPrepared(t, vault, key, prepareRaw(t, c, "setPaused", map[string]any{"paused": false}))
	first := c.post("/v1/vault/ops", bodyA, map[string]string{"Idempotency-Key": "rl-0"})
	consumed++
	if first.Status != 200 {
		t.Fatalf("first relay: %s", first)
	}
	var tx txResp
	first.decode(t, &tx)
	c.waitTx(tx.ID)

	start := time.Now()
	firstIdx, n429 := -1, 0
	var elapsedAtFirst time.Duration
	for i := 0; i < 25; i++ {
		r := c.post("/v1/vault/ops", bodyA, map[string]string{"Idempotency-Key": fmt.Sprintf("rl-%d", i+1)})
		var p problemResp
		_ = json.Unmarshal(r.Body, &p)
		if r.Status == 429 {
			if firstIdx < 0 {
				firstIdx, elapsedAtFirst = i, time.Since(start)
			}
			n429++
			if p.Type != ownerLimitedType || r.Header.Get("Retry-After") == "" {
				t.Fatalf("attempt %d: 429 is not the OWNER limit with Retry-After: %s (Retry-After %q)", i, r, r.Header.Get("Retry-After"))
			}
			continue
		}
		if firstIdx >= 0 {
			t.Fatalf("attempt %d: %d after the limit was hit at attempt %d", i, r.Status, firstIdx)
		}
		if r.Status != 422 || p.ErrorName != "NonceUsed" {
			t.Fatalf("attempt %d (before the limit): %s, want 422 NonceUsed", i, r)
		}
	}
	// first 429 after (20 - consumed) free attempts, plus at most one refill per 3 s elapsed
	lo := 20 - consumed
	hi := lo + int((elapsedAtFirst+3*time.Second-1)/(3*time.Second))
	if firstIdx < lo || firstIdx > hi || n429 != 25-firstIdx {
		t.Fatalf("first 429 at attempt %d (%d x 429), want in [%d, %d] after %s", firstIdx, n429, lo, hi, elapsedAtFirst)
	}

	// A valid, freshly signed op over the limit is refused and NOT relayed; once a token refills the same op relays and mines.
	bodyB := signPrepared(t, vault, key, prepareRaw(t, c, "setPaused", map[string]any{"paused": false})) // prepare has its own bucket
	nonceBefore := f.relayerNonce(t)
	// the bucket may have refilled one token since the loop; a valid op is the only thing that can use it
	eventuallyPost := func() resp { return c.post("/v1/vault/ops", bodyB, map[string]string{"Idempotency-Key": "rl-fresh"}) }
	limited := eventuallyPost()
	if limited.Status == 200 {
		// a refilled token let it through (slow run): exhaust again with a second fresh op below
		var tx txResp
		limited.decode(t, &tx)
		c.waitTx(tx.ID)
		bodyB = signPrepared(t, vault, key, prepareRaw(t, c, "setPaused", map[string]any{"paused": false}))
		nonceBefore = f.relayerNonce(t)
		limited = eventuallyPost()
	}
	var pb problemResp
	_ = json.Unmarshal(limited.Body, &pb)
	if limited.Status != 429 || pb.Type != ownerLimitedType {
		t.Fatalf("fresh valid op over the owner limit: %s, want 429 owner limit", limited)
	}
	if got := f.relayerNonce(t); got != nonceBefore {
		t.Fatalf("relayer nonce moved %d -> %d for a rate-limited valid op", nonceBefore, got)
	}
	var out resp
	eventually(t, 20*time.Second, "limit recovers and the same signed op relays", func() bool {
		out = eventuallyPost()
		return out.Status != 429
	})
	if out.Status != 200 {
		t.Fatalf("op after the limit recovered: %s, want 200", out)
	}
	var tx2 txResp
	out.decode(t, &tx2)
	c.waitTx(tx2.ID)
	if got := f.relayerNonce(t); got != nonceBefore+1 {
		t.Fatalf("relayer nonce = %d after the recovered op, want %d", got, nonceBefore+1)
	}
	// other owners are unaffected
	if r := f.owner1.get("/v1/vault"); r.Status != 200 {
		t.Fatalf("owner1 affected by another owner's limit: %s", r)
	}
}

// testDailyCaps proves the cap boundary. The caps are api.Deps.Config fields, so
// extra servers over the same real dependencies are started with a cap one
// above the current database count: the first request is accepted and mines,
// the next is refused with 429 and nothing is relayed.
func (f *fixture) testDailyCaps(t *testing.T) {
	ctx := context.Background()
	count := func(kind string) int {
		n, err := f.st.CountRelayTxs(ctx, time.Now().Add(-24*time.Hour), kind)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	f.sub(t, "vault_cap", func(t *testing.T) {
		base := f.startServer(t, func(c *config.Config) { c.MaxVaultsPerDay = uint64(count("createVault") + 1) })
		okKey, capKey := newKey(t), newKey(t)
		a, b := newAPIClient(t, base), newAPIClient(t, base)
		a.login(okKey, chaintest.ChainID)
		b.login(capKey, chaintest.ChainID)

		r := a.post("/v1/vault", "{}", nil)
		var cv struct{ Tx *txResp }
		r.decode(t, &cv)
		if r.Status != 200 || cv.Tx == nil {
			t.Fatalf("first vault under the cap: %s", r)
		}
		a.waitTx(cv.Tx.ID)
		if _, deployed, err := f.c.VaultOf(ctx, addrOf(okKey)); err != nil || !deployed {
			t.Fatalf("first vault not deployed (deployed=%v err=%v)", deployed, err)
		}

		nonceBefore := f.relayerNonce(t)
		r = b.post("/v1/vault", "{}", nil)
		var p problemResp
		_ = json.Unmarshal(r.Body, &p)
		if r.Status != 429 || p.Type != "urn:errand:problem:daily-vault-cap" || r.Header.Get("Retry-After") == "" {
			t.Fatalf("second vault over the cap: %s, want 429 daily-vault-cap with Retry-After", r)
		}
		if _, deployed, err := f.c.VaultOf(ctx, addrOf(capKey)); err != nil || deployed {
			t.Fatalf("vault deployed despite the cap (deployed=%v err=%v)", deployed, err)
		}
		if got := f.relayerNonce(t); got != nonceBefore {
			t.Fatalf("relayer nonce moved %d -> %d while capped", nonceBefore, got)
		}
		// An owner whose vault exists is not subject to the cap.
		r = a.post("/v1/vault", "{}", nil)
		cv.Tx = nil
		r.decode(t, &cv)
		if r.Status != 200 || cv.Tx != nil {
			t.Fatalf("existing vault at the cap: %s, want 200 with tx null", r)
		}
	})
	f.sub(t, "relay_cap", func(t *testing.T) {
		base := f.startServer(t, func(c *config.Config) { c.MaxRelaysPerDay = uint64(count("") + 1) })
		c := newAPIClient(t, base)
		c.login(f.ownerKey, chaintest.ChainID)

		p1 := f.prepareOp(t, c, "setPaused", map[string]any{"paused": false})
		r, _, _ := f.relayOp(t, c, f.ownerKey, p1, "cap-relay-1")
		var tx txResp
		r.decode(t, &tx)
		if r.Status != 200 {
			t.Fatalf("first relay under the cap: %s", r)
		}
		c.waitTx(tx.ID)

		nonceBefore := f.relayerNonce(t)
		p2 := f.prepareOp(t, c, "setPaused", map[string]any{"paused": false})
		r, _, _ = f.relayOp(t, c, f.ownerKey, p2, "cap-relay-2")
		var pb problemResp
		_ = json.Unmarshal(r.Body, &pb)
		if r.Status != 429 || pb.Type != "urn:errand:problem:daily-relay-cap" || r.Header.Get("Retry-After") == "" {
			t.Fatalf("second relay over the cap: %s, want 429 daily-relay-cap with Retry-After", r)
		}
		if got := f.relayerNonce(t); got != nonceBefore {
			t.Fatalf("relayer nonce moved %d -> %d while capped", nonceBefore, got)
		}
	})
}
