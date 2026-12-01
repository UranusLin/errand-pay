package aevumair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// deadlineMargin: no booking starts, and reconciliation gives up, once the
// chain time is within this margin of the escrow fulfilBy deadline.
const deadlineMargin = 2 * 60

// PollOnce stores new OrderCreated logs for this merchant, from the cursor up
// to head - confirmations, in batches of at most 1000 blocks. Each batch's rows
// and the cursor advance commit in one transaction.
func (s *Service) PollOnce(ctx context.Context) error {
	head, err := s.chain.Head(ctx)
	if err != nil {
		return err
	}
	if head.Number < s.cfg.Confirmations {
		return nil
	}
	to := head.Number - s.cfg.Confirmations
	last, err := s.store.cursor(ctx)
	if errors.Is(err, errNotFound) {
		last = int64(s.chain.StartBlock()) - 1
	} else if err != nil {
		return err
	}
	for from := uint64(last + 1); from <= to; {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(from+maxLogRange-1, to)
		logs, err := s.chain.OrderCreatedLogs(ctx, from, end)
		if err != nil {
			return err
		}
		rows := make([]newOrder, 0, len(logs))
		for _, l := range logs {
			r, err := s.classify(ctx, l)
			if err != nil {
				return err
			}
			rows = append(rows, r)
		}
		if err := s.store.ingest(ctx, rows, end); err != nil {
			return err
		}
		for _, r := range rows {
			s.log.Info("escrow order seen", "orderKey", r.Log.OrderKey.Hex(), "status", r.Status, "failure", r.Failure)
		}
		from = end + 1
	}
	return nil
}

// classify matches a log against the stored quote. Anything that does not
// match exactly is refunded and never booked.
func (s *Service) classify(ctx context.Context, l OrderCreated) (newOrder, error) {
	r := newOrder{Log: l, Status: stFunded}
	q, err := s.store.quoteByOrderID(ctx, s.store.pool, l.OrderID)
	if errors.Is(err, errNotFound) {
		r.Status, r.Failure = stCancelling, "no quote of this merchant has this orderId; refunding"
		return r, nil
	}
	if err != nil {
		return newOrder{}, err
	}
	qid := q.QuoteID
	r.QuoteID = &qid
	var bad []string
	if l.Merchant != s.merchant {
		bad = append(bad, "merchant "+l.Merchant.Hex())
	}
	if l.Buyer != q.Vault {
		bad = append(bad, fmt.Sprintf("buyer %s != quoted vault %s", l.Buyer.Hex(), q.Vault.Hex()))
	}
	if l.Amount == nil || l.Amount.Cmp(q.Amount) != 0 {
		bad = append(bad, fmt.Sprintf("amount %v != quoted %s", l.Amount, q.Amount))
	}
	if l.FulfillBy != q.FulfillBy {
		bad = append(bad, fmt.Sprintf("fulfillBy %d != quoted %d", l.FulfillBy, q.FulfillBy))
	}
	if l.OrderKey != q.OrderKey {
		bad = append(bad, "orderKey does not match the quoted vault")
	}
	if len(bad) > 0 {
		r.Status, r.Failure = stCancelling, "escrow order does not match the quote ("+strings.Join(bad, "; ")+"); refunding"
	}
	return r, nil
}

// FulfilOnce polls logs, then advances every due order of this merchant as far
// as it can go. Row errors are collected; the pass continues with other rows.
func (s *Service) FulfilOnce(ctx context.Context) error {
	var errs []error
	if err := s.PollOnce(ctx); err != nil {
		var ab *abortError
		if errors.As(err, &ab) {
			return err
		}
		errs = append(errs, fmt.Errorf("poll: %w", err))
	}
	rows, err := s.store.ordersIn(ctx, s.now(), stFunded, stBooking, stBooked, stCancelling)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, r := range rows {
		if err := s.advance(ctx, r); err != nil {
			var ab *abortError
			if errors.As(err, &ab) {
				return err
			}
			errs = append(errs, fmt.Errorf("order %s: %w", r.OrderKey.Hex(), err))
		}
	}
	return errors.Join(errs...)
}

