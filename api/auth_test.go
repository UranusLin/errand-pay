package api_test

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAuth_fullFlow(t *testing.T) {
	e := newEnv(t)
	key := newKey(t)
	v := e.registerVault(key)
	cookie := e.login(t, key)

	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || !cookie.Secure {
		t.Fatalf("cookie flags wrong: %+v", cookie)
	}
	if got := cookie.MaxAge; got != 12*3600 {
		t.Fatalf("MaxAge = %d, want 43200", got)
	}
	rec := e.call("GET", "/v1/vault", nil, withCookie(cookie))
	if rec.Code != 200 {
		t.Fatalf("GET /v1/vault = %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	decode(t, rec, &out)
	if out["vault"] != v.Hex() || out["balance"] != "5000000" || out["remainingToday"] != "2000000" {
		t.Fatalf("unexpected vault body: %v", out)
	}

	rec = e.call("POST", "/v1/auth/logout", nil, withCookie(cookie), withHeader("Origin", origin))
	if rec.Code != 204 {
		t.Fatalf("logout = %d", rec.Code)
	}
	var cleared bool
	for _, c := range rec.Result().Cookies() {
		if c.Name == "errand_session" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("logout must clear the cookie")
	}
}

func TestAuth_plainHTTPOriginHasNoSecureFlag(t *testing.T) {
	e := newEnv(t, func(c *configT, _ *depsT) { c.PublicOrigin = "http://localhost:3000" })
	key := newKey(t)
	msg, sig := siweMessage(t, key, "localhost:3000", "http://localhost:3000", e.nonce(t), 44005, nil, e.clock.Now())
	rec := e.call("POST", "/v1/auth/verify", map[string]string{"message": msg, "signature": sig})
	if rec.Code != 200 {
		t.Fatalf("verify = %d: %s", rec.Code, rec.Body.String())
	}
	c := rec.Result().Cookies()[0]
	if c.Secure {
		t.Fatal("Secure must be off for http origins")
	}
}

func TestAuth_nonceSingleUse(t *testing.T) {
	e := newEnv(t)
	key := newKey(t)
	msg, sig := siweMessage(t, key, "app.errand.test", origin, e.nonce(t), 44005, nil, e.clock.Now())
	body := map[string]string{"message": msg, "signature": sig}
	if rec := e.call("POST", "/v1/auth/verify", body); rec.Code != 200 {
		t.Fatalf("first verify = %d", rec.Code)
	}
	rec := e.call("POST", "/v1/auth/verify", body)
	wantProblem(t, rec, 401)
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("replayed nonce must not set a cookie")
	}
}

func TestAuth_unknownAndExpiredNonce(t *testing.T) {
	e := newEnv(t)
	key := newKey(t)
	msg, sig := siweMessage(t, key, "app.errand.test", origin, "neverissued1", 44005, nil, e.clock.Now())
	wantProblem(t, e.call("POST", "/v1/auth/verify", map[string]string{"message": msg, "signature": sig}), 401)

	n := e.nonce(t)
	e.clock.Advance(5*time.Minute + time.Second)
	msg, sig = siweMessage(t, key, "app.errand.test", origin, n, 44005, nil, e.clock.Now())
	wantProblem(t, e.call("POST", "/v1/auth/verify", map[string]string{"message": msg, "signature": sig}), 401)
}

func TestAuth_wrongDomainRejected(t *testing.T) {
	key := newKey(t)
	other := newKey(t)
	tests := []struct {
		name string
		mk   func(e *env) (string, string)
	}{
		{"domain", func(e *env) (string, string) {
			return siweMessage(t, key, "evil.example", origin, e.nonce(t), 44005, nil, e.clock.Now())
		}},
		{"uri origin", func(e *env) (string, string) {
			return siweMessage(t, key, "app.errand.test", "https://evil.example", e.nonce(t), 44005, nil, e.clock.Now())
		}},
		{"uri scheme", func(e *env) (string, string) {
			return siweMessage(t, key, "app.errand.test", "http://app.errand.test", e.nonce(t), 44005, nil, e.clock.Now())
		}},
		{"chain id", func(e *env) (string, string) {
			return siweMessage(t, key, "app.errand.test", origin, e.nonce(t), 1, nil, e.clock.Now())
		}},
		{"expired message", func(e *env) (string, string) {
			exp := e.clock.Now().Add(-time.Minute).Format(time.RFC3339)
			return siweMessage(t, key, "app.errand.test", origin, e.nonce(t), 44005, map[string]any{"expirationTime": exp}, e.clock.Now())
		}},
		{"signed by another key", func(e *env) (string, string) {
			msg, _ := siweMessage(t, key, "app.errand.test", origin, e.nonce(t), 44005, nil, e.clock.Now())
			return msg, signEIP191(t, other, msg)
		}},
		{"garbage signature", func(e *env) (string, string) {
			msg, _ := siweMessage(t, key, "app.errand.test", origin, e.nonce(t), 44005, nil, e.clock.Now())
			return msg, "0x1234"
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			msg, sig := tc.mk(e)
			rec := e.call("POST", "/v1/auth/verify", map[string]string{"message": msg, "signature": sig})
			wantProblem(t, rec, 401)
			if len(rec.Result().Cookies()) != 0 {
				t.Fatal("no cookie may be set")
			}
		})
	}
}

func TestAuth_malformedVerifyBody(t *testing.T) {
	e := newEnv(t)
	wantProblem(t, e.call("POST", "/v1/auth/verify", `{"message":"nope","signature":"0x"}`), 401)
	wantProblem(t, e.call("POST", "/v1/auth/verify", `{not json`), 400)
}

func TestAuth_cookieTamperingRejected(t *testing.T) {
	e := newEnv(t)
	key := newKey(t)
	e.registerVault(key)
	good := e.login(t, key)
	payload, mac, _ := strings.Cut(good.Value, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(payload)
	altered := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(raw), "|", "|9", 1)))
	other := strings.ToLower(addrOf(newKey(t)).Hex())
	swapped := base64.RawURLEncoding.EncodeToString([]byte(other + "|" + strings.SplitN(string(raw), "|", 2)[1]))

	tests := map[string]string{
		"payload altered": altered + "." + mac,
		"owner swapped":   swapped + "." + mac,
		"mac altered":     payload + "." + strings.Repeat("A", len(mac)),
		"no mac":          payload,
		"garbage":         "%%%.%%%",
		"empty":           "",
	}
	for name, val := range tests {
		t.Run(name, func(t *testing.T) {
			c := *good
			c.Value = val
			wantProblem(t, e.call("GET", "/v1/vault", nil, withCookie(&c)), 401)
		})
	}
	t.Run("expired", func(t *testing.T) {
		e.clock.Advance(12*time.Hour + time.Second)
		wantProblem(t, e.call("GET", "/v1/vault", nil, withCookie(good)), 401)
	})
}

