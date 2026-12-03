package aevumair

import "sort"

// Failure codes stored in air_orders.failure and shown as `failure` by
// GET /air/orders/{orderKey}, with a fixed sentence as `failureText`. Raw
// upstream error text never reaches the public view; details are logged.
const (
	// terminal (cancelled / stuck)
	fNoQuote          = "no_quote"
	fQuoteMismatch    = "quote_mismatch"
	fTooLateToBook    = "too_late_to_book"
	fBookingFailed    = "booking_failed"
	fOfferUnavailable = "offer_unavailable"
	fPriceChanged     = "price_changed"
	fUnknownRefunded  = "unknown_outcome_refunded"
	fDeadlineMissed   = "deadline_missed"
	fUnpaidCancelled  = "unpaid_booking_cancelled"
	// stuck while the follow-up sweep retries / after its 24 h window
	fUnpaidCancelPending = "unpaid_booking_cancel_pending"
	fManualCancel        = "unpaid_booking_needs_manual_cancel"
	fManualCheck         = "unknown_outcome_needs_manual_check"
	fEscrowRefunded      = "escrow_refunded"
	fDisputeRefunded     = "dispute_refunded"
	fEscrowUnexpected    = "escrow_unexpected"
	fCancelFailed        = "refund_failed"
	// transient (still booking)
	fReconciling  = "reconciling"
	fRateLimited  = "rate_limited"
	fRebooking    = "rebooking"
	fCheckingSale = "checking_order"
	fChainLagging = "chain_lagging"
)

var failureTexts = map[string]string{
	fNoQuote:             "No quote of this merchant matches this escrow order; the buyer is refunded.",
	fQuoteMismatch:       "The escrow order does not match the quote (buyer, amount or deadline); the buyer is refunded.",
	fTooLateToBook:       "The order could not be booked before its fulfilment deadline; the buyer is refunded.",
	fBookingFailed:       "The airline or Duffel rejected the booking; the buyer is refunded.",
	fOfferUnavailable:    "The offer is no longer available and no identical offer was found; the buyer is refunded.",
	fPriceChanged:        "The fare changed since the quote; the buyer is refunded.",
	fUnknownRefunded:     "The booking outcome could not be confirmed in time; the buyer is refunded and the booking is checked separately.",
	fDeadlineMissed:      "The booking could not be confirmed on chain before the deadline; the buyer is refunded and the booking cancelled.",
	fUnpaidCancelled:     "The escrow can no longer pay for this booking; the booking is cancelled.",
	fUnpaidCancelPending: "The escrow can no longer pay for this booking; cancelling the booking is being retried.",
	fManualCancel:        "A booking that was not paid for could not be cancelled automatically; it needs a manual cancel.",
	fManualCheck:         "The buyer is refunded; whether a booking exists could not be confirmed and needs a manual check.",
	fEscrowRefunded:      "The escrow order was refunded before the flight was booked.",
	fDisputeRefunded:     "The arbiter refunded the buyer after a dispute.",
	fEscrowUnexpected:    "The escrow order is in an unexpected state; it needs a manual check.",
	fCancelFailed:        "The refund transaction keeps failing; it needs a manual check.",
	fReconciling:         "Confirming the booking outcome with Duffel.",
	fRateLimited:         "Duffel is rate limiting; retrying.",
	fRebooking:           "The offer was taken; looking for an identical offer.",
	fCheckingSale:        "The booking failed at the airline; checking that no order exists.",
	fChainLagging:        "Waiting for the chain node to catch up.",
}

func failureText(code string) string { return failureTexts[code] }

// FailureCodes is the merchant's whole failure vocabulary, sorted: every code
// GET /air/orders/{orderKey} can report as `failure`. Consumers that map codes
// to their own sentences test against it.
func FailureCodes() []string {
	out := make([]string, 0, len(failureTexts))
	for k := range failureTexts {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
