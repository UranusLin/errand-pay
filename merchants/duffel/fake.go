package duffel

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fake is a deterministic in-memory Client for other packages' tests. It is
// safe for concurrent use.
//
// It mirrors the live sandbox where that was observed (2026-12-02): Duffel
// allows ONE order per offer request, so a second CreateOrder for an offer
// from the same search fails with 422 validation_error
// offer_request_already_booked (IsAlreadyBooked). SearchOffers mints a fresh
// offer request id and fresh offer ids on every call; offers handed to NewFake
// and fetched without a search belong to one implicit request, "orq_fake_00".
// A failed attempt (scripted failure, instant payment unavailable, price
// mismatch) does not use up the request; a committed order, including one
// whose call returned an ambiguous error, does. AllowDoubleBooking(true)
// switches the rule off so tests can prove an "at most one order" invariant by
// counting. Duffel documents no idempotency, so HonourIdempotency is off.
//
// # Not Duffel behaviour
//
// These are inventions of the Fake; do not rely on them against the real API:
//   - RejectDuplicateBookings is a heuristic (same offer id, same passenger
//     names and birth dates, order not cancelled); Duffel's duplicate_booking
//     detection rules are not documented.
//   - HonourIdempotency and AllowDoubleBooking are test switches.
//   - Ids: orders ord_fake_NN, booking references FAKENN, minted offers
//     <id>.sN, offer requests orq_fake_NN, all counted per Fake.
//   - A hold order's PaymentRequiredBy is offer ExpiresAt plus 72 hours;
//     cancelled_at is a fixed instant.
//   - An expired offer answers 422 offer_expired (documented, never observed
//     live); an unknown offer 404 not_found (observed).
//   - FailInstantOnly returns 422 invalid_state_error/insufficient_balance; the
//     type and the whole scenario are unobserved live (the test balance never
//     ran out; the code itself is documented).
//   - The amount-mismatch pointer is "/payments" as observed for amount, but
//     the Fake's message text is invented.
//   - Validation order in CreateOrder (input, idempotency replay, scripted
//     failures, instant failure, offer lookup/expiry, hold eligibility,
//     currency, amount, already booked, duplicate heuristic) is a guess;
//     Duffel's check order is unknown.
//   - Cancelling an order does NOT free its offer request (unverified live).
//   - Minted offers never expire unless Expire is called, and offer ids from
//     older searches stay usable.
//   - FailNextCreateAfterCommitWith can return any error for a committed
//     order, including ones Duffel would never return for it.
//   - FindOrderByIdempotencyKey is conclusive and sees every order unless
//     SetFindInconclusive(true).
type Fake struct {
	mu        sync.Mutex
	offers    map[string]Offer // templates and minted offers by id
	order     []string         // template ids in insertion order
	baseOf    map[string]string
	price     map[string]string // scripted price by template id
	expired   map[string]bool   // by template id
	booked    map[string]bool   // offer request ids with an order
	searches  int
	allowDbl  bool
	orders    []fakeOrder
	cancelled map[string]bool
	calls     []OrderRequest

	failNext        error
	failAfterCommit error
	failAfterRaw    bool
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
	reqID   string
	paxSig  string
}

const fakeNow = "2026-12-01T00:00:00Z"

var _ Client = (*Fake)(nil)

// FakeCodeHoldNotAvailable is the code for holding an offer that is not
// Holdable.
//
// Deprecated: the real code was observed live; use CodeNotValidWithSelectedOffer.
const FakeCodeHoldNotAvailable = CodeNotValidWithSelectedOffer