// advance runs one row through as many transitions as are possible now.
func (s *Service) advance(ctx context.Context, r orderRow) error {
	fresh := false // true only right after funded -> booking in this pass
	for range 8 {
		prev := r.Status
		var err error
		switch r.Status {
		case stFunded:
			fresh, err = s.startBooking(ctx, r)
		case stBooking:
			err = s.book(ctx, r, fresh)
			fresh = false
		case stBooked:
			err = s.fulfil(ctx, r)
		case stCancelling:
			err = s.cancel(ctx, r)
		default:
			return nil
		}
		if errors.Is(err, errConflict) {
			return nil // another pass moved the row; it is picked up again later
		}
		if err != nil {
			return err
		}
		if r, err = s.store.order(ctx, r.OrderKey); err != nil {
			return err
		}
		if r.Status == prev {
			return nil // waiting (backoff, inconclusive lookup, ...)
		}
	}
	return nil
}

func idempotencyKey(orderKey common.Hash) string { return strings.TrimPrefix(orderKey.Hex(), "0x") }

// ---- funded ----

// startBooking re-checks the escrow order and moves funded -> booking.
func (s *Service) startBooking(ctx context.Context, r orderRow) (bool, error) {
	o, err := s.chain.EscrowOrder(ctx, r.OrderKey)
	if err != nil {
		return false, err
	}
	head, err := s.chain.Head(ctx)
	if err != nil {
		return false, err
	}
	switch {
	case o.Status == EscrowRefunded:
		return false, s.store.update(ctx, r.OrderKey, stFunded, `status = 'cancelled', escrow_refunded = true, failure = $4`,
			"escrow order was refunded before booking")
	case o.Status != EscrowFunded:
		return false, s.toStuck(ctx, r, stFunded, fmt.Sprintf("escrow order is %s before booking", o.Status))
	case o.Buyer != r.Buyer || o.Merchant != s.merchant || o.Amount == nil || o.Amount.Cmp(r.Amount) != 0 || r.QuoteID == nil:
		return false, s.toCancelling(ctx, r, stFunded, "escrow order does not match the stored order; refunding", false)
	case head.Time+deadlineMargin >= o.FulfillBy:
		return false, s.toCancelling(ctx, r, stFunded, "funded too close to the fulfilment deadline to book; refunding", false)
	}
	if err := s.store.update(ctx, r.OrderKey, stFunded,
		`status = 'booking', booking_since = $4, mode = 'instant', create_calls = 0, lookup_clear = false, attempts = 0, next_attempt_at = $4,
		 offer_id = (SELECT duffel_offer_id FROM air_quotes WHERE merchant = air_orders.merchant AND quote_id = air_orders.quote_id)`,
		s.now()); err != nil {
		return false, err
	}
	s.log.Info("booking", "orderKey", r.OrderKey.Hex())
	return true, s.fp(fpBookingCommitted)
}

// ---- booking ----

func (s *Service) giveUpDue(r orderRow, head Head) bool {
	if head.Time+deadlineMargin >= r.FulfillBy {
		return true
	}
	return r.BookingSince != nil && !s.now().Before(r.BookingSince.Add(s.cfg.ReconcileGiveUp))
}

