package store_test

import (
	"context"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

func TestMigrate_idempotent(t *testing.T) {
	s := storetest.New(t)
	if err := store.Migrate(context.Background(), s.Pool()); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	n, err := s.NextNonce(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("NextNonce = %d, %v; want 0", n, err)
	}
}

func TestInsertRelayTx_nullNoncesDoNotCollide(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	for i := range 3 {
		if _, err := s.InsertRelayTx(ctx, store.RelayTx{Kind: "k", Vault: common.Address{1}, To: common.Address{2}, Data: []byte{byte(i)}, Status: store.StatusQueued}); err != nil {
			t.Fatalf("insert with NULL nonce and NULL key: %v", err)
		}
	}
	if _, err := s.Pool().Exec(ctx, `UPDATE relay_txs SET nonce = 5 WHERE id IN (SELECT id FROM relay_txs LIMIT 2)`); err == nil {
		t.Fatal("two rows with nonce 5 must violate the unique constraint")
	}
}

func TestRaiseNextNonce_neverLowers(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	if n, _ := s.RaiseNextNonce(ctx, 7); n != 7 {
		t.Fatalf("got %d, want 7", n)
	}
	if n, _ := s.RaiseNextNonce(ctx, 3); n != 7 {
		t.Fatalf("got %d, want 7 (must not lower)", n)
	}
}
