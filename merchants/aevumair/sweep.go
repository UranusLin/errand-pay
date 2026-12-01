package aevumair

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// sweepWindow bounds the follow-up of unresolved stuck rows.
const sweepWindow = 24 * time.Hour

// RunSweep runs SweepOnce every 5 minutes until ctx ends.
func (s *Service) RunSweep(ctx context.Context) error {
	return s.loop(ctx, "sweep", 5*time.Minute, s.SweepOnce)
}

// SweepOnce follows up rows that gave up on an unknown Duffel outcome (the
// buyer was refunded, the row is stuck with unresolved=true and no order
// adopted), for up to 24 hours: if our order surfaces live it is cancelled
// (we were not paid for it); a conclusive not-found resolves the row.
func (s *Service) SweepOnce(ctx context.Context) error {
	rows, err := s.store.unresolvedStuck(ctx, s.now().Add(-sweepWindow))
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		res, err := s.duffel.FindOrderByIdempotencyKey(ctx, idempotencyKey(r.OrderKey))
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("order %s: lookup: %w", r.OrderKey.Hex(), err))
		case res.Found && !res.Order.Cancelled():
			s.log.Error("Duffel order surfaced after give-up; cancelling it (buyer already refunded)",
				"orderKey", r.OrderKey.Hex(), "bookingReference", res.Order.BookingReference)
			r.DuffelOrderID = res.Order.ID
			out := s.cancelDuffel(ctx, r)
			pctx, cancel := persistCtx(ctx)
			set := `duffel_order_id = $4, booking_reference = $5, duffel_cancel = $6`
			if out == "cancelled" {
				set += `, unresolved = false, status = 'cancelled'`
			}
			err := s.store.update(pctx, r.OrderKey, stStuck, set, res.Order.ID, res.Order.BookingReference, out)
			cancel()
			if err != nil && !errors.Is(err, errConflict) {
				errs = append(errs, err)
			}
		case res.Conclusive:
			// No live order of ours exists (none, or only cancelled ones).
			if err := s.store.update(ctx, r.OrderKey, stStuck, `unresolved = false, status = 'cancelled'`); err != nil && !errors.Is(err, errConflict) {
				errs = append(errs, err)
			}
			s.log.Info("unresolved order resolved: no Duffel order exists", "orderKey", r.OrderKey.Hex())
		}
	}
	return errors.Join(errs...)
}