// book creates the Duffel order for a booking row, or reconciles one whose
// outcome is unknown. CreateOrder runs only through store.authoriseCreate.
func (s *Service) book(ctx context.Context, r orderRow, fresh bool) error {
	if r.QuoteID == nil {
		return s.toCancelling(ctx, r, stBooking, "no quote for this order", r.CreateCalls > 0)
	}
	q, err := s.store.quoteByID(ctx, *r.QuoteID)
	if err != nil {
		return err
	}
	head, err := s.chain.Head(ctx)
	if err != nil {
		return err
	}
	key := idempotencyKey(r.OrderKey)

	// A row that was already in booking when we picked it up (restart, or an
	// earlier unknown outcome) is always looked up first. After a create call
	// whose outcome is unknown, wait AIR_RECONCILE_DELAY first: a listing taken
	// right away could miss an order Duffel is still committing and read as a
	// conclusive not-found. (Not after offer_request_already_booked: that
	// answer was definite for the call just made.)
	if !fresh && r.CreateCalls > 0 && !r.LookupClear && r.Rebook != "pending" && r.LastCreateAt != nil {
		if due := r.LastCreateAt.Add(s.cfg.ReconcileDelay); s.now().Before(due) {
			return s.store.update(ctx, r.OrderKey, stBooking, `next_attempt_at = $4`, due)
		}
	}
	if !fresh {
		res, ferr := s.duffel.FindOrderByIdempotencyKey(ctx, key)
		switch {
		case ferr == nil && res.Found && !res.Order.Cancelled():
			s.log.Info("adopting existing Duffel order", "orderKey", r.OrderKey.Hex())
			return s.adopt(ctx, r, res.Order)
		case ferr == nil && (res.Conclusive || res.Found):
			// Definitely no live order of ours (a cancelled one does not count).
			switch {
			case r.VerifyCancel != "":
				return s.toCancelling(ctx, r, stBooking, r.VerifyCancel+"; no order exists; refunding", false)
			case r.Rebook == "pending":
				return s.rebook(ctx, r, q)
			}
			if err := s.store.update(ctx, r.OrderKey, stBooking, `lookup_clear = true`); err != nil {
				return err
			}
			r.LookupClear = true
		default:
			reason := "Duffel order lookup inconclusive"
			if ferr != nil {
				reason = "Duffel order lookup failed: " + ferr.Error()
			}
			if s.giveUpDue(r, head) {
				// Unresolved unless no order can exist (never called, or the
				// last call was definitely rejected).
				return s.toCancelling(ctx, r, stBooking,
					reason+"; gave up reconciling; refunding buyer (if a Duffel order exists it needs a manual check)",
					r.CreateCalls != 0 && !r.LookupClear)
			}
			if err := s.store.update(ctx, r.OrderKey, stBooking, `attempts = attempts + 1, next_attempt_at = $4, failure = $5`,
				s.now().Add(backoff(r.Attempts)), reason); err != nil {
				return err
			}
			return ferr
		}
	}

	if s.giveUpDue(r, head) {
		// No order can exist: never called, or a conclusive not-found since.
		return s.toCancelling(ctx, r, stBooking, "could not book before the fulfilment deadline; refunding",
			r.CreateCalls != 0 && !r.LookupClear)
	}

	offerID, pax := q.OfferID, q.PassengerIDs
	if r.OfferID != "" && r.OfferID != q.OfferID {
		offerID, pax = r.OfferID, r.PassengerIDs
	}
	for range 2 { // the instant attempt, then at most one hold attempt
		if err := s.store.authoriseCreate(ctx, r.OrderKey); err != nil {
			if errors.Is(err, errConflict) {
				return fmt.Errorf("create not authorised (calls=%d, lookup clear=%t): %w", r.CreateCalls, r.LookupClear, err)
			}
			return err
		}
		if err := s.fp(fpCreateAuthorised); err != nil {
			return err
		}
		hold := r.Mode == "hold"
		req := duffel.OrderRequest{OfferID: offerID, Passengers: s.passengers(pax), Hold: hold, IdempotencyKey: key}
		if !hold {
			// Pay Duffel exactly its own price stored at quote time; a moved
			// price is a clean failure, never a silent re-price.
			req.TotalAmount, req.Currency = q.DuffelTotal, q.DuffelCurrency
		}
		ord, err := s.duffel.CreateOrder(ctx, req)
		if err == nil {
			if err := s.fp(fpOrderCreated); err != nil {
				return err
			}
			return s.adopt(ctx, r, ord)
		}

		var ae *duffel.APIError
		isAPI := errors.As(err, &ae)
		switch {
		case duffel.IsAirlineError(err):
			// airline_internal (the client may also mark it ambiguous): never
			// cancel or resend on the error itself. After AIR_RECONCILE_DELAY one
			// lookup decides: our order found -> adopt; conclusive not-found ->
			// cancelling (re-creating would only fail at the airline again);
			// inconclusive -> retry, then stuck.
			return s.store.update(ctx, r.OrderKey, stBooking, `verify_cancel = $4, next_attempt_at = $5, failure = $6`,
				"booking failed: "+describeDuffel(err), s.now(), "airline error; checking that no order exists")
		case duffel.IsAmbiguous(err) || !isAPI || ae.Status >= 500 || ae.Code == "duplicate_booking":
			// The order may exist: never create again without a conclusive
			// not-found; the next pass looks it up.
			_ = s.store.update(ctx, r.OrderKey, stBooking, `next_attempt_at = $4, failure = $5`,
				s.now().Add(s.cfg.ReconcileDelay), "Duffel outcome unknown; reconciling")
			return fmt.Errorf("booking outcome unknown: %w", err)
		case duffel.IsAlreadyBooked(err) || duffel.IsOfferGone(err):
			// The offer request was consumed (maybe by our own earlier
			// attempt) or the offer is gone: look up first, then re-search once.
			if r.Rebook == "done" {
				// Already re-searched once: no second re-search, but our own
				// create may still have landed. One lookup decides.
				return s.store.update(ctx, r.OrderKey, stBooking, `verify_cancel = $4, next_attempt_at = $5, failure = $6`,
					"booking failed after re-search: "+describeDuffel(err), s.now(), describeDuffel(err)+" after re-search; checking for our order")
			}
			return s.store.update(ctx, r.OrderKey, stBooking, `rebook = 'pending', next_attempt_at = $4, failure = $5`,
				s.now(), describeDuffel(err)+"; checking for our order, then re-searching")
		case ae.Status == 429:
			// A definite rejection: nothing was created, so a later attempt is allowed.
			return s.store.update(ctx, r.OrderKey, stBooking,
				`lookup_clear = true, attempts = attempts + 1, next_attempt_at = $4, failure = $5`,
				s.now().Add(max(backoff(r.Attempts), ae.RetryAfter)), "Duffel rate limited; retrying")
		case duffel.IsPaymentUnavailable(err) && !hold:
			s.log.Info("instant payment unavailable, trying a hold order", "orderKey", r.OrderKey.Hex())
			if err := s.store.update(ctx, r.OrderKey, stBooking, `mode = 'hold', lookup_clear = true`); err != nil {
				return err
			}
			r.Mode, r.LookupClear = "hold", true
			if err := s.fp(fpHoldChosen); err != nil {
				return err
			}
			continue
		default:
			return s.toCancelling(ctx, r, stBooking, "booking failed: "+describeDuffel(err)+"; refunding", false)
		}
	}
	return nil
}

