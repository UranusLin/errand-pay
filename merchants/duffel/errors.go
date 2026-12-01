package duffel

import (
	"errors"
	"fmt"
)

// APIError is a Duffel error response. It never contains credentials.
type APIError struct {
	Status                     int
	Type, Code, Title, Message string
	RequestID                  string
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

// IsOfferExpired reports that the offer can no longer be bought.
func IsOfferExpired(err error) bool {
	return hasCode(err, "offer_expired", "offer_no_longer_available")
}

// IsPaymentUnavailable reports that paying an instant order from balance is
// not possible, so the caller may retry as a hold order.
func IsPaymentUnavailable(err error) bool {
	return hasCode(err, "insufficient_balance", "payment_declined")
}

// IsPriceChanged reports that the price moved since the offer was quoted.
func IsPriceChanged(err error) bool {
	return hasCode(err, "price_changed", "payment_amount_does_not_match_order_amount", "payment_currency_does_not_match_order_currency")
}

// IsRetryable reports a transient failure (429, 5xx, transport). It is false
// for an *AmbiguousOrderError (resending could double-book), order_not_created
// and oversized responses. Whether a retry is safe is otherwise the caller's
// decision.
func IsRetryable(err error) bool {
	if IsAmbiguous(err) {
		return false // resending could double-book
	}
	if errors.Is(err, errTooLarge) {
		return false
	}
	if ae := apiErr(err); ae != nil {
		if ae.Code == "order_not_created" {
			return false
		}
		return ae.Status == 429 || ae.Status >= 500
	}
	var te *TransportError
	return errors.As(err, &te)
}
