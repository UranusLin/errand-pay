package duffel

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Fake is a deterministic in-memory Client for other packages' tests. It is
// safe for concurrent use.
type Fake struct {
	mu         sync.Mutex
	offers     map[string]Offer
	order      []string // offer ids in insertion order
	expired    map[string]bool
	orders     []Order
	byKey      map[string]int // idempotency key -> index in orders
	cancelled  map[string]bool
	calls      []OrderRequest
	failNext   error
	failInst   bool
	holdWindow time.Duration
}

var _ Client = (*Fake)(nil)

// NewFake builds a Fake serving the given offers.
func NewFake(offers []Offer) *Fake {
	f := &Fake{offers: map[string]Offer{}, expired: map[string]bool{}, byKey: map[string]int{}, cancelled: map[string]bool{}, holdWindow: 72 * time.Hour}
	for _, o := range offers {
		f.offers[o.ID] = o
		f.order = append(f.order, o.ID)
	}
	return f
}

// SetPrice scripts GetOffer/CreateOrder to return a changed price.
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

// FailNextCreate makes the next non-replayed CreateOrder return err once.
func (f *Fake) FailNextCreate(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failNext = err
}

// FailInstantOnly makes every instant CreateOrder fail with a
// payment-unavailable error while hold orders succeed.
func (f *Fake) FailInstantOnly() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failInst = true
}

// CreateCalls is the number of CreateOrder invocations, including replays and failures.
func (f *Fake) CreateCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// Calls returns a copy of every CreateOrder request received.
func (f *Fake) Calls() []OrderRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]OrderRequest(nil), f.calls...)
}

// Orders returns the distinct orders created.
func (f *Fake) Orders() []Order {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Order(nil), f.orders...)
}

// OrderByIdempotencyKey looks up the order created under key.
func (f *Fake) OrderByIdempotencyKey(key string) (Order, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i, ok := f.byKey[key]
	if !ok {
		return Order{}, false
	}
	return f.orders[i], true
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
		if q.Date != "" && s.DepartAt.Format("2006-01-02") != q.Date {
			continue
		}
		if q.Cabin != "" && o.Cabin != q.Cabin {
			continue
		}
		out = append(out, o)
	}
	return out, nil
}

func (f *Fake) lookup(id string) (Offer, error) {
	o, ok := f.offers[id]
	if !ok {
		return Offer{}, &APIError{Status: 404, Type: "invalid_request_error", Code: "not_found", Title: "Not found", Message: "offer " + id}
	}
	if f.expired[id] {
		return Offer{}, &APIError{Status: 422, Type: "invalid_state_error", Code: "offer_expired", Title: "Offer expired", Message: "offer " + id}
	}
	return o, nil
}

// GetOffer returns the offer with any scripted price, or an expired/not-found error.
func (f *Fake) GetOffer(_ context.Context, id string) (Offer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lookup(id)
}

// CreateOrder records the call, honours IdempotencyKey and scripted failures.
func (f *Fake) CreateOrder(_ context.Context, r OrderRequest) (Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r)
	if r.IdempotencyKey != "" {
		if i, ok := f.byKey[r.IdempotencyKey]; ok {
			return f.orders[i], nil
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
	n := len(f.orders) + 1
	ord := Order{ID: fmt.Sprintf("ord_fake_%02d", n), BookingReference: fmt.Sprintf("FAKE%02d", n), TotalAmount: o.TotalAmount, Currency: o.Currency, Hold: r.Hold}
	if r.Hold {
		t := o.ExpiresAt.Add(f.holdWindow)
		ord.PaymentRequiredBy = &t
	}
	f.orders = append(f.orders, ord)
	if r.IdempotencyKey != "" {
		f.byKey[r.IdempotencyKey] = n - 1
	}
	return ord, nil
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
