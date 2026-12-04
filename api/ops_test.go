package api_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

const (
	addrA = "0x00000000000000000000000000000000000000a1"
	addrB = "0x00000000000000000000000000000000000000b2"
	h32   = "0x1111111111111111111111111111111111111111111111111111111111111111"
	h32b  = "0x2222222222222222222222222222222222222222222222222222222222222222"
)

var sig65 = "0x" + strings.Repeat("ab", 65)

// session logs in a fresh owner with an indexed vault.
func (e *env) session(t *testing.T) (*http.Cookie, common.Address) {
	t.Helper()
	k := newKey(t)
	e.registerVault(k)
	return e.login(t, k), addrOf(k)
}

func TestVault_createReturnsVaultAndTx(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	id := uuid.New()
	e.vaults.ensureRes = relayer.Result{ID: id, Status: relayer.StatusQueued}
	rec := e.call("POST", "/v1/vault", nil, withCookie(c))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Vault string
		Tx    *struct{ ID, Status string }
	}
	decode(t, rec, &out)
	if out.Vault != vaultFor(owner).Hex() || out.Tx == nil || out.Tx.ID != id.String() || out.Tx.Status != "queued" {
		t.Fatalf("body %s", rec.Body.String())
	}
	if len(e.vaults.ensured) != 1 || e.vaults.ensured[0] != owner {
		t.Fatalf("EnsureVault owners = %v, want session owner", e.vaults.ensured)
	}

	// Already deployed: zero Result serialises as tx:null.
	e.vaults.ensureRes = relayer.Result{}
	rec = e.call("POST", "/v1/vault", nil, withCookie(c))
	if !strings.Contains(rec.Body.String(), `"tx":null`) {
		t.Fatalf("want tx:null, got %s", rec.Body.String())
	}
	// A body naming a vault/owner is refused.
	wantProblem(t, e.call("POST", "/v1/vault", map[string]string{"owner": addrB}, withCookie(c)), 400)
}

func TestOps_vaultDerivedFromSession(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}

	body := map[string]any{"data": "0x01020304", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "k1"))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(e.vaults.ownerReqs) != 1 || e.vaults.ownerReqs[0].Owner != owner {
		t.Fatalf("relay owner = %+v, want session owner %s", e.vaults.ownerReqs, owner)
	}
	req := e.vaults.ownerReqs[0]
	if req.Nonce.Cmp(big.NewInt(5)) != 0 || req.Deadline != 1893456000 || !bytes.Equal(req.Data, []byte{1, 2, 3, 4}) || len(req.Signature) != 65 {
		t.Fatalf("decoded request wrong: %+v", req)
	}
	if !strings.Contains(req.IdempotencyKey, "k1") || !strings.Contains(strings.ToLower(req.IdempotencyKey), strings.ToLower(owner.Hex())) {
		t.Fatalf("idempotency key %q must be namespaced by owner and contain the client key", req.IdempotencyKey)
	}

	// Another vault or owner in the body is rejected, never honoured.
	for _, field := range []string{"vault", "owner"} {
		b := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65, field: addrB}
		wantProblem(t, e.call("POST", "/v1/vault/ops", b, withCookie(c), withHeader("Idempotency-Key", "k2")), 400)
	}
	for _, field := range []string{"vault", "owner"} {
		b := map[string]any{"op": "setPaused", "params": map[string]any{"paused": true, field: addrB}}
		wantProblem(t, e.call("POST", "/v1/vault/ops/prepare", b, withCookie(c)), 400)
	}
	if len(e.vaults.ownerReqs) != 1 || len(e.vaults.prepared) != 0 {
		t.Fatal("rejected bodies must not reach the service")
	}
}

func TestOps_idempotencyKey(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c)), 400)
	wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", strings.Repeat("a", 129))), 400)
	wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "bad key\x7f")), 400)
	if len(e.vaults.ownerReqs) != 0 {
		t.Fatal("invalid keys must not reach the service")
	}
	e.vaults.relayErr = fmt.Errorf("submit: %w", relayer.ErrIdempotencyConflict)
	p := wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "dup")), 409)
	if !strings.Contains(p.Type, "idempotency") {
		t.Fatalf("type %q", p.Type)
	}
}