// rebook runs the one re-search after offer_request_already_booked or a gone
// offer (each offer request books once): same route, date, cabin and adults,
// a bookable owner, and exactly the stored flight number, local departure and
// Duffel price. A match is booked from its fresh offer request; anything else
// is a clean failure (refund).
func (s *Service) rebook(ctx context.Context, r orderRow, q quoteRow) error {
	it := q.Item
	offers, err := s.duffel.SearchOffers(ctx, duffel.OfferQuery{
		Origin: it.Origin, Destination: it.Destination, Date: it.Date, Cabin: it.Cabin, Adults: it.Adults,
	})
	if err != nil {
		_ = s.store.update(ctx, r.OrderKey, stBooking, `attempts = attempts + 1, next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
		return fmt.Errorf("re-search: %w", err)
	}
	for _, o := range offers {
		if o.ID == q.OfferID || o.ID == r.OfferID || !s.cfg.bookable(o.OwnerIATA) || len(o.Slices) != 1 ||
			o.TotalAmount != q.DuffelTotal || o.Currency != q.DuffelCurrency || len(o.PassengerIDs) != len(q.PassengerIDs) {
			continue
		}
		sl := o.Slices[0]
		dep, _, derr := itemTime(sl.DepartAt, sl.LocalDepartAt)
		if derr != nil || sl.FlightNumber != it.FlightNumber || dep != it.DepartAt {
			continue
		}
		pax, err := json.Marshal(o.PassengerIDs)
		if err != nil {
			return err
		}
		if err := s.store.update(ctx, r.OrderKey, stBooking,
			`offer_id = $4, passenger_ids = $5, rebook = 'done', lookup_clear = true, next_attempt_at = $6`,
			o.ID, pax, s.now()); err != nil {
			return err
		}
		s.log.Info("re-searched an equivalent offer", "orderKey", r.OrderKey.Hex(), "offer", o.ID)
		return nil
	}
	return s.toCancelling(ctx, r, stBooking,
		"offer no longer bookable and no identical offer (flight, departure, price) found on re-search; refunding", false)
}

func describeDuffel(err error) string {
	var ae *duffel.APIError
	if errors.As(err, &ae) {
		switch {
		case duffel.IsOfferExpired(err):
			return "offer expired (" + ae.Code + ")"
		case duffel.IsPriceChanged(err):
			return "price changed (" + ae.Code + ")"
		case duffel.IsPaymentUnavailable(err):
			return "payment unavailable (" + ae.Code + ")"
		}
		return fmt.Sprintf("Duffel %d %s", ae.Status, ae.Code)
	}
	return err.Error()
}

// passengers builds the demo travellers from config. Extra adults get a
// letter suffix on the given name (Ada, AdaB, AdaC, ...) so names differ.
func (s *Service) passengers(ids []string) []duffel.Passenger {
	p := s.cfg.Passenger
	out := make([]duffel.Passenger, len(ids))
	for i, id := range ids {
		given := p.GivenName
		if i > 0 {
			given += string(rune('A' + i))
		}
		out[i] = duffel.Passenger{
			ID: id, Title: p.Title, Gender: p.Gender, GivenName: given, FamilyName: p.FamilyName,
			BornOn: p.BornOn, Email: p.Email, PhoneNumber: p.Phone,
		}
	}
	return out
}

// adopt stores a Duffel order (created now or found by lookup): booking -> booked.
func (s *Service) adopt(ctx context.Context, r orderRow, ord duffel.Order) error {
	if ord.ID == "" || ord.BookingReference == "" {
		_ = s.store.update(ctx, r.OrderKey, stBooking, `next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
		return errors.New("duffel order without id or booking reference; reconciling")
	}
	if err := s.store.update(ctx, r.OrderKey, stBooking,
		`status = 'booked', duffel_order_id = $4, booking_reference = $5, hold = $6, failure = '', attempts = 0, next_attempt_at = $7`,
		ord.ID, ord.BookingReference, ord.Hold, s.now()); err != nil {
		return err
	}
	s.log.Info("booked", "orderKey", r.OrderKey.Hex(), "bookingReference", ord.BookingReference, "hold", ord.Hold)
	return s.fp(fpBookedCommitted)
}

// ---- booked ----

// fulfil sends markFulfilled(orderKey, keccak256(bookingReference)) after
// checking the escrow state, so an action already applied (crash after send,
// receipt timeout) is recognised instead of resent.
func (s *Service) fulfil(ctx context.Context, r orderRow) error {
	if r.BookingRef == "" {
		return errors.New("booked row without booking reference") // excluded by a CHECK constraint
	}
	proof := crypto.Keccak256Hash([]byte(r.BookingRef))
	for range 2 {
		o, err := s.chain.EscrowOrder(ctx, r.OrderKey)
		if err != nil {
			return err
		}
		head, err := s.chain.Head(ctx)
		if err != nil {
			return err
		}
		if o.ProofHash == proof && o.FulfilledAt != 0 {
			// Our markFulfilled was applied (crash or receipt timeout after
			// sending). Later states (disputed, released, refunded by the
			// arbiter) are the release worker's business.
			return s.fulfilled(ctx, r, nil, o.FulfilledAt)
		}
		switch o.Status {
		case EscrowFulfilled:
			return s.unpaidBooking(ctx, r, "escrow order was fulfilled with a different proof")
		case EscrowFunded:
		default:
			return s.unpaidBooking(ctx, r, fmt.Sprintf("escrow order is %s; booking %s was not paid for", o.Status, r.BookingRef))
		}
		if head.Time >= o.FulfillBy {
			return s.deadlineMissed(ctx, r)
		}
		txh, err := s.chain.MarkFulfilled(ctx, r.OrderKey, proof)
		if err == nil {
			if err := s.fp(fpFulfilSent); err != nil {
				return err
			}
			at := head.Time // fallback if the node does not show the new state yet
			if o, err := s.chain.EscrowOrder(ctx, r.OrderKey); err == nil && o.FulfilledAt != 0 {
				at = o.FulfilledAt
			}
			return s.fulfilled(ctx, r, &txh, at)
		}
		if rev, ok := deterministic(err); ok {
			s.log.Warn("markFulfilled reverted", "orderKey", r.OrderKey.Hex(), "revert", rev.Name)
			if rev.Name == "DeadlinePassed" {
				return s.deadlineMissed(ctx, r)
			}
			continue // re-read the state and decide (e.g. already fulfilled)
		}
		_ = s.store.update(ctx, r.OrderKey, stBooked, `attempts = attempts + 1, next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
		return fmt.Errorf("markFulfilled: %w", err)
	}
	return s.unpaidBooking(ctx, r, "markFulfilled keeps reverting")
}

func (s *Service) fulfilled(ctx context.Context, r orderRow, tx *common.Hash, at uint64) error {
	var txb []byte
	if tx != nil {
		txb = tx.Bytes()
	}
	if err := s.store.update(ctx, r.OrderKey, stBooked, `status = 'fulfilled', fulfil_tx = $4, fulfilled_at = $5, attempts = 0, next_attempt_at = $6`,
		txb, int64(at), s.now()); err != nil {
		return err
	}
	s.log.Info("fulfilled", "orderKey", r.OrderKey.Hex(), "fulfilledAt", at)
	return nil
}

// cancelDuffel cancels a booking we will not be paid for (best effort) and
// returns the outcome text stored in duffel_cancel.
func (s *Service) cancelDuffel(ctx context.Context, r orderRow) string {
	if r.DuffelOrderID == "" {
		return ""
	}
	if err := s.duffel.CancelOrder(ctx, r.DuffelOrderID); err != nil {
		return "cancel failed: " + describeDuffel(err)
	}
	return "cancelled"
}

// deadlineMissed: booked, but the escrow deadline passed. The escrow order is
// still Funded, which the merchant may cancel: refund the buyer, cancel the
// Duffel order best effort, and end in stuck (manual follow-up).
func (s *Service) deadlineMissed(ctx context.Context, r orderRow) error {
	out := s.cancelDuffel(ctx, r)
	return s.store.update(ctx, r.OrderKey, stBooked,
		`status = 'cancelling', unresolved = true, duffel_cancel = $4, failure = $5, next_attempt_at = $6`,
		out, "booked but the fulfilment deadline passed before markFulfilled; Duffel order "+orNone(out)+"; refunding buyer", s.now())
}

// unpaidBooking: we hold a booking but the escrow can no longer pay us.
func (s *Service) unpaidBooking(ctx context.Context, r orderRow, reason string) error {
	out := s.cancelDuffel(ctx, r)
	return s.toStuck(ctx, r, stBooked, reason+"; Duffel order "+orNone(out), `duffel_cancel = $5`, out)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// ---- cancelling ----

// cancel refunds the buyer with Escrow.cancel (merchant-only, allowed while
// Funded or Disputed). The row ends cancelled, or stuck when unresolved.
func (s *Service) cancel(ctx context.Context, r orderRow) error {
	final := stCancelled
	if r.Unresolved {
		final = stStuck
	}
	for range 2 {
		o, err := s.chain.EscrowOrder(ctx, r.OrderKey)
		if err != nil {
			return err
		}
		switch o.Status {
		case EscrowRefunded:
			return s.finishCancel(ctx, r, final, nil)
		case EscrowFunded, EscrowDisputed:
		default:
			return s.toStuck(ctx, r, stCancelling, fmt.Sprintf("cannot refund: escrow order is %s (%s)", o.Status, r.Failure))
		}
		txh, err := s.chain.Cancel(ctx, r.OrderKey)
		if err == nil {
			if err := s.fp(fpCancelSent); err != nil {
				return err
			}
			return s.finishCancel(ctx, r, final, &txh)
		}
		if rev, ok := deterministic(err); ok {
			s.log.Warn("cancel reverted", "orderKey", r.OrderKey.Hex(), "revert", rev.Name)
			continue
		}
		_ = s.store.update(ctx, r.OrderKey, stCancelling, `attempts = attempts + 1, next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
		return fmt.Errorf("cancel: %w", err)
	}
	return s.toStuck(ctx, r, stCancelling, "Escrow.cancel keeps reverting ("+r.Failure+")")
}

func (s *Service) finishCancel(ctx context.Context, r orderRow, final string, tx *common.Hash) error {
	var txb []byte
	if tx != nil {
		txb = tx.Bytes()
	}
	if err := s.store.update(ctx, r.OrderKey, stCancelling, `status = $4, cancel_tx = $5`, final, txb); err != nil {
		return err
	}
	if final == stStuck {
		s.log.Error("order stuck: needs manual reconciliation", "orderKey", r.OrderKey.Hex(), "failure", r.Failure)
	} else {
		s.log.Info("cancelled, buyer refunded", "orderKey", r.OrderKey.Hex(), "failure", r.Failure)
	}
	return nil
}

func (s *Service) toCancelling(ctx context.Context, r orderRow, from, reason string, unresolved bool) error {
	if err := s.store.update(ctx, r.OrderKey, from, `status = 'cancelling', failure = $4, unresolved = $5, next_attempt_at = $6`,
		reason, unresolved, s.now()); err != nil {
		return err
	}
	s.log.Warn("cancelling", "orderKey", r.OrderKey.Hex(), "reason", reason)
	return nil
}

// toStuck is terminal for the worker; it logs at ERROR once (the
// compare-and-swap succeeds once). extraSet may add "col = $5" with extra args.
func (s *Service) toStuck(ctx context.Context, r orderRow, from, reason string, extra ...any) error {
	set := `status = 'stuck', failure = $4`
	var args []any
	if len(extra) > 0 {
		set += ", " + extra[0].(string)
		args = extra[1:]
	}
	if err := s.store.update(ctx, r.OrderKey, from, set, append([]any{reason}, args...)...); err != nil {
		return err
	}
	s.log.Error("order stuck: needs manual reconciliation", "orderKey", r.OrderKey.Hex(), "failure", reason)
	return nil
}
