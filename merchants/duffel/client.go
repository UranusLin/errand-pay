package duffel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.duffel.com"
	apiVersion     = "v2"
	testPrefix     = "duffel_test_"
	maxRetryAfter  = 10 * time.Minute // sanity clamp on a server-supplied wait
	maxBody        = 16 << 20
	findPageSize   = 50
	maxFindPages   = 5
)

var errTooLarge = errors.New("response too large")

// httpClient implements Client. Retry policy: a request is attempted at most
// twice. A 429 is retried once for every call, including POST /air/orders
// (Duffel rejected it unprocessed), if the requested wait is <= MaxRetryWait;
// a longer wait is returned as the 429 with APIError.RetryAfter set. A 5xx is
// retried once, after min(Retry-After, MaxRetryWait) (default 1 s), only for
// calls that are safe to repeat. POST /air/orders is never retried after
// anything but a 429: Duffel documents no server-side idempotency, so on that
// call every 5xx, 408, 1xx/3xx, transport error, timeout or unusable 2xx leaves
// the outcome unknown and is returned as an *AmbiguousOrderError. Go's transport silently replays a POST on a stale
// keep-alive connection only if it carries an Idempotency-Key header and its
// body is replayable; the order POST sends no such header (the safeguard) and
// also clears GetBody (belt and braces).
type httpClient struct {
	token string
	base  string
	hc    *http.Client
	opts  Options
	sleep func(context.Context, time.Duration) error
}

// Options overrides per-call timeouts and the retry wait; zero values mean the
// defaults. Defaults come from live sandbox timings: searches take up to ~3 s,
// successful orders 0.6-1.5 s, but a failing real-airline order ~8 s.
type Options struct {
	SearchTimeout      time.Duration // default 20 s
	GetOfferTimeout    time.Duration // default 10 s
	CreateOrderTimeout time.Duration // default 45 s
	ListTimeout        time.Duration // default 15 s (GET /air/orders)
	CancelTimeout      time.Duration // default 15 s (each cancellation step)
	// MaxRetryWait is the longest 429/Retry-After wait the client will sleep
	// before its single retry (default 5 s). A longer requested wait (Duffel's
	// ratelimit-reset can be up to 60 s away) is not slept: the 429 is returned
	// with APIError.RetryAfter set so the caller can schedule.
	MaxRetryWait time.Duration
}

func (o Options) withDefaults() Options {
	def := func(v *time.Duration, d time.Duration) {
		if *v <= 0 {
			*v = d
		}
	}
	def(&o.SearchTimeout, 20*time.Second)
	def(&o.GetOfferTimeout, 10*time.Second)
	def(&o.CreateOrderTimeout, 45*time.Second)
	def(&o.ListTimeout, 15*time.Second)
	def(&o.CancelTimeout, 15*time.Second)
	def(&o.MaxRetryWait, 5*time.Second)
	return o
}

// New returns a client. The token must be a Duffel test token; live tokens are
// refused so the service cannot run against live mode. baseURL empty means
// https://api.duffel.com. hc may be nil; a supplied client is copied and its
// redirect policy replaced (redirects are never followed, so the bearer token
// cannot be forwarded elsewhere).
func New(token, baseURL string, hc *http.Client) (Client, error) {
	return NewWithOptions(token, baseURL, hc, Options{})
}