func TestProblemJSON_revertCarriesErrorName(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	id := uuid.New()
	e.vaults.relayRes = relayer.Result{ID: id, Status: relayer.StatusFailed, ErrorName: "PayeeNotAllowed", ErrorDetail: "rpc says: secret-internal"}
	rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "r1"))
	p := wantProblem(t, rec, 422)
	if p.ErrorName != "PayeeNotAllowed" || !strings.Contains(p.Title, "PayeeNotAllowed") {
		t.Fatalf("problem %+v", p)
	}
	if strings.Contains(rec.Body.String(), "secret-internal") {
		t.Fatal("internal detail leaked")
	}
}

func TestProblemJSON_vaultopsErrorsMapToStableTypes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		title  string
	}{
		{vaultops.ErrBadSigner, 403, "ErrBadSigner"},
		{vaultops.ErrSelectorNotAllowed, 403, "ErrSelectorNotAllowed"},
		{vaultops.ErrNestedRelay, 403, "ErrNestedRelay"},
		{vaultops.ErrDeadlineExpired, 400, "ErrDeadlineExpired"},
		{vaultops.ErrDeadlineTooFar, 400, "ErrDeadlineTooFar"},
		{vaultops.ErrVaultNotDeployed, 409, "ErrVaultNotDeployed"},
		{vaultops.ErrTooManyMerchants, 400, "ErrTooManyMerchants"},
		{eip712.ErrSigLength, 400, "ErrSigLength"},
		{fmt.Errorf("wrapped: %w", vaultops.ErrBadSigner), 403, "ErrBadSigner"},
	}
	types := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			e := newEnv(t)
			c, _ := e.session(t)
			e.vaults.relayErr = tc.err
			body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
			p := wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "x")), tc.status)
			if p.Title != tc.title {
				t.Fatalf("title %q want %q", p.Title, tc.title)
			}
			types[p.Type] = true
		})
	}
	if len(types) < 8 {
		t.Fatalf("each error kind needs its own stable type, got %v", types)
	}
}

func TestProblemJSON_internalErrorsAreOpaque(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	e.vaults.relayErr = errBoom
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "x"))
	p := wantProblem(t, rec, 500)
	if p.RequestID == "" || strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Fatalf("internal detail leaked or no request id: %s", rec.Body.String())
	}
}

