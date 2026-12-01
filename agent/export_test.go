package agent

import "github.com/jackc/pgx/v5/pgxpool"

// Pool gives tests raw database access; production code must go through Store.
func (s *Store) Pool() *pgxpool.Pool { return s.db.Pool() }
