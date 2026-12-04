package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/merchants/aevumair"
)

// Wire types of the Aevum Air merchant API (owned by package aevumair, which
// also serves them). Everything decoded into them is untrusted merchant input.
type (
	// AirSearchRequest is POST /air/search.
	AirSearchRequest = aevumair.SearchRequest
	// AirSearchResponse lists offers and a skipped-reason breakdown.
	AirSearchResponse = aevumair.SearchResponse
	// AirOffer is one offer of a search.
	AirOffer = aevumair.OfferView
	// AirQuoteRequest is POST /air/quote.
	AirQuoteRequest = aevumair.QuoteRequest
	// AirQuoteResponse is a merchant-signed cart.
	AirQuoteResponse = aevumair.QuoteResponse
	// AirOrder is GET /air/orders/{orderKey}.
	AirOrder = aevumair.OrderView
)

// AirClient calls a merchant's /air/* API. baseURL always comes from the
// merchant directory entry resolved for the task (operator configuration),
// never from model input.
type AirClient interface {
	Search(ctx context.Context, baseURL string, req AirSearchRequest) (AirSearchResponse, error)
	Quote(ctx context.Context, baseURL string, req AirQuoteRequest) (AirQuoteResponse, error)
	Order(ctx context.Context, baseURL string, orderKey common.Hash) (AirOrder, error)
}

// Per-call limits of the HTTP air client.
const (
	AirSearchTimeout = 25 * time.Second
	AirQuoteTimeout  = 15 * time.Second
	AirOrderTimeout  = 10 * time.Second
	AirMaxResponse   = 256 << 10
	// AirBusyMaxWait caps how long a merchant's Retry-After is honoured (once)
	// before a 429 becomes the tool error merchant_busy.
	AirBusyMaxWait = 30 * time.Second
	// airBusyDefaultWait is used when a 429 carries no usable Retry-After.
	airBusyDefaultWait = 2 * time.Second
)

// AirError is a failed merchant call. Status is the HTTP status (0 for a
// transport failure or a malformed body); Type is the problem type slug when
// the merchant sent application/problem+json. Detail is the merchant's free
// text: it is never shown to the model (the runner maps Type to its own
// sentence) and is only logged, bounded and redacted.
type AirError struct {
	Status int
	Type   string
	Detail string
	Reason string // our own short classification: "unreachable", "timeout", "too_large", "malformed", "redirect", "problem", "busy"
	// RetryAfter is the merchant's Retry-After on a 429 (0 when absent).
	RetryAfter time.Duration
}

func (e *AirError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("merchant: %s (status %d %s)", e.Reason, e.Status, e.Type)
	}
	return "merchant: " + e.Reason
}

// HTTPAirClient is the production AirClient.
type HTTPAirClient struct {
	hc    *http.Client
	sleep func(ctx context.Context, d time.Duration) error
}

