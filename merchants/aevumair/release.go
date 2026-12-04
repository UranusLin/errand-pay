package aevumair

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// ReleaseOnce releases every fulfilled order whose dispute window has passed on
// chain (chain time, not the wall clock) and that is still Fulfilled in the
// escrow. Disputed orders are left alone; orders the buyer confirmed or the
// arbiter settled are recorded.
func (s *Service) ReleaseOnce(ctx context.Context) error {
	rows, err := s.store.ordersIn(ctx, s.now(), stFulfilled)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	head, err := s.chain.Head(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		if err := s.releaseOne(ctx, r, head); err != nil {
			var ab *abortError
			if errors.As(err, &ab) {
				return err
			}
			if !errors.Is(err, errConflict) {
				errs = append(errs, fmt.Errorf("order %s: %w", r.OrderKey.Hex(), err))
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Service) releaseOne(ctx context.Context, r orderRow, head Head) error {
	if head.Number < r.BlockNumber {
		return nil // lagging node
	}
	o, err := s.chain.EscrowOrder(ctx, r.OrderKey, head.Number)
	if err != nil {
		return err
	}
	switch o.Status {
	case EscrowReleased: // buyer confirmed (or an earlier release whose DB update was lost)
		return s.released(ctx, r, nil)
	case EscrowRefunded:
		// The arbiter refunded the buyer: nobody pays for the booking, so it
		// is cancelled like any unpaid booking (sweep retries a failed cancel).
		s.log.Warn("dispute resolved for the buyer; cancelling the booking", "orderKey", r.OrderKey.Hex())
		return s.cancelUnpaid(ctx, r, stFulfilled, fDisputeRefunded, `escrow_refunded = true`, "the arbiter refunded the buyer after a dispute")
	case EscrowFulfilled:
	case EscrowDisputed: // the arbiter decides; look again in 10 minutes
		return s.store.update(ctx, r.OrderKey, stFulfilled, `next_attempt_at = $4`, s.now().Add(10*time.Minute))
	default: // None at a block >= the log's: a stale answer; look again later
		return s.store.update(ctx, r.OrderKey, stFulfilled, `next_attempt_at = $4`, s.now().Add(time.Minute))
	}
	if end := o.FulfilledAt + s.chain.DisputeWindow(); head.Time < end {
		// Window still open: come back when it ends (chain seconds as wall
		// time), so waiting rows do not crowd out newer ones.
		return s.store.update(ctx, r.OrderKey, stFulfilled, `next_attempt_at = $4`,
			s.now().Add(time.Duration(end-head.Time)*time.Second))
	}
	txh, err := s.chain.Release(ctx, r.OrderKey)
	if err == nil {
		if err := s.fp(fpReleaseSent); err != nil {
			return err
		}
		return s.released(ctx, r, &txh)
	}
	if rev, ok := deterministic(err); ok {
		o2, rerr := s.chain.EscrowOrder(ctx, r.OrderKey, 0)
		if rerr == nil && o2.Status == EscrowReleased {
			return s.released(ctx, r, nil)
		}
		if rev.Name == "WindowOpen" || rev.Name == "BadStatus" {
			return nil // state moved (dispute) or the next block decides; look again later
		}
		return fmt.Errorf("release reverted: %w", rev)
	}
	_ = s.store.update(ctx, r.OrderKey, stFulfilled, `attempts = attempts + 1, next_attempt_at = $4`, s.now().Add(backoff(r.Attempts)))
	return fmt.Errorf("release: %w", err)
}

func (s *Service) released(ctx context.Context, r orderRow, tx *common.Hash) error {
	ctx, cancel := persistCtx(ctx)
	defer cancel()
	var txb []byte
	if tx != nil {
		txb = tx.Bytes()
	}
	if err := s.store.update(ctx, r.OrderKey, stFulfilled, `status = 'released', release_tx = $4`, txb); err != nil {
		return err
	}
	s.log.Info("released", "orderKey", r.OrderKey.Hex())
	return nil
}