// NewWithOptions is New with per-call timeout overrides.
func NewWithOptions(token, baseURL string, hc *http.Client, opts Options) (Client, error) {
	if !strings.HasPrefix(token, testPrefix) {
		return nil, errors.New("duffel: token must be a test-mode token (prefix " + testPrefix + ")")
	}
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	cp := http.Client{}
	if hc != nil {
		cp = *hc
	}
	cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &httpClient{token: token, base: strings.TrimRight(baseURL, "/"), hc: &cp, opts: opts.withDefaults(), sleep: sleepCtx}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type callOpts struct {
	timeout  time.Duration
	retry5xx bool
	noReplay bool // order POST: never let the transport replay
}

// do returns the decoded 2xx body in out. Non-2xx become *APIError, transport
// failures *TransportError, an oversized body a *TransportError wrapping
// errTooLarge; decode failures are returned as decodeError so callers can
// treat them as ambiguous.
func (c *httpClient) do(ctx context.Context, method, path string, in, out any, o callOpts) error {
	var payload []byte
	if in != nil {
		b, err := json.Marshal(map[string]any{"data": in})
		if err != nil {
			return err
		}
		payload = b
	}
	op := method + " " + strings.SplitN(path, "?", 2)[0]
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		status, hdr, body, err := c.once(ctx, method, path, payload, o)
		if err != nil {
			if cerr := ctx.Err(); cerr != nil && !o.noReplay {
				return cerr
			}
			return &TransportError{Op: op, Err: err}
		}
		if status >= 200 && status < 300 {
			if out == nil {
				return nil
			}
			if err := json.Unmarshal(body, out); err != nil {
				return &decodeError{op: op, err: err}
			}
			return nil
		}
		ae := parseAPIError(status, body)
		lastErr = ae
		if attempt == 0 && status == 429 {
			// Only a 429 consults Ratelimit-Reset (Duffel sends it on every
			// response, up to 60 s away).
			wait := retryAfter(hdr, true)
			ae.RetryAfter = wait
			if wait <= c.opts.MaxRetryWait {
				if err := c.sleep(ctx, wait); err != nil {
					return err
				}
				continue
			}
			return lastErr
		}
		if status == 429 {
			ae.RetryAfter = retryAfter(hdr, true)
		}
		if attempt == 0 && status >= 500 && o.retry5xx {
			wait := retryAfter(hdr, false)
			if wait > c.opts.MaxRetryWait {
				wait = c.opts.MaxRetryWait
			}
			if err := c.sleep(ctx, wait); err != nil {
				return err
			}
			continue
		}
		return lastErr
	}
	return lastErr
}

type decodeError struct {
	op  string
	err error
}

func (e *decodeError) Error() string {
	return "duffel: " + e.op + ": decode response: " + e.err.Error()
}
func (e *decodeError) Unwrap() error { return e.err }

// once performs a single HTTP exchange.
func (c *httpClient) once(ctx context.Context, method, path string, payload []byte, o callOpts) (int, http.Header, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, nil, nil, errors.New("build request failed")
	}
	if o.noReplay {
		req.GetBody = nil
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Duffel-Version", apiVersion)
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		// url.Error carries only method and URL, never headers; unwrap anyway.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return 0, nil, nil, err
	}
	if len(b) > maxBody {
		return 0, nil, nil, errTooLarge
	}
	return resp.StatusCode, resp.Header, b, nil
}

// retryAfter reads Retry-After and, only if rateLimited (a 429), then
// Ratelimit-Reset (seconds or HTTP-date; Duffel sends an HTTP-date on every
// response), defaulting to 1 s and clamped to [0, 10 min].
// Compared in seconds first so huge, Inf or NaN values cannot overflow a Duration.
func retryAfter(h http.Header, rateLimited bool) time.Duration {
	sec := 1.0
	keys := []string{"Retry-After"}
	if rateLimited {
		keys = append(keys, "Ratelimit-Reset")
	}
	for _, k := range keys {
		v := strings.TrimSpace(h.Get(k))
		if v == "" {
			continue
		}
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			if math.IsNaN(n) || math.IsInf(n, 0) {
				continue
			}
			sec = n
			break
		}
		if t, err := http.ParseTime(v); err == nil {
			sec = time.Until(t).Seconds()
			break
		}
	}
	if sec < 0 {
		sec = 0
	}
	if m := maxRetryAfter.Seconds(); sec > m {
		sec = m
	}
	return time.Duration(sec * float64(time.Second))
}

func parseAPIError(status int, body []byte) *APIError {
	var env struct {
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
		Errors []struct {
			Type, Code, Title, Message string
			// source is an object {field, pointer} for validation errors and a
			// plain string (e.g. "travelport") for airline errors.
			Source json.RawMessage `json:"source"`
		} `json:"errors"`
	}
	ae := &APIError{Status: status}
	if json.Unmarshal(body, &env) == nil {
		ae.RequestID = env.Meta.RequestID
		if len(env.Errors) > 0 {
			e := env.Errors[0]
			ae.Type, ae.Code, ae.Title, ae.Message = e.Type, e.Code, e.Title, e.Message
			var src struct {
				Pointer string `json:"pointer"`
			}
			if json.Unmarshal(e.Source, &src) == nil {
				ae.Pointer = src.Pointer
			}
		}
	}
	return ae
}

// ---- wire types ----

