package store_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

func payloadRow(key string) store.RelayTx {
	return store.RelayTx{
		Kind: "sessionOp:fundHot", Vault: common.Address{1}, To: common.Address{1},
		Data: []byte{0xca, 0xfe}, IdempotencyKey: key, Status: store.StatusQueued,
	}
}

func countRows(t *testing.T, s *store.Store) int {
	t.Helper()
	var n int
	if err := s.Pool().QueryRow(context.Background(), `SELECT count(*) FROM relay_txs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestInsertRelayTx_inFlightPayloadIsDeduplicated(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	first, err := s.InsertRelayTx(ctx, payloadRow("k1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"k2", ""} {
		got, err := s.InsertRelayTx(ctx, payloadRow(key))
		if err != nil || got.ID != first.ID {
			t.Fatalf("key %q while in flight: %v, %v; want the queued row %s", key, got.ID, err, first.ID)
		}
	}
	// Same key, different payload is still a conflict.
	other := payloadRow("k1")
	other.Data = []byte{1}
	if _, err := s.InsertRelayTx(ctx, other); !errors.Is(err, store.ErrIdempotencyConflict) {
		t.Fatalf("same key, other payload: %v; want ErrIdempotencyConflict", err)
	}
	// A failed-at-simulation row never blocks (no nonce, no gas).
	failed := payloadRow("k3")
	failed.Status = store.StatusFailed
	if got, err := s.InsertRelayTx(ctx, failed); err != nil || got.ID == first.ID {
		t.Fatalf("failed insert: %v, %v", got.ID, err)
	}
	if n := countRows(t, s); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}

	// The sent state still deduplicates.
	if _, _, err := s.SignAndMarkSent(ctx, first.ID, first.CreatedAt, func(uint64) (store.SignedTx, error) {
		return store.SignedTx{Hash: common.Hash{9}, Raw: []byte{1}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.InsertRelayTx(ctx, payloadRow("k4")); err != nil || got.ID != first.ID {
		t.Fatalf("while sent: %v, %v; want %s", got.ID, err, first.ID)
	}

	// Once terminal, the payload may be submitted again (a new row).
	if err := s.MarkFailedMined(ctx, first.ID, common.Hash{9}, 21000, 1, "X", "x"); err != nil {
		t.Fatal(err)
	}
	again, err := s.InsertRelayTx(ctx, payloadRow("k5"))
	if err != nil || again.ID == first.ID || again.Status != store.StatusQueued {
		t.Fatalf("after terminal: %+v, %v; want a new queued row", again, err)
	}
}

func TestInsertRelayTx_concurrentSamePayloadYieldsOneRow(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	const n = 16
	ids := make([]uuid.UUID, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got, err := s.InsertRelayTx(ctx, payloadRow(fmt.Sprintf("key-%d", i)))
			if err != nil {
				t.Errorf("insert %d: %v", i, err)
				return
			}
			ids[i] = got.ID
		}()
	}
	close(start)
	wg.Wait()
	for i := range ids {
		if ids[i] != ids[0] {
			t.Fatalf("insert %d returned %s, insert 0 returned %s", i, ids[i], ids[0])
		}
	}
	if c := countRows(t, s); c != 1 {
		t.Fatalf("rows = %d, want 1", c)
	}
}

func TestBindRelayer(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	a, b, c := common.Address{0xa}, common.Address{0xb}, common.Address{0xc}

	got, err := s.BindRelayer(ctx, a, 3)
	if err != nil || got.Previous != nil || got.NextNonce != 3 {
		t.Fatalf("first bind = %+v, %v; want next 3, no previous", got, err)
	}
	if got, err = s.BindRelayer(ctx, a, 1); err != nil || got.NextNonce != 3 {
		t.Fatalf("same key, lower pending = %+v, %v; want next 3 (never lowered)", got, err)
	}
	if got, err = s.BindRelayer(ctx, a, 9); err != nil || got.NextNonce != 9 {
		t.Fatalf("same key, higher pending = %+v, %v; want 9", got, err)
	}
	// Another key, nothing outstanding: reset to the new account's nonce.
	got, err = s.BindRelayer(ctx, b, 2)
	if err != nil || got.NextNonce != 2 || got.Previous == nil || *got.Previous != a {
		t.Fatalf("rotate = %+v, %v; want next 2, previous a", got, err)
	}
	if n, _ := s.NextNonce(ctx); n != 2 {
		t.Fatalf("next_nonce = %d, want 2", n)
	}
	// Another key while a row is outstanding: refused, nothing changed.
	if _, err := s.InsertRelayTx(ctx, payloadRow("q")); err != nil {
		t.Fatal(err)
	}
	_, err = s.BindRelayer(ctx, c, 0)
	if !errors.Is(err, store.ErrRelayerKeyChanged) || !strings.Contains(err.Error(), "1 transactions are outstanding") {
		t.Fatalf("rotate with outstanding row: %v", err)
	}
	if got, err = s.BindRelayer(ctx, b, 0); err != nil || got.NextNonce != 2 {
		t.Fatalf("bound key still works = %+v, %v", got, err)
	}
}

func TestSignAndMarkSent_noncesAreUniquePerRelayerAccount(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	sign := func(uint64) (store.SignedTx, error) { return store.SignedTx{Hash: common.Hash{1}, Raw: []byte{1}}, nil }
	if _, err := s.BindRelayer(ctx, common.Address{0xa}, 0); err != nil {
		t.Fatal(err)
	}
	old, err := s.InsertRelayTx(ctx, payloadRow("old"))
	if err != nil {
		t.Fatal(err)
	}
	if _, n, err := s.SignAndMarkSent(ctx, old.ID, time.Now(), sign); err != nil || n != 0 {
		t.Fatalf("old key: nonce %d, %v", n, err)
	}
	if err := s.MarkMined(ctx, old.ID, common.Hash{1}, 21000, 1); err != nil {
		t.Fatal(err)
	}
	// The new key starts at its own nonce 0, which the old key already used.
	if _, err := s.BindRelayer(ctx, common.Address{0xb}, 0); err != nil {
		t.Fatal(err)
	}
	next, err := s.InsertRelayTx(ctx, payloadRow("new"))
	if err != nil {
		t.Fatal(err)
	}
	if _, n, err := s.SignAndMarkSent(ctx, next.ID, time.Now(), sign); err != nil || n != 0 {
		t.Fatalf("new key: nonce %d, %v; want 0", n, err)
	}
	// Within one account a nonce is still unique.
	if _, err := s.Pool().Exec(ctx, `UPDATE relay_txs SET sender = (SELECT sender FROM relay_txs WHERE id = $1) WHERE id = $2`,
		next.ID, old.ID); err == nil {
		t.Fatal("two rows of one account with nonce 0 must violate the unique index")
	}
}

func TestInstanceLock_excludesSecondHolder(t *testing.T) {
	dsn := storetest.SchemaDSN(t)
	ctx := context.Background()
	key := int64(uuid.New().ID()) // random: advisory locks are database-wide and packages test in parallel
	first, err := store.AcquireInstanceLock(ctx, dsn, key)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := store.AcquireInstanceLock(ctx, dsn, key); !errors.Is(err, store.ErrInstanceLocked) {
		t.Fatalf("second while held: %v, want ErrInstanceLocked", err)
	}
	first.Release()
	again, err := store.AcquireInstanceLock(ctx, dsn, key)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	again.Release()
}
