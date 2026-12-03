package agent

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SetSleep replaces the client's wait before retrying a 429.
func (c *HTTPAirClient) SetSleep(f func(context.Context, time.Duration) error) { c.sleep = f }

// Pool gives tests raw database access; production code must go through Store.
func (s *Store) Pool() *pgxpool.Pool { return s.db.Pool() }