type wireOffer struct {
	ID             string `json:"id"`
	TotalAmount    string `json:"total_amount"`
	TotalCurrency  string `json:"total_currency"`
	ExpiresAt      string `json:"expires_at"`
	OfferRequestID string `json:"offer_request_id"`
	Owner          struct {
		Name string `json:"name"`
		IATA string `json:"iata_code"`
	} `json:"owner"`
	PaymentRequirements struct {
		RequiresInstantPayment *bool `json:"requires_instant_payment"`
	} `json:"payment_requirements"`
	Passengers []struct {
		ID string `json:"id"`
	} `json:"passengers"`
	Slices []struct {
		Origin struct {
			IATA string `json:"iata_code"`
		} `json:"origin"`
		Destination struct {
			IATA string `json:"iata_code"`
		} `json:"destination"`
		Segments []struct {
			DepartingAt string `json:"departing_at"`
			ArrivingAt  string `json:"arriving_at"`
			Marketing   struct {
				IATA string `json:"iata_code"`
			} `json:"marketing_carrier"`
			FlightNo   string `json:"marketing_carrier_flight_number"`
			Passengers []struct {
				CabinClass string `json:"cabin_class"`
			} `json:"passengers"`
		} `json:"segments"`
	} `json:"slices"`
}

var cabinRank = map[string]int{"economy": 1, "premium_economy": 2, "business": 3, "first": 4}

// parseInstant parses a timestamp that must carry an offset (Z or +hh:mm).
func parseInstant(s string) (time.Time, error) {
	for _, l := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid timestamp %q", s)
}

// parseSegmentTime returns the exact string, plus a parsed time only when
// Duffel sent an offset. A string that is neither form is an error.
func parseSegmentTime(s string) (local string, t time.Time, err error) {
	if tt, e := parseInstant(s); e == nil {
		return s, tt, nil
	}
	for _, l := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if _, e := time.Parse(l, s); e == nil {
			return s, time.Time{}, nil
		}
	}
	return "", time.Time{}, fmt.Errorf("invalid segment time %q", s)
}

// toOffer maps the wire offer. Cabin is the lowest class found across all
// segment passengers (an offer mixing classes is sold as its weakest leg),
// falling back to fallbackCabin.
func (w wireOffer) toOffer(fallbackCabin string) (Offer, error) {
	exp, err := parseInstant(w.ExpiresAt)
	if err != nil {
		return Offer{}, fmt.Errorf("duffel: offer %s expires_at: %w", w.ID, err)
	}
	instant := w.PaymentRequirements.RequiresInstantPayment == nil || *w.PaymentRequirements.RequiresInstantPayment
	o := Offer{
		ID: w.ID, TotalAmount: w.TotalAmount, Currency: w.TotalCurrency, ExpiresAt: exp, Owner: w.Owner.Name, OwnerIATA: w.Owner.IATA, OfferRequestID: w.OfferRequestID,
		// A missing field is treated as "instant payment required": the safe default.
		RequiresInstantPayment: instant, Holdable: !instant,
	}
	for _, p := range w.Passengers {
		o.PassengerIDs = append(o.PassengerIDs, p.ID)
	}
	lowest := 0
	for _, s := range w.Slices {
		sl := Slice{Origin: s.Origin.IATA, Destination: s.Destination.IATA}
		for _, seg := range s.Segments {
			for _, p := range seg.Passengers {
				if r := cabinRank[p.CabinClass]; r > 0 && (lowest == 0 || r < lowest) {
					lowest = r
					o.Cabin = p.CabinClass
				}
			}
		}
		if n := len(s.Segments); n > 0 {
			first, last := s.Segments[0], s.Segments[n-1]
			var err error
			if sl.LocalDepartAt, sl.DepartAt, err = parseSegmentTime(first.DepartingAt); err != nil {
				return Offer{}, fmt.Errorf("duffel: offer %s: %w", w.ID, err)
			}
			if sl.LocalArriveAt, sl.ArriveAt, err = parseSegmentTime(last.ArrivingAt); err != nil {
				return Offer{}, fmt.Errorf("duffel: offer %s: %w", w.ID, err)
			}
			sl.Carrier = first.Marketing.IATA
			sl.FlightNumber = first.Marketing.IATA + first.FlightNo
			sl.Stops = n - 1
		}
		o.Slices = append(o.Slices, sl)
	}
	if o.Cabin == "" {
		o.Cabin = fallbackCabin
	}
	return o, nil
}

type wireOrder struct {
	ID               string         `json:"id"`
	Type             string         `json:"type"`
	BookingReference string         `json:"booking_reference"`
	TotalAmount      string         `json:"total_amount"`
	TotalCurrency    string         `json:"total_currency"`
	Metadata         map[string]any `json:"metadata"`
	CancelledAt      *string        `json:"cancelled_at"`
	PaymentStatus    struct {
		PaymentRequiredBy *string `json:"payment_required_by"`
	} `json:"payment_status"`
}

