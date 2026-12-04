package duffel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testToken = "duffel_test_SECRETVALUE123"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// rec records requests from handler goroutines safely.
type rec struct {
	mu   sync.Mutex
	reqs []seen
}

type seen struct {
	Method, Path, URL string
	Header            http.Header
	Body              map[string]any
}

func (r *rec) add(req *http.Request) seen {
	var body map[string]any
	if b, _ := io.ReadAll(req.Body); len(b) > 0 {
		_ = json.Unmarshal(b, &body)
	}
	s := seen{Method: req.Method, Path: req.URL.Path, URL: req.URL.String(), Header: req.Header.Clone(), Body: body}
	r.mu.Lock()
	r.reqs = append(r.reqs, s)
	r.mu.Unlock()
	return s
}

func (r *rec) all() []seen {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]seen(nil), r.reqs...)
}

func (r *rec) last(t *testing.T) seen {
	t.Helper()
	a := r.all()
	if len(a) == 0 {
		t.Fatal("no request seen")
	}
	return a[len(a)-1]
}

func newTestClient(t *testing.T, h http.HandlerFunc) *httpClient {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(testToken, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	hc := c.(*httpClient)
	hc.sleep = func(context.Context, time.Duration) error { return nil }
	return hc
}

func serve(t *testing.T, r *rec, status int, fx string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		r.add(req)
		w.WriteHeader(status)
		_, _ = w.Write(fixture(t, fx))
	}
}

func TestNew_rejectsLiveToken(t *testing.T) {
	for _, tok := range []string{"duffel_live_abc", "", "abc", "DUFFEL_TEST_x"} {
		if _, err := New(tok, "", nil); err == nil {
			t.Errorf("token %q accepted", tok)
		} else if tok != "" && strings.Contains(err.Error(), tok) {
			t.Errorf("error leaks token: %v", err)
		}
	}
	if _, err := New("duffel_test_x", "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestSearchOffers_mapsFields(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 201, "offer_request.json"))
	offers, err := c.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1})
	if err != nil {
		t.Fatal(err)
	}
	s := r.last(t)
	if s.URL != "/air/offer_requests?return_offers=true" || s.Header.Get("Duffel-Version") != "v2" || s.Header.Get("Authorization") != "Bearer "+testToken {
		t.Errorf("request %+v", s)
	}
	d := s.Body["data"].(map[string]any)
	if d["cabin_class"] != "economy" || len(d["passengers"].([]any)) != 1 {
		t.Errorf("body %v", d)
	}
	if len(offers) != 1 {
		t.Fatalf("offers %d", len(offers))
	}
	o := offers[0]
	if o.ID != "off_0001" || o.TotalAmount != "123.40" || o.Currency != "USD" || o.Owner != "Duffel Airways" ||
		o.RequiresInstantPayment || !o.Holdable || len(o.PassengerIDs) != 1 || o.PassengerIDs[0] != "pas_0001" {
		t.Errorf("offer %+v", o)
	}
	if o.Cabin != "economy" {
		t.Errorf("cabin should be lowest of segments, got %q", o.Cabin)
	}
	if !o.ExpiresAt.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("expires %v", o.ExpiresAt)
	}
	if len(o.Slices) != 1 {
		t.Fatalf("slices %+v", o.Slices)
	}
	sl := o.Slices[0]
	if sl.Origin != "TPE" || sl.Destination != "NRT" || sl.Carrier != "ZZ" || sl.FlightNumber != "ZZ1234" || sl.Stops != 1 ||
		sl.LocalDepartAt != "2026-12-20T08:00:00" || sl.LocalArriveAt != "2026-12-20T12:10:00" {
		t.Errorf("slice %+v", sl)
	}
	if !sl.DepartAt.IsZero() || !sl.ArriveAt.IsZero() {
		t.Errorf("offset-less times must not be parsed into UTC fields: %+v", sl)
	}
}

func TestGetOffer_readsCabinFromSegmentPassengers(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 200, "offer.json"))
	o, err := c.GetOffer(context.Background(), "off_0001")
	if err != nil || o.TotalAmount != "125.00" || !o.RequiresInstantPayment || o.Holdable || o.Cabin != "business" {
		t.Fatalf("%+v %v", o, err)
	}
	if s := r.last(t); s.Method != "GET" || s.Path != "/air/offers/off_0001" {
		t.Errorf("%+v", s)
	}
}

