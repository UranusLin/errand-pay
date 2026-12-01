package duffel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

func newTestClient(t *testing.T, h http.HandlerFunc) (*httpClient, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(testToken, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	hc := c.(*httpClient)
	hc.sleep = func(context.Context, time.Duration) error { return nil }
	return hc, srv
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
	var gotBody map[string]any
	var gotURL string
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		if r.Header.Get("Duffel-Version") != "v2" || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("bad headers: %v", r.Header)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(201)
		_, _ = w.Write(fixture(t, "offer_request.json"))
	})
	offers, err := c.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1})
	if err != nil {
		t.Fatal(err)
	}
	if gotURL != "/air/offer_requests?return_offers=true" {
		t.Errorf("url %s", gotURL)
	}
	d := gotBody["data"].(map[string]any)
	if d["cabin_class"] != "economy" || len(d["passengers"].([]any)) != 1 {
		t.Errorf("body %v", d)
	}
	if len(offers) != 1 {
		t.Fatalf("offers %d", len(offers))
	}
	o := offers[0]
	if o.ID != "off_0001" || o.TotalAmount != "123.40" || o.Currency != "USD" || o.Owner != "Duffel Airways" ||
		o.RequiresInstantPayment || len(o.PassengerIDs) != 1 || o.PassengerIDs[0] != "pas_0001" {
		t.Errorf("offer %+v", o)
	}
	if !o.ExpiresAt.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("expires %v", o.ExpiresAt)
	}
	if len(o.Slices) != 1 {
		t.Fatalf("slices %+v", o.Slices)
	}
	s := o.Slices[0]
	if s.Origin != "TPE" || s.Destination != "NRT" || s.Carrier != "ZZ" || s.FlightNumber != "ZZ1234" || s.Stops != 1 ||
		s.DepartAt.Format("2006-01-02T15:04") != "2026-12-20T08:00" || s.ArriveAt.Format("2006-01-02T15:04") != "2026-12-20T12:10" {
		t.Errorf("slice %+v", s)
	}
}

func TestGetOffer(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/air/offers/off_0001" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		_, _ = w.Write(fixture(t, "offer.json"))
	})
	o, err := c.GetOffer(context.Background(), "off_0001")
	if err != nil || o.TotalAmount != "125.00" || !o.RequiresInstantPayment {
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
	var body map[string]any
	var hdr http.Header
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(201)
		_, _ = w.Write(fixture(t, "order_hold.json"))
	})
	o, err := c.CreateOrder(context.Background(), orderReq(true))
	if err != nil {
		t.Fatal(err)
	}
	d := body["data"].(map[string]any)
	if d["type"] != "hold" {
		t.Errorf("type %v", d["type"])
	}
	if _, has := d["payments"]; has {
		t.Error("hold must omit payments")
	}
	if d["selected_offers"].([]any)[0] != "off_0001" {
		t.Errorf("selected_offers %v", d["selected_offers"])
	}
	if d["metadata"].(map[string]any)["idempotency_key"] != "k1" || hdr.Get("Idempotency-Key") != "k1" {
		t.Errorf("idempotency not propagated")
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
	var body map[string]any
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(201)
		_, _ = w.Write(fixture(t, "order_instant.json"))
	})
	o, err := c.CreateOrder(context.Background(), orderReq(false))
	if err != nil {
		t.Fatal(err)
	}
	d := body["data"].(map[string]any)
	pay := d["payments"].([]any)[0].(map[string]any)
	if d["type"] != "instant" || pay["type"] != "balance" || pay["amount"] != "125.00" || pay["currency"] != "USD" {
		t.Errorf("body %v", d)
	}
	if o.Hold || o.BookingReference != "ABC123" || o.TotalAmount != "125.00" || o.Currency != "USD" || o.PaymentRequiredBy != nil {
		t.Errorf("order %+v", o)
	}
}