func (d wireOrder) toOrder() (Order, error) {
	o := Order{ID: d.ID, BookingReference: d.BookingReference, TotalAmount: d.TotalAmount, Currency: d.TotalCurrency, Hold: d.Type == "hold"}
	if o.Hold && d.PaymentStatus.PaymentRequiredBy != nil {
		t, err := parseInstant(*d.PaymentStatus.PaymentRequiredBy)
		if err != nil {
			return Order{}, fmt.Errorf("duffel: order %s payment_required_by: %w", d.ID, err)
		}
		o.PaymentRequiredBy = &t
	}
	if d.CancelledAt != nil {
		t, err := parseInstant(*d.CancelledAt)
		if err != nil {
			return Order{}, fmt.Errorf("duffel: order %s cancelled_at: %w", d.ID, err)
		}
		o.CancelledAt = &t
	}
	return o, nil
}

// ---- Client methods ----

func (c *httpClient) SearchOffers(ctx context.Context, q OfferQuery) ([]Offer, error) {
	n := q.Adults
	if n < 1 {
		n = 1
	}
	pax := make([]map[string]string, n)
	for i := range pax {
		pax[i] = map[string]string{"type": "adult"}
	}
	in := map[string]any{
		"slices":     []map[string]string{{"origin": q.Origin, "destination": q.Destination, "departure_date": q.Date}},
		"passengers": pax,
	}
	if q.Cabin != "" {
		in["cabin_class"] = q.Cabin
	}
	var out struct {
		Data struct {
			ID     string      `json:"id"`
			Offers []wireOffer `json:"offers"`
		} `json:"data"`
	}
	if err := c.do(ctx, "POST", "/air/offer_requests?return_offers=true", in, &out, callOpts{timeout: c.opts.SearchTimeout, retry5xx: true}); err != nil {
		return nil, err
	}
	offers := make([]Offer, 0, len(out.Data.Offers))
	for _, w := range out.Data.Offers {
		if w.OfferRequestID == "" {
			w.OfferRequestID = out.Data.ID
		}
		o, err := w.toOffer(q.Cabin)
		if err != nil {
			return nil, err
		}
		offers = append(offers, o)
	}
	return offers, nil
}

func (c *httpClient) GetOffer(ctx context.Context, offerID string) (Offer, error) {
	var out struct {
		Data wireOffer `json:"data"`
	}
	if err := c.do(ctx, "GET", "/air/offers/"+url.PathEscape(offerID), nil, &out, callOpts{timeout: c.opts.GetOfferTimeout, retry5xx: true}); err != nil {
		return Offer{}, err
	}
	return out.Data.toOffer("")
}

// validateOrderRequest is shared with the Fake so both reject the same inputs.
func validateOrderRequest(r OrderRequest) error {
	if r.OfferID == "" {
		return errors.New("duffel: OfferID required")
	}
	if len(r.Passengers) == 0 {
		return errors.New("duffel: at least one passenger required")
	}
	if !r.Hold && (r.TotalAmount == "" || r.Currency == "") {
		return errors.New("duffel: TotalAmount and Currency are required for instant orders")
	}
	return nil
}

// cleanOrderStatus reports statuses on POST /air/orders that mean Duffel
// rejected the request: 4xx other than 408.
func cleanOrderStatus(s int) bool { return s >= 400 && s < 500 && s != http.StatusRequestTimeout }