func TestTxs_otherOwners404(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	mine, theirs := uuid.New(), uuid.New()
	h := common.HexToHash("0xabc")
	e.store.txs[mine] = store.RelayTx{ID: mine, Kind: "ownerOp:setPaused", Vault: vaultFor(owner), Status: "mined", TxHash: &h}
	e.store.txs[theirs] = store.RelayTx{ID: theirs, Kind: "ownerOp:setPaused", Vault: vaultFor(common.HexToAddress(addrB)), Status: "mined", TxHash: &h}

	rec := e.call("GET", "/v1/txs/"+mine.String(), nil, withCookie(c))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"mined"`) || !strings.Contains(rec.Body.String(), h.Hex()) {
		t.Fatalf("own tx: %d %s", rec.Code, rec.Body.String())
	}
	other := e.call("GET", "/v1/txs/"+theirs.String(), nil, withCookie(c))
	unknown := e.call("GET", "/v1/txs/"+uuid.NewString(), nil, withCookie(c))
	malformed := e.call("GET", "/v1/txs/not-a-uuid", nil, withCookie(c))
	po := wantProblem(t, other, 404)
	pu := wantProblem(t, unknown, 404)
	wantProblem(t, malformed, 404)
	if po.Type != pu.Type || po.Title != pu.Title || po.Detail != pu.Detail {
		t.Fatalf("other-owner problem %+v differs from unknown-id problem %+v", po, pu)
	}
}

func TestTxs_failedExposesErrorName(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	id := uuid.New()
	e.store.txs[id] = store.RelayTx{ID: id, Vault: vaultFor(owner), Status: "failed", ErrorName: "Paused", ErrorDetail: "rpc: internal stuff"}
	rec := e.call("GET", "/v1/txs/"+id.String(), nil, withCookie(c))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"errorName":"Paused"`) || strings.Contains(rec.Body.String(), "internal stuff") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestPrepare_allTwelveOps(t *testing.T) {
	merchants := []string{addrA, addrB}
	mustB := func(b []byte, err error) []byte {
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	cases := []struct {
		op     string
		params map[string]any
		want   []byte
	}{
		{"setRules", map[string]any{"dailyLimit": "1000", "autoApproveThreshold": "10", "paused": false}, mustB(vaultops.SetRules(big.NewInt(1000), big.NewInt(10), false))},
		{"setPayee", map[string]any{"payee": addrA, "allowed": true}, mustB(vaultops.SetPayee(common.HexToAddress(addrA), true))},
		{"setPaused", map[string]any{"paused": true}, mustB(vaultops.SetPaused(true))},
		{"withdraw", map[string]any{"to": addrA, "amount": "42"}, mustB(vaultops.Withdraw(common.HexToAddress(addrA), big.NewInt(42)))},
		{"createTask", map[string]any{
			"taskId": h32, "sessionKey": addrA, "budget": "100", "hotAllowance": "10", "expiry": "1893456000",
			"merchants": merchants, "maxPerPurchase": "50", "constraintsHash": h32b,
		}, mustB(vaultops.CreateTask(eip712.Intent{
			TaskID: common.HexToHash(h32), SessionKey: common.HexToAddress(addrA), Budget: big.NewInt(100), HotAllowance: big.NewInt(10),
			Expiry: 1893456000, Merchants: []common.Address{common.HexToAddress(addrA), common.HexToAddress(addrB)},
			MaxPerPurchase: big.NewInt(50), ConstraintsHash: common.HexToHash(h32b),
		}))},
		{"revokeTask", map[string]any{"taskId": h32}, mustB(vaultops.RevokeTask(common.HexToHash(h32)))},
		{"closeTask", map[string]any{"taskId": h32}, mustB(vaultops.CloseTask(common.HexToHash(h32)))},
		{"requestCloseChannel", map[string]any{"channelId": h32}, mustB(vaultops.RequestCloseChannel(common.HexToHash(h32)))},
		{"approve", map[string]any{"id": "7"}, mustB(vaultops.Approve(big.NewInt(7)))},
		{"reject", map[string]any{"id": "7"}, mustB(vaultops.Reject(big.NewInt(7)))},
		{"confirmOrder", map[string]any{"orderKey": h32}, mustB(vaultops.ConfirmOrder(common.HexToHash(h32)))},
		{"disputeOrder", map[string]any{"orderKey": h32}, mustB(vaultops.DisputeOrder(common.HexToHash(h32)))},
	}
	if len(cases) != len(vaultops.OwnerOpNames) {
		t.Fatalf("test covers %d ops, vaultops has %d", len(cases), len(vaultops.OwnerOpNames))
	}
	for _, tc := range cases {
		t.Run(tc.op, func(t *testing.T) {
			e := newEnv(t)
			c, _ := e.session(t)
			rec := e.call("POST", "/v1/vault/ops/prepare", map[string]any{"op": tc.op, "params": tc.params}, withCookie(c))
			if rec.Code != 200 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			var out struct {
				TypedData map[string]any
				Nonce     string
				Deadline  string
				Data      string
			}
			decode(t, rec, &out)
			if out.Nonce != "77" || out.Deadline != "1893456000" || out.TypedData["primaryType"] != "OwnerOp" {
				t.Fatalf("body %s", rec.Body.String())
			}
			if out.Data != "0x"+common.Bytes2Hex(tc.want) || !bytes.Equal(e.vaults.prepared[0], tc.want) {
				t.Fatalf("data = %s, want 0x%x", out.Data, tc.want)
			}
		})
	}
}

func TestPrepare_badInput(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	bad := []map[string]any{
		{"op": "selfDestruct", "params": map[string]any{}},
		{"op": "executeOwnerOp", "params": map[string]any{}},
		{"op": "", "params": map[string]any{}},
		{"op": "setPaused", "params": map[string]any{}},                           // missing field
		{"op": "setPaused", "params": map[string]any{"paused": "yes"}},            // wrong type
		{"op": "setPaused", "params": map[string]any{"paused": true, "extra": 1}}, // unknown field
		{"op": "setPayee", "params": map[string]any{"payee": "0x12", "allowed": true}},
		{"op": "setPayee", "params": map[string]any{"payee": strings.TrimPrefix(addrA, "0x"), "allowed": true}},
		{"op": "approve", "params": map[string]any{"id": 7}}, // amounts are strings
		{"op": "revokeTask", "params": map[string]any{"taskId": "0x1234"}},
		{"op": "createTask", "params": map[string]any{"taskId": h32}},
	}
	for i, b := range bad {
		wantProblem(t, e.call("POST", "/v1/vault/ops/prepare", b, withCookie(c)), 400)
		_ = i
	}
	wantProblem(t, e.call("POST", "/v1/vault/ops/prepare", `{"op":"setPaused","params":{"paused":true}} trailing`, withCookie(c)), 400)
	if len(e.vaults.prepared) != 0 {
		t.Fatal("bad input reached the service")
	}
	e.vaults.prepErr = vaultops.ErrVaultNotDeployed
	wantProblem(t, e.call("POST", "/v1/vault/ops/prepare", map[string]any{"op": "setPaused", "params": map[string]any{"paused": true}}, withCookie(c)), 409)
}

func TestAmounts_rejectNegativeAndOverflow(t *testing.T) {
	maxAmt := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1)).String()
	over := new(big.Int).Lsh(big.NewInt(1), 128).String()
	bad := []string{"-1", "-0", "+5", "1.5", "1e3", "0x10", " 1", "1 ", "", "abc", "١٢٣", over, strings.Repeat("9", 41), "1_000"}
	e := newEnv(t)
	c, _ := e.session(t)
	for _, amount := range bad {
		rec := e.call("POST", "/v1/vault/ops/prepare",
			map[string]any{"op": "withdraw", "params": map[string]any{"to": addrA, "amount": amount}}, withCookie(c))
		if rec.Code != 400 {
			t.Errorf("amount %q accepted (%d)", amount, rec.Code)
		}
	}
	if len(e.vaults.prepared) != 0 {
		t.Fatal("rejected amounts reached the service")
	}
	for _, amount := range []string{"0", "1", "007", maxAmt} {
		rec := e.call("POST", "/v1/vault/ops/prepare",
			map[string]any{"op": "withdraw", "params": map[string]any{"to": addrA, "amount": amount}}, withCookie(c))
		if rec.Code != 200 {
			t.Errorf("amount %q rejected: %d %s", amount, rec.Code, rec.Body.String())
		}
	}
	// nonce is a uint256 and must also be a plain decimal string.
	body := map[string]any{"data": "0x01", "nonce": "-3", "deadline": "1893456000", "signature": sig65}
	wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "n")), 400)
	body["nonce"] = new(big.Int).Lsh(big.NewInt(1), 256).String()
	wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "n")), 400)
}

