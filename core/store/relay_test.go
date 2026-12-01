package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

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