func (c *httpClient) CreateOrder(ctx context.Context, r OrderRequest) (Order, error) {
	if err := validateOrderRequest(r); err != nil {
		return Order{}, err
	}
	pax := make([]map[string]string, 0, len(r.Passengers))
	for _, p := range r.Passengers {
		pax = append(pax, map[string]string{
			"id": p.ID, "title": p.Title, "gender": p.Gender, "given_name": p.GivenName, "family_name": p.FamilyName,
			"born_on": p.BornOn, "email": p.Email, "phone_number": p.PhoneNumber,
		})
	}
	in := map[string]any{"selected_offers": []string{r.OfferID}, "passengers": pax}
	if r.Hold {
		in["type"] = "hold"
	} else {
		in["type"] = "instant"
		in["payments"] = []map[string]string{{"type": "balance", "amount": r.TotalAmount, "currency": r.Currency}}
	}
	if r.IdempotencyKey != "" {
		in["metadata"] = map[string]string{"idempotency_key": r.IdempotencyKey}
	}
	var out struct {
		Data wireOrder `json:"data"`
	}
	err := c.do(ctx, "POST", "/air/orders", in, &out, callOpts{timeout: c.opts.CreateOrderTimeout, noReplay: true})
	if err != nil {
		var te *TransportError
		var de *decodeError
		var ae *APIError
		switch {
		case errors.As(err, &te):
			return Order{}, &AmbiguousOrderError{Reason: "transport failure", Err: err}
		case errors.As(err, &de):
			return Order{}, &AmbiguousOrderError{Reason: "unreadable success response", Err: err}
		case errors.As(err, &ae) && !cleanOrderStatus(ae.Status):
			// Every 5xx (including 502 airline_internal), 408 and any
			// 1xx/3xx: an order may exist. A 4xx (except 408) and a 429 are
			// clean rejections.
			return Order{}, &AmbiguousOrderError{Reason: "unexpected status " + strconv.Itoa(ae.Status), Err: err}
		}
		return Order{}, err
	}
	if out.Data.ID == "" || out.Data.BookingReference == "" {
		return Order{}, &AmbiguousOrderError{Reason: "success response without order id or booking reference"}
	}
	o, err := out.Data.toOrder()
	if err != nil {
		return Order{}, &AmbiguousOrderError{Reason: "unreadable success response", Err: err}
	}
	return o, nil
}

func (c *httpClient) FindOrderByIdempotencyKey(ctx context.Context, key string) (FindResult, error) {
	if key == "" {
		return FindResult{}, errors.New("duffel: empty idempotency key")
	}
	after := ""
	seenCursors := map[string]bool{}
	// A cancelled match does not end the scan: a live order with the same key
	// may be listed further on. The first cancelled match is kept as fallback.
	var cancelled *Order
	unknown := func() (FindResult, error) {
		if cancelled != nil {
			return FindResult{Order: *cancelled, Found: true}, nil // no live match seen; more may exist
		}
		return FindResult{}, nil
	}
	for page := 0; page < maxFindPages; page++ {
		path := "/air/orders?limit=" + strconv.Itoa(findPageSize)
		if after != "" {
			path += "&after=" + url.QueryEscape(after)
		}
		var out struct {
			Data []wireOrder                `json:"data"`
			Meta map[string]json.RawMessage `json:"meta"`
		}
		if err := c.do(ctx, "GET", path, nil, &out, callOpts{timeout: c.opts.ListTimeout, retry5xx: true}); err != nil {
			return FindResult{}, err
		}
		for _, w := range out.Data {
			if v, _ := w.Metadata["idempotency_key"].(string); v == key {
				o, err := w.toOrder()
				if err != nil {
					return FindResult{}, err
				}
				if !o.Cancelled() {
					return FindResult{Order: o, Found: true, Conclusive: true}, nil
				}
				if cancelled == nil {
					cancelled = &o
				}
			}
		}
		// Only an explicit "after": null means the listing is exhausted; a
		// missing meta or a missing/odd "after" cannot be trusted.
		raw, hasAfter := out.Meta["after"]
		if !hasAfter {
			return unknown()
		}
		if string(raw) == "null" {
			if cancelled != nil {
				return FindResult{Order: *cancelled, Found: true, Conclusive: true}, nil
			}
			return FindResult{Conclusive: true}, nil
		}
		if err := json.Unmarshal(raw, &after); err != nil || after == "" {
			return unknown()
		}
		if seenCursors[after] {
			return unknown() // cursor loop: untrustworthy
		}
		seenCursors[after] = true
	}
	return unknown() // page cap reached with more pages remaining
}

func (c *httpClient) CancelOrder(ctx context.Context, orderID string) error {
	var quote struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err := c.do(ctx, "POST", "/air/order_cancellations", map[string]string{"order_id": orderID}, &quote, callOpts{timeout: c.opts.CancelTimeout, retry5xx: true})
	if err != nil {
		if hasCode(err, "already_cancelled") {
			return nil
		}
		return err
	}
	if quote.Data.ID == "" {
		return errors.New("duffel: cancellation quote has no id")
	}
	err = c.do(ctx, "POST", "/air/order_cancellations/"+url.PathEscape(quote.Data.ID)+"/actions/confirm", nil, nil, callOpts{timeout: c.opts.CancelTimeout, retry5xx: true})
	if hasCode(err, "already_cancelled") {
		return nil
	}
	return err
}
