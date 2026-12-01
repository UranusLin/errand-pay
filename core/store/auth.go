package store

import (
	"context"
	"fmt"
	"time"
)

// CreateNonce stores a fresh single-use SIWE nonce that is valid until expires.
// Expired rows are pruned opportunistically.
func (s *Store) CreateNonce(ctx context.Context, nonce string, expires time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM siwe_nonces WHERE expires_at < now() - interval '1 hour'`); err != nil {
		return fmt.Errorf("prune nonces: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO siwe_nonces (nonce, expires_at) VALUES ($1, $2)`, nonce, expires); err != nil {
		return fmt.Errorf("create nonce: %w", err)
	}
	return nil
}

// ConsumeNonce atomically marks the nonce used. It reports true only for the
// one call that finds the nonce present, unexpired at now and unused.
func (s *Store) ConsumeNonce(ctx context.Context, nonce string, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE siwe_nonces SET used_at = $2 WHERE nonce = $1 AND used_at IS NULL AND expires_at > $2`, nonce, now)
	if err != nil {
		return false, fmt.Errorf("consume nonce: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
