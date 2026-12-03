package duffel

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func fakeOffers() []Offer {
	d := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	exp := time.Now().Add(time.Hour)
	return []Offer{
		{ID: "off_a", TotalAmount: "100.00", Currency: "USD", ExpiresAt: exp, Cabin: "economy", Holdable: true, PassengerIDs: []string{"pas_1"}, Slices: []Slice{{Origin: "TPE", Destination: "NRT", DepartAt: d}}},
		{ID: "off_b", TotalAmount: "300.00", Currency: "USD", ExpiresAt: exp, Cabin: "business", PassengerIDs: []string{"pas_1"}, Slices: []Slice{{Origin: "TPE", Destination: "NRT", LocalDepartAt: "2026-12-20T08:00:00"}}},
		{ID: "off_c", TotalAmount: "90.00", Currency: "USD", ExpiresAt: exp, Cabin: "economy", PassengerIDs: []string{"pas_1"}, Slices: []Slice{{Origin: "TPE", Destination: "KIX", DepartAt: d}}},
	}
}

var ada = []Passenger{{ID: "pas_1", GivenName: "Ada", FamilyName: "Lovelace", BornOn: "1990-01-01"}}

func inst(offer, amount, key string) OrderRequest {
	return OrderRequest{OfferID: offer, TotalAmount: amount, Currency: "USD", IdempotencyKey: key, Passengers: ada}
}

func hold(offer, key string) OrderRequest {
	return OrderRequest{OfferID: offer, Hold: true, IdempotencyKey: key, Passengers: ada}
}

func TestFake_searchFilters(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	got, _ := f.SearchOffers(ctx, OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1})
	if len(got) != 1 || !strings.HasPrefix(got[0].ID, "off_a.") {
		t.Errorf("%+v", got)
	}
	if got, _ = f.SearchOffers(ctx, OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-21"}); len(got) != 0 {
		t.Errorf("date filter %+v", got)
	}
	if got, _ = f.SearchOffers(ctx, OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"}); len(got) != 2 {
		t.Errorf("empty cabin should match all (local-time offer too): %+v", got)
	}
}

func TestFake_holdableDefaultsToInstantOnlyAndCopies(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	o, _ := f.GetOffer(ctx, "off_b")
	if !o.RequiresInstantPayment || o.Holdable {
		t.Errorf("default must be instant-only: %+v", o)
	}
	a, _ := f.GetOffer(ctx, "off_a")
	if a.RequiresInstantPayment || !a.Holdable {
		t.Errorf("holdable: %+v", a)
	}
	a.PassengerIDs[0] = "mutated"
	a.Slices[0].Origin = "XXX"
	again, _ := f.GetOffer(ctx, "off_a")
	if again.PassengerIDs[0] != "pas_1" || again.Slices[0].Origin != "TPE" {
		t.Error("returned offer aliases fake state")
	}
	_, err := f.CreateOrder(ctx, hold("off_b", "k"))
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != CodeNotValidWithSelectedOffer {
		t.Errorf("hold on instant-only offer must fail with fake code, got %v", err)
	}
	if _, err := f.CreateOrder(ctx, hold("off_a", "k")); err != nil {
		t.Error(err)
	}
}

func TestFake_getOfferScripts(t *testing.T) {
	f := NewFake(fakeOffers())
	f.SetPrice("off_a", "111.00")
	o, err := f.GetOffer(context.Background(), "off_a")
	if err != nil || o.TotalAmount != "111.00" {
		t.Fatalf("%+v %v", o, err)
	}
	f.Expire("off_a")
	if _, err := f.GetOffer(context.Background(), "off_a"); !IsOfferExpired(err) {
		t.Errorf("want expired, got %v", err)
	}
	if _, err := f.GetOffer(context.Background(), "nope"); err == nil {
		t.Error("unknown offer")
	}
}

