// Package duffel is a small client for the Duffel flights API in test mode,
// plus an in-memory Fake for other packages' tests. Amounts are decimal strings
// exactly as Duffel returns them; no floats are used anywhere.
package duffel

import (
	"context"
	"time"
)

// Client is the subset of the Duffel API the Aevum Air merchant needs.
type Client interface {
	// SearchOffers calls POST /air/offer_requests?return_offers=true.
	SearchOffers(ctx context.Context, q OfferQuery) ([]Offer, error)
	// GetOffer calls GET /air/offers/{id} (fresh price and expiry).
	GetOffer(ctx context.Context, offerID string) (Offer, error)
	// CreateOrder calls POST /air/orders. Only a 429 is retried (Duffel rejected
	// the request unprocessed); a 5xx, 408, transport error, timeout or unusable
	// 2xx body is never retried and is returned as an *AmbiguousOrderError
	// (IsAmbiguous, order may exist): reconcile with FindOrderByIdempotencyKey
	// instead of resending. Instant orders require TotalAmount and Currency.
	CreateOrder(ctx context.Context, r OrderRequest) (Order, error)
	// FindOrderByIdempotencyKey scans GET /air/orders (up to maxFindPages pages
	// of 50, following meta.after) for an order whose metadata.idempotency_key
	// equals key, stopping at the first match.
	//
	// Found=false with Conclusive=false means UNKNOWN: more pages existed than
	// were scanned, or the listing could not be fully trusted. The caller must
	// not create another order for this key. Only Found=false with
	// Conclusive=true means the order definitively does not exist.
	FindOrderByIdempotencyKey(ctx context.Context, key string) (FindResult, error)
	// CancelOrder runs Duffel's two-step cancellation (quote, then confirm).
	// An order that is already cancelled counts as success.
	CancelOrder(ctx context.Context, orderID string) error
}

// OfferQuery is a one-way search.
type OfferQuery struct {
	Origin, Destination string
	Date                string // YYYY-MM-DD
	Cabin               string // economy, premium_economy, business, first; empty = any
	Adults              int    // 0 is treated as 1
}

// Offer is one purchasable itinerary.
type Offer struct {
	ID                     string
	TotalAmount            string // decimal string, e.g. "123.40"
	Currency               string
	ExpiresAt              time.Time
	Owner                  string // airline name, e.g. "Duffel Airways"
	Cabin                  string
	Slices                 []Slice
	PassengerIDs           []string // ids to reuse in the order's passengers
	RequiresInstantPayment bool     // false means a hold order is possible
	// Holdable is the inverse of RequiresInstantPayment. The real client sets
	// both. For hand-built offers (Fake) only Holdable is read; it defaults to
	// false, i.e. instant-only.
	Holdable bool
}

// Slice is one directional leg of an offer; multi-segment legs are collapsed
// (carrier/flight number of the first segment, Stops = segments-1).
type Slice struct {
	Origin, Destination string
	// DepartAt/ArriveAt are set only when Duffel sent an explicit UTC offset.
	// Duffel's segment times carry none (airport-local), so normally these are
	// zero and LocalDepartAt/LocalArriveAt hold the strings exactly as received
	// (e.g. "2026-12-20T08:00:00").
	DepartAt, ArriveAt           time.Time
	LocalDepartAt, LocalArriveAt string
	Carrier                      string // IATA code of the first segment's marketing carrier
	FlightNumber                 string // carrier + number, e.g. "ZZ1234"
	Stops                        int
}

// Passenger carries the fields Duffel requires to create an order.
type Passenger struct {
	ID          string // from the offer / offer request
	Title       string // mr, ms, mrs, miss, dr
	Gender      string // m, f
	GivenName   string
	FamilyName  string
	BornOn      string // YYYY-MM-DD
	Email       string
	PhoneNumber string // E.164
}

// OrderRequest creates an order. Hold selects type "hold" (no payment);
// otherwise type "instant" paid from the Duffel balance.
type OrderRequest struct {
	OfferID    string
	Passengers []Passenger
	Hold       bool
	// TotalAmount and Currency are the quoted price paid from the Duffel
	// balance. They are REQUIRED for instant orders (CreateOrder returns an
	// error without sending anything if either is empty; the offer is never
	// fetched implicitly). Hold orders send no payment and ignore them. A moved
	// price makes Duffel answer price_changed.
	TotalAmount, Currency string
	// IdempotencyKey is sent only as the order's metadata.idempotency_key. No
	// Idempotency-Key header is sent. Duffel documents no idempotency or
	// de-duplication, so this is a reconciliation tag, not a dedupe guarantee:
	// resending the same key can book twice. Use FindOrderByIdempotencyKey to
	// find out whether an order with this key already exists.
	IdempotencyKey string
}

// Order is the result of CreateOrder.
type Order struct {
	ID, BookingReference string
	TotalAmount          string
	Currency             string
	Hold                 bool
	PaymentRequiredBy    *time.Time // set for hold orders
}

// FindResult is the outcome of FindOrderByIdempotencyKey.
type FindResult struct {
	Order Order
	Found bool
	// Conclusive is true if Found, or the whole listing was scanned without a
	// match. Found=false with Conclusive=false means UNKNOWN: do not re-book.
	Conclusive bool
}
