package store

import (
	"context"
	"fmt"
	"time"
)

// CountRelayTxs counts relay rows created at or after since that spend (or may
// spend) sponsored gas: every row that got a nonce, including ones that
// reverted on chain, plus every row that is not failed. Rows that failed
// before a nonce was assigned (simulation or estimate reverts) are free and
// not counted. kind "" counts every kind. It backs the daily caps.
func (s *Store) CountRelayTxs(ctx context.Context, since time.Time, kind string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM relay_txs
		WHERE created_at >= $1 AND (nonce IS NOT NULL OR status <> 'failed') AND ($2 = '' OR kind = $2)`, since, kind).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count relay txs: %w", err)
	}
	return n, nil
}
