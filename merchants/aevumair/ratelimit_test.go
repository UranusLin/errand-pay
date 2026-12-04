package aevumair

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestConfig_rateLimitDefaultsAndOverrides(t *testing.T) {
	c, err := LoadConfigFrom(envMap(baseEnv()))
	if err != nil {
		t.Fatal(err)
	}
	if c.RatePerMin != 60 || c.RateBurst != 60 || len(c.TrustedClients) != 0 {
		t.Fatalf("defaults: per min %d burst %d trusted %v", c.RatePerMin, c.RateBurst, c.TrustedClients)
	}
	e := baseEnv()
	e["AIR_RATE_PER_MIN"] = "600"
	e["AIR_RATE_BURST"] = "120"
	e["AIR_TRUSTED_CLIENTS"] = " 10.5.0.0/16, 192.168.1.7 ,::1, fd00::/8"
	c, err = LoadConfigFrom(envMap(e))
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.5.0.0/16"), netip.MustParsePrefix("192.168.1.7/32"),
		netip.MustParsePrefix("::1/128"), netip.MustParsePrefix("fd00::/8"),
	}
	if c.RatePerMin != 600 || c.RateBurst != 120 || len(c.TrustedClients) != len(want) {
		t.Fatalf("overrides: %d %d %v", c.RatePerMin, c.RateBurst, c.TrustedClients)
	}
	for i := range want {
		if c.TrustedClients[i] != want[i] {
			t.Fatalf("trusted[%d] = %s, want %s", i, c.TrustedClients[i], want[i])
		}
	}
	// The burst defaults to the per-minute rate.
	e = baseEnv()
	e["AIR_RATE_PER_MIN"] = "300"
	if c, err = LoadConfigFrom(envMap(e)); err != nil || c.RateBurst != 300 {
		t.Fatalf("burst default: %v %d", err, c.RateBurst)
	}
}

func TestConfig_rateLimitErrorsNameTheVariable(t *testing.T) {
	for _, tc := range []struct{ name, val string }{
		{"AIR_TRUSTED_CLIENTS", "10.0.0.0/33"},
		{"AIR_TRUSTED_CLIENTS", "localhost"},
		{"AIR_TRUSTED_CLIENTS", "10.0.0.1,nope"},
		{"AIR_RATE_PER_MIN", "0"},
		{"AIR_RATE_PER_MIN", "x"},
		{"AIR_RATE_BURST", "0"},
	} {
		e := baseEnv()
		e[tc.name] = tc.val
		_, err := LoadConfigFrom(envMap(e))
		if err == nil || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("%s=%q: err = %v", tc.name, tc.val, err)
		}
	}
}

func limitedService(perMin, burst int, trusted ...string) *Service {
	s := &Service{ipLim: newLimiter(perMin, burst, func() time.Time { return time.Unix(1_700_000_000, 0) })}
	for _, t := range trusted {
		p, _ := parseTrustedClients(t)
		s.trusted = append(s.trusted, p...)
	}
	return s
}

func hit(h http.Handler, remote string, xff string) int {
	r := httptest.NewRequest(http.MethodGet, "/air/info", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestLimiter_trustedBypassUntrustedLimited(t *testing.T) {
	s := limitedService(60, 3, "10.5.0.0/16")
	h := s.ipLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	// Trusted peer: never limited.
	for i := range 50 {
		if c := hit(h, "10.5.3.4:5555", ""); c != http.StatusOK {
			t.Fatalf("trusted request %d: %d", i, c)
		}
	}
	// IPv4-mapped IPv6 form of a trusted peer is trusted too.
	if c := hit(h, "[::ffff:10.5.3.4]:5555", ""); c != http.StatusOK {
		t.Fatalf("mapped trusted: %d", c)
	}
	// Untrusted peer: the burst, then 429 with Retry-After.
	for i := range 3 {
		if c := hit(h, "203.0.113.9:4000", ""); c != http.StatusOK {
			t.Fatalf("untrusted request %d: %d", i, c)
		}
	}
	if c := hit(h, "203.0.113.9:4000", ""); c != http.StatusTooManyRequests {
		t.Fatalf("untrusted over burst: %d", c)
	}
	// X-Forwarded-For naming a trusted address is ignored: the socket peer decides.
	if c := hit(h, "203.0.113.9:4000", "10.5.3.4"); c != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Forwarded-For bypassed the limit: %d", c)
	}
	// Loopback is not implicitly trusted.
	s2 := limitedService(60, 1)
	h2 := s2.ipLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	hit(h2, "127.0.0.1:1", "")
	if c := hit(h2, "127.0.0.1:1", ""); c != http.StatusTooManyRequests {
		t.Fatalf("loopback must be limited unless listed: %d", c)
	}
}

// Final wave M4: loopback in both families, and IPv4-mapped forms on either
// side, match AIR_TRUSTED_CLIENTS as documented ("127.0.0.1/32,::1/128").
func TestLimiter_trustedLoopbackBothFamilies(t *testing.T) {
	for _, tc := range []struct{ trusted, peer string }{
		{"::1/128", "[::1]:5555"},
		{"127.0.0.1/32", "[::ffff:127.0.0.1]:5555"},
		{"127.0.0.1/32,::1/128", "127.0.0.1:5555"},
		{"::ffff:127.0.0.1/128", "127.0.0.1:5555"},
		{"::ffff:127.0.0.0/104", "[::ffff:127.0.0.9]:5555"},
	} {
		s := limitedService(60, 1, tc.trusted)
		h := s.ipLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
		for i := range 5 {
			if c := hit(h, tc.peer, ""); c != http.StatusOK {
				t.Fatalf("trusted %q, peer %s, request %d: %d", tc.trusted, tc.peer, i, c)
			}
		}
	}
}