func TestGetOffer_badTimeIsError(t *testing.T) {
	for _, repl := range [][2]string{{`"expires_at":"2026-12-02T10:30:00.545123Z"`, `"expires_at":"soon"`}, {`"departing_at":"2026-12-20T08:00:00"`, `"departing_at":"banana"`}} {
		bad := strings.Replace(string(fixture(t, "offer.json")), repl[0], repl[1], 1)
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(bad)) })
		if o, err := c.GetOffer(context.Background(), "x"); err == nil {
			t.Errorf("want error for %s, got %+v", repl[1], o)
		}
	}
}

func TestGetOffer_offsetTimesAreParsed(t *testing.T) {
	body := strings.Replace(string(fixture(t, "offer.json")), `"departing_at":"2026-12-20T08:00:00"`, `"departing_at":"2026-12-20T08:00:00+08:00"`, 1)
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	o, err := c.GetOffer(context.Background(), "x")
	if err != nil || !o.Slices[0].DepartAt.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) || o.Slices[0].LocalDepartAt != "2026-12-20T08:00:00+08:00" {
		t.Fatalf("%+v %v", o, err)
	}
}

func orderReq(hold bool) OrderRequest {
	return OrderRequest{
		OfferID: "off_0001", Hold: hold, IdempotencyKey: "k1", TotalAmount: "125.00", Currency: "USD",
		Passengers: []Passenger{{ID: "pas_0001", Title: "mr", Gender: "m", GivenName: "Ada", FamilyName: "Lovelace", BornOn: "1990-01-01", Email: "a@example.com", PhoneNumber: "+886912345678"}},
	}
}

func TestCreateOrder_holdSelectsRequestShape(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 201, "order_hold.json"))
	o, err := c.CreateOrder(context.Background(), orderReq(true))
	if err != nil {
		t.Fatal(err)
	}
	s := r.last(t)
	d := s.Body["data"].(map[string]any)
	if d["type"] != "hold" {
		t.Errorf("type %v", d["type"])
	}
	if _, has := d["payments"]; has {
		t.Error("hold must omit payments")
	}
	if d["selected_offers"].([]any)[0] != "off_0001" {
		t.Errorf("selected_offers %v", d["selected_offers"])
	}
	if d["metadata"].(map[string]any)["idempotency_key"] != "k1" {
		t.Error("metadata.idempotency_key missing")
	}
	if _, has := s.Header["Idempotency-Key"]; has {
		t.Error("Idempotency-Key header must not be sent (makes the POST replayable)")
	}
	p := d["passengers"].([]any)[0].(map[string]any)
	for _, k := range []string{"id", "title", "gender", "given_name", "family_name", "born_on", "email", "phone_number"} {
		if p[k] == nil || p[k] == "" {
			t.Errorf("passenger missing %s", k)
		}
	}
	if !o.Hold || o.ID != "ord_0002" || o.BookingReference != "HLD456" || o.PaymentRequiredBy == nil ||
		!o.PaymentRequiredBy.Equal(time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("order %+v", o)
	}
}

func TestCreateOrder_instantSendsBalancePayment(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 201, "order_instant.json"))
	o, err := c.CreateOrder(context.Background(), orderReq(false))
	if err != nil {
		t.Fatal(err)
	}
	d := r.last(t).Body["data"].(map[string]any)
	pay := d["payments"].([]any)[0].(map[string]any)
	if d["type"] != "instant" || pay["type"] != "balance" || pay["amount"] != "125.00" || pay["currency"] != "USD" {
		t.Errorf("body %v", d)
	}
	if o.Hold || o.BookingReference != "ABC123" || o.TotalAmount != "125.00" || o.Currency != "USD" || o.PaymentRequiredBy != nil {
		t.Errorf("order %+v", o)
	}
}

