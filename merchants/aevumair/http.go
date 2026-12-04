package aevumair

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/go-chi/chi/v5"
)

const (
	problemPrefix       = "urn:aevumair:problem:"
	maxBody             = 64 << 10
	ipRequestsPerMinute = 60
	maxLimiterKeys      = 100_000
)

// Handler is the merchant's HTTP API (server-to-server: no CORS).
func (s *Service) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(s.recoverPanics, s.ipLimit)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusNotFound, "not-found", "no such route")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusMethodNotAllowed, "method-not-allowed", "method not allowed on this route")
	})
	r.Get("/healthz", s.handleHealth)
	r.Get("/air/info", s.handleInfo)
	r.Post("/air/search", s.handleSearch)
	r.Post("/air/quote", s.handleQuote)
	r.Get("/air/orders/{orderKey}", s.handleOrder)
	return r
}

// NewHTTPServer applies the same timeouts as `errand serve`.
func NewHTTPServer(baseCtx context.Context, addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
		BaseContext:    func(net.Listener) context.Context { return baseCtx },
	}
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	h := Health{Name: s.cfg.Name, Merchant: s.merchant, ChainID: s.cfg.ChainID}
	head, err := s.chain.Head(r.Context())
	if err != nil {
		s.fail(w, upstream("chain", err))
		return
	}
	h.Head = head.Number
	cur, err := s.store.cursor(r.Context())
	switch {
	case errors.Is(err, errNotFound):
		cur = int64(s.chain.StartBlock()) - 1
	case err != nil:
		s.fail(w, err)
		return
	}
	h.Cursor = cur
	writeJSON(w, http.StatusOK, h)
}

func (s *Service) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Info{
		Name: s.cfg.Name, Merchant: s.merchant, Rate: s.cfg.Rate, ChainID: s.cfg.ChainID, Markdown: s.cfg.Markdown, TimeNote: TimeNote,
	})
}

func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	var req SearchRequest
	if !decode(w, r, &req) {
		return
	}
	resp, err := s.search(r.Context(), req)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) handleQuote(w http.ResponseWriter, r *http.Request) {
	var req QuoteRequest
	if !decode(w, r, &req) {
		return
	}
	resp, err := s.quote(r.Context(), req)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) handleOrder(w http.ResponseWriter, r *http.Request) {
	raw := chi.URLParam(r, "orderKey")
	b, err := hexBytes(raw)
	if err != nil || len(b) != 32 {
		writeProblem(w, http.StatusBadRequest, "validation", "orderKey must be 32 bytes of 0x-prefixed hex")
		return
	}
	v, err := s.orderView(r.Context(), common.BytesToHash(b))
	if errors.Is(err, errNotFound) {
		writeProblem(w, http.StatusNotFound, "not-found", "no order or quote of this merchant has this orderKey")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func hexBytes(s string) ([]byte, error) {
	if !strings.HasPrefix(s, "0x") && !strings.HasPrefix(s, "0X") {
		return nil, errors.New("missing 0x")
	}
	return common.ParseHexOrString(s)
}

// decode reads a JSON body: at most 64 KiB, unknown fields and trailing data
// rejected.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeProblem(w, http.StatusRequestEntityTooLarge, "body-too-large", "request body exceeds 64 KiB")
			return false
		}
		writeProblem(w, http.StatusBadRequest, "invalid-json", "could not read the request body")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-json", "invalid JSON: "+err.Error())
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeProblem(w, http.StatusBadRequest, "invalid-json", "trailing data after the JSON object")
		return false
	}
	return true
}

func (s *Service) fail(w http.ResponseWriter, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		if ae.status >= 500 {
			s.log.Warn("request failed", "problem", ae.slug, "err", ae.err)
		}
		writeProblem(w, ae.status, ae.slug, ae.detail)
		return
	}
	s.log.Error("internal error", "err", err)
	writeProblem(w, http.StatusInternalServerError, "internal", "internal error")
}

var problemTitles = map[string]string{
	"validation":         "Invalid request",
	"invalid-json":       "Malformed JSON",
	"body-too-large":     "Request body too large",
	"not-found":          "Not found",
	"method-not-allowed": "Method not allowed",
	"offer-not-found":    "Offer not found",
	"offer-expired":      "Offer expired",
	"offer-unusable":     "Offer cannot be sold",
	"offer-not-bookable": "Offer not bookable",
	"unknown-vault":      "Unknown vault",
	"too-many-quotes":    "Too many live quotes",
	"rate-limited":       "Too many requests",
	"upstream":           "Upstream unavailable",
	"internal":           "Internal error",
}

func writeProblem(w http.ResponseWriter, status int, slug, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{Type: problemPrefix + slug, Title: problemTitles[slug], Status: status, Detail: detail})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler { //nolint:errorlint // sentinel compared by identity, as net/http does
				panic(rec)
			}
			s.log.Error("panic in handler", "path", r.URL.Path, "panic", rec)
			writeProblem(w, http.StatusInternalServerError, "internal", "internal error")
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Service) ipLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if s.isTrusted(ip) {
			next.ServeHTTP(w, r)
			return
		}
		if ok, wait := s.ipLim.allow(ipKey(ip)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(int(math.Ceil(wait.Seconds())), 1)))
			writeProblem(w, http.StatusTooManyRequests, "rate-limited", "too many requests from this address")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isTrusted reports whether the socket peer is in AIR_TRUSTED_CLIENTS.
func (s *Service) isTrusted(ip string) bool {
	if len(s.trusted) == 0 {
		return false
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap().WithZone("")
	for _, p := range s.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ---- per-IP token bucket ----
//
// Copied in small from api/ratelimit.go rather than importing package api, so
// the merchant stays independent of the platform API.

type limiter struct {
	mu        sync.Mutex
	perMinute float64 // refill per minute
	burst     float64 // bucket size
	now       func() time.Time
	buckets   map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	tokens float64
	at     time.Time
}

func newLimiter(perMinute, burst int, now func() time.Time) *limiter {
	return &limiter{perMinute: float64(perMinute), burst: float64(burst), now: now, buckets: map[string]*bucket{}}
}

func (l *limiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	rate := l.perMinute / 60
	if now.Sub(l.lastSweep) > time.Minute {
		for k, b := range l.buckets {
			if b.tokens+now.Sub(b.at).Seconds()*rate >= l.burst {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxLimiterKeys {
			for k := range l.buckets { // evict an arbitrary key
				delete(l.buckets, k)
				break
			}
		}
		b = &bucket{tokens: l.burst, at: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.at).Seconds()*rate)
	b.at = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / rate * float64(time.Second))
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ipKey buckets IPv6 clients by /64.
func ipKey(ip string) string {
	p := net.ParseIP(ip)
	if p == nil || p.To4() != nil {
		return ip
	}
	return p.Mask(net.CIDRMask(64, 128)).String() + "/64"
}
