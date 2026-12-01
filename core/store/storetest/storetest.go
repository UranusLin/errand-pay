// Package storetest gives tests an isolated, migrated Postgres schema.
package storetest

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UranusLin/errand-pay/core/store"
)

const defaultURL = "postgres://errand:errand@localhost:55432/errand?sslmode=disable"

// SchemaDSN creates a uniquely named schema in the test database and returns a
// connection URL whose search_path points at it. The schema is dropped when the
// test ends. The test is skipped when the database is unreachable
// (start it with `task db:up`; override with ERRAND_TEST_DATABASE_URL).
func SchemaDSN(t testing.TB) string {
	t.Helper()
	base := os.Getenv("ERRAND_TEST_DATABASE_URL")
	if base == "" {
		base = defaultURL
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Skipf("postgres unreachable (run `task db:up` or set ERRAND_TEST_DATABASE_URL): %v", err)
	}
	schema := "t_" + uuid.NewString()[:8] + "_" + uuid.NewString()[:8]
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = conn.Close(ctx)
		t.Fatalf("create schema: %v", err)
	}
	_ = conn.Close(ctx)
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		c, err := pgx.Connect(cctx, base)
		if err != nil {
			return
		}
		defer func() { _ = c.Close(cctx) }()
		_, _ = c.Exec(cctx, "DROP SCHEMA "+schema+" CASCADE")
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

// New returns a Store on a fresh, migrated schema (see SchemaDSN).
func New(t testing.TB) *store.Store {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, SchemaDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := store.Migrate(ctx, s.Pool()); err != nil {
		t.Fatal(err)
	}
	return s
}
