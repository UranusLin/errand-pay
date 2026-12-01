package duffel

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSearchOffers_exposesOwnerIATAAndRequestID(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 201, "offer_request.json"))
	offers, err := c.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"})
	if err != nil || len(offers) != 1 {
		t.Fatal(err)
	}
	o := offers[0]
	if o.OwnerIATA != "ZZ" || o.Owner != "Duffel Airways" || o.OfferRequestID != "orq_0001" {
		t.Errorf("%+v", o)
	}
}

func TestCreateOrder_airlineInternal502IsDefinitive(t *testing.T) {
	var n int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&n, 1)
		w.WriteHeader(502)
		_, _ = w.Write(fixture(t, "error_airline_internal.json"))
	})
	_, err := c.CreateOrder(context.Background(), orderReq(false))
	if err == nil || !IsAirlineError(err) || IsAmbiguous(err) || IsRetryable(err) || atomic.LoadInt32(&n) != 1 {
		t.Fatalf("err %v n %d", err, n)
	}
}

func TestCreateOrder_airline504TimeoutStaysAmbiguous(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(504)
		_, _ = w.Write([]byte(`{"errors":[{"type":"airline_error","code":"airline_internal","title":"t","message":"timeout"}]}`))
	})
	_, err := c.CreateOrder(context.Background(), orderReq(false))
	if !IsAmbiguous(err) || !IsAirlineError(err) {
		t.Fatalf("%v", err)
	}
}

func TestCreateOrder_alreadyBooked(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 422, "error_already_booked.json"))
	_, err := c.CreateOrder(context.Background(), orderReq(false))
	if !IsAlreadyBooked(err) || IsAmbiguous(err) || IsRetryable(err) || IsPriceChanged(err) {
		t.Fatalf("%v", err)
	}
}

func TestPredicates_observedCodes(t *testing.T) {
	var r rec
	c := newTestClient(t, serve(t, &r, 422, "error_currency_no_match.json"))
	_, err := c.CreateOrder(context.Background(), orderReq(false))
	var ae *APIError
	if !errors.As(err, &ae) || ae.Pointer != "/payments/0/currency" {
		t.Fatalf("pointer: %+v", ae)
	}
	if !IsCurrencyMismatch(err) || IsPriceChanged(err) {
		t.Errorf("currency: %v", err)
	}
	if IsCurrencyMismatch(&APIError{Code: "no_match", Pointer: "/payments/0/amount"}) {
		t.Error("no_match on another field is not a currency mismatch")
	}
	c2 := newTestClient(t, serve(t, &r, 422, "error_not_valid_with_selected_offer.json"))
	_, err = c2.CreateOrder(context.Background(), orderReq(true))
	if !hasCode(err, CodeNotValidWithSelectedOffer) {
		t.Errorf("%v", err)
	}
	if !IsOfferGone(&APIError{Status: 404, Code: "not_found"}) || !IsOfferGone(&APIError{Code: "offer_expired"}) || IsOfferGone(&APIError{Status: 422, Code: "x"}) {
		t.Error("IsOfferGone")
	}
	if IsOfferExpired(&APIError{Status: 404, Code: "not_found"}) {
		t.Error("IsOfferExpired is codes only")
	}
}

func TestOptions_perCallTimeoutDefaultsAndOverrides(t *testing.T) {
	cl, err := New(testToken, "http://x", nil)
	if err != nil {
		t.Fatal(err)
	}
	o := cl.(*httpClient).opts
	if o.SearchTimeout != 20*time.Second || o.GetOfferTimeout != 10*time.Second || o.CreateOrderTimeout != 45*time.Second ||
		o.ListTimeout != 15*time.Second || o.CancelTimeout != 15*time.Second || o.MaxRetryWait != 5*time.Second {
		t.Errorf("defaults %+v", o)
	}
	cl, err = NewWithOptions(testToken, "http://x", nil, Options{CreateOrderTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	o = cl.(*httpClient).opts
	if o.CreateOrderTimeout != time.Second || o.SearchTimeout != 20*time.Second {
		t.Errorf("override %+v", o)
	}
	if _, err := NewWithOptions("duffel_live_x", "", nil, Options{}); err == nil {
		t.Error("live token accepted")
	}
}

func TestOptions_searchTimeoutIsIndependentOfOrderTimeout(t *testing.T) {
	release := make(chan struct{})
	c := newTestClient(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/air/offer_requests" {
			time.Sleep(120 * time.Millisecond) // slower than the order timeout below, faster than search's
			_, _ = w.Write(fixture(t, "offer_request.json"))
			return
		}
		<-release
	})
	t.Cleanup(func() { close(release) })
	c.opts.CreateOrderTimeout = 30 * time.Millisecond
	c.opts.SearchTimeout = 2 * time.Second
	if _, err := c.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"}); err != nil {
		t.Fatalf("search must use its own timeout: %v", err)
	}
}

