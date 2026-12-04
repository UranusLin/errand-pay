package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// InstanceLockKey is the advisory-lock key `errand serve` holds: one relayer
// (nonce sequence, in-memory limits, SSE fan-out) per database.
const InstanceLockKey int64 = 0x65_72_72_61_6e_64 // "errand"

// ErrInstanceLocked is returned by AcquireInstanceLock when another session
// holds the lock.
var ErrInstanceLocked = errors.New("store: instance lock is held by another process")

// InstanceLock is a session-level advisory lock held on its own connection.
type InstanceLock struct {
	conn *pgx.Conn
	key  int64

	mu      sync.Mutex
	stopMon context.CancelFunc
	monDone chan struct{}
}

// AcquireInstanceLock opens a dedicated connection to url and takes the
// session-level advisory lock key with pg_try_advisory_lock. It returns
// ErrInstanceLocked when another session holds it. The lock lasts until
// Release (or until the connection ends). Errors never contain url.
func AcquireInstanceLock(ctx context.Context, url string, key int64) (*InstanceLock, error) {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("instance lock: connect: %w", err)
	}
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&ok); err != nil {
		_ = conn.Close(context.Background())
		return nil, fmt.Errorf("instance lock: %w", err)
	}
	if !ok {
		_ = conn.Close(context.Background())
		return nil, ErrInstanceLocked
	}
	return &InstanceLock{conn: conn, key: key}, nil
}

// Monitor pings the lock's connection every `every` (one at a time; the
// connection is not shared). The returned channel is closed when a ping
// fails: the connection, and with it the session lock, is gone, and the
// caller must stop. Release stops the monitor first. Call it at most once.
func (l *InstanceLock) Monitor(every time.Duration) <-chan struct{} {
	lost := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	l.stopMon, l.monDone = cancel, make(chan struct{})
	done := l.monDone
	l.mu.Unlock()
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			pctx, pcancel := context.WithTimeout(ctx, max(every, 5*time.Second))
			err := l.conn.Ping(pctx)
			pcancel()
			if ctx.Err() != nil {
				return // stopped by Release (a cancelled ping is not a loss)
			}
			if err != nil {
				close(lost)
				return
			}
		}
	}()
	return lost
}

// Release unlocks and closes the connection. It uses its own short timeout so
// it works after the caller's context is cancelled (e.g. during shutdown).
func (l *InstanceLock) Release() {
	l.mu.Lock()
	stop, done := l.stopMon, l.monDone
	l.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = l.conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, l.key)
	_ = l.conn.Close(ctx)
}
