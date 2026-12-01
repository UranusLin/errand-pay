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
	// CreateOrder calls POST /air/orders. It is never retried after a 5xx or
	// transport error (see package docs in client.go).
	CreateOrder(ctx context.Context, r OrderRequest) (Order, error)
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
}

// Slice is one directional leg of an offer; multi-segment legs are collapsed
// (carrier/flight number of the first segment, Stops = segments-1).
type Slice struct {
	Origin, Destination string
	DepartAt, ArriveAt  time.Time // airport-local wall time, labelled UTC
	Carrier             string    // IATA code of the first segment's marketing carrier
	FlightNumber        string    // carrier + number, e.g. "ZZ1234"
	Stops               int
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
	// TotalAmount and Currency are the quoted price for an instant payment. If
	// empty the client fetches the offer first. A moved price makes Duffel
	// answer price_changed.
	TotalAmount, Currency string
	// IdempotencyKey is sent as the Idempotency-Key header and as
	// metadata.idempotency_key. Duffel does not document server-side
	// de-duplication, so this is a correlation key, not a guarantee.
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