func TestBodyOver64KiBRejected(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	big := `{"op":"setPaused","params":{"paused":true},"pad":"` + strings.Repeat("a", 64*1024) + `"}`
	wantProblem(t, e.call("POST", "/v1/vault/ops/prepare", big, withCookie(c)), 413)
	wantProblem(t, e.call("POST", "/v1/auth/verify", big), 413)
}

func TestUnknownOpErrorsAreNotInternal(t *testing.T) {
	// guard: errors.Is on joined errors still maps
	e := newEnv(t)
	c, _ := e.session(t)
	e.vaults.relayErr = errors.Join(errors.New("ctx"), vaultops.ErrBadSigner)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "x")), 403)
}

const erc20Detail = "execution reverted: Error(ERC20: transfer amount exceeds balance)"

func TestProblemJSON_errorStringRevertCarriesReason(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusFailed, ErrorName: "Error", ErrorDetail: erc20Detail}
	p := wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "e1")), 422)
	if p.ErrorName != "Error" || p.Reason != "ERC20: transfer amount exceeds balance" ||
		p.Detail != "the contract rejected the operation: ERC20: transfer amount exceeds balance" {
		t.Fatalf("problem %+v", p)
	}
}

func TestProblemJSON_panicRevertCarriesReason(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusFailed, ErrorName: "Panic", ErrorDetail: "execution reverted: Panic(17)"}
	p := wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "p1")), 422)
	if p.Reason != "panic 0x11" || p.Detail != "the contract rejected the operation: panic 0x11" {
		t.Fatalf("problem %+v", p)
	}
}