func TestCreateOrder_validatesInputWithoutRequest(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 201, "order_instant.json"))
	noPrice := orderReq(false)
	noPrice.TotalAmount = ""
	noCur := orderReq(false)
	noCur.Currency = ""
	noPax := orderReq(true)
	noPax.Passengers = nil
	noOffer := orderReq(true)
	noOffer.OfferID = ""
	for name, req := range map[string]OrderRequest{"price": noPrice, "currency": noCur, "pax": noPax, "offer": noOffer} {
		_, err := c.CreateOrder(context.Background(), req)
		if err == nil || IsAmbiguous(err) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	if len(r.all()) != 0 {
		t.Error("no request may be sent for invalid input")
	}
}

func TestCreateOrder_unusableSuccessIsAmbiguous(t *testing.T) {
	for name, body := range map[string]string{
		"no ref":   `{"data":{"id":"ord_1","type":"instant","total_amount":"1","total_currency":"USD"}}`,
		"no id":    `{"data":{"booking_reference":"X"}}`,
		"garbage":  `<html>`,
		"bad time": `{"data":{"id":"o","type":"hold","booking_reference":"X","payment_status":{"payment_required_by":"nope"}}}`,
	} {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
		_, err := c.CreateOrder(context.Background(), orderReq(true))
		if !IsAmbiguous(err) || IsRetryable(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestErrors_carryDuffelCodeWithoutToken(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 422, "error_insufficient_balance.json"))
	_, err := c.CreateOrder(context.Background(), orderReq(false))
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("not APIError: %v", err)
	}
	if ae.Status != 422 || ae.Type != "invalid_state_error" || ae.Code != "insufficient_balance" || ae.RequestID != "FZreq123" || ae.Title == "" || ae.Message == "" {
		t.Errorf("%+v", ae)
	}
	if !IsPaymentUnavailable(err) || IsOfferExpired(err) || IsRetryable(err) || IsAmbiguous(err) {
		t.Error("predicates wrong")
	}
	for _, s := range []string{err.Error(), ae.Error()} {
		if strings.Contains(s, "SECRETVALUE") || strings.Contains(strings.ToLower(s), "authorization") || strings.Contains(s, "Bearer") {
			t.Errorf("leak: %s", s)
		}
	}
	if !strings.Contains(err.Error(), "insufficient_balance") {
		t.Errorf("code missing: %v", err)
	}
}

func TestErrors_transportErrorHasNoToken(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c, _ := New(testToken, url, nil)
	_, err := c.GetOffer(context.Background(), "x")
	if err == nil || strings.Contains(err.Error(), "SECRETVALUE") || strings.Contains(err.Error(), "Bearer") {
		t.Fatalf("err %v", err)
	}
	if !IsRetryable(err) {
		t.Error("transport error should be retryable for reads")
	}
	_, err = c.CreateOrder(context.Background(), orderReq(true))
	if !IsAmbiguous(err) || strings.Contains(err.Error(), "SECRETVALUE") || strings.Contains(err.Error(), "Bearer") {
		t.Errorf("order transport error: %v", err)
	}
}

func TestPredicates(t *testing.T) {
	if !IsOfferExpired(&APIError{Status: 422, Code: "offer_expired"}) || !IsOfferExpired(&APIError{Status: 422, Code: "offer_no_longer_available"}) {
		t.Error("expired")
	}
	if !IsPriceChanged(&APIError{Code: "price_changed"}) || !IsPriceChanged(&APIError{Code: "payment_amount_does_not_match_order_amount"}) || IsPriceChanged(&APIError{Code: "offer_expired"}) {
		t.Error("price changed")
	}
	if IsOfferExpired(nil) || IsPaymentUnavailable(errors.New("x")) || IsAmbiguous(nil) {
		t.Error("nil/other")
	}
	if !IsRetryable(&APIError{Status: 503}) || !IsRetryable(&APIError{Status: 429}) || IsRetryable(&APIError{Status: 422, Code: "order_not_created"}) {
		t.Error("retryable")
	}
	if IsRetryable(&AmbiguousOrderError{Err: &APIError{Status: 503}}) {
		t.Error("ambiguous is never retryable")
	}
}

func TestClient_retryOn429WithinCap(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(429)
			return
		}
		_, _ = w.Write(fixture(t, "offer.json"))
	})
	var slept atomic.Int64
	c.sleep = func(_ context.Context, d time.Duration) error { slept.Store(int64(d)); return nil }
	if _, err := c.GetOffer(context.Background(), "off_0001"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&n) != 2 || time.Duration(slept.Load()) != 2*time.Second {
		t.Errorf("calls %d slept %v", n, time.Duration(slept.Load()))
	}
}

