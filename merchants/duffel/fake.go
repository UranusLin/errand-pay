package duffel

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fake is a deterministic in-memory Client for other packages' tests. It is
// safe for concurrent use.
//
// Like the real Duffel API (which documents no server-side idempotency) it does
// NOT de-duplicate by default: a second CreateOrder for the same offer creates
// a second order, so double booking is observable. Opt in to other behaviours
// with HonourIdempotency and RejectDuplicateBookings.
//
// # Not Duffel behaviour
//
// These are inventions of the Fake; do not rely on them against the real API:
//   - FakeCodeHoldNotAvailable: Duffel documents no code for holding an offer
//     that requires instant payment.
//   - RejectDuplicateBookings is a heuristic (same offer id, same passenger
//     names and birth dates, order not cancelled); Duffel's duplicate_booking
//     detection rules are not documented.
//   - Ids are ord_fake_NN and booking references FAKENN, counted per Fake.
//   - A hold order's PaymentRequiredBy is offer ExpiresAt plus 72 hours.
//   - FindOrderByIdempotencyKey is conclusive and sees every order unless
//     SetFindInconclusive(true).
type Fake struct {
	mu        sync.Mutex
	offers    map[string]Offer
	order     []string // offer ids in insertion order
	expired   map[string]bool
	orders    []fakeOrder
	cancelled map[string]bool
	calls     []OrderRequest

	failNext        error
	failAfterCommit error
	failInst        bool
	honourIdem      bool
	rejectDup       bool
	findUnknown     bool
	holdWindow      time.Duration
}

type fakeOrder struct {
	Order
	key     string
	offerID string
	paxSig  string
}

var _ Client = (*Fake)(nil)

// FakeCodeHoldNotAvailable is the Fake-only error code for holding an offer
// that is not Holdable. It is not a Duffel code.
const FakeCodeHoldNotAvailable = "hold_not_available"

// NewFake builds a Fake serving the given offers. Hand-built offers are
// instant-only unless Holdable is set.
func NewFake(offers []Offer) *Fake {
	f := &Fake{offers: map[string]Offer{}, expired: map[string]bool{}, cancelled: map[string]bool{}, holdWindow: 72 * time.Hour}
	for _, o := range offers {
		o.RequiresInstantPayment = !o.Holdable
		f.offers[o.ID] = cloneOffer(o)
		f.order = append(f.order, o.ID)
	}
	return f
}

func cloneOffer(o Offer) Offer {
	o.Slices = append([]Slice(nil), o.Slices...)
	o.PassengerIDs = append([]string(nil), o.PassengerIDs...)
	return o
}

func cloneOrder(o Order) Order {
	if o.PaymentRequiredBy != nil {
		t := *o.PaymentRequiredBy
		o.PaymentRequiredBy = &t
	}
	return o
}

// SetPrice scripts GetOffer/CreateOrder to see a changed price. Callers that
// pass the old TotalAmount then get a price_changed error.
func (f *Fake) SetPrice(offerID, amount string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if o, ok := f.offers[offerID]; ok {
		o.TotalAmount = amount
		f.offers[offerID] = o
	}
}

// Expire makes the offer answer as expired.
func (f *Fake) Expire(offerID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expired[offerID] = true
}

// FailNextCreate makes the next CreateOrder return err once; no order is created.
func (f *Fake) FailNextCreate(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failNext = err
}

// FailNextCreateAfterCommit makes the next successful CreateOrder create and
// record the order but return an *AmbiguousOrderError wrapping err, modelling a
// timeout or 5xx after Duffel created the order.
func (f *Fake) FailNextCreateAfterCommit(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAfterCommit = err
}

// FailInstantOnly makes every instant CreateOrder fail with a
// payment-unavailable error while hold orders succeed.
func (f *Fake) FailInstantOnly() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failInst = true
}

// HonourIdempotency (off by default) makes a repeated IdempotencyKey return the
// first order instead of creating another. Real Duffel is not documented to do so.
func (f *Fake) HonourIdempotency(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.honourIdem = on
}

// RejectDuplicateBookings makes an order with the same offer and passengers as
// an existing one fail with a duplicate_booking APIError.
func (f *Fake) RejectDuplicateBookings() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rejectDup = true
}

// CreateCalls is the number of CreateOrder invocations, including failures.
func (f *Fake) CreateCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// Calls returns a copy of every CreateOrder request received.
func (f *Fake) Calls() []OrderRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]OrderRequest, len(f.calls))
	for i, c := range f.calls {
		c.Passengers = append([]Passenger(nil), c.Passengers...)
		out[i] = c
	}
	return out
}

// Orders returns copies of the orders created, oldest first.
func (f *Fake) Orders() []Order {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Order, len(f.orders))
	for i, o := range f.orders {
		out[i] = cloneOrder(o.Order)
	}
	return out
}

// OrderByIdempotencyKey returns the most recent order created under key.
func (f *Fake) OrderByIdempotencyKey(key string) (Order, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.findLocked(key)
}

func (f *Fake) findLocked(key string) (Order, bool) {
	if key == "" {
		return Order{}, false
	}
	for i := len(f.orders) - 1; i >= 0; i-- {
		if f.orders[i].key == key {
			return cloneOrder(f.orders[i].Order), true
		}
	}
	return Order{}, false
}

