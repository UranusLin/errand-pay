package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
)

func TestIPLimiter_ipv6BucketedBy64(t *testing.T) {
	e := newEnv(t)
	for i := range 120 {
		addr := "[2001:db8:aa:bb::" + string(rune('a'+i%6)) + ":" + itoa(i) + "]:1000"
		_ = addr
		a := "[2001:db8:aa:bb:0:0:" + itoa(i/256) + ":" + itoa(i%256) + "]:1000"
		if rec := e.call("GET", "/v1/auth/nonce", nil, withAddr(a)); rec.Code != 200 {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}
	wantProblem(t, e.call("GET", "/v1/auth/nonce", nil, withAddr("[2001:db8:aa:bb:9:9:9:9]:1")), 429)
	if rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("[2001:db8:aa:cc::1]:1")); rec.Code != 200 {
		t.Fatalf("other /64 = %d", rec.Code)
	}
}

func TestRecover_panicBecomes500(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	e.vaults.panicOn = true
	rec := e.call("POST", "/v1/vault", nil, withCookie(c))
	p := wantProblem(t, rec, 500)
	if p.RequestID == "" || strings.Contains(rec.Body.String(), "kaboom") {
		t.Fatalf("body %s", rec.Body.String())
	}
	e.vaults.panicOn = false
	if rec := e.call("GET", "/healthz", nil); rec.Code != 200 {
		t.Fatalf("server unusable after panic: %d", rec.Code)
	}
}

func TestOwnerLimits_beforeService(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	for i := range 20 {
		if rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "k")); rec.Code != 200 {
			t.Fatalf("op %d = %d", i, rec.Code)
		}
	}
	rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "k"))
	wantProblem(t, rec, 429)
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	// POST /v1/vault shares the owner's relay budget.
	wantProblem(t, e.call("POST", "/v1/vault", nil, withCookie(c)), 429)
	if len(e.vaults.ownerReqs) != 20 || len(e.vaults.ensured) != 0 {
		t.Fatalf("service reached while limited: %d ops, %d ensure", len(e.vaults.ownerReqs), len(e.vaults.ensured))
	}
	// Another owner is unaffected.
	c2, _ := e.session(t)
	if rec := e.call("POST", "/v1/vault", nil, withCookie(c2)); rec.Code != 200 {
		t.Fatalf("other owner = %d", rec.Code)
	}
}

func TestOwnerLimits_prepare(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	b := map[string]any{"op": "setPaused", "params": map[string]any{"paused": true}}
	for i := range 60 {
		if rec := e.call("POST", "/v1/vault/ops/prepare", b, withCookie(c)); rec.Code != 200 {
			t.Fatalf("prepare %d = %d", i, rec.Code)
		}
	}
	wantProblem(t, e.call("POST", "/v1/vault/ops/prepare", b, withCookie(c)), 429)
	if len(e.vaults.prepared) != 60 {
		t.Fatalf("prepared = %d", len(e.vaults.prepared))
	}
}

func TestOwnerPosts_ipLimited(t *testing.T) {
	e := newEnv(t)
	b := map[string]any{"op": "setPaused", "params": map[string]any{"paused": true}}
	// 3 owners x 50 prepares = 150 > 120 per IP.
	var limited bool
	for o := range 3 {
		c, _ := e.session(t)
		_ = o
		for range 50 {
			if rec := e.call("POST", "/v1/vault/ops/prepare", b, withCookie(c), withAddr("203.0.113.50:1")); rec.Code == 429 {
				limited = true
			}
		}
	}
	if !limited {
		t.Fatal("per-IP limit did not apply to owner POSTs")
	}
}

func TestDailyCaps(t *testing.T) {
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	t.Run("vault cap", func(t *testing.T) {
		e := newEnv(t, func(c *configT, _ *depsT) { c.MaxVaultsPerDay = 3 })
		e.chain.undeployed.Store(true)
		c, _ := e.session(t)
		e.store.counts = map[string]int{"createVault": 2}
		if rec := e.call("POST", "/v1/vault", nil, withCookie(c)); rec.Code != 200 {
			t.Fatalf("below cap = %d", rec.Code)
		}
		e.store.counts["createVault"] = 3
		p := wantProblem(t, e.call("POST", "/v1/vault", nil, withCookie(c)), 429)
		if !strings.HasSuffix(p.Type, "daily-vault-cap") {
			t.Fatalf("type %q", p.Type)
		}
		if len(e.vaults.ensured) != 1 {
			t.Fatalf("EnsureVault calls = %d, want 1", len(e.vaults.ensured))
		}
	})
	t.Run("relay cap on owner and session ops", func(t *testing.T) {
		e := newEnv(t, func(c *configT, _ *depsT) { c.MaxRelaysPerDay = 10 })
		e.chain.undeployed.Store(true)
		c, _ := e.session(t)
		e.store.counts = map[string]int{"": 10}
		p := wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "k")), 429)
		if !strings.HasSuffix(p.Type, "daily-relay-cap") {
			t.Fatalf("type %q", p.Type)
		}
		wantProblem(t, e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"})), 429)
		wantProblem(t, e.call("POST", "/v1/vault", nil, withCookie(c)), 429)
		if len(e.vaults.ownerReqs)+e.vaults.sessionCalls()+len(e.vaults.ensured) != 0 {
			t.Fatal("service reached over the cap")
		}
		e.store.counts[""] = 9
		e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
		if rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "k")); rec.Code != 200 {
			t.Fatalf("below cap = %d", rec.Code)
		}
	})
	t.Run("defaults", func(t *testing.T) {
		e := newEnv(t)
		e.chain.undeployed.Store(true)
		c, _ := e.session(t)
		e.store.counts = map[string]int{"createVault": 199}
		if rec := e.call("POST", "/v1/vault", nil, withCookie(c)); rec.Code != 200 {
			t.Fatalf("199 of default 200 = %d", rec.Code)
		}
		e.store.counts["createVault"] = 200
		wantProblem(t, e.call("POST", "/v1/vault", nil, withCookie(c)), 429)
	})
}