func TestClient_429BeyondCapIsSurfacedNotRetried(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Header().Set("Ratelimit-Reset", time.Now().Add(40*time.Second).UTC().Format(http.TimeFormat))
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"errors":[{"type":"rate_limit_error","code":"rate_limit_exceeded","title":"t","message":"m"}]}`))
	})
	c.sleep = func(context.Context, time.Duration) error { t.Error("must not sleep past the cap"); return nil }
	_, err := c.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 429 || atomic.LoadInt32(&n) != 1 {
		t.Fatalf("err %v n %d", err, n)
	}
	if ae.RetryAfter < 30*time.Second || ae.RetryAfter > 41*time.Second || !IsRetryable(err) {
		t.Errorf("RetryAfter %v", ae.RetryAfter)
	}
}

func TestRetryAfter(t *testing.T) {
	h := func(k, v string) http.Header { return http.Header{k: {v}} }
	soon := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	for _, tc := range []struct {
		name     string
		hdr      http.Header
		min, max time.Duration
	}{
		{"none", http.Header{}, time.Second, time.Second},
		{"seconds", h("Retry-After", "2"), 2 * time.Second, 2 * time.Second},
		{"fraction", h("Retry-After", "0.5"), 500 * time.Millisecond, 500 * time.Millisecond},
		{"negative", h("Retry-After", "-4"), 0, 0},
		{"huge", h("Retry-After", "1e300"), maxRetryAfter, maxRetryAfter},
		{"inf", h("Retry-After", "Inf"), time.Second, time.Second},
		{"nan", h("Retry-After", "NaN"), time.Second, time.Second},
		{"http-date", h("Retry-After", soon), time.Second, 4 * time.Second},
		{"past date", h("Retry-After", past), 0, 0},
		{"far date", h("Retry-After", time.Now().Add(24*time.Hour).UTC().Format(http.TimeFormat)), maxRetryAfter, maxRetryAfter},
		{"ratelimit-reset date", h("Ratelimit-Reset", soon), time.Second, 4 * time.Second},
	} {
		if d := retryAfter(tc.hdr, true); d < tc.min || d > tc.max {
			t.Errorf("%s: %v not in [%v,%v]", tc.name, d, tc.min, tc.max)
		}
	}
}

func TestRetryAfter_non429IgnoresRatelimitReset(t *testing.T) {
	reset := http.Header{"Ratelimit-Reset": {time.Now().Add(50 * time.Second).UTC().Format(http.TimeFormat)}}
	if d := retryAfter(reset, false); d != time.Second {
		t.Errorf("5xx must ignore ratelimit-reset, got %v", d)
	}
	if d := retryAfter(reset, true); d < 40*time.Second {
		t.Errorf("429 must use it, got %v", d)
	}
}

// Duffel sends ratelimit-* on EVERY response (header names/format observed
// live); a 5xx read must still be retried once.
func TestClient_5xxReadRetriedDespiteRatelimitHeaders(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Ratelimit-Limit", "120")
		w.Header().Set("Ratelimit-Remaining", "118")
		w.Header().Set("Ratelimit-Reset", time.Now().Add(55*time.Second).UTC().Format(http.TimeFormat))
		if atomic.AddInt32(&n, 1) == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write(fixture(t, "offer.json"))
	})
	var slept atomic.Int64
	c.sleep = func(_ context.Context, d time.Duration) error { slept.Store(int64(d)); return nil }
	if _, err := c.GetOffer(context.Background(), "off_0001"); err != nil || atomic.LoadInt32(&n) != 2 {
		t.Fatalf("err %v n %d", err, n)
	}
	if time.Duration(slept.Load()) != time.Second {
		t.Errorf("slept %v, want default 1s", time.Duration(slept.Load()))
	}
}

func TestClient_5xxRetryAfterIsClampedNotSkipped(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(500)
			return
		}
		_, _ = w.Write(fixture(t, "offer.json"))
	})
	var slept atomic.Int64
	c.sleep = func(_ context.Context, d time.Duration) error { slept.Store(int64(d)); return nil }
	if _, err := c.GetOffer(context.Background(), "x"); err != nil || time.Duration(slept.Load()) != 5*time.Second {
		t.Fatalf("err %v slept %v", err, time.Duration(slept.Load()))
	}
}

func TestClient_second429AfterRetryIsReturned(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(429)
	})
	_, err := c.GetOffer(context.Background(), "x")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 429 || ae.RetryAfter != time.Second || atomic.LoadInt32(&n) != 2 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_long429OnCreateOrderIsCleanWithRetryAfter(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Header().Set("Ratelimit-Reset", time.Now().Add(45*time.Second).UTC().Format(http.TimeFormat))
		w.WriteHeader(429)
	})
	c.sleep = func(context.Context, time.Duration) error { t.Error("must not sleep"); return nil }
	_, err := c.CreateOrder(context.Background(), orderReq(true))
	var ae *APIError
	if !errors.As(err, &ae) || IsAmbiguous(err) || ae.RetryAfter < 30*time.Second || atomic.LoadInt32(&n) != 1 {
		t.Fatalf("err %v n %d", err, n)
	}
}

// Pins the CreateOrder outcome classification. Bodies/headers for 429 and 504
// are assumed shapes (never observed live).
func TestCreateOrder_classificationMatrix(t *testing.T) {
	type tc struct {
		name      string
		status    int
		body      string
		ambiguous bool
		check     func(error) bool
	}
	empty := `{}`
	cases := []tc{
		{"2xx unusable", 201, `{"data":{"id":"o"}}`, true, nil},
		{"400 generic", 400, empty, false, nil},
		{"401", 401, `{"errors":[{"type":"authentication_error","code":"access_token_not_found"}]}`, false, nil},
		{"422 generic", 422, `{"errors":[{"type":"validation_error","code":"validation_required"}]}`, false, nil},
		{"422 already booked", 422, string(fixture(t, "error_already_booked.json")), false, IsAlreadyBooked},
		{"404", 404, `{"errors":[{"type":"invalid_request_error","code":"not_found"}]}`, false, IsOfferGone},
		{"408", 408, empty, true, nil},
		{"500", 500, empty, true, nil},
		{"502 airline_internal", 502, string(fixture(t, "error_airline_internal.json")), true, IsAirlineError},
		{"502 other code", 502, `{"errors":[{"type":"airline_error","code":"invalid_order"}]}`, true, nil},
		{"502 no body", 502, ``, true, nil},
		{"503", 503, empty, true, nil},
		{"504", 504, `{"errors":[{"type":"airline_error","code":"airline_internal"}]}`, true, IsAirlineError},
		{"3xx", 302, ``, true, nil},
	}
	for _, k := range cases {
		var n int32
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			atomic.AddInt32(&n, 1)
			if k.status == 302 {
				w.Header().Set("Location", "/elsewhere")
			}
			w.WriteHeader(k.status)
			_, _ = w.Write([]byte(k.body))
		})
		_, err := c.CreateOrder(context.Background(), orderReq(true))
		if err == nil || IsAmbiguous(err) != k.ambiguous || atomic.LoadInt32(&n) != 1 {
			t.Errorf("%s: err %v ambiguous want %v requests %d", k.name, err, k.ambiguous, n)
			continue
		}
		if k.ambiguous && k.status >= 300 {
			var ae *APIError
			if !errors.As(err, &ae) || ae.Status != k.status {
				t.Errorf("%s: underlying APIError lost: %v", k.name, err)
			}
			if IsRetryable(err) {
				t.Errorf("%s: ambiguous must not be retryable", k.name)
			}
		}
		if k.check != nil && !k.check(err) {
			t.Errorf("%s: predicate false for %v", k.name, err)
		}
	}
	// 2xx valid -> Order
	c := newTestClient(t, serve(t, &rec{}, 201, "order_hold.json"))
	if o, err := c.CreateOrder(context.Background(), orderReq(true)); err != nil || o.ID == "" {
		t.Errorf("2xx valid: %+v %v", o, err)
	}
	// 429 short -> retried once
	var m int32
	c = newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&m, 1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		_, _ = w.Write(fixture(t, "order_hold.json"))
	})
	if _, err := c.CreateOrder(context.Background(), orderReq(true)); err != nil || atomic.LoadInt32(&m) != 2 {
		t.Errorf("429 short: %v n %d", err, m)
	}
	// transport error, timeout, caller cancel mid-flight -> ambiguous; cancelled before send -> raw, nothing sent
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	cl, _ := New(testToken, dead.URL, nil)
	if _, err := cl.CreateOrder(context.Background(), orderReq(true)); !IsAmbiguous(err) {
		t.Errorf("transport: %v", err)
	}
	var sent int32
	started := make(chan struct{}, 1)
	c = newTestClient(t, func(_ http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body) // lets the server notice the client hanging up
		atomic.AddInt32(&sent, 1)
		started <- struct{}{}
		<-req.Context().Done()
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	if _, err := c.CreateOrder(ctx, orderReq(true)); !IsAmbiguous(err) || !errors.Is(err, context.Canceled) {
		t.Errorf("cancel mid-flight: %v", err)
	}
	pre, cancel2 := context.WithCancel(context.Background())
	cancel2()
	before := atomic.LoadInt32(&sent)
	_, err := c.CreateOrder(pre, orderReq(true))
	if !errors.Is(err, context.Canceled) || IsAmbiguous(err) || atomic.LoadInt32(&sent) != before {
		t.Errorf("pre-cancelled: %v sent %d->%d", err, before, sent)
	}
}

func TestClient_retriesOnlyOnce(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(503)
	})
	_, err := c.GetOffer(context.Background(), "off_0001")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 503 || atomic.LoadInt32(&n) != 2 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_neverRetries5xxOnCreateOrder(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(502)
	})
	_, err := c.CreateOrder(context.Background(), orderReq(true))
	var ae *APIError
	if !IsAmbiguous(err) || !errors.As(err, &ae) || ae.Status != 502 || atomic.LoadInt32(&n) != 1 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_retries429OnCreateOrder(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.WriteHeader(429)
			return
		}
		_, _ = w.Write(fixture(t, "order_hold.json"))
	})
	if _, err := c.CreateOrder(context.Background(), orderReq(true)); err != nil || atomic.LoadInt32(&n) != 2 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_timeoutOnCreateOrderIsAmbiguousAndSent_once(t *testing.T) {
	var n int32
	release := make(chan struct{})
	c := newTestClient(t, func(_ http.ResponseWriter, req *http.Request) {
		atomic.AddInt32(&n, 1)
		select {
		case <-release:
		case <-req.Context().Done():
		}
	})
	t.Cleanup(func() { close(release) })
	c.opts.CreateOrderTimeout = 50 * time.Millisecond
	start := time.Now()
	_, err := c.CreateOrder(context.Background(), orderReq(true))
	if !IsAmbiguous(err) || !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second || atomic.LoadInt32(&n) != 1 {
		t.Fatalf("err %v after %v, requests %d", err, time.Since(start), n)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.GetOffer(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("want context.Canceled, got %v", err)
	}
}

func TestClient_cancelDuringRetryWait(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) })
	ctx, cancel := context.WithCancel(context.Background())
	c.sleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	if _, err := c.GetOffer(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// A reused keep-alive connection that the server resets after reading the
// request must not make the transport silently resend the order POST.
func TestCreateOrder_staleConnectionResetIsNotReplayed(t *testing.T) {
	var orderPosts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/air/orders" {
			_, _ = w.Write(fixture(t, "offer.json")) // warms a keep-alive connection
			return
		}
		atomic.AddInt32(&orderPosts, 1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetLinger(0) // RST
		}
		_ = conn.Close()
	}))
	defer srv.Close()
	cl, _ := New(testToken, srv.URL, nil)
	c := cl.(*httpClient)
	c.sleep = func(context.Context, time.Duration) error { return nil }
	if _, err := c.GetOffer(context.Background(), "off_0001"); err != nil {
		t.Fatal(err)
	}
	_, err := c.CreateOrder(context.Background(), orderReq(true))
	if !IsAmbiguous(err) {
		t.Fatalf("want ambiguous, got %v", err)
	}
	if got := atomic.LoadInt32(&orderPosts); got != 1 {
		t.Fatalf("server saw %d order requests, want exactly 1", got)
	}
}

func TestClient_redirectsAreNotFollowedAndCallerClientUntouched(t *testing.T) {
	var targetHits int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { atomic.AddInt32(&targetHits, 1) }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, target.URL, http.StatusFound)
	}))
	defer srv.Close()
	mine := &http.Client{}
	cl, _ := New(testToken, srv.URL, mine)
	_, err := cl.GetOffer(context.Background(), "x")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 302 || atomic.LoadInt32(&targetHits) != 0 {
		t.Fatalf("err %v hits %d", err, targetHits)
	}
	if mine.CheckRedirect != nil {
		t.Error("caller's http.Client was mutated")
	}
}

func TestClient_responseTooLarge(t *testing.T) {
	big := strings.Repeat(" ", maxBody+10)
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(big)) })
	_, err := c.GetOffer(context.Background(), "x")
	if err == nil || !strings.Contains(err.Error(), "response too large") {
		t.Fatalf("err %v", err)
	}
	if IsRetryable(err) {
		t.Error("oversized response must not be retryable")
	}
	_, err = c.CreateOrder(context.Background(), orderReq(true))
	if !IsAmbiguous(err) {
		t.Errorf("order: %v", err)
	}
}

func TestFindOrderByIdempotencyKey_foundOnFirstPage(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 200, "orders_list.json"))
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "k1")
	if err != nil || !res.Found || !res.Conclusive || res.Order.ID != "ord_0002" || !res.Order.Hold || res.Order.PaymentRequiredBy == nil {
		t.Fatalf("%+v %v", res, err)
	}
	if s := r.last(t); s.Method != "GET" || s.URL != "/air/orders?limit=50" {
		t.Errorf("%+v", s)
	}
	if _, err := c.FindOrderByIdempotencyKey(context.Background(), ""); err == nil {
		t.Error("empty key must error")
	}
}

func TestFindOrderByIdempotencyKey_matchOnSecondPage(t *testing.T) {
	var r rec
	c := newTestClient(t, func(w http.ResponseWriter, req *http.Request) {
		r.add(req)
		if req.URL.Query().Get("after") == "" {
			_, _ = w.Write(fixture(t, "orders_page1.json"))
			return
		}
		_, _ = w.Write(fixture(t, "orders_page2.json"))
	})
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "k-page2")
	if err != nil || !res.Found || !res.Conclusive || res.Order.ID != "ord_0200" {
		t.Fatalf("%+v %v", res, err)
	}
	a := r.all()
	if len(a) != 2 || a[1].URL != "/air/orders?limit=50&after=cur%2F1%2Bx" {
		t.Errorf("requests %+v", a)
	}
}

func TestFindOrderByIdempotencyKey_exhaustedListingIsConclusiveNotFound(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("after") == "" {
			_, _ = w.Write(fixture(t, "orders_page1.json"))
			return
		}
		_, _ = w.Write(fixture(t, "orders_page2.json"))
	})
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "nobody")
	if err != nil || res.Found || !res.Conclusive {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestFindOrderByIdempotencyKey_pageCapIsInconclusive(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		i := atomic.AddInt32(&n, 1)
		_, _ = w.Write([]byte(`{"data":[],"meta":{"after":"c` + strconv.Itoa(int(i)) + `"}}`))
	})
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "k")
	if err != nil || res.Found || res.Conclusive || atomic.LoadInt32(&n) != maxFindPages {
		t.Fatalf("%+v %v pages %d", res, err, n)
	}
}

func TestFindOrderByIdempotencyKey_untrustworthyListingIsInconclusive(t *testing.T) {
	for name, body := range map[string]string{
		"no meta":                `{"data":[]}`,
		"cursor loop":            `{"data":[],"meta":{"after":"same"}}`,
		"meta without after key": `{"data":[],"meta":{"limit":50}}`,
		"after empty string":     `{"data":[],"meta":{"after":""}}`,
		"after wrong type":       `{"data":[],"meta":{"after":7}}`,
	} {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
		res, err := c.FindOrderByIdempotencyKey(context.Background(), "k")
		if err != nil || res.Found || res.Conclusive {
			t.Errorf("%s: %+v %v", name, res, err)
		}
	}
}

func TestFindOrderByIdempotencyKey_errorIsNotAnAnswer(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "k")
	if err == nil || res.Conclusive {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestCreateOrder_408IsAmbiguous(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(408) })
	if _, err := c.CreateOrder(context.Background(), orderReq(true)); !IsAmbiguous(err) {
		t.Errorf("%v", err)
	}
}

func TestFindOrderByIdempotencyKey_exposesCancelled(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(fixture(t, "orders_cancelled.json")) })
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "kc")
	if err != nil || !res.Found || res.Order.CancelledAt == nil || !res.Order.Cancelled() ||
		!res.Order.CancelledAt.Equal(time.Date(2026, 12, 2, 5, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v %v", res, err)
	}
	live, _ := c.FindOrderByIdempotencyKey(context.Background(), "klive")
	if !live.Found || live.Order.Cancelled() {
		t.Errorf("live order marked cancelled: %+v", live)
	}
}

func TestCancelOrder_twoStep(t *testing.T) {
	var r rec
	c := newTestClient(t, func(w http.ResponseWriter, req *http.Request) {
		r.add(req)
		switch req.URL.Path {
		case "/air/order_cancellations":
			w.WriteHeader(201)
			_, _ = w.Write(fixture(t, "cancellation_quote.json"))
		case "/air/order_cancellations/ore_0001/actions/confirm":
			_, _ = w.Write(fixture(t, "cancellation_confirmed.json"))
		default:
			w.WriteHeader(404)
		}
	})
	if err := c.CancelOrder(context.Background(), "ord_0001"); err != nil {
		t.Fatal(err)
	}
	a := r.all()
	if len(a) != 2 || a[0].Body["data"].(map[string]any)["order_id"] != "ord_0001" {
		t.Errorf("seq %+v", a)
	}
}

func TestCancelOrder_alreadyCancelledIsSuccess(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"errors":[{"type":"invalid_state_error","code":"already_cancelled","title":"t","message":"m"}]}`))
	})
	if err := c.CancelOrder(context.Background(), "ord_0001"); err != nil {
		t.Fatal(err)
	}
}

