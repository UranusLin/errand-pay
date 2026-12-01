package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

func TestCountRelayTxs(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	var nonce int64
	add := func(kind, status string, age time.Duration, withNonce ...bool) {
		t.Helper()
		row, err := s.InsertRelayTx(ctx, store.RelayTx{Kind: kind, Vault: common.Address{1}, To: common.Address{2}, Data: []byte(kind + status + age.String()), Status: store.StatusQueued})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pool().Exec(ctx, `UPDATE relay_txs SET status = $2, created_at = now() - $3::interval WHERE id = $1`,
			row.ID, status, age.String()); err != nil {
			t.Fatal(err)
		}
		if len(withNonce) > 0 && withNonce[0] {
			if _, err := s.Pool().Exec(ctx, `UPDATE relay_txs SET nonce = $2 WHERE id = $1`, row.ID, nonce); err != nil {
				t.Fatal(err)
			}
			nonce++
		}
	}
	add("createVault", "queued", time.Hour)
	add("createVault", "mined", 2*time.Hour)
	add("createVault", "failed", time.Hour)       // not counted: failed before a nonce (no gas spent)
	add("createVault", "failed", time.Hour, true) // counted: reverted on chain, gas spent
	add("ownerOp:withdraw", "failed", time.Hour, true)
	add("createVault", "mined", 25*time.Hour) // too old
	add("ownerOp:setPaused", "sent", time.Hour)
	add("sessionOp:fundHot", "dropped", time.Minute)
	since := time.Now().Add(-24 * time.Hour)
	if n, err := s.CountRelayTxs(ctx, since, "createVault"); err != nil || n != 3 {
		t.Fatalf("createVault = %d, %v; want 3", n, err)
	}
	if n, err := s.CountRelayTxs(ctx, since, ""); err != nil || n != 6 {
		t.Fatalf("all = %d, %v; want 6", n, err)
	}
}