// NewFake builds a Fake serving the given offers. Hand-built offers are
// instant-only unless Holdable is set.
func NewFake(offers []Offer) *Fake {
	f := &Fake{
		offers: map[string]Offer{}, baseOf: map[string]string{}, price: map[string]string{}, expired: map[string]bool{},
		booked: map[string]bool{}, cancelled: map[string]bool{}, holdWindow: 72 * time.Hour,
	}
	for _, o := range offers {
		o.RequiresInstantPayment = !o.Holdable
		if o.OfferRequestID == "" {
			o.OfferRequestID = "orq_fake_00"
		}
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

func (f *Fake) base(id string) string {
	if b, ok := f.baseOf[id]; ok {
		return b
	}
	return id
}

// SetPrice scripts GetOffer/CreateOrder to see a changed price for the offer
// and every offer later minted from it. Callers that pass the old TotalAmount
// then get an amount-mismatch error (IsPriceChanged).
func (f *Fake) SetPrice(offerID, amount string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.offers[offerID]; ok {
		f.price[f.base(offerID)] = amount
	}
}

// Expire makes the offer (and its minted copies) answer as expired.
func (f *Fake) Expire(offerID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expired[f.base(offerID)] = true
}

// AllowDoubleBooking switches off the one-order-per-offer-request rule so a
// test can simulate a double booking and count it via Orders().
func (f *Fake) AllowDoubleBooking(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.allowDbl = on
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
	f.failAfterCommit, f.failAfterRaw = err, false
}

// FailNextCreateAfterCommitWith is FailNextCreateAfterCommit but returns err
// exactly as given: the order is committed (and its offer request consumed)
// while the caller sees, say, a clean *APIError or an airline error. It models
// the dangerous case a reconcile-before-cancel/rebook flow must survive.
func (f *Fake) FailNextCreateAfterCommitWith(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAfterCommit, f.failAfterRaw = err, true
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

// OrdersByIdempotencyKey returns every order created under key, oldest first,
// so a test can assert "exactly one, not cancelled".
func (f *Fake) OrdersByIdempotencyKey(key string) []Order {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Order
	if key == "" {
		return out
	}
	for _, o := range f.orders {
		if o.key == key {
			out = append(out, cloneOrder(o.Order))
		}
	}
	return out
}

func (f *Fake) findLocked(key string) (Order, bool) {
	if key == "" {
		return Order{}, false
	}
	// Newest live match first; a cancelled match only if no live one exists
	// (mirrors the real client's preference for a live order).
	fallback := -1
	for i := len(f.orders) - 1; i >= 0; i-- {
		if f.orders[i].key != key {
			continue
		}
		if !cloneOrder(f.orders[i].Order).Cancelled() {
			return cloneOrder(f.orders[i].Order), true
		}
		if fallback < 0 {
			fallback = i
		}
	}
	if fallback >= 0 {
		return cloneOrder(f.orders[fallback].Order), true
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

// SearchOffers filters the scripted offers by route, date and cabin and mints
// them as a new offer request with fresh offer ids.
func (f *Fake) SearchOffers(_ context.Context, q OfferQuery) ([]Offer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches++
	req := fmt.Sprintf("orq_fake_%02d", f.searches)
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
		m := cloneOffer(o)
		m.ID = fmt.Sprintf("%s.s%d", id, f.searches)
		m.OfferRequestID = req
		f.offers[m.ID] = m
		f.baseOf[m.ID] = id
		out = append(out, f.priced(m))
	}
	return out, nil
}

// priced applies a scripted price.
func (f *Fake) priced(o Offer) Offer {
	if p, ok := f.price[f.base(o.ID)]; ok {
		o.TotalAmount = p
	}
	return cloneOffer(o)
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
	if f.expired[f.base(id)] {
		return Offer{}, &APIError{Status: 422, Type: "invalid_state_error", Code: "offer_expired", Title: "Offer expired", Message: "offer " + id}
	}
	return f.priced(o), nil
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
	for i, p := range r.Passengers {
		if p.PhoneNumber != "" && !fakePhoneOK(p.PhoneNumber) {
			return Order{}, &APIError{
				Status: 422, Type: "validation_error", Code: "invalid_phone_number", Title: "Invalid phone number",
				Message: "fake: phone_number must be a valid E.164 number", Pointer: fmt.Sprintf("/passengers/%d/phone_number", i),
			}
		}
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
		return Order{}, &APIError{Status: 422, Type: "validation_error", Code: CodeNotValidWithSelectedOffer, Title: "Invalid type for selected offer", Message: "Field 'type' is not valid for the selected offer", Pointer: "/type"}
	}
	if !r.Hold {
		if r.Currency != o.Currency {
			return Order{}, &APIError{Status: 422, Type: "validation_error", Code: "no_match", Title: "Value doesn't match our records", Message: "Field 'currency' didn't match " + o.Currency, Pointer: "/payments/0/currency"}
		}
		if r.TotalAmount != o.TotalAmount {
			return Order{}, &APIError{Status: 422, Type: "validation_error", Code: "payment_amount_does_not_match_order_amount", Title: "Invalid payment amount", Message: "fake: offer price is " + o.TotalAmount + " " + o.Currency, Pointer: "/payments"}
		}
	}
	if !f.allowDbl && f.booked[o.OfferRequestID] {
		return Order{}, &APIError{Status: 422, Type: "validation_error", Code: CodeAlreadyBooked, Title: "Offer request already booked", Message: "Can't book multiple offers from the same offer request, please perform a new search", Pointer: "/selected_offers"}
	}
	sig := paxSignature(r.Passengers)
	if f.rejectDup {
		for _, e := range f.orders {
			if e.offerID == r.OfferID && e.paxSig == sig && e.CancelledAt == nil {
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
	f.orders = append(f.orders, fakeOrder{Order: ord, key: r.IdempotencyKey, offerID: r.OfferID, reqID: o.OfferRequestID, paxSig: sig})
	f.booked[o.OfferRequestID] = true
	if f.failAfterCommit != nil {
		err, raw := f.failAfterCommit, f.failAfterRaw
		f.failAfterCommit = nil
		if raw {
			return Order{}, err
		}
		return Order{}, &AmbiguousOrderError{Reason: "fake: failure after commit", Err: err}
	}
	return cloneOrder(ord), nil
}

// CancelOrder marks a known order cancelled.
func (f *Fake) CancelOrder(_ context.Context, orderID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.orders {
		if f.orders[i].ID == orderID {
			if f.orders[i].CancelledAt == nil {
				t, _ := time.Parse(time.RFC3339, fakeNow)
				f.orders[i].CancelledAt = &t
			}
			f.cancelled[orderID] = true
			return nil
		}
	}
	return &APIError{Status: 404, Type: "invalid_request_error", Code: "not_found", Title: "Not found", Message: "order " + orderID}
}

var (
	e164RE = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	nanpRE = regexp.MustCompile(`^\+1([2-9][0-9]{2})[2-9][0-9]{6}$`)
)

// fakePhoneOK approximates the sandbox's phone check: E.164, and a NANP
// (+1) number needs a valid area code and exchange, area code 555 excluded.
// Observed live: +15555550123 rejected (invalid_phone_number), +14155550123
// accepted (an exchange of 555 is fine).
func fakePhoneOK(p string) bool {
	if !e164RE.MatchString(p) {
		return false
	}
	if !strings.HasPrefix(p, "+1") {
		return true
	}
	m := nanpRE.FindStringSubmatch(p)
	return m != nil && m[1] != "555"
}