// ---- Fake mirrors live behaviour ----

func searchOne(t *testing.T, f *Fake, q OfferQuery) []Offer {
	t.Helper()
	o, err := f.SearchOffers(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

var routeQ = OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"}

func TestFake_searchMintsRequestIdentityAndFreshIDs(t *testing.T) {
	f := NewFake(fakeOffers())
	a := searchOne(t, f, routeQ)
	b := searchOne(t, f, routeQ)
	if len(a) != 2 || a[0].OfferRequestID == "" || a[0].OfferRequestID != a[1].OfferRequestID {
		t.Fatalf("offers of one search share a request id: %+v", a)
	}
	if b[0].OfferRequestID == a[0].OfferRequestID || b[0].ID == a[0].ID || b[1].ID == a[1].ID {
		t.Errorf("new search must yield fresh ids: %+v vs %+v", a, b)
	}
	if got, err := f.GetOffer(context.Background(), a[0].ID); err != nil || got.ID != a[0].ID {
		t.Errorf("minted offer must be gettable: %+v %v", got, err)
	}
}

func TestFake_secondOrderFromSameSearchIsAlreadyBooked(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	offers := searchOne(t, f, routeQ)
	first, err := f.CreateOrder(ctx, inst(offers[0].ID, offers[0].TotalAmount, "k1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.CreateOrder(ctx, inst(offers[0].ID, offers[0].TotalAmount, "k1"))
	if !IsAlreadyBooked(err) {
		t.Fatalf("same offer again: %v", err)
	}
	if _, err = f.CreateOrder(ctx, inst(offers[1].ID, offers[1].TotalAmount, "k2")); !IsAlreadyBooked(err) {
		t.Fatalf("other offer, same request: %v", err)
	}
	if len(f.Orders()) != 1 || f.CreateCalls() != 3 {
		t.Errorf("orders %d calls %d", len(f.Orders()), f.CreateCalls())
	}
	fresh := searchOne(t, f, routeQ)
	second, err := f.CreateOrder(ctx, inst(fresh[0].ID, fresh[0].TotalAmount, "k3"))
	if err != nil || second.ID == first.ID {
		t.Errorf("fresh search can book: %+v %v", second, err)
	}
}

func TestFake_failedAttemptsDoNotBurnTheRequest(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	offers := searchOne(t, f, routeQ)
	f.FailInstantOnly()
	if _, err := f.CreateOrder(ctx, inst(offers[0].ID, offers[0].TotalAmount, "a")); !IsPaymentUnavailable(err) {
		t.Fatal(err)
	}
	if _, err := f.CreateOrder(ctx, hold(offers[0].ID, "a")); err != nil {
		t.Errorf("hold fallback on same offer after failed instant: %v", err)
	}
}

func TestFake_afterCommitFailureBurnsTheRequest(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	offers := searchOne(t, f, routeQ)
	f.FailNextCreateAfterCommit(errors.New("timeout"))
	_, err := f.CreateOrder(ctx, hold(offers[0].ID, "k"))
	if !IsAmbiguous(err) {
		t.Fatal(err)
	}
	if _, err := f.CreateOrder(ctx, hold(offers[0].ID, "k")); !IsAlreadyBooked(err) {
		t.Errorf("blind resend: %v", err)
	}
	res, _ := f.FindOrderByIdempotencyKey(ctx, "k")
	if !res.Found || len(f.Orders()) != 1 {
		t.Errorf("%+v", res)
	}
}

func TestFake_cancelSetsCancelledAt(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	o, _ := f.CreateOrder(ctx, hold("off_a", "k"))
	if o.Cancelled() {
		t.Fatal("new order cancelled")
	}
	if err := f.CancelOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	res, _ := f.FindOrderByIdempotencyKey(ctx, "k")
	if !res.Found || !res.Order.Cancelled() || !f.Orders()[0].Cancelled() {
		t.Errorf("%+v", res)
	}
	if err := f.CancelOrder(ctx, o.ID); err != nil {
		t.Errorf("recancel is idempotent like the client: %v", err)
	}
}

func TestFake_realCodes(t *testing.T) {
	f := NewFake(fakeOffers())
	_, err := f.CreateOrder(context.Background(), hold("off_b", "k"))
	var ae *APIError
	if !errors.As(err, &ae) || ae.Type != "validation_error" || ae.Code != "not_valid_with_selected_offer" || ae.Pointer != "/type" || !strings.Contains(ae.Message, "type") {
		t.Errorf("%+v", ae)
	}
	f.AllowDoubleBooking(true)
	if _, err := f.CreateOrder(context.Background(), inst("off_a", "100.00", "x")); err != nil {
		t.Fatal(err)
	}
}