func TestProblemJSON_customErrorHasNoReason(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusFailed, ErrorName: "PayeeNotAllowed", ErrorDetail: "execution reverted: PayeeNotAllowed"}
	rec := e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "c1"))
	p := wantProblem(t, rec, 422)
	if p.Reason != "" || strings.Contains(rec.Body.String(), `"reason"`) || p.Detail != "the contract rejected the operation: PayeeNotAllowed" {
		t.Fatalf("problem %+v body %s", p, rec.Body.String())
	}
}

func TestProblemJSON_reasonIsSanitised(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	body := map[string]any{"data": "0x01", "nonce": "5", "deadline": "1893456000", "signature": sig65}
	hostile := "bad\x1b[31m\r\nline\u202eevil\x00 \xff" + strings.Repeat("é", 300)
	e.vaults.relayRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusFailed, ErrorName: "Error", ErrorDetail: "execution reverted: Error(" + hostile + ")"}
	p := wantProblem(t, e.call("POST", "/v1/vault/ops", body, withCookie(c), withHeader("Idempotency-Key", "s1")), 422)
	if n := utf8.RuneCountInString(p.Reason); n != 200 {
		t.Fatalf("reason has %d characters, want capped at 200: %q", n, p.Reason)
	}
	for _, r := range p.Reason {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			t.Fatalf("reason keeps control/format character %U: %q", r, p.Reason)
		}
	}
	if !strings.HasPrefix(p.Reason, "bad[31mlineevil") {
		t.Fatalf("reason = %q", p.Reason)
	}
	if p.Detail != "the contract rejected the operation: "+p.Reason {
		t.Fatalf("detail %q does not carry the sanitised reason", p.Detail)
	}
}

func TestTxs_failedCarriesReason(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	failed, internal, sent := uuid.New(), uuid.New(), uuid.New()
	e.store.txs[failed] = store.RelayTx{ID: failed, Vault: vaultFor(owner), Status: "failed", ErrorName: "Error", ErrorDetail: erc20Detail}
	e.store.txs[internal] = store.RelayTx{ID: internal, Vault: vaultFor(owner), Status: "failed", ErrorName: "Error", ErrorDetail: "rpc: Error(internal stuff"}
	e.store.txs[sent] = store.RelayTx{ID: sent, Vault: vaultFor(owner), Status: "sent", ErrorName: "Error", ErrorDetail: erc20Detail}

	var v struct {
		Status, ErrorName, Reason string
	}
	rec := e.call("GET", "/v1/txs/"+failed.String(), nil, withCookie(c))
	decode(t, rec, &v)
	if rec.Code != 200 || v.Status != "failed" || v.ErrorName != "Error" || v.Reason != "ERC20: transfer amount exceeds balance" {
		t.Fatalf("failed tx: %d %s", rec.Code, rec.Body.String())
	}
	for _, id := range []uuid.UUID{internal, sent} {
		rec := e.call("GET", "/v1/txs/"+id.String(), nil, withCookie(c))
		if rec.Code != 200 || strings.Contains(rec.Body.String(), `"reason"`) || strings.Contains(rec.Body.String(), "internal stuff") {
			t.Fatalf("tx %s: %d %s; want no reason", id, rec.Code, rec.Body.String())
		}
	}
}

func TestSessionTxs_failedCarriesReason(t *testing.T) {
	e := newEnv(t)
	id := uuid.New()
	e.store.txs[id] = store.RelayTx{ID: id, Kind: "sessionOp:payCart", Vault: common.HexToAddress(addrA), Status: "failed", ErrorName: "Error", ErrorDetail: erc20Detail}
	rec := e.call("GET", "/v1/session/txs/"+id.String(), nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"reason":"ERC20: transfer amount exceeds balance"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
