package aevumair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/merchants/duffel"
)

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
		// A database that never quoted cannot have orders of its own: start
		// at the head instead of scanning from the deployment block, and
		// persist the cursor at once.
		quoted, err := s.store.hasQuotes(ctx)
		if err != nil {
			return err
		}
		if !quoted && int64(to) > last {
			s.log.Info("no cursor and no quotes in this database: starting the order log cursor at the chain head", "block", to)
			return s.store.ingest(ctx, nil, to)
		}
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
		// Already settled on chain (an old order, e.g. from another
		// database of this merchant key): nothing to refund; record it as
		// ignored.
		if o, err := s.chain.EscrowOrder(ctx, l.OrderKey, 0); err == nil && (o.Status == EscrowReleased || o.Status == EscrowRefunded) {
			r.Status, r.Failure = stCancelled, fNoQuote
			s.log.Info("escrow order without a quote is already settled on chain; ignored", "orderKey", l.OrderKey.Hex(), "escrowStatus", o.Status.String())
			return r, nil
		}
		r.Status, r.Failure = stCancelling, fNoQuote
		s.log.Warn("escrow order without a quote; refunding", "orderKey", l.OrderKey.Hex(), "orderId", l.OrderID.Hex())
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
		r.Status, r.Failure = stCancelling, fQuoteMismatch
		s.log.Warn("escrow order does not match the quote; refunding", "orderKey", l.OrderKey.Hex(), "detail", strings.Join(bad, "; "))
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

// ---- helpers ----

// persistCtx is for the DB write that records a side effect which already
// happened (Duffel order, mined transaction): it must not be lost to a
// cancelled shutdown context.
func persistCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
}

func secs(d time.Duration) uint64 { return uint64(d / time.Second) }

// readEscrow reads the head first, then the order at that block. A head below
// the order's log block means a lagging node: lag=true, nothing is decided.
func (s *Service) readEscrow(ctx context.Context, r orderRow) (head Head, o EscrowOrder, lag bool, err error) {
	if head, err = s.chain.Head(ctx); err != nil {
		return Head{}, EscrowOrder{}, false, err
	}
	if head.Number < r.BlockNumber {
		return head, EscrowOrder{}, true, nil
	}
	o, err = s.chain.EscrowOrder(ctx, r.OrderKey, head.Number)
	return head, o, false, err
}

func (s *Service) lagging(ctx context.Context, r orderRow, from string) error {
	s.log.Debug("chain node behind the order's block; waiting", "orderKey", r.OrderKey.Hex())
	return s.store.update(ctx, r.OrderKey, from, `next_attempt_at = $4`, s.now().Add(5*time.Second))
}

// oddStatus decides whether to act on an unexpected escrow status: only when
// the same status was already seen at a lower block (a stale read cannot
// repeat at a higher block), and None only once the deadline has passed (an
// order we learned from a confirmed log exists; None is a lagging node).
func (s *Service) oddStatus(ctx context.Context, r orderRow, from string, st EscrowStatus, head Head) (bool, error) {
	if r.OddStatus == st.String() && head.Number > r.OddBlock && (st != EscrowNone || head.Time > r.FulfillBy) {
		return true, nil
	}
	s.log.Warn("unexpected escrow status; re-checking before acting", "orderKey", r.OrderKey.Hex(), "status", st.String(), "block", head.Number)
	return false, s.store.update(ctx, r.OrderKey, from,
		`odd_status = $4, odd_block = CASE WHEN odd_status = $4 THEN odd_block ELSE $5 END, next_attempt_at = $6`,
		st.String(), int64(head.Number), s.now().Add(5*time.Second))
}

// ---- funded ----