func TestOps_requireSession(t *testing.T) {
	e := newEnv(t)
	for _, ep := range []struct{ method, path string }{
		{"POST", "/v1/auth/logout"},
		{"POST", "/v1/vault"},
		{"GET", "/v1/vault"},
		{"POST", "/v1/vault/ops/prepare"},
		{"POST", "/v1/vault/ops"},
		{"GET", "/v1/txs/00000000-0000-0000-0000-000000000001"},
		{"GET", "/v1/tasks"},
		{"GET", "/v1/tasks/0x00"},
		{"GET", "/v1/approvals"},
		{"GET", "/v1/orders"},
		{"GET", "/v1/payees"},
		{"GET", "/v1/events"},
		{"GET", "/v1/stream"},
	} {
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			wantProblem(t, e.call(ep.method, ep.path, nil), 401)
		})
	}
	if len(e.vaults.ensured)+len(e.vaults.ownerReqs)+len(e.vaults.prepared) != 0 {
		t.Fatal("vault service must not be reached without a session")
	}
}

func TestCSRF_foreignOriginRejectedOnPost(t *testing.T) {
	e := newEnv(t)
	key := newKey(t)
	e.registerVault(key)
	c := e.login(t, key)

	rec := e.call("POST", "/v1/vault", nil, withCookie(c), withHeader("Origin", "https://evil.example"))
	wantProblem(t, rec, 403)
	rec = e.call("POST", "/v1/vault/ops/prepare", map[string]any{"op": "setPaused", "params": map[string]any{"paused": true}},
		withCookie(c), withHeader("Origin", "https://evil.example"))
	wantProblem(t, rec, 403)
	if len(e.vaults.ensured)+len(e.vaults.prepared) != 0 {
		t.Fatal("service called despite foreign origin")
	}
	// Matching origin and absent origin are accepted.
	if rec := e.call("POST", "/v1/vault", nil, withCookie(c), withHeader("Origin", origin)); rec.Code != 200 {
		t.Fatalf("matching origin = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := e.call("POST", "/v1/vault", nil, withCookie(c)); rec.Code != 200 {
		t.Fatalf("absent origin = %d", rec.Code)
	}
}

func TestCORS_onlyPublicOrigin(t *testing.T) {
	e := newEnv(t)
	rec := e.call("OPTIONS", "/v1/vault/ops", nil, withHeader("Origin", origin),
		withHeader("Access-Control-Request-Method", "POST"), withHeader("Access-Control-Request-Headers", "content-type,idempotency-key"))
	h := rec.Header()
	if rec.Code != 204 || h.Get("Access-Control-Allow-Origin") != origin || h.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight = %d %v", rec.Code, h)
	}
	if !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Idempotency-Key") || !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Last-Event-ID") {
		t.Fatalf("allow-headers = %q", h.Get("Access-Control-Allow-Headers"))
	}
	rec = e.call("OPTIONS", "/v1/vault/ops", nil, withHeader("Origin", "https://evil.example"), withHeader("Access-Control-Request-Method", "POST"))
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin must not be allowed")
	}
	rec = e.call("GET", "/healthz", nil, withHeader("Origin", "https://evil.example"))
	if rec.Header().Get("Access-Control-Allow-Origin") != "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers: %v", rec.Header())
	}
}
