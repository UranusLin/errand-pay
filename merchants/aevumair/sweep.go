package aevumair

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// sweepWindow bounds the follow-up of a stuck row.
const sweepWindow = 24 * time.Hour

// RunSweep runs SweepOnce every 5 minutes until ctx ends.
func (s *Service) RunSweep(ctx context.Context) error {
	return s.loop(ctx, "sweep", 5*time.Minute, s.SweepOnce)
}

// followupBackoff: 5m, 10m, 20m, ... capped at 1h.
func followupBackoff(tries int) time.Duration {
	d := 5 * time.Minute
	for i := 0; i < tries && d < time.Hour; i++ {
		d *= 2
	}
	return min(d, time.Hour)
}

// SweepOnce follows up stuck rows for 24 hours (service clock):
//   - a booking we were not paid for whose Duffel cancel has not succeeded:
//     retry CancelOrder with backoff; every failure logs an ERROR;
//   - an unknown Duffel outcome after give-up (buyer refunded, no order
//     adopted): look the order up; a live one is cancelled, a conclusive
//     not-found resolves the row.
//
// When the window ends unresolved, one final ERROR is logged and the row's
// failure says manual reconciliation is needed.
func (s *Service) SweepOnce(ctx context.Context) error {
	now := s.now()
	rows, err := s.store.followups(ctx, now)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		var err error
		switch {
		case r.FollowupSince == nil:
			continue
		case now.Sub(*r.FollowupSince) >= sweepWindow:
			err = s.followupExpired(ctx, r)
		case r.DuffelOrderID != "":
			err = s.retryDuffelCancel(ctx, r)
		default:
			err = s.lookForSurfacedOrder(ctx, r)
		}
		if err != nil && !errors.Is(err, errConflict) {
			errs = append(errs, fmt.Errorf("order %s: %w", r.OrderKey.Hex(), err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) retryDuffelCancel(ctx context.Context, r orderRow) error {
	pctx, cancel := persistCtx(ctx)
	defer cancel()
	if s.cancelDuffel(pctx, r) != "cancelled" {
		return s.followupFailed(pctx, r)
	}
	if err := s.store.update(pctx, r.OrderKey, stStuck,
		`status = 'cancelled', unresolved = false, duffel_cancel = 'cancelled', followup_done = true,
		 failure = CASE WHEN failure = 'unpaid_booking_cancel_pending' THEN 'unpaid_booking_cancelled' ELSE failure END`); err != nil {
		return err
	}
	s.log.Info("follow-up: Duffel booking cancelled", "orderKey", r.OrderKey.Hex(), "bookingReference", r.BookingRef)
	return nil
}

func (s *Service) lookForSurfacedOrder(ctx context.Context, r orderRow) error {
	res, err := s.duffel.FindOrderByIdempotencyKey(ctx, idempotencyKey(r.OrderKey))
	switch {
	case err != nil:
		_ = s.store.update(ctx, r.OrderKey, stStuck, `followup_attempts = followup_attempts + 1, followup_next_at = $4`,
			s.now().Add(followupBackoff(r.FollowupTries)))
		return fmt.Errorf("lookup: %w", err)
	case res.Found && !res.Order.Cancelled():
		s.log.Error("Duffel order surfaced after give-up; cancelling it (buyer already refunded)",
			"orderKey", r.OrderKey.Hex(), "bookingReference", res.Order.BookingReference)
		pctx, cancel := persistCtx(ctx)
		defer cancel()
		if err := s.store.update(pctx, r.OrderKey, stStuck, `duffel_order_id = $4, booking_reference = $5`,
			res.Order.ID, res.Order.BookingReference); err != nil {
			return err
		}
		r.DuffelOrderID, r.BookingRef = res.Order.ID, res.Order.BookingReference
		return s.retryDuffelCancel(pctx, r)
	case res.Conclusive:
		// No live order of ours exists (none, or only cancelled ones).
		if err := s.store.update(ctx, r.OrderKey, stStuck, `unresolved = false, status = 'cancelled', followup_done = true`); err != nil {
			return err
		}
		s.log.Info("follow-up: no Duffel order exists; resolved", "orderKey", r.OrderKey.Hex())
		return nil
	}
	// Inconclusive: try again later.
	return s.store.update(ctx, r.OrderKey, stStuck, `followup_attempts = followup_attempts + 1, followup_next_at = $4`,
		s.now().Add(followupBackoff(r.FollowupTries)))
}

// followupFailed records a failed Duffel cancel: ERROR, backoff.
func (s *Service) followupFailed(ctx context.Context, r orderRow) error {
	s.log.Error("Duffel cancel of an unpaid booking failed; retrying", "orderKey", r.OrderKey.Hex(),
		"bookingReference", r.BookingRef, "attempt", r.FollowupTries+1)
	return s.store.update(ctx, r.OrderKey, stStuck,
		`duffel_cancel = 'cancel_failed', followup_attempts = followup_attempts + 1, followup_next_at = $4`,
		s.now().Add(followupBackoff(r.FollowupTries)))
}

// followupExpired ends the follow-up: one final ERROR, visible failure code.
func (s *Service) followupExpired(ctx context.Context, r orderRow) error {
	code, set := fManualCheck, `followup_done = true, failure = $4`
	if r.DuffelOrderID != "" {
		code, set = fManualCancel, set+`, duffel_cancel = 'manual'`
	}
	if err := s.store.update(ctx, r.OrderKey, stStuck, set, code); err != nil {
		return err
	}
	s.log.Error("manual reconciliation needed: follow-up window ended", "orderKey", r.OrderKey.Hex(),
		"bookingReference", r.BookingRef, "failure", code)
	return nil
}