func TestFake_doubleBookingIsObservableWhenAllowed(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	ctx := context.Background()
	o1, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k1"))
	if err != nil || o1.BookingReference != "FAKE01" || o1.TotalAmount != "100.00" || o1.Hold {
		t.Fatalf("%+v %v", o1, err)
	}
	o2, _ := f.CreateOrder(ctx, inst("off_a", "100.00", "k2"))
	if o2.ID == o1.ID || o2.BookingReference != "FAKE02" || len(f.Orders()) != 2 || f.CreateCalls() != 2 {
		t.Errorf("second order expected: %+v orders %d", o2, len(f.Orders()))
	}
	if got, ok := f.OrderByIdempotencyKey("k2"); !ok || got.ID != o2.ID || got.BookingReference != "FAKE02" {
		t.Errorf("k2 lookup: %+v", got)
	}
	if got, ok := f.OrderByIdempotencyKey("k1"); !ok || got.ID != o1.ID {
		t.Errorf("k1 lookup: %+v", got)
	}
	h, _ := f.CreateOrder(ctx, hold("off_a", "k3"))
	if !h.Hold || h.PaymentRequiredBy == nil {
		t.Errorf("%+v", h)
	}
	f.mu.Lock()
	f.orders = append(f.orders, fakeOrder{Order: Order{ID: "dup"}, key: "k1"})
	f.mu.Unlock()
	if got, ok := f.OrderByIdempotencyKey("k1"); !ok || got.ID != "dup" {
		t.Errorf("lookup returns the latest: %+v", got)
	}
	f.mu.Lock()
	f.orders = f.orders[:len(f.orders)-1]
	f.mu.Unlock()
	if _, ok := f.OrderByIdempotencyKey("zz"); ok {
		t.Error("phantom")
	}
	orders := f.Orders()
	*orders[2].PaymentRequiredBy = time.Time{}
	if f.Orders()[2].PaymentRequiredBy.IsZero() {
		t.Error("Orders aliases internal pointer")
	}
}

func TestFake_honourIdempotency(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	f.HonourIdempotency(true)
	ctx := context.Background()
	o1, _ := f.CreateOrder(ctx, inst("off_a", "100.00", "k1"))
	o2, _ := f.CreateOrder(ctx, inst("off_a", "100.00", "k1"))
	if o1.ID != o2.ID || len(f.Orders()) != 1 || f.CreateCalls() != 2 {
		t.Errorf("%+v %+v orders %d", o1, o2, len(f.Orders()))
	}
}

func TestFake_rejectDuplicateBookings(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	f.RejectDuplicateBookings()
	ctx := context.Background()
	if _, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k1")); err != nil {
		t.Fatal(err)
	}
	_, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k2"))
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != "duplicate_booking" {
		t.Errorf("%v", err)
	}
	other := inst("off_a", "100.00", "k3")
	other.Passengers = []Passenger{{ID: "pas_1", GivenName: "Grace", FamilyName: "Hopper", BornOn: "1985-02-02"}}
	if _, err := f.CreateOrder(ctx, other); err != nil {
		t.Errorf("different passengers allowed: %v", err)
	}
}

func TestFake_failAfterCommit(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	ctx := context.Background()
	boom := errors.New("timeout")
	f.FailNextCreateAfterCommit(boom)
	_, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k1"))
	if !IsAmbiguous(err) || !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
	if len(f.Orders()) != 1 {
		t.Fatal("order must exist")
	}
	res, ferr := f.FindOrderByIdempotencyKey(ctx, "k1")
	if ferr != nil || !res.Found || !res.Conclusive || res.Order.BookingReference != "FAKE01" {
		t.Errorf("reconcile: %+v %v", res, ferr)
	}
	if res, _ := f.FindOrderByIdempotencyKey(ctx, "none"); res.Found || !res.Conclusive {
		t.Errorf("absent should be conclusive: %+v", res)
	}
	f.SetFindInconclusive(true)
	if res, _ := f.FindOrderByIdempotencyKey(ctx, "k1"); res.Found || res.Conclusive {
		t.Errorf("scripted unknown: %+v", res)
	}
	f.SetFindInconclusive(false)
	if _, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k2")); err != nil {
		t.Errorf("only the next call fails: %v", err)
	}
}

func TestFake_priceChangedAndValidation(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	ctx := context.Background()
	f.SetPrice("off_a", "111.00")
	if _, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k")); !IsPriceChanged(err) {
		t.Errorf("want amount mismatch, got %v", err)
	}
	cur := inst("off_a", "111.00", "k")
	cur.Currency = "EUR"
	if _, err := f.CreateOrder(ctx, cur); !IsCurrencyMismatch(err) || IsPriceChanged(err) {
		t.Errorf("want currency mismatch, got %v", err)
	}
	if _, err := f.CreateOrder(ctx, inst("off_a", "111.00", "k")); err != nil {
		t.Errorf("current price accepted: %v", err)
	}
	if _, err := f.CreateOrder(ctx, OrderRequest{OfferID: "off_a", Passengers: ada}); err == nil {
		t.Error("instant without price must fail like the real client")
	}
	if len(f.Orders()) != 1 {
		t.Error("failures must not create orders")
	}
}

