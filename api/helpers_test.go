package api_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"
	"github.com/spruceid/siwe-go"

	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

const (
	origin = "https://app.errand.test"
	secret = "0123456789abcdef0123456789abcdef"
)

// clock is a settable fake clock.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// fakeStore implements api.Store in memory.
type fakeStore struct {
	mu        sync.Mutex
	nonces    map[string]*nonceRow
	vaults    map[common.Address]store.Vault // by owner
	tasks     []store.Task
	approvals []store.Approval
	orders    []store.Order
	payees    []store.Payee
	channels  []store.Channel
	events    []store.Event
	txs       map[uuid.UUID]store.RelayTx
	cursor    int64
	counts    map[string]int // CountRelayTxs result by kind ("" = all)
	countErr  error
}

type nonceRow struct {
	exp  time.Time
	used bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{nonces: map[string]*nonceRow{}, vaults: map[common.Address]store.Vault{}, txs: map[uuid.UUID]store.RelayTx{}}
}

func (f *fakeStore) CreateNonce(_ context.Context, n string, exp time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nonces[n] = &nonceRow{exp: exp}
	return nil
}

func (f *fakeStore) ConsumeNonce(_ context.Context, n string, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.nonces[n]
	if !ok || r.used || !r.exp.After(now) {
		return false, nil
	}
	r.used = true
	return true, nil
}

func (f *fakeStore) IndexCursor(context.Context) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cursor, f.cursor != 0, nil
}

func (f *fakeStore) VaultByOwner(_ context.Context, o common.Address) (store.Vault, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if v, ok := f.vaults[o]; ok {
		return v, nil
	}
	return store.Vault{}, store.ErrNotFound
}