// FindOrderByIdempotencyKey sees every order, including those created by
// FailNextCreateAfterCommit. The result is conclusive unless
// SetFindInconclusive(true) scripts the "unknown" case.
func (f *Fake) FindOrderByIdempotencyKey(_ context.Context, key string) (FindResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.findUnknown {
		return FindResult{}, nil
	}
	o, ok := f.findLocked(key)
	return FindResult{Order: o, Found: ok, Conclusive: true}, nil
}

// SetFindInconclusive makes FindOrderByIdempotencyKey answer Found=false,
// Conclusive=false (unknown), as when the real listing was truncated.
func (f *Fake) SetFindInconclusive(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.findUnknown = on
}

// Cancelled reports whether CancelOrder succeeded for the order.
func (f *Fake) Cancelled(orderID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancelled[orderID]
}

// SearchOffers filters the scripted offers by route, date and cabin.
func (f *Fake) SearchOffers(_ context.Context, q OfferQuery) ([]Offer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Offer
	for _, id := range f.order {
		o := f.offers[id]
		if f.expired[id] || len(o.Slices) == 0 {
			continue
		}
		s := o.Slices[0]
		if s.Origin != q.Origin || s.Destination != q.Destination {
			continue
		}
		if q.Date != "" && sliceDate(s) != q.Date {
			continue
		}
		if q.Cabin != "" && o.Cabin != q.Cabin {
			continue
		}
		out = append(out, cloneOffer(o))
	}
	return out, nil
}

func sliceDate(s Slice) string {
	if !s.DepartAt.IsZero() {
		return s.DepartAt.Format("2006-01-02")
	}
	if len(s.LocalDepartAt) >= 10 {
		return s.LocalDepartAt[:10]
	}
	return ""
}

func (f *Fake) lookup(id string) (Offer, error) {
	o, ok := f.offers[id]
	if !ok {
		return Offer{}, &APIError{Status: 404, Type: "invalid_request_error", Code: "not_found", Title: "Not found", Message: "offer " + id}
	}
	if f.expired[id] {
		return Offer{}, &APIError{Status: 422, Type: "invalid_state_error", Code: "offer_expired", Title: "Offer expired", Message: "offer " + id}
	}
	return cloneOffer(o), nil
}

// GetOffer returns the offer with any scripted price, or an expired/not-found error.
func (f *Fake) GetOffer(_ context.Context, id string) (Offer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lookup(id)
}

func paxSignature(ps []Passenger) string {
	parts := make([]string, len(ps))
	for i, p := range ps {
		parts[i] = strings.ToLower(p.GivenName + "|" + p.FamilyName + "|" + p.BornOn)
	}
	sort.Strings(parts)
	return strings.Join(parts, ";")
}

// CreateOrder records the call and applies the scripted behaviours.
func (f *Fake) CreateOrder(_ context.Context, r OrderRequest) (Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r)
	if err := validateOrderRequest(r); err != nil {
		return Order{}, err
	}
	if f.honourIdem && r.IdempotencyKey != "" {
		if o, ok := f.findLocked(r.IdempotencyKey); ok {
			return o, nil
		}
	}
	if f.failNext != nil {
		err := f.failNext
		f.failNext = nil
		return Order{}, err
	}
	if f.failInst && !r.Hold {
		return Order{}, &APIError{Status: 422, Type: "invalid_state_error", Code: "insufficient_balance", Title: "Insufficient balance", Message: "fake: instant payment unavailable"}
	}
	o, err := f.lookup(r.OfferID)
	if err != nil {
		return Order{}, err
	}
	if r.Hold && !o.Holdable {
		return Order{}, &APIError{Status: 422, Type: "invalid_state_error", Code: FakeCodeHoldNotAvailable, Title: "Hold not available", Message: "fake: offer requires instant payment"}
	}
	if !r.Hold && (r.TotalAmount != o.TotalAmount || r.Currency != o.Currency) {
		return Order{}, &APIError{Status: 422, Type: "airline_error", Code: "price_changed", Title: "Price changed", Message: "fake: offer price is " + o.TotalAmount + " " + o.Currency}
	}
	sig := paxSignature(r.Passengers)
	if f.rejectDup {
		for _, e := range f.orders {
			if e.offerID == r.OfferID && e.paxSig == sig && !f.cancelled[e.ID] {
				return Order{}, &APIError{Status: 422, Type: "airline_error", Code: "duplicate_booking", Title: "Duplicate booking", Message: "fake: same offer and passengers already booked"}
			}
		}
	}
	n := len(f.orders) + 1
	ord := Order{ID: fmt.Sprintf("ord_fake_%02d", n), BookingReference: fmt.Sprintf("FAKE%02d", n), TotalAmount: o.TotalAmount, Currency: o.Currency, Hold: r.Hold}
	if r.Hold {
		t := o.ExpiresAt.Add(f.holdWindow)
		ord.PaymentRequiredBy = &t
	}
	f.orders = append(f.orders, fakeOrder{Order: ord, key: r.IdempotencyKey, offerID: r.OfferID, paxSig: sig})
	if f.failAfterCommit != nil {
		err := f.failAfterCommit
		f.failAfterCommit = nil
		return Order{}, &AmbiguousOrderError{Reason: "fake: failure after commit", Err: err}
	}
	return cloneOrder(ord), nil
}

// CancelOrder marks a known order cancelled.
func (f *Fake) CancelOrder(_ context.Context, orderID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.orders {
		if o.ID == orderID {
			f.cancelled[orderID] = true
			return nil
		}
	}
	return &APIError{Status: 404, Type: "invalid_request_error", Code: "not_found", Title: "Not found", Message: "order " + orderID}
}
