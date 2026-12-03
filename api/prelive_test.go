package api_test

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/store"
)

// Prelive wave G2/G3: approvals carry createdAt/expiresAt and fulfilled orders
// fulfilledAt/disputeWindowEndsAt (unix seconds), left out when unknown.
func TestReads_approvalAndOrderTimes(t *testing.T) {
	e := newEnv(t, func(_ *config.Config, d *api.Deps) { d.DisputeWindow = 600 })
	c, owner := e.session(t)
	mine := vaultFor(owner)
	tid := common.HexToHash(h32)
	e.store.approvals = []store.Approval{
		{Vault: mine, ID: 1, TaskID: tid, Amount: big.NewInt(50), Status: 1, CreatedAt: 1_796_000_000},
		{Vault: mine, ID: 2, TaskID: tid, Amount: big.NewInt(60), Status: 1},
	}
	e.store.orders = []store.Order{
		{OrderKey: tid, Buyer: mine, Amount: big.NewInt(9), Status: "fulfilled", FulfilledAt: 1_796_000_100},
		{OrderKey: common.HexToHash(h32b), Buyer: mine, Amount: big.NewInt(9), Status: "created"},
	}
	var aps struct{ Items []map[string]any }
	decode(t, e.call("GET", "/v1/approvals", nil, withCookie(c)), &aps)
	if len(aps.Items) != 2 || aps.Items[0]["createdAt"] != float64(1_796_000_000) || aps.Items[0]["expiresAt"] != float64(1_796_086_400) {
		t.Fatalf("approvals = %v", aps.Items)
	}
	if _, ok := aps.Items[1]["createdAt"]; ok {
		t.Fatalf("unknown createdAt must be left out: %v", aps.Items[1])
	}
	var ords struct{ Items []map[string]any }
	decode(t, e.call("GET", "/v1/orders", nil, withCookie(c)), &ords)
	var fulfilled, created map[string]any
	for _, o := range ords.Items {
		if o["status"] == "fulfilled" {
			fulfilled = o
		} else {
			created = o
		}
	}
	if fulfilled["fulfilledAt"] != float64(1_796_000_100) || fulfilled["disputeWindowEndsAt"] != float64(1_796_000_700) {
		t.Fatalf("fulfilled order = %v", fulfilled)
	}
	if _, ok := created["fulfilledAt"]; ok {
		t.Fatalf("unfulfilled order = %v", created)
	}
}