func (f *fakeStore) ListEvents(_ context.Context, v common.Address, after store.EventPos, limit int) ([]store.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Event
	for _, e := range f.events {
		if e.Vault == nil || *e.Vault != v {
			continue
		}
		// Mirror Postgres: events.log_index is int32 and ListEvents binds int32(after.LogIndex).
		ei, ai := int32(e.LogIndex), int32(after.LogIndex)
		if e.Block < after.Block || (e.Block == after.Block && ei <= ai) {
			continue
		}
		out = append(out, e)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeStore) addEvent(e store.Event) {
	f.mu.Lock()
	f.events = append(f.events, e)
	f.mu.Unlock()
}

func (f *fakeStore) ListTasks(_ context.Context, v common.Address) ([]store.Task, error) {
	var out []store.Task
	for _, t := range f.tasks {
		if t.Vault == v {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) ListApprovals(_ context.Context, v common.Address) ([]store.Approval, error) {
	var out []store.Approval
	for _, t := range f.approvals {
		if t.Vault == v {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) ListOrders(_ context.Context, v common.Address) ([]store.Order, error) {
	var out []store.Order
	for _, t := range f.orders {
		if t.Buyer == v {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) ListPayees(_ context.Context, v common.Address) ([]store.Payee, error) {
	var out []store.Payee
	for _, t := range f.payees {
		if t.Vault == v {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) ListChannels(_ context.Context, v common.Address) ([]store.Channel, error) {
	var out []store.Channel
	for _, t := range f.channels {
		if t.Vault != nil && *t.Vault == v {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) GetRelayTx(_ context.Context, id uuid.UUID) (store.RelayTx, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.txs[id]; ok {
		return t, nil
	}
	return store.RelayTx{}, store.ErrNotFound
}

// fakeVaults implements api.VaultService and records calls.
type fakeVaults struct {
	mu        sync.Mutex
	ownerReqs []vaultops.OwnerOpRequest
	sessReqs  []vaultops.SessionOpRequest
	prepared  [][]byte
	ensured   []common.Address

	relayRes  relayer.Result
	relayErr  error
	sessRes   relayer.Result
	sessErr   error
	prepErr   error
	ensureRes relayer.Result
	ensureErr error
	panicOn   bool
}

func (f *fakeVaults) EnsureVault(_ context.Context, o common.Address) (common.Address, relayer.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensured = append(f.ensured, o)
	if f.panicOn {
		panic("kaboom secret-detail")
	}
	return vaultFor(o), f.ensureRes, f.ensureErr
}

func (f *fakeVaults) PrepareOwnerOp(_ context.Context, _ common.Address, data []byte) (json.RawMessage, *big.Int, uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prepared = append(f.prepared, data)
	if f.prepErr != nil {
		return nil, nil, 0, f.prepErr
	}
	return json.RawMessage(`{"primaryType":"OwnerOp"}`), big.NewInt(77), 1893456000, nil
}

func (f *fakeVaults) RelayOwnerOp(_ context.Context, r vaultops.OwnerOpRequest) (relayer.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ownerReqs = append(f.ownerReqs, r)
	return f.relayRes, f.relayErr
}

func (f *fakeVaults) RelaySessionOp(_ context.Context, r vaultops.SessionOpRequest) (relayer.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessReqs = append(f.sessReqs, r)
	return f.sessRes, f.sessErr
}

func (f *fakeVaults) sessionCalls() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.sessReqs) }

// vaultFor derives a deterministic fake vault address for an owner.
func vaultFor(o common.Address) common.Address {
	return common.BytesToAddress(crypto.Keccak256([]byte("vault"), o.Bytes()))
}

// fakeChain reports every owner's vault as deployed unless undeployed is set.
type fakeChain struct{ undeployed *atomic.Bool }

func (fakeChain) Head(context.Context) (uint64, error) { return 1234, nil }
func (f fakeChain) VaultOf(_ context.Context, o common.Address) (common.Address, bool, error) {
	return vaultFor(o), f.undeployed == nil || !f.undeployed.Load(), nil
}

func (fakeChain) VaultBalances(context.Context, common.Address) (*big.Int, *big.Int, error) {
	return big.NewInt(5_000_000), big.NewInt(2_000_000), nil
}

// fakeEvents implements api.EventSource.
type fakeEvents struct {
	mu   sync.Mutex
	subs []chan store.Event
	// preload is pushed into every new subscription right after it is created.
	preload func(n int, ch chan store.Event)
}

func (f *fakeEvents) Subscribe() (<-chan store.Event, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan store.Event, 64)
	f.subs = append(f.subs, ch)
	if f.preload != nil {
		f.preload(len(f.subs), ch)
	}
	return ch, func() {}
}

func (f *fakeEvents) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.subs) }
func (f *fakeEvents) sub(i int) chan store.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.subs[i]
}

// env bundles a router with its fakes.
type env struct {
	h      http.Handler
	clock  *clock
	store  *fakeStore
	vaults *fakeVaults
	events *fakeEvents
	chain  fakeChain
	cfg    config.Config
}

func newEnv(t *testing.T, mut ...func(*config.Config, *api.Deps)) *env {
	t.Helper()
	e := &env{
		clock:  &clock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)},
		store:  newFakeStore(),
		vaults: &fakeVaults{},
		events: &fakeEvents{},
		chain:  fakeChain{undeployed: new(atomic.Bool)},
		cfg:    config.Config{ChainID: 44005, PublicOrigin: origin, SessionSecret: secret},
	}
	d := api.Deps{
		Vaults: e.vaults, Store: e.store, Chain: e.chain, Events: e.events,
		RelayerAddress: common.HexToAddress("0x00000000000000000000000000000000000000aa"),
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:            e.clock.Now, HeartbeatInterval: 15 * time.Second,
	}
	for _, m := range mut {
		m(&e.cfg, &d)
	}
	d.Config = e.cfg
	h, err := api.New(d)
	if err != nil {
		t.Fatal(err)
	}
	e.h = h
	return e
}

// call performs a request against the handler.
func (e *env) call(method, path string, body any, mod ...func(*http.Request)) *httptest.ResponseRecorder {
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, m := range mod {
		m(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func withCookie(c *http.Cookie) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(c) }
}

func withHeader(k, v string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(k, v) }
}

func withAddr(a string) func(*http.Request) {
	return func(r *http.Request) { r.RemoteAddr = a }
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
}

type problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	ErrorName string `json:"errorName"`
	Reason    string `json:"reason"`
	RequestID string `json:"requestId"`
}

func wantProblem(t *testing.T, rec *httptest.ResponseRecorder, status int) problem {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content-type = %q, want application/problem+json", ct)
	}
	var p problem
	decode(t, rec, &p)
	if p.Status != status || p.Type == "" || p.Title == "" {
		t.Fatalf("incomplete problem body: %+v", p)
	}
	return p
}

// siweMessage builds and signs an EIP-4361 message.
func siweMessage(t *testing.T, key *ecdsa.PrivateKey, domain, uri, nonce string, chainID int, extra map[string]any, now time.Time) (string, string) {
	t.Helper()
	opts := map[string]any{"chainId": chainID, "issuedAt": now.Format(time.RFC3339), "statement": "Sign in to Errand"}
	for k, v := range extra {
		opts[k] = v
	}
	m, err := siwe.InitMessage(domain, crypto.PubkeyToAddress(key.PublicKey).Hex(), uri, nonce, opts)
	if err != nil {
		t.Fatal(err)
	}
	text := m.String()
	return text, signEIP191(t, key, text)
}

func signEIP191(t *testing.T, key *ecdsa.PrivateKey, text string) string {
	t.Helper()
	h := crypto.Keccak256Hash([]byte("\x19Ethereum Signed Message:\n" + itoa(len(text)) + text))
	sig, err := crypto.Sign(h.Bytes(), key)
	if err != nil {
		t.Fatal(err)
	}
	sig[64] += 27
	return "0x" + common.Bytes2Hex(sig)
}

func itoa(n int) string { return big.NewInt(int64(n)).String() }

func (e *env) nonce(t *testing.T) string {
	t.Helper()
	rec := e.call("GET", "/v1/auth/nonce", nil)
	if rec.Code != 200 {
		t.Fatalf("nonce status %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Nonce string `json:"nonce"`
	}
	decode(t, rec, &out)
	return out.Nonce
}

// login completes the SIWE flow and returns the session cookie.
func (e *env) login(t *testing.T, key *ecdsa.PrivateKey) *http.Cookie {
	t.Helper()
	msg, sig := siweMessage(t, key, "app.errand.test", origin, e.nonce(t), 44005, nil, e.clock.Now())
	rec := e.call("POST", "/v1/auth/verify", map[string]string{"message": msg, "signature": sig})
	if rec.Code != 200 {
		t.Fatalf("verify status %d: %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "errand_session" {
			return c
		}
	}
	t.Fatal("no errand_session cookie")
	return nil
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func addrOf(k *ecdsa.PrivateKey) common.Address { return crypto.PubkeyToAddress(k.PublicKey) }

// registerVault indexes a vault for the key's owner and returns its address.
func (e *env) registerVault(k *ecdsa.PrivateKey) common.Address {
	o := addrOf(k)
	v := vaultFor(o)
	e.store.mu.Lock()
	e.store.vaults[o] = store.Vault{Address: v, Owner: o, DailyLimit: big.NewInt(100), AutoApproveThreshold: big.NewInt(10), CreatedBlock: 3}
	e.store.mu.Unlock()
	return v
}

var errBoom = errors.New("boom: pq: password authentication failed for user errand at 10.0.0.5")

type (
	configT = config.Config
	depsT   = api.Deps
)

func (f *fakeStore) CountRelayTxs(_ context.Context, _ time.Time, kind string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts[kind], f.countErr
}
