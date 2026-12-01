package aevumair

import (
	"context"
	"errors"
	"fmt"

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
	o, err := s.chain.EscrowOrder(ctx, r.OrderKey)
	if err != nil {
		return err
	}
	switch o.Status {
	case EscrowReleased: // buyer confirmed (or an earlier release whose DB update was lost)
		return s.released(ctx, r, nil)
	case EscrowRefunded:
		err := s.store.update(ctx, r.OrderKey, stFulfilled, `status = 'cancelled', escrow_refunded = true, failure = $4`,
			"the arbiter refunded the buyer after a dispute")
		if err == nil {
			s.log.Warn("dispute resolved for the buyer", "orderKey", r.OrderKey.Hex())
		}
		return err
	case EscrowFulfilled:
	default: // Disputed: the arbiter decides; nothing for us to do
		return nil
	}
	if head.Time < o.FulfilledAt+s.chain.DisputeWindow() {
		return nil // window still open
	}
	txh, err := s.chain.Release(ctx, r.OrderKey)
	if err == nil {
		if err := s.fp(fpReleaseSent); err != nil {
			return err
		}
		return s.released(ctx, r, &txh)
	}
	if rev, ok := deterministic(err); ok {
		o2, rerr := s.chain.EscrowOrder(ctx, r.OrderKey)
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