// NewHTTPAirClient returns a client that never follows redirects. A nil hc
// uses a fresh http.Client; per-call timeouts come from the constants above.
func NewHTTPAirClient(hc *http.Client) *HTTPAirClient {
	c := http.Client{}
	if hc != nil {
		c = *hc
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &HTTPAirClient{hc: &c, sleep: sleepCtx}
}

var _ AirClient = (*HTTPAirClient)(nil)

// Search calls POST /air/search.
func (c *HTTPAirClient) Search(ctx context.Context, base string, r AirSearchRequest) (AirSearchResponse, error) {
	var out AirSearchResponse
	return out, c.call(ctx, AirSearchTimeout, http.MethodPost, base, "/air/search", r, &out)
}

// Quote calls POST /air/quote.
func (c *HTTPAirClient) Quote(ctx context.Context, base string, r AirQuoteRequest) (AirQuoteResponse, error) {
	var out AirQuoteResponse
	return out, c.call(ctx, AirQuoteTimeout, http.MethodPost, base, "/air/quote", r, &out)
}

// Order calls GET /air/orders/{orderKey}.
func (c *HTTPAirClient) Order(ctx context.Context, base string, key common.Hash) (AirOrder, error) {
	var out AirOrder
	return out, c.call(ctx, AirOrderTimeout, http.MethodGet, base, "/air/orders/"+key.Hex(), nil, &out)
}

// call makes one request. A rate-limit 429 (problem type rate-limited, or a
// 429 without a usable problem body: the request was refused before it did
// anything) is retried once after the merchant's Retry-After, capped at
// AirBusyMaxWait; a second one is returned as Reason "busy". Other 429
// problems (too-many-quotes) are returned at once as problems. The wait is outside the per-call timeout.
func (c *HTTPAirClient) call(ctx context.Context, timeout time.Duration, method, base, path string, in, out any) error {
	err := c.callOnce(ctx, timeout, method, base, path, in, out)
	var ae *AirError
	if !errors.As(err, &ae) || ae.Reason != "busy" {
		return err
	}
	wait := ae.RetryAfter
	if wait <= 0 {
		wait = airBusyDefaultWait
	}
	if err := c.sleep(ctx, min(wait, AirBusyMaxWait)); err != nil {
		return &AirError{Status: http.StatusTooManyRequests, Reason: "busy"}
	}
	return c.callOnce(ctx, timeout, method, base, path, in, out)
}

// retryAfter parses a Retry-After header in seconds (an HTTP date is not used
// by our merchants and is ignored).
func retryAfter(h string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n < 0 {
		return 0
	}
	return time.Duration(min(n, 3600)) * time.Second
}

func (c *HTTPAirClient) callOnce(ctx context.Context, timeout time.Duration, method, base, path string, in, out any) error {
	u, err := url.Parse(strings.TrimRight(base, "/") + path)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return &AirError{Reason: "bad_base_url"}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return &AirError{Reason: "bad_request"}
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return &AirError{Reason: "bad_request"}
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &AirError{Reason: "timeout"}
		}
		return &AirError{Reason: "unreachable"}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, AirMaxResponse+1))
	if err != nil {
		return &AirError{Status: resp.StatusCode, Reason: "unreadable"}
	}
	if len(raw) > AirMaxResponse {
		return &AirError{Status: resp.StatusCode, Reason: "too_large"}
	}
	if resp.StatusCode/100 == 3 {
		return &AirError{Status: resp.StatusCode, Reason: "redirect"}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		// Only the merchant's request-rate limit (or a 429 without a usable
		// problem body) is "busy" and worth waiting for; any other 429
		// problem (e.g. too-many-quotes, the per-vault quote cap) is a
		// problem like any other, with its own sentence and no wait.
		var p aevumair.Problem
		if json.Unmarshal(raw, &p) == nil && p.Type != "" {
			if slug := problemSlug(p.Type); slug != "rate-limited" {
				return &AirError{Status: resp.StatusCode, Type: slug, Detail: clip(p.Detail, maxMerchantText), Reason: "problem"}
			}
		}
		return &AirError{Status: resp.StatusCode, Reason: "busy", RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
	}
	if resp.StatusCode/100 != 2 {
		var p aevumair.Problem
		if json.Unmarshal(raw, &p) != nil {
			return &AirError{Status: resp.StatusCode, Reason: "http_error"}
		}
		return &AirError{Status: resp.StatusCode, Type: problemSlug(p.Type), Detail: clip(p.Detail, maxMerchantText), Reason: "problem"}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(out); err != nil {
		return &AirError{Status: resp.StatusCode, Reason: "malformed"}
	}
	return nil
}

// problemSlug keeps the last path element of a problem type, restricted to a
// small alphabet (it is shown to the model as a code).
func problemSlug(t string) string {
	if i := strings.LastIndexAny(t, ":/"); i >= 0 {
		t = t[i+1:]
	}
	var b strings.Builder
	for _, r := range t {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if b.Len() >= 40 {
			break
		}
	}
	return b.String()
}
