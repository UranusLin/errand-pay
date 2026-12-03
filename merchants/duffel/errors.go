package duffel

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// APIError is a Duffel error response. The client never puts credentials in
// it, but Title and Message are Duffel's own text and could echo request
// data (in principle even a credential): callers that log it should redact.
type APIError struct {
	Status                     int
	Type, Code, Title, Message string
	RequestID                  string
	// Pointer is source.pointer of a validation error (e.g. "/payments/0/currency"),
	// empty if Duffel sent none or sent source as a plain string (airline errors).
	Pointer string
	// RetryAfter is the wait Duffel asked for on a 429 (Retry-After or
	// Ratelimit-Reset). Zero otherwise.
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	s := fmt.Sprintf("duffel: HTTP %d", e.Status)
	if e.Type != "" || e.Code != "" {
		s += fmt.Sprintf(" %s/%s", e.Type, e.Code)
	}
	if e.Title != "" {
		s += ": " + e.Title
	}
	if e.Message != "" {
		s += ": " + e.Message
	}
	if e.RequestID != "" {
		s += " (request_id=" + e.RequestID + ")"
	}
	return s
}

// TransportError wraps a network failure or timeout. For CreateOrder the
// outcome on Duffel's side is unknown.
type TransportError struct {
	Op  string
	Err error
}

func (e *TransportError) Error() string { return "duffel: " + e.Op + ": " + e.Err.Error() }
func (e *TransportError) Unwrap() error { return e.Err }

// AmbiguousOrderError means POST /air/orders may or may not have created an
// order (transport error, timeout, 5xx, or an unusable 2xx body). The caller
// must reconcile with FindOrderByIdempotencyKey and must not blindly resend.
type AmbiguousOrderError struct {
	Reason string
	Err    error
}

func (e *AmbiguousOrderError) Error() string {
	s := "duffel: order may exist (" + e.Reason + ")"
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}
func (e *AmbiguousOrderError) Unwrap() error { return e.Err }

// IsAmbiguous reports an unknown order-creation outcome.
func IsAmbiguous(err error) bool {
	var ae *AmbiguousOrderError
	return errors.As(err, &ae)
}

func apiErr(err error) *APIError {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae
	}
	return nil
}

func hasCode(err error, codes ...string) bool {
	ae := apiErr(err)
	if ae == nil {
		return false
	}
	for _, c := range codes {
		if ae.Code == c {
			return true
		}
	}
	return false
}

// Error codes. "Observed" means seen against the live sandbox on 2026-12-02;
// "documented, not observed" means only listed in Duffel's error docs.
const (
	// CodeAlreadyBooked: observed (422 validation_error): one order per offer request.
	CodeAlreadyBooked = "offer_request_already_booked"
	// CodeNotValidWithSelectedOffer: observed (422 validation_error): e.g. a hold
	// order on an offer with requires_instant_payment=true.
	CodeNotValidWithSelectedOffer = "not_valid_with_selected_offer"
	// CodeAirlineInternal: observed (502 airline_error) for real-airline offers.
	// airline_unknown (also airline_error) is documented, not observed.
	CodeAirlineInternal = "airline_internal"
)

// IsOfferExpired reports that the offer can no longer be bought. Codes are
// documented, not observed (an offer cannot be expired within a test session).
func IsOfferExpired(err error) bool {
	return hasCode(err, "offer_expired", "offer_no_longer_available")
}

// IsOfferGone is IsOfferExpired or a 404 not_found (observed for an unknown
// offer id on GET /air/offers/{id}). Use it for "this offer is not usable
// any more, search again".
func IsOfferGone(err error) bool {
	if IsOfferExpired(err) {
		return true
	}
	ae := apiErr(err)
	return ae != nil && ae.Status == 404 && ae.Code == "not_found"
}

// IsPaymentUnavailable reports that paying an instant order from balance is
// not possible, so the caller may retry as a hold order. Both codes are
// documented, not observed (the test balance never ran out).
func IsPaymentUnavailable(err error) bool {
	return hasCode(err, "insufficient_balance", "payment_declined")
}

// IsPriceChanged reports that the amount moved or does not match. Observed:
// 422 validation_error payment_amount_does_not_match_order_amount. Documented,
// not observed: price_changed.
func IsPriceChanged(err error) bool {
	return hasCode(err, "price_changed", "payment_amount_does_not_match_order_amount")
}

// IsCurrencyMismatch reports a payment currency that differs from the order's.
// Observed: 422 validation_error no_match with pointer /payments/0/currency.
// Documented, not observed: payment_currency_does_not_match_order_currency.
func IsCurrencyMismatch(err error) bool {
	ae := apiErr(err)
	if ae == nil {
		return false
	}
	if ae.Code == "payment_currency_does_not_match_order_currency" {
		return true
	}
	return ae.Code == "no_match" && strings.HasSuffix(ae.Pointer, "/currency")
}

// IsAlreadyBooked reports offer_request_already_booked: an order already exists
// for this offer request. It does not say whether the earlier attempt
// succeeded; reconcile with FindOrderByIdempotencyKey and search again for a
// new order.
func IsAlreadyBooked(err error) bool { return hasCode(err, CodeAlreadyBooked) }

// IsAirlineError reports the airline-side failure class: airline_internal
// (observed live as 502 for real-airline offers in test mode) and
// airline_unknown (documented, not observed).
//
// Informational; never implies that no order exists — callers must reconcile
// with FindOrderByIdempotencyKey before cancelling or rebooking. On CreateOrder
// it is typically true together with IsAmbiguous.
func IsAirlineError(err error) bool { return hasCode(err, CodeAirlineInternal, "airline_unknown") }

// IsRetryable reports a transient failure (429, 5xx, transport). It is false
// for an *AmbiguousOrderError (resending could double-book), order_not_created,
// oversized responses. Whether a retry is safe is otherwise the caller's
// decision.
func IsRetryable(err error) bool {
	if IsAmbiguous(err) {
		return false // resending could double-book
	}
	if errors.Is(err, errTooLarge) {
		return false
	}
	if ae := apiErr(err); ae != nil {
		if ae.Code == "order_not_created" { // documented, not observed
			return false
		}
		return ae.Status == 429 || ae.Status >= 500
	}
	var te *TransportError
	return errors.As(err, &te)
}
