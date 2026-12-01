package api

import (
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	sessionOpsPerMinute = 30
	ipRequestsPerMinute = 120
	maxLimiterKeys      = 100_000

	ownerRelaysPerMinute   = 20
	ownerPreparesPerMinute = 60

	defaultMaxVaultsPerDay = 200
	defaultMaxRelaysPerDay = 5000
)

// limiter is an in-memory token bucket keyed by string. Idle (full) buckets
// are swept so attacker-chosen keys cannot grow the map without bound.
type limiter struct {
	mu        sync.Mutex
	perMinute float64
	now       func() time.Time
	buckets   map[string]*bucket
	lastSweep time.Time
	maxKeys   int
}

type bucket struct {
	tokens float64
	at     time.Time
}

func newLimiter(perMinute int, now func() time.Time) *limiter {
	return &limiter{perMinute: float64(perMinute), now: now, buckets: map[string]*bucket{}, maxKeys: maxLimiterKeys}
}

// allow takes one token for key. When none is available it reports how long
// until the next one.
func (l *limiter) allow(key string) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	rate := l.perMinute / 60 // tokens per second
	if now.Sub(l.lastSweep) > time.Minute {
		for k, b := range l.buckets {
			if b.tokens+now.Sub(b.at).Seconds()*rate >= l.perMinute {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}
	b, found := l.buckets[key]
	if !found {
		if len(l.buckets) >= l.maxKeys {
			l.evictOne()
		}
		b = &bucket{tokens: l.perMinute, at: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.perMinute, b.tokens+now.Sub(b.at).Seconds()*rate)
	b.at = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / rate * float64(time.Second))
}

// evictOne removes the least recently touched of a small random sample (map
// iteration order is random), so a full map never locks new clients out.
func (l *limiter) evictOne() {
	var victim string
	var oldest time.Time
	n := 0
	for k, b := range l.buckets {
		if n == 0 || b.at.Before(oldest) {
			victim, oldest = k, b.at
		}
		if n++; n >= 16 {
			break
		}
	}
	delete(l.buckets, victim)
}

func retrySeconds(d time.Duration) int {
	s := int(math.Ceil(d.Seconds()))
	return max(s, 1)
}

// clientIP is the connection's remote address; X-Forwarded-For is only
// consulted (the last entry across all header lines, as appended by our own
// proxy, and only when it parses as an IP) when trustProxy.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := strings.Join(r.Header.Values("X-Forwarded-For"), ","); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ipKey buckets IPv6 clients by /64 (one subscriber typically owns a whole
// /64, so per-address keys would be free to mint).
func ipKey(ip string) string {
	p := net.ParseIP(ip)
	if p == nil || p.To4() != nil {
		return ip
	}
	return p.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

func (s *Server) ipLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := s.ipLim.allow(ipKey(clientIP(r, s.cfg.TrustProxy))); !ok {
			tooManyRequests(w, r, slugLimitedIP, retrySeconds(wait), "too many requests from this address")
			return
		}
		next.ServeHTTP(w, r)
	})
}
