package store

import (
	"context"
	"fmt"
	"time"
)

// CountRelayTxs counts relay rows created at or after since that are not
// failed. kind "" counts every kind. It backs the sponsored-gas daily caps.
func (s *Store) CountRelayTxs(ctx context.Context, since time.Time, kind string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM relay_txs
		WHERE created_at >= $1 AND status <> 'failed' AND ($2 = '' OR kind = $2)`, since, kind).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count relay txs: %w", err)
	}
	return n, nil
}
