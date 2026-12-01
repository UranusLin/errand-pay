package api_test

import (
	"fmt"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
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

func TestRateLimits_distinctProblemTypes(t *testing.T) {
	const base = "urn:errand:problem:"
	e := newEnv(t)
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}

	// Per IP.
	for range 120 {
		e.call("GET", "/v1/auth/nonce", nil, withAddr("192.0.2.10:1"))
	}
	rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("192.0.2.10:1"))
	if p := wantProblem(t, rec, 429); p.Type != base+"rate-limited-ip" || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("ip limit: %+v retry-after %q", p, rec.Header().Get("Retry-After"))
	}

	// Per owner (each request from a fresh IP so only the owner bucket fills).
	c, _ := e.session(t)
	var last *httptest.ResponseRecorder
	for i := range 21 {
		last = e.call("POST", "/v1/vault", nil, withCookie(c), withAddr(fmt.Sprintf("192.0.2.%d:1", 20+i)))
	}
	if p := wantProblem(t, last, 429); p.Type != base+"rate-limited-owner" || last.Header().Get("Retry-After") == "" {
		t.Fatalf("owner limit: %+v", p)
	}

	// Per session task bucket.
	for i := range 31 {
		last = e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"}),
			withAddr(fmt.Sprintf("192.0.2.%d:1", 60+i)))
	}
	if p := wantProblem(t, last, 429); p.Type != base+"rate-limited-task" || last.Header().Get("Retry-After") == "" {
		t.Fatalf("task limit: %+v", p)
	}
}

func TestCreateVault_existingVaultSkipsDailyCaps(t *testing.T) {
	e := newEnv(t, func(c *configT, _ *depsT) { c.MaxVaultsPerDay, c.MaxRelaysPerDay = 1, 1 })
	c, owner := e.session(t)
	e.store.counts = map[string]int{"createVault": 1, "": 1} // both caps reached
	rec := e.call("POST", "/v1/vault", nil, withCookie(c))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tx":null`) || !strings.Contains(rec.Body.String(), vaultFor(owner).Hex()) {
		t.Fatalf("existing vault at the caps: %d %s; want 200 with tx:null", rec.Code, rec.Body.String())
	}
	// A new owner is still capped.
	e.chain.undeployed.Store(true)
	wantProblem(t, e.call("POST", "/v1/vault", nil, withCookie(c)), 429)
}

func TestSessionOps_expiredDeadlineRejectedBeforeBucket(t *testing.T) {
	e := newEnv(t)
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
	expired := signedSessionBodyAt(sessKey, addrA, h32, map[string]any{"type": "fundHot", "amount": "1"},
		uint64(e.clock.Now().Add(-time.Minute).Unix()))
	// Replaying a victim's old signed op must not drain the victim's bucket.
	for i := range 40 {
		p := wantProblem(t, e.call("POST", "/v1/session/ops", expired, withAddr(fmt.Sprintf("198.51.100.%d:1", i))), 400)
		if p.Type != "urn:errand:problem:deadline-expired" {
			t.Fatalf("type %q", p.Type)
		}
	}
	if e.vaults.sessionCalls() != 0 {
		t.Fatal("expired op reached the service")
	}
	for i := range 30 {
		if rec := e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"}),
			withAddr("198.51.100.200:1")); rec.Code != 200 {
			t.Fatalf("legit %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
}

func TestSessionSigner_sharedWithVaultops(t *testing.T) {
	body := sessionBody(map[string]any{"type": "fundHot", "amount": "7"})
	dom := eip712.VaultDomain(44005, common.HexToAddress(addrA))
	ah, _ := eip712.ActionFundHot(big.NewInt(7))
	digest, err := eip712.SessionOpDigest(dom, common.HexToHash(h32), ah, big.NewInt(9), 1893456000)
	if err != nil {
		t.Fatal(err)
	}
	sig := common.FromHex(body["signature"].(string))
	want, err := eip712.Recover(digest, sig)
	if err != nil {
		t.Fatal(err)
	}
	got, err := vaultops.SessionSigner(44005, vaultops.SessionOpRequest{
		Vault: common.HexToAddress(addrA), TaskID: common.HexToHash(h32), Nonce: big.NewInt(9), Deadline: 1893456000,
		Signature: sig, Action: vaultops.FundHot{Amount: big.NewInt(7)},
	})
	if err != nil || got != want || got != crypto.PubkeyToAddress(sessKey.PublicKey) {
		t.Fatalf("SessionSigner = %s, %v; want %s", got.Hex(), err, want.Hex())
	}
}