func TestSessionOps_bucketKeyedBySigner(t *testing.T) {
	e := newEnv(t)
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
	attacker := newKey(t)
	// Third parties know (vault, taskId); their junk signed by another key
	// must not consume the legitimate agent's budget.
	for range 40 {
		rec := e.call("POST", "/v1/session/ops", signedSessionBody(attacker, addrA, h32, map[string]any{"type": "fundHot", "amount": "1"}), withAddr("198.51.100.1:1"))
		if rec.Code != 200 && rec.Code != 429 {
			t.Fatalf("attacker = %d", rec.Code)
		}
	}
	for i := range 30 {
		rec := e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"}), withAddr("198.51.100.2:1"))
		if rec.Code != 200 {
			t.Fatalf("legit request %d = %d: %s", i, rec.Code, rec.Body.String())
		}
	}
	wantProblem(t, e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"}), withAddr("198.51.100.2:1")), 429)
}

func TestSessionOps_unrecoverableSignatureChargesNoBucket(t *testing.T) {
	e := newEnv(t)
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
	junk := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	junk["signature"] = sig65 // v = 0xab: not recoverable
	for range 40 {
		wantProblem(t, e.call("POST", "/v1/session/ops", junk, withAddr("198.51.100.1:1")), 400)
	}
	if e.vaults.sessionCalls() != 0 {
		t.Fatal("junk reached the service")
	}
	for i := range 30 {
		if rec := e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"}), withAddr("198.51.100.2:1")); rec.Code != 200 {
			t.Fatalf("legit %d = %d", i, rec.Code)
		}
	}
}

func TestOrigin_mixedCaseAndDefaultPortNormalised(t *testing.T) {
	e := newEnv(t, func(c *configT, _ *depsT) { c.PublicOrigin = "HTTPS://App.Errand.TEST:443" })
	key := newKey(t)
	e.registerVault(key)
	c := e.login(t, key)
	if rec := e.call("POST", "/v1/vault", nil, withCookie(c), withHeader("Origin", origin)); rec.Code != 200 {
		t.Fatalf("POST with canonical Origin = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := e.call("OPTIONS", "/v1/vault", nil, withHeader("Origin", origin)); rec.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatal("CORS origin not normalised")
	}
}

func TestStream_afterQueryAndIndexBounds(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	for i := uint64(1); i <= 3; i++ {
		e.store.addEvent(ev(v, i, 0))
	}
	// ?after= works like Last-Event-ID; the header wins when both are given.
	cl, _ := openStreamURL(t, e, c, "/v1/stream?after=1:0", "")
	if got := cl.events(2); strings.Join(got, ",") != "2:0,3:0" {
		t.Fatalf("after= replay %v", got)
	}
	cl, _ = openStreamURL(t, e, c, "/v1/stream?after=1:0", "2:0")
	if got := cl.events(1); got[0] != "3:0" {
		t.Fatalf("header must win: %v", got)
	}
	for _, bad := range []string{"1:2147483648", "1:4294967295", "x", "1:-1"} {
		wantProblem(t, e.call("GET", "/v1/stream?after="+bad, nil, withCookie(c)), 400)
		wantProblem(t, e.call("GET", "/v1/stream", nil, withCookie(c), withHeader("Last-Event-ID", bad)), 400)
		wantProblem(t, e.call("GET", "/v1/events?after="+bad, nil, withCookie(c)), 400)
	}
}

func TestStream_eventCommittedBetweenCursorAndSubscribeIsNotLost(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	e.store.cursor = 5
	e.store.addEvent(ev(v, 5, 7)) // at the cursor block: history
	// The indexer commits block 6 after the cursor was read but before (or while) we subscribe,
	// so the live channel never sees it.
	e.events.preload = func(_ int, _ chan store.Event) { e.store.addEvent(ev(v, 6, 0)) }
	cl, _ := openStream(t, e, c, "")
	if got := cl.events(1); got[0] != "6:0" {
		t.Fatalf("got %v, want the event committed after the cursor read", got)
	}
	cl.expectQuiet()
}

func TestStream_endsWhenSessionExpires(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	e.clock.Advance(12*time.Hour - 300*time.Millisecond) // cookie still valid, 300 ms left
	cl, _ := openStream(t, e, c, "")
	deadline := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-cl.ch:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("stream outlived the session cookie")
		}
	}
}

func openStreamURL(t *testing.T, e *env, c *http.Cookie, path, lastID string) (*sseClient, context.CancelFunc) {
	t.Helper()
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+path, nil)
	req.AddCookie(c)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("stream %d", resp.StatusCode)
	}
	cl := newSSEClient(t, resp)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return cl, cancel
}

var _ = common.Address{}