func TestFake_scriptedFailures(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	ctx := context.Background()
	f.FailInstantOnly()
	if _, err := f.CreateOrder(ctx, inst("off_a", "100.00", "a")); !IsPaymentUnavailable(err) {
		t.Errorf("instant: %v", err)
	}
	if _, err := f.CreateOrder(ctx, hold("off_a", "a2")); err != nil {
		t.Errorf("hold: %v", err)
	}
	if len(f.Orders()) != 1 {
		t.Errorf("failed create must not record order")
	}
	boom := &APIError{Status: 500}
	f.FailNextCreate(boom)
	if _, err := f.CreateOrder(ctx, hold("off_a", "b")); !errors.Is(err, boom) {
		t.Errorf("got %v", err)
	}
	if _, err := f.CreateOrder(ctx, hold("off_a", "b")); err != nil {
		t.Errorf("next call should succeed: %v", err)
	}
	f.Expire("off_c")
	if _, err := f.CreateOrder(ctx, hold("off_c", "")); !IsOfferExpired(err) {
		t.Errorf("expired offer: %v", err)
	}
	if err := f.CancelOrder(ctx, "ghost"); err == nil {
		t.Error("cancel unknown")
	}
	if err := f.CancelOrder(ctx, "ord_fake_01"); err != nil || !f.Cancelled("ord_fake_01") {
		t.Error("cancel known")
	}
}

func TestFake_concurrent(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	f.HonourIdempotency(true)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = f.CreateOrder(context.Background(), inst("off_a", "100.00", "same"))
			_, _ = f.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"})
			_, _ = f.FindOrderByIdempotencyKey(context.Background(), "same")
		}()
	}
	wg.Wait()
	if len(f.Orders()) != 1 || f.CreateCalls() != 50 {
		t.Errorf("orders %d calls %d", len(f.Orders()), f.CreateCalls())
	}
}

func TestFake_afterCommitWithReturnsErrorAsGiven(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	offers, _ := f.SearchOffers(ctx, OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"})
	clean := &APIError{Status: 400, Code: "bad_request"}
	f.FailNextCreateAfterCommitWith(clean)
	_, err := f.CreateOrder(ctx, hold(offers[0].ID, "kk"))
	if !errors.Is(err, clean) || IsAmbiguous(err) {
		t.Fatalf("must be returned verbatim: %v", err)
	}
	got := f.OrdersByIdempotencyKey("kk")
	if len(got) != 1 || got[0].Cancelled() {
		t.Fatalf("committed order: %+v", got)
	}
	if _, err := f.CreateOrder(ctx, hold(offers[0].ID, "kk")); !IsAlreadyBooked(err) {
		t.Errorf("request consumed: %v", err)
	}
	if len(f.OrdersByIdempotencyKey("")) != 0 || len(f.OrdersByIdempotencyKey("nope")) != 0 {
		t.Error("empty/unknown key")
	}
}

func TestFake_findPrefersLiveOrder(t *testing.T) {
	f := NewFake(fakeOffers())
	f.AllowDoubleBooking(true)
	ctx := context.Background()
	a, err := f.CreateOrder(ctx, inst("off_a", "100.00", "k"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.CreateOrder(ctx, inst("off_c", "90.00", "k"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.CancelOrder(ctx, b.ID); err != nil { // the newest one is cancelled
		t.Fatal(err)
	}
	res, _ := f.FindOrderByIdempotencyKey(ctx, "k")
	if !res.Found || res.Order.ID != a.ID || res.Order.Cancelled() {
		t.Fatalf("%+v", res)
	}
	_ = f.CancelOrder(ctx, a.ID)
	if res, _ = f.FindOrderByIdempotencyKey(ctx, "k"); !res.Found || !res.Order.Cancelled() || !res.Conclusive {
		t.Fatalf("all cancelled: %+v", res)
	}
}

// TestFake_rejectsInvalidPhone mirrors the sandbox: a passenger phone that is
// not E.164, or a NANP number with area code 555, is a 422
// validation_error/invalid_phone_number (observed live 2026-12-03 for
// +15555550123; +14155550123, exchange 555, was accepted).
func TestFake_rejectsInvalidPhone(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		phone string
		ok    bool
	}{
		{"+14155550123", true},
		{"+886912345678", true},
		{"", true},
		{"+15555550123", false},
		{"14155550123", false},
		{"+1415555012", false},
		{"+0123456789", false},
		{"+1 415 555 0123", false},
		{"+14155550123x", false},
		{"+11155550123", false},
	} {
		f := NewFake(fakeOffers())
		r := inst("off_a", "100.00", "k")
		r.Passengers = []Passenger{{ID: "pas_1", GivenName: "Ada", FamilyName: "Lovelace", BornOn: "1990-01-01", PhoneNumber: tc.phone}}
		_, err := f.CreateOrder(ctx, r)
		var ae *APIError
		switch {
		case tc.ok && err != nil:
			t.Errorf("%q: %v", tc.phone, err)
		case !tc.ok && (!errors.As(err, &ae) || ae.Status != 422 || ae.Type != "validation_error" || ae.Code != "invalid_phone_number"):
			t.Errorf("%q: err %v, want 422 validation_error/invalid_phone_number", tc.phone, err)
		}
	}
}