// startBooking re-checks the escrow order and moves funded -> booking.
func (s *Service) startBooking(ctx context.Context, r orderRow) (bool, error) {
	head, o, lag, err := s.readEscrow(ctx, r)
	if err != nil {
		return false, err
	}
	if lag {
		return false, s.lagging(ctx, r, stFunded)
	}
	switch o.Status {
	case EscrowFunded:
	case EscrowRefunded:
		if act, err := s.oddStatus(ctx, r, stFunded, o.Status, head); !act {
			return false, err
		}
		return false, s.store.update(ctx, r.OrderKey, stFunded, `status = 'cancelled', escrow_refunded = true, failure = $4`, fEscrowRefunded)
	default:
		if act, err := s.oddStatus(ctx, r, stFunded, o.Status, head); !act {
			return false, err
		}
		return false, s.toStuck(ctx, r, stFunded, fEscrowUnexpected, "escrow order is "+o.Status.String()+" before booking")
	}
	switch {
	case o.Buyer != r.Buyer || o.Merchant != s.merchant || o.Amount == nil || o.Amount.Cmp(r.Amount) != 0 || r.QuoteID == nil:
		return false, s.toCancelling(ctx, r, stFunded, fQuoteMismatch, false, "escrow order does not match the stored order")
	case head.Time+secs(s.cfg.createMargin()) >= o.FulfillBy:
		return false, s.toCancelling(ctx, r, stFunded, fTooLateToBook, false, "funded too close to the fulfilment deadline to book")
	}
	if err := s.store.update(ctx, r.OrderKey, stFunded,
		`status = 'booking', booking_since = $4, mode = 'instant', create_calls = 0, lookup_clear = false, attempts = 0, next_attempt_at = $4,
		 odd_status = '', offer_id = (SELECT duffel_offer_id FROM air_quotes WHERE merchant = air_orders.merchant AND quote_id = air_orders.quote_id)`,
		s.now()); err != nil {
		return false, err
	}
	s.log.Info("booking", "orderKey", r.OrderKey.Hex())
	return true, s.fp(fpBookingCommitted)
}

// ---- booking ----

// createTooLate: no Duffel create starts this close to fulfillBy.
func (s *Service) createTooLate(r orderRow, head Head) bool {
	return head.Time+secs(s.cfg.createMargin()) >= r.FulfillBy
}

// giveUpDue: stop reconciling an unknown outcome (chain time near fulfillBy;
// AIR_RECONCILE_GIVE_UP is only a wall-clock upper bound for a stalled chain).
func (s *Service) giveUpDue(r orderRow, head Head) bool {
	if head.Time+secs(s.cfg.giveUpMargin()) >= r.FulfillBy {
		return true
	}
	return r.BookingSince != nil && !s.now().Before(r.BookingSince.Add(s.cfg.ReconcileGiveUp))
}

