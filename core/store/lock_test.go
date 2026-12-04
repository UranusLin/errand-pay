package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

// Final wave G11: losing the instance-lock connection is noticed (the lock
// is gone with it) so the process can stop instead of running unlocked.
func TestInstanceLock_monitorReportsLostConnection(t *testing.T) {
	dsn := storetest.SchemaDSN(t)
	ctx := context.Background()
	key := int64(uuid.New().ID())
	l, err := store.AcquireInstanceLock(ctx, dsn, key)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	lost := l.Monitor(10 * time.Millisecond)
	select {
	case <-lost:
		t.Fatal("lost while the connection is fine")
	case <-time.After(100 * time.Millisecond):
	}
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close(ctx) }()
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(pg_terminate_backend(pid)) FROM pg_locks
		WHERE locktype = 'advisory' AND classid::bigint = ($1::bigint >> 32) AND objid::bigint = ($1::bigint & 4294967295) AND granted`, key).Scan(&n); err != nil || n != 1 {
		t.Fatalf("terminated %d backends: %v", n, err)
	}
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("a terminated lock connection was not reported")
	}
}

// Release stops the monitor; a released lock is never reported lost.
func TestInstanceLock_releaseStopsMonitor(t *testing.T) {
	dsn := storetest.SchemaDSN(t)
	l, err := store.AcquireInstanceLock(context.Background(), dsn, int64(uuid.New().ID()))
	if err != nil {
		t.Fatal(err)
	}
	lost := l.Monitor(5 * time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	l.Release()
	select {
	case <-lost:
		t.Fatal("reported lost after Release")
	case <-time.After(50 * time.Millisecond):
	}
}
