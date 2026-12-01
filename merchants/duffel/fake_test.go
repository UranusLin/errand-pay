package duffel

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func fakeOffers() []Offer {
	d := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	exp := time.Now().Add(time.Hour)
	return []Offer{
		{ID: "off_a", TotalAmount: "100.00", Currency: "USD", ExpiresAt: exp, Cabin: "economy", PassengerIDs: []string{"pas_1"}, Slices: []Slice{{Origin: "TPE", Destination: "NRT", DepartAt: d}}},
		{ID: "off_b", TotalAmount: "300.00", Currency: "USD", ExpiresAt: exp, Cabin: "business", PassengerIDs: []string{"pas_1"}, Slices: []Slice{{Origin: "TPE", Destination: "NRT", DepartAt: d}}},
		{ID: "off_c", TotalAmount: "90.00", Currency: "USD", ExpiresAt: exp, Cabin: "economy", PassengerIDs: []string{"pas_1"}, Slices: []Slice{{Origin: "TPE", Destination: "KIX", DepartAt: d}}},
	}
}

func TestFake_searchFilters(t *testing.T) {
	f := NewFake(fakeOffers())
	got, _ := f.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1})
	if len(got) != 1 || got[0].ID != "off_a" {
		t.Errorf("%+v", got)
	}
	got, _ = f.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-21"})
	if len(got) != 0 {
		t.Errorf("date filter %+v", got)
	}
	got, _ = f.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"})
	if len(got) != 2 {
		t.Errorf("empty cabin should match all: %+v", got)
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

func TestFake_createOrderRefsAndIdempotency(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	r := OrderRequest{OfferID: "off_a", IdempotencyKey: "k1"}
	o1, err := f.CreateOrder(ctx, r)
	if err != nil || o1.BookingReference != "FAKE01" || o1.TotalAmount != "100.00" || o1.Hold {
		t.Fatalf("%+v %v", o1, err)
	}
	o1b, _ := f.CreateOrder(ctx, r)
	if o1b.ID != o1.ID || o1b.BookingReference != "FAKE01" {
		t.Errorf("replay %+v", o1b)
	}
	o2, _ := f.CreateOrder(ctx, OrderRequest{OfferID: "off_b", Hold: true, IdempotencyKey: "k2"})
	if o2.BookingReference != "FAKE02" || !o2.Hold || o2.PaymentRequiredBy == nil {
		t.Errorf("%+v", o2)
	}
	if len(f.Orders()) != 2 || f.CreateCalls() != 3 {
		t.Errorf("orders %d calls %d", len(f.Orders()), f.CreateCalls())
	}
	if got, ok := f.OrderByIdempotencyKey("k2"); !ok || got.ID != o2.ID {
		t.Errorf("lookup %+v %v", got, ok)
	}
	if _, ok := f.OrderByIdempotencyKey("zz"); ok {
		t.Error("phantom")
	}
}

func TestFake_scriptedFailures(t *testing.T) {
	f := NewFake(fakeOffers())
	ctx := context.Background()
	f.FailInstantOnly()
	if _, err := f.CreateOrder(ctx, OrderRequest{OfferID: "off_a", IdempotencyKey: "a"}); !IsPaymentUnavailable(err) {
		t.Errorf("instant: %v", err)
	}
	if _, err := f.CreateOrder(ctx, OrderRequest{OfferID: "off_a", Hold: true, IdempotencyKey: "a2"}); err != nil {
		t.Errorf("hold: %v", err)
	}
	if len(f.Orders()) != 1 {
		t.Errorf("failed create must not record order")
	}
	boom := &APIError{Status: 500}
	f.FailNextCreate(boom)
	if _, err := f.CreateOrder(ctx, OrderRequest{OfferID: "off_a", Hold: true, IdempotencyKey: "b"}); !errors.Is(err, boom) {
		t.Errorf("got %v", err)
	}
	if _, err := f.CreateOrder(ctx, OrderRequest{OfferID: "off_a", Hold: true, IdempotencyKey: "b"}); err != nil {
		t.Errorf("next call should succeed: %v", err)
	}
	f.Expire("off_c")
	if _, err := f.CreateOrder(ctx, OrderRequest{OfferID: "off_c", Hold: true}); !IsOfferExpired(err) {
		t.Errorf("expired offer: %v", err)
	}
	if err := f.CancelOrder(ctx, "ghost"); err == nil {
		t.Error("cancel unknown")
	}
}

func TestFake_concurrent(t *testing.T) {
	f := NewFake(fakeOffers())
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = f.CreateOrder(context.Background(), OrderRequest{OfferID: "off_a", IdempotencyKey: "same"})
			_, _ = f.SearchOffers(context.Background(), OfferQuery{Origin: "TPE", Destination: "NRT", Date: "2026-12-20"})
		}()
	}
	wg.Wait()
	if len(f.Orders()) != 1 || f.CreateCalls() != 50 {
		t.Errorf("orders %d calls %d", len(f.Orders()), f.CreateCalls())
	}
}

var _ Client = (*Fake)(nil)