// book creates the Duffel order for a booking row, or reconciles one whose
// outcome is unknown. CreateOrder runs only through store.authoriseCreate.
func (s *Service) book(ctx context.Context, r orderRow, fresh bool) error {
	if r.QuoteID == nil {
		return s.toCancelling(ctx, r, stBooking, fNoQuote, r.CreateCalls > 0, "booking row without quote")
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

	// Reconcile before any further create, unless provably unneeded: no call
	// was ever made (create_calls = 0), or the last call was definitely
	// rejected / the last lookup was conclusive (lookup_clear). An earlier
	// create may still be invisible in the listing: wait AIR_RECONCILE_DELAY
	// after the last call before trusting a not-found.
	if !fresh && r.CreateCalls != 0 && !r.LookupClear {
		if r.LastCreateAt != nil {
			if due := r.LastCreateAt.Add(s.cfg.ReconcileDelay); s.now().Before(due) {
				return s.store.update(ctx, r.OrderKey, stBooking, `next_attempt_at = $4`, due)
			}
		}
		res, ferr := s.duffel.FindOrderByIdempotencyKey(ctx, key)
		switch {
		case ferr == nil && res.Found && !res.Order.Cancelled():
			s.log.Info("adopting existing Duffel order", "orderKey", r.OrderKey.Hex())
			return s.adopt(ctx, r, res.Order)
		case ferr == nil && res.Conclusive:
			// Definitely no live order of ours (none, or only cancelled ones).
			switch {
			case r.VerifyCancel != "":
				return s.toCancelling(ctx, r, stBooking, r.VerifyCancel, false, "lookup after a failed create: no order exists")
			case r.Rebook == "pending":
				return s.rebook(ctx, r, q, head, r.CreateCalls)
			}
			if err := s.store.updateCalls(ctx, r.OrderKey, r.CreateCalls, `lookup_clear = true`); err != nil {
				return err
			}
			r.LookupClear = true
		default:
			if ferr != nil {
				s.log.Warn("Duffel order lookup failed", "orderKey", r.OrderKey.Hex(), "err", ferr)
			}
			if s.giveUpDue(r, head) {
				// Unknown outcome at the deadline: refund the buyer (nobody
				// else would call refund()); the row ends stuck and the sweep
				// keeps looking for a surfaced order.
				return s.toCancelling(ctx, r, stBooking, fUnknownRefunded, true, "gave up reconciling an unknown Duffel outcome")
			}
			if err := s.store.update(ctx, r.OrderKey, stBooking, `attempts = attempts + 1, next_attempt_at = $4, failure = $5`,
				s.now().Add(backoff(r.Attempts)), fReconciling); err != nil {
				return err
			}
			return ferr
		}
	}

	if s.createTooLate(r, head) {
		// Here no order can exist (never called, or conclusively not found).
		return s.toCancelling(ctx, r, stBooking, fTooLateToBook, false, "no time left to book before fulfillBy")
	}

	offerID, pax := q.OfferID, q.PassengerIDs
	if r.OfferID != "" && r.OfferID != q.OfferID {
		offerID, pax = r.OfferID, r.PassengerIDs
	}
	calls := r.CreateCalls
	for range 2 { // the instant attempt, then at most one hold attempt
		if err := s.store.authoriseCreate(ctx, r.OrderKey); err != nil {
			if errors.Is(err, errConflict) {
				return fmt.Errorf("create not authorised (calls=%d, lookup clear=%t): %w", calls, r.LookupClear, err)
			}
			return err
		}
		calls++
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
		s.log.Warn("Duffel order creation failed", "orderKey", r.OrderKey.Hex(), "err", describeDuffel(err))

		var ae *duffel.APIError
		isAPI := errors.As(err, &ae)
		switch {
		case duffel.IsAirlineError(err):
			// Never cancel or resend on the error itself: after the reconcile
			// delay one lookup decides (found -> adopt, conclusive not-found ->
			// cancelling, inconclusive -> retry, then unresolved stuck).
			return s.store.updateCalls(ctx, r.OrderKey, calls, `verify_cancel = $5, next_attempt_at = $6, failure = $7`,
				fBookingFailed, s.now(), fCheckingSale)
		case duffel.IsAmbiguous(err) || !isAPI || ae.Status >= 500 || ae.Code == "duplicate_booking" || ae.Code == "order_creation_already_attempted":
			// The order may exist (order_creation_already_attempted: an
			// earlier create with this request may have landed): never
			// create again without a conclusive not-found; the next pass
			// looks it up after the delay.
			_ = s.store.update(ctx, r.OrderKey, stBooking, `next_attempt_at = $4, failure = $5`,
				s.now().Add(s.cfg.ReconcileDelay), fReconciling)
			return fmt.Errorf("booking outcome unknown: %w", err)
		case duffel.IsAlreadyBooked(err) || duffel.IsOfferGone(err):
			switch {
			case r.Rebook == "done":
				// Already re-searched once; our own create may have landed.
				return s.store.updateCalls(ctx, r.OrderKey, calls, `verify_cancel = $5, next_attempt_at = $6, failure = $7`,
					fOfferUnavailable, s.now(), fReconciling)
			case calls == 1:
				// The row's first-ever call: it cannot have consumed the offer
				// request, so no lookup is needed; re-search at once.
				return s.rebook(ctx, r, q, head, calls)
			}
			return s.store.updateCalls(ctx, r.OrderKey, calls, `rebook = 'pending', next_attempt_at = $5, failure = $6`, s.now(), fRebooking)
		case ae.Status == 429:
			// A definite rejection: nothing was created, so a later attempt is allowed.
			return s.store.updateCalls(ctx, r.OrderKey, calls,
				`lookup_clear = true, attempts = attempts + 1, next_attempt_at = $5, failure = $6`,
				s.now().Add(max(backoff(r.Attempts), min(ae.RetryAfter, 5*time.Minute))), fRateLimited) // re-check deadlines at least every 5m
		case duffel.IsPaymentUnavailable(err) && !hold:
			s.log.Info("instant payment unavailable, trying a hold order", "orderKey", r.OrderKey.Hex())
			if err := s.store.updateCalls(ctx, r.OrderKey, calls, `mode = 'hold', lookup_clear = true`); err != nil {
				return err
			}
			r.Mode, r.LookupClear = "hold", true
			if err := s.fp(fpHoldChosen); err != nil {
				return err
			}
			continue
		default:
			return s.toCancelling(ctx, r, stBooking, classifyDuffel(err), false, "booking rejected: "+describeDuffel(err))
		}
	}
	return nil
}

// rebook runs the one re-search after offer_request_already_booked or a gone
// offer (each offer request books once). An offer is accepted only if it
// rebuilds into exactly the quoted item (every field but offerId: route, date,
// cabin, adults, stops, departure, arrival, carrier, flight number, price,
// rate) at exactly the stored Duffel total and currency, from a bookable
// owner. Anything else is a clean failure (refund).
func (s *Service) rebook(ctx context.Context, r orderRow, q quoteRow, head Head, calls int) error {
	if s.createTooLate(r, head) {
		return s.toCancelling(ctx, r, stBooking, fOfferUnavailable, false, "no time left to re-search before fulfillBy")
	}
	it := q.Item
	offers, err := s.duffel.SearchOffers(ctx, duffel.OfferQuery{
		Origin: it.Origin, Destination: it.Destination, Date: it.Date, Cabin: it.Cabin, Adults: it.Adults,
	})
	if err != nil {
		var ae *duffel.APIError
		if !errors.As(err, &ae) || ae.Status < 400 || ae.Status >= 500 || ae.Status == 429 {
			_ = s.store.update(ctx, r.OrderKey, stBooking, `attempts = attempts + 1, next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
			return fmt.Errorf("re-search: %w", err)
		}
		// A clean 4xx (e.g. a date already in the past) will not change: no match.
		s.log.Warn("re-search rejected", "orderKey", r.OrderKey.Hex(), "err", describeDuffel(err))
		offers = nil
	}
	for _, o := range offers {
		if o.ID == q.OfferID || o.ID == r.OfferID || !s.cfg.bookable(o.OwnerIATA) ||
			o.TotalAmount != q.DuffelTotal || o.Currency != q.DuffelCurrency {
			continue
		}
		cand, err := offerToItem(o, it.Rate, s.cfg.Markdown)
		if err != nil {
			continue
		}
		cand.OfferID = it.OfferID
		if cand != it {
			continue
		}
		pax, err := json.Marshal(o.PassengerIDs)
		if err != nil {
			return err
		}
		if err := s.store.updateCalls(ctx, r.OrderKey, calls,
			`offer_id = $5, passenger_ids = $6, rebook = 'done', lookup_clear = true, next_attempt_at = $7, failure = ''`,
			o.ID, pax, s.now()); err != nil {
			return err
		}
		s.log.Info("re-searched an identical offer", "orderKey", r.OrderKey.Hex(), "offer", o.ID)
		return nil
	}
	return s.toCancelling(ctx, r, stBooking, fOfferUnavailable, false, "no identical offer found on re-search")
}

func classifyDuffel(err error) string {
	switch {
	case duffel.IsPriceChanged(err) || duffel.IsCurrencyMismatch(err):
		return fPriceChanged
	case duffel.IsOfferGone(err):
		return fOfferUnavailable
	}
	return fBookingFailed
}

// describeDuffel is for logs only (never stored in the public failure field).
func describeDuffel(err error) string {
	var ae *duffel.APIError
	if errors.As(err, &ae) {
		return fmt.Sprintf("Duffel %d %s/%s", ae.Status, ae.Type, ae.Code)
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
	pctx, cancel := persistCtx(ctx)
	defer cancel()
	if ord.ID == "" || ord.BookingReference == "" {
		// Unusable answer: an order may exist. Bounded by the give-up like
		// any other unknown outcome.
		if head, err := s.chain.Head(ctx); err == nil && s.giveUpDue(r, head) {
			return s.toCancelling(pctx, r, stBooking, fUnknownRefunded, true, "Duffel order without id or booking reference until give-up")
		}
		_ = s.store.update(pctx, r.OrderKey, stBooking, `attempts = attempts + 1, next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
		return errors.New("duffel order without id or booking reference; reconciling")
	}
	if err := s.store.update(pctx, r.OrderKey, stBooking,
		`status = 'booked', duffel_order_id = $4, booking_reference = $5, hold = $6, failure = '', attempts = 0, next_attempt_at = $7`,
		ord.ID, ord.BookingReference, ord.Hold, s.now()); err != nil {
		return err
	}
	s.log.Info("booked", "orderKey", r.OrderKey.Hex(), "bookingReference", ord.BookingReference, "hold", ord.Hold)
	return s.fp(fpBookedCommitted)
}

// ---- booked ----

// fulfil sends markFulfilled(orderKey, keccak256(bookingReference)) after
// checking the escrow state (head first, then the order at that block), so an
// action already applied (crash after send, receipt timeout) is recognised.
func (s *Service) fulfil(ctx context.Context, r orderRow) error {
	if r.BookingRef == "" {
		return errors.New("booked row without booking reference") // excluded by a CHECK constraint
	}
	proof := crypto.Keccak256Hash([]byte(r.BookingRef))
	for range 2 {
		head, o, lag, err := s.readEscrow(ctx, r)
		if err != nil {
			return err
		}
		if lag {
			return s.lagging(ctx, r, stBooked)
		}
		if o.ProofHash == proof && o.FulfilledAt != 0 {
			// Our markFulfilled was applied (crash or receipt timeout after
			// sending). Later states (disputed, released, refunded by the
			// arbiter) are the release worker's business.
			return s.fulfilled(ctx, r, nil, o.FulfilledAt)
		}
		if o.Status != EscrowFunded {
			if act, err := s.oddStatus(ctx, r, stBooked, o.Status, head); !act {
				return err
			}
			return s.unpaidBooking(ctx, r, "escrow order is "+o.Status.String()+" without our proof")
		}
		if err := s.clearOdd(ctx, r, stBooked); err != nil {
			return err
		}
		if head.Time > o.FulfillBy { // the contract allows block.timestamp == fulfillBy
			return s.deadlineMissed(ctx, r)
		}
		txh, err := s.chain.MarkFulfilled(ctx, r.OrderKey, proof)
		if err == nil {
			if err := s.fp(fpFulfilSent); err != nil {
				return err
			}
			at := head.Time // fallback if the node does not show the new state yet
			if o, err := s.chain.EscrowOrder(ctx, r.OrderKey, 0); err == nil && o.FulfilledAt != 0 {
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
	return s.toStuck(ctx, r, stBooked, fEscrowUnexpected, "markFulfilled keeps reverting while the order is funded")
}

func (s *Service) fulfilled(ctx context.Context, r orderRow, tx *common.Hash, at uint64) error {
	pctx, cancel := persistCtx(ctx)
	defer cancel()
	var txb []byte
	if tx != nil {
		txb = tx.Bytes()
	}
	if err := s.store.update(pctx, r.OrderKey, stBooked,
		`status = 'fulfilled', fulfil_tx = $4, fulfilled_at = $5, attempts = 0, next_attempt_at = $6, odd_status = ''`,
		txb, int64(at), s.now()); err != nil {
		return err
	}
	s.log.Info("fulfilled", "orderKey", r.OrderKey.Hex(), "fulfilledAt", at)
	return nil
}

// cancelDuffel cancels a booking we will not be paid for (best effort) and
// returns the outcome stored in duffel_cancel.
func (s *Service) cancelDuffel(ctx context.Context, r orderRow) string {
	if r.DuffelOrderID == "" {
		return ""
	}
	if err := s.duffel.CancelOrder(ctx, r.DuffelOrderID); err != nil {
		s.log.Warn("Duffel cancel failed", "orderKey", r.OrderKey.Hex(), "err", describeDuffel(err))
		return "cancel_failed"
	}
	return "cancelled"
}

// deadlineMissed: booked, but fulfillBy passed with the escrow still Funded,
// which the merchant may cancel. The Duffel booking is cancelled only after
// the escrow is seen Refunded (a timed-out markFulfilled could still mine
// first; then the order is paid and the booking kept).
func (s *Service) deadlineMissed(ctx context.Context, r orderRow) error {
	return s.store.update(ctx, r.OrderKey, stBooked,
		`status = 'cancelling', unresolved = true, duffel_cancel_pending = true, failure = $4, next_attempt_at = $5`,
		fDeadlineMissed, s.now())
}

// unpaidBooking: we hold a booking but the escrow can no longer pay us
// (confirmed at two block heights).
func (s *Service) unpaidBooking(ctx context.Context, r orderRow, detail string) error {
	return s.cancelUnpaid(ctx, r, stBooked, fUnpaidCancelled, "", detail)
}

// cancelUnpaid cancels the Duffel booking of a row from state `from` that will
// not be paid. Success: cancelled with failure code done. A failed cancel:
// stuck unpaid_booking_cancel_pending, retried by the follow-up sweep (ERROR
// and unpaid_booking_needs_manual_cancel when its window ends). extraSet is
// added to both updates (no placeholders).
func (s *Service) cancelUnpaid(ctx context.Context, r orderRow, from, done, extraSet, detail string) error {
	pctx, cancel := persistCtx(ctx)
	defer cancel()
	if extraSet != "" {
		extraSet = ", " + extraSet
	}
	if s.cancelDuffel(pctx, r) == "cancelled" {
		if err := s.store.update(pctx, r.OrderKey, from, `status = 'cancelled', failure = $4, duffel_cancel = 'cancelled'`+extraSet, done); err != nil {
			return err
		}
		s.log.Warn("unpaid booking cancelled", "orderKey", r.OrderKey.Hex(), "bookingReference", r.BookingRef, "detail", detail)
		return nil
	}
	// The cancel failed: stuck, and the follow-up sweep retries it.
	return s.toStuck(pctx, r, from, fUnpaidCancelPending, detail+"; Duffel cancel failed, retrying",
		`duffel_cancel = 'cancel_failed', followup_since = $5, followup_next_at = $5`+extraSet, s.now())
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
		head, o, lag, err := s.readEscrow(ctx, r)
		if err != nil {
			return err
		}
		if lag {
			return s.lagging(ctx, r, stCancelling)
		}
		if r.BookingRef != "" && o.FulfilledAt != 0 && o.ProofHash == crypto.Keccak256Hash([]byte(r.BookingRef)) {
			return s.lateFulfilled(ctx, r, o)
		}
		switch o.Status {
		case EscrowRefunded:
			return s.finishCancel(ctx, r, final, nil)
		case EscrowFunded, EscrowDisputed:
			if err := s.clearOdd(ctx, r, stCancelling); err != nil {
				return err
			}
		default:
			if act, err := s.oddStatus(ctx, r, stCancelling, o.Status, head); !act {
				return err
			}
			return s.toStuck(ctx, r, stCancelling, fEscrowUnexpected, "cannot refund: escrow order is "+o.Status.String())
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
		if r.Attempts+1 == cancelEscalateAfter {
			s.log.Error("refund keeps failing; still retrying", "orderKey", r.OrderKey.Hex(), "attempts", r.Attempts+1, "err", err)
		}
		return fmt.Errorf("cancel: %w", err)
	}
	return s.toStuck(ctx, r, stCancelling, fCancelFailed, "Escrow.cancel keeps reverting")
}

// finishCancel records the refund and, if pending, cancels the Duffel booking
// now that the escrow is Refunded (markFulfilled can no longer succeed).
func (s *Service) finishCancel(ctx context.Context, r orderRow, final string, tx *common.Hash) error {
	// The Duffel cancel and its record must survive a shutdown mid-way.
	pctx, cancel := persistCtx(ctx)
	defer cancel()
	out, followup := "", false
	switch {
	case r.CancelPending:
		out = s.cancelDuffel(pctx, r)
		if out == "cancelled" {
			final = stCancelled // booking cancelled, buyer refunded: resolved
		} else {
			final, followup = stStuck, true // the sweep retries the cancel
		}
	case final == stStuck:
		followup = true // unknown outcome: the sweep looks for a surfaced order
	}
	var txb []byte
	if tx != nil {
		txb = tx.Bytes()
	}
	var since any
	if followup {
		since = s.now()
	}
	if err := s.store.update(pctx, r.OrderKey, stCancelling,
		`status = $4, cancel_tx = $5, unresolved = ($4 = 'stuck'), followup_since = $6, followup_next_at = $6,
		 duffel_cancel = CASE WHEN $7 THEN $8 ELSE duffel_cancel END, duffel_cancel_pending = false`,
		final, txb, since, r.CancelPending, out); err != nil {
		return err
	}
	if final == stStuck {
		s.log.Error("order stuck: follow-up sweep running", "orderKey", r.OrderKey.Hex(), "failure", r.Failure,
			"bookingReference", r.BookingRef, "duffelCancel", out)
	} else {
		s.log.Info("cancelled, buyer refunded", "orderKey", r.OrderKey.Hex(), "failure", r.Failure)
	}
	return nil
}

func (s *Service) toCancelling(ctx context.Context, r orderRow, from, code string, unresolved bool, detail string) error {
	if err := s.store.update(ctx, r.OrderKey, from, `status = 'cancelling', failure = $4, unresolved = $5, next_attempt_at = $6, attempts = 0`,
		code, unresolved, s.now()); err != nil {
		return err
	}
	s.log.Warn("cancelling", "orderKey", r.OrderKey.Hex(), "failure", code, "detail", detail, "unresolved", unresolved)
	return nil
}

// toStuck is terminal for the worker; it logs at ERROR once (the
// compare-and-swap succeeds once). extra may add "col = $5" with its args.
func (s *Service) toStuck(ctx context.Context, r orderRow, from, code, detail string, extra ...any) error {
	set := `status = 'stuck', failure = $4`
	var args []any
	if len(extra) > 0 {
		set += ", " + extra[0].(string)
		args = extra[1:]
	}
	if err := s.store.update(ctx, r.OrderKey, from, set, append([]any{code}, args...)...); err != nil {
		return err
	}
	s.log.Error("order stuck: needs manual reconciliation", "orderKey", r.OrderKey.Hex(), "failure", code, "detail", detail)
	return nil
}

// cancelEscalateAfter consecutive transient refund failures log one ERROR.
const cancelEscalateAfter = 10

// lateFulfilled: a timed-out markFulfilled mined after all; the order is paid.
func (s *Service) lateFulfilled(ctx context.Context, r orderRow, o EscrowOrder) error {
	pctx, cancel := persistCtx(ctx)
	defer cancel()
	if err := s.store.update(pctx, r.OrderKey, stCancelling,
		`status = 'fulfilled', fulfilled_at = $4, unresolved = false, duffel_cancel_pending = false, failure = '', odd_status = '', next_attempt_at = $5`,
		int64(o.FulfilledAt), s.now()); err != nil {
		return err
	}
	s.log.Warn("markFulfilled landed before the refund; order fulfilled", "orderKey", r.OrderKey.Hex())
	return nil
}

// clearOdd forgets an earlier unexpected-status observation once a normal
// status is read, so it cannot pair with a much later one.
func (s *Service) clearOdd(ctx context.Context, r orderRow, from string) error {
	if r.OddStatus == "" {
		return nil
	}
	return s.store.update(ctx, r.OrderKey, from, `odd_status = '', odd_block = 0`)
}
