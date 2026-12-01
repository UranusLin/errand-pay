package api_test

import (
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"
)

func TestSessionTxs_onlySessionOpsWithoutCookie(t *testing.T) {
	e := newEnv(t)
	sess, owner := uuid.New(), uuid.New()
	h := common.HexToHash("0xabc")
	e.store.txs[sess] = store.RelayTx{ID: sess, Kind: "sessionOp:payCart", Vault: common.HexToAddress(addrA), Status: "failed", TxHash: &h, ErrorName: "NonceUsed", ErrorDetail: "rpc internals"}
	e.store.txs[owner] = store.RelayTx{ID: owner, Kind: "ownerOp:withdraw", Vault: common.HexToAddress(addrA), Status: "mined", TxHash: &h}

	rec := e.call("GET", "/v1/session/txs/"+sess.String(), nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"failed"`) ||
		!strings.Contains(rec.Body.String(), `"errorName":"NonceUsed"`) || !strings.Contains(rec.Body.String(), `"kind":"sessionOp:payCart"`) ||
		strings.Contains(rec.Body.String(), "rpc internals") {
		t.Fatalf("session tx: %d %s", rec.Code, rec.Body.String())
	}
	po := wantProblem(t, e.call("GET", "/v1/session/txs/"+owner.String(), nil), 404)
	pu := wantProblem(t, e.call("GET", "/v1/session/txs/"+uuid.NewString(), nil), 404)
	pm := wantProblem(t, e.call("GET", "/v1/session/txs/nope", nil), 404)
	for _, p := range []problem{po, pm} {
		if p.Type != pu.Type || p.Title != pu.Title || p.Detail != pu.Detail || pu.Detail != "no such transaction" {
			t.Fatalf("problem %+v differs from unknown-id problem %+v", p, pu)
		}
	}
}

func TestSessionTxs_perIPLimited(t *testing.T) {
	e := newEnv(t)
	id := uuid.NewString()
	for i := range 120 {
		if rec := e.call("GET", "/v1/session/txs/"+id, nil, withAddr("192.0.2.77:1")); rec.Code != 404 {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}
	wantProblem(t, e.call("GET", "/v1/session/txs/"+id, nil, withAddr("192.0.2.77:1")), 429)
}