func TestFindOrderByIdempotencyKey_prefersLiveOverCancelled(t *testing.T) {
	cancelled := `{"id":"ord_c","type":"instant","booking_reference":"CNC","total_amount":"1.00","total_currency":"USD","metadata":{"idempotency_key":"k"},"cancelled_at":"2026-12-02T05:00:00Z","payment_status":{"awaiting_payment":false}}`
	live := `{"id":"ord_l","type":"instant","booking_reference":"LIV","total_amount":"1.00","total_currency":"USD","metadata":{"idempotency_key":"k"},"cancelled_at":null,"payment_status":{"awaiting_payment":false}}`
	c := newTestClient(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("after") == "" {
			_, _ = w.Write([]byte(`{"data":[` + cancelled + `],"meta":{"after":"p2"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[` + live + `],"meta":{"after":null}}`))
	})
	res, err := c.FindOrderByIdempotencyKey(context.Background(), "k")
	if err != nil || !res.Found || !res.Conclusive || res.Order.ID != "ord_l" || res.Order.Cancelled() {
		t.Fatalf("%+v %v", res, err)
	}

	// Only a cancelled match and the page cap reached: found, but not conclusive.
	var n int32
	c = newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		i := atomic.AddInt32(&n, 1)
		data := ""
		if i == 1 {
			data = cancelled
		}
		_, _ = w.Write([]byte(`{"data":[` + data + `],"meta":{"after":"c` + strconv.Itoa(int(i)) + `"}}`))
	})
	res, err = c.FindOrderByIdempotencyKey(context.Background(), "k")
	if err != nil || !res.Found || res.Conclusive || !res.Order.Cancelled() {
		t.Fatalf("capped: %+v %v", res, err)
	}

	// Only a cancelled match and the listing exhausted: conclusive, cancelled.
	c = newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[` + cancelled + `],"meta":{"after":null}}`))
	})
	res, err = c.FindOrderByIdempotencyKey(context.Background(), "k")
	if err != nil || !res.Found || !res.Conclusive || !res.Order.Cancelled() {
		t.Fatalf("exhausted: %+v %v", res, err)
	}
}