func TestCreateOrder_instantWithoutPriceFetchesOffer(t *testing.T) {
	var paths []string
	var body map[string]any
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Method == "GET" {
			_, _ = w.Write(fixture(t, "offer.json"))
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write(fixture(t, "order_instant.json"))
	})
	r := orderReq(false)
	r.TotalAmount, r.Currency = "", ""
	if _, err := c.CreateOrder(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != "GET /air/offers/off_0001" {
		t.Errorf("paths %v", paths)
	}
	pay := body["data"].(map[string]any)["payments"].([]any)[0].(map[string]any)
	if pay["amount"] != "125.00" {
		t.Errorf("pay %v", pay)
	}
}

func TestErrors_carryDuffelCodeWithoutToken(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write(fixture(t, "error_insufficient_balance.json"))
	})
	_, err := c.CreateOrder(context.Background(), orderReq(false))
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("not APIError: %v", err)
	}
	if ae.Status != 422 || ae.Type != "invalid_state_error" || ae.Code != "insufficient_balance" || ae.RequestID != "FZreq123" || ae.Title == "" || ae.Message == "" {
		t.Errorf("%+v", ae)
	}
	if !IsPaymentUnavailable(err) || IsOfferExpired(err) || IsRetryable(err) {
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
		t.Error("transport error should be retryable")
	}
}

func TestPredicates(t *testing.T) {
	if !IsOfferExpired(&APIError{Status: 422, Code: "offer_expired"}) || !IsOfferExpired(&APIError{Status: 422, Code: "offer_no_longer_available"}) {
		t.Error("expired")
	}
	if IsOfferExpired(nil) || IsPaymentUnavailable(errors.New("x")) {
		t.Error("nil/other")
	}
	if !IsRetryable(&APIError{Status: 503}) || !IsRetryable(&APIError{Status: 429}) || IsRetryable(&APIError{Status: 422, Code: "order_not_created"}) {
		t.Error("retryable")
	}
}

func TestClient_retryOn429HonoursRetryAfter(t *testing.T) {
	var n int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"errors":[{"type":"rate_limit_error","code":"rate_limit_exceeded","title":"t","message":"m"}]}`))
			return
		}
		_, _ = w.Write(fixture(t, "offer.json"))
	})
	var slept time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { slept = d; return nil }
	if _, err := c.GetOffer(context.Background(), "off_0001"); err != nil {
		t.Fatal(err)
	}
	if n != 2 || slept != 5*time.Second {
		t.Errorf("calls %d slept %v (want cap 5s)", n, slept)
	}
}

func TestClient_retriesOnlyOnce(t *testing.T) {
	var n int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(503)
	})
	_, err := c.GetOffer(context.Background(), "off_0001")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 503 || n != 2 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_neverRetries5xxOnCreateOrder(t *testing.T) {
	var n int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(502)
	})
	if _, err := c.CreateOrder(context.Background(), orderReq(true)); err == nil || n != 1 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_retries429OnCreateOrder(t *testing.T) {
	var n int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.WriteHeader(429)
			return
		}
		_, _ = w.Write(fixture(t, "order_hold.json"))
	})
	if _, err := c.CreateOrder(context.Background(), orderReq(true)); err != nil || n != 2 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestClient_timeoutAndContextCancel(t *testing.T) {
	release := make(chan struct{})
	c, _ := newTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { close(release) })
	c.timeout = 50 * time.Millisecond
	start := time.Now()
	_, err := c.CreateOrder(context.Background(), orderReq(true))
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.GetOffer(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("want context.Canceled, got %v", err)
	}
}

func TestClient_cancelDuringRetryWait(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) })
	ctx, cancel := context.WithCancel(context.Background())
	c.sleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	if _, err := c.GetOffer(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestCancelOrder_twoStep(t *testing.T) {
	var seq []string
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seq = append(seq, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/air/order_cancellations":
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"order_id":"ord_0001"`) {
				t.Errorf("body %s", b)
			}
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
	if len(seq) != 2 {
		t.Errorf("seq %v", seq)
	}
}

func TestCancelOrder_alreadyCancelledIsSuccess(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"errors":[{"type":"invalid_state_error","code":"already_cancelled","title":"t","message":"m"}]}`))
	})
	if err := c.CancelOrder(context.Background(), "ord_0001"); err != nil {
		t.Fatal(err)
	}
}
