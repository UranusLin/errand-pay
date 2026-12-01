package api_test

import (
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"strconv"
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

// sessKey is the task's session key in tests.
var sessKey = func() *ecdsa.PrivateKey {
	k, err := crypto.HexToECDSA("4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318")
	if err != nil {
		panic(err)
	}
	return k
}()

func sessionBody(action map[string]any) map[string]any {
	return signedSessionBody(sessKey, addrA, h32, action)
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

func amt(s string) *big.Int { n, _ := new(big.Int).SetString(s, 10); return n }

// actionHash mirrors what the API/vaultops compute. ok=false for malformed actions.
func actionHash(dom eip712.Domain, a map[string]any) (common.Hash, bool) {
	var (
		h   common.Hash
		err error
	)
	switch str(a, "type") {
	case "fundHot":
		h, err = eip712.ActionFundHot(amt(str(a, "amount")))
	case "openChannel":
		h, err = eip712.ActionOpenChannel(common.HexToAddress(str(a, "payee")), amt(str(a, "deposit")), common.HexToHash(str(a, "salt")))
	case "topUpChannel":
		h, err = eip712.ActionTopUpChannel(common.HexToHash(str(a, "channelId")), amt(str(a, "amount")))
	case "payCart":
		c, _ := a["cart"].(map[string]any)
		fb, _ := new(big.Int).SetString(str(c, "fulfillBy"), 10)
		ex, _ := new(big.Int).SetString(str(c, "expiry"), 10)
		if fb == nil || ex == nil {
			return h, false
		}
		var d common.Hash
		d, err = eip712.CartDigest(dom, eip712.Cart{
			TaskID: common.HexToHash(str(c, "taskId")), IntentHash: common.HexToHash(str(c, "intentHash")), OrderID: common.HexToHash(str(c, "orderId")),
			Merchant: common.HexToAddress(str(c, "merchant")), Amount: amt(str(c, "amount")), ItemsHash: common.HexToHash(str(c, "itemsHash")),
			FulfillBy: fb.Uint64(), Expiry: ex.Uint64(),
		})
		h = eip712.ActionPayCart(d)
	default:
		return h, false
	}
	return h, err == nil
}

func signedSessionBody(key *ecdsa.PrivateKey, vault, task string, action map[string]any) map[string]any {
	return signedSessionBodyAt(key, vault, task, action, 1893456000)
}

func signedSessionBodyAt(key *ecdsa.PrivateKey, vault, task string, action map[string]any, deadline uint64) map[string]any {
	body := map[string]any{
		"vault": vault, "taskId": task, "nonce": "9", "deadline": strconv.FormatUint(deadline, 10), "signature": sig65, "action": action,
	}
	dom := eip712.VaultDomain(44005, common.HexToAddress(vault))
	if ah, ok := actionHash(dom, action); ok {
		if digest, err := eip712.SessionOpDigest(dom, common.HexToHash(task), ah, big.NewInt(9), deadline); err == nil {
			if sig, err := eip712.Sign(digest, key); err == nil {
				body["signature"] = "0x" + common.Bytes2Hex(sig)
			}
		}
	}
	return body
}

func TestSessionOps_actions(t *testing.T) {
	cart := map[string]any{
		"taskId": h32, "intentHash": h32b, "orderId": h32, "merchant": addrB,
		"amount": "250", "itemsHash": h32b, "fulfillBy": "1893456000", "expiry": "1893456000",
	}
	tests := []struct {
		name   string
		action map[string]any
		check  func(t *testing.T, a vaultops.Action)
	}{
		{"openChannel", map[string]any{"type": "openChannel", "payee": addrB, "deposit": "100", "salt": h32b}, func(t *testing.T, a vaultops.Action) {
			oc, ok := a.(vaultops.OpenChannel)
			if !ok || oc.Payee != common.HexToAddress(addrB) || oc.Deposit.Int64() != 100 || oc.Salt != common.HexToHash(h32b) {
				t.Fatalf("%#v", a)
			}
		}},
		{"topUpChannel", map[string]any{"type": "topUpChannel", "channelId": h32, "amount": "5"}, func(t *testing.T, a vaultops.Action) {
			if tu, ok := a.(vaultops.TopUpChannel); !ok || tu.ChannelID != common.HexToHash(h32) || tu.Amount.Int64() != 5 {
				t.Fatalf("%#v", a)
			}
		}},
		{"fundHot", map[string]any{"type": "fundHot", "amount": "7"}, func(t *testing.T, a vaultops.Action) {
			if fh, ok := a.(vaultops.FundHot); !ok || fh.Amount.Int64() != 7 {
				t.Fatalf("%#v", a)
			}
		}},
		{"payCart", map[string]any{"type": "payCart", "cart": cart, "merchantSig": sig65}, func(t *testing.T, a vaultops.Action) {
			pc, ok := a.(vaultops.PayCart)
			if !ok || pc.Cart.Amount.Int64() != 250 || pc.Cart.Merchant != common.HexToAddress(addrB) || len(pc.MerchantSig) != 65 || pc.Cart.FulfillBy != 1893456000 {
				t.Fatalf("%#v", a)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			id := uuid.New()
			e.vaults.sessRes = relayer.Result{ID: id, Status: relayer.StatusMined}
			rec := e.call("POST", "/v1/session/ops", sessionBody(tc.action))
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), id.String()) {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			req := e.vaults.sessReqs[0]
			if req.Vault != common.HexToAddress(addrA) || req.TaskID != common.HexToHash(h32) || req.Nonce.Cmp(big.NewInt(9)) != 0 || req.Deadline != 1893456000 {
				t.Fatalf("req %+v", req)
			}
			tc.check(t, req.Action)
		})
	}
}

func TestSessionOps_badRequests(t *testing.T) {
	e := newEnv(t)
	bodies := map[string]map[string]any{
		"unknown type":  sessionBody(map[string]any{"type": "withdraw", "amount": "1"}),
		"no type":       sessionBody(map[string]any{"amount": "1"}),
		"extra field":   sessionBody(map[string]any{"type": "fundHot", "amount": "1", "to": addrA}),
		"missing field": sessionBody(map[string]any{"type": "fundHot"}),
		"neg amount":    sessionBody(map[string]any{"type": "fundHot", "amount": "-1"}),
		"big amount":    sessionBody(map[string]any{"type": "fundHot", "amount": strings.Repeat("9", 41)}),
	}
	noSig := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	delete(noSig, "signature")
	bodies["no signature"] = noSig
	bad := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	bad["vault"] = "nope"
	bodies["bad vault"] = bad
	for name, b := range bodies {
		t.Run(name, func(t *testing.T) { wantProblem(t, e.call("POST", "/v1/session/ops", b), 400) })
	}
	if e.vaults.sessionCalls() != 0 {
		t.Fatal("invalid requests reached the service")
	}
}

func TestSessionOps_errorMapping(t *testing.T) {
	e := newEnv(t)
	b := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	e.vaults.sessErr = vaultops.ErrBadSigner
	wantProblem(t, e.call("POST", "/v1/session/ops", b), 403)
	e.vaults.sessErr = vaultops.ErrTaskNotFound
	wantProblem(t, e.call("POST", "/v1/session/ops", b), 404)
	e.vaults.sessErr = nil
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusFailed, ErrorName: "BudgetExceeded"}
	p := wantProblem(t, e.call("POST", "/v1/session/ops", b), 422)
	if p.ErrorName != "BudgetExceeded" {
		t.Fatalf("%+v", p)
	}
}

func TestSessionOps_idempotencyKeyScopedToVaultAndTask(t *testing.T) {
	e := newEnv(t)
	b := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	b["idempotencyKey"] = "agent-key-1"
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
	if rec := e.call("POST", "/v1/session/ops", b); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	k := e.vaults.sessReqs[0].IdempotencyKey
	if !strings.Contains(k, "agent-key-1") || !strings.Contains(strings.ToLower(k), strings.ToLower(addrA)) {
		t.Fatalf("key %q not scoped", k)
	}
	b["idempotencyKey"] = strings.Repeat("a", 129)
	wantProblem(t, e.call("POST", "/v1/session/ops", b), 400)
	delete(b, "idempotencyKey")
	e.call("POST", "/v1/session/ops", b, withHeader("Idempotency-Key", "hdr-key"))
	if !strings.Contains(e.vaults.sessReqs[1].IdempotencyKey, "hdr-key") {
		t.Fatalf("header key ignored: %q", e.vaults.sessReqs[1].IdempotencyKey)
	}
}

func TestSessionOps_rateLimited(t *testing.T) {
	e := newEnv(t)
	e.vaults.sessRes = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
	b := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	for i := range 30 {
		if rec := e.call("POST", "/v1/session/ops", b); rec.Code != 200 {
			t.Fatalf("request %d = %d: %s", i, rec.Code, rec.Body.String())
		}
	}
	if e.vaults.sessionCalls() != 30 {
		t.Fatalf("calls = %d", e.vaults.sessionCalls())
	}
	rec := e.call("POST", "/v1/session/ops", b)
	wantProblem(t, rec, 429)
	if ra := rec.Header().Get("Retry-After"); ra == "" || ra == "0" {
		t.Fatalf("Retry-After = %q", ra)
	}
	if e.vaults.sessionCalls() != 30 {
		t.Fatal("rate-limited request must not reach the vault service (no chain calls)")
	}
	// A different task has its own bucket.
	other := sessionBody(map[string]any{"type": "fundHot", "amount": "1"})
	other["taskId"] = h32b
	if rec := e.call("POST", "/v1/session/ops", other); rec.Code != 200 {
		t.Fatalf("other task = %d", rec.Code)
	}
	// Tokens refill with time.
	e.clock.Advance(10 * time.Second)
	if rec := e.call("POST", "/v1/session/ops", b); rec.Code != 200 {
		t.Fatalf("after refill = %d", rec.Code)
	}
}

func TestIPLimiter_unauthenticatedEndpoints(t *testing.T) {
	e := newEnv(t)
	for i := range 120 {
		if rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("203.0.113.9:5000")); rec.Code != 200 {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}
	rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("203.0.113.9:5001"), withHeader("X-Forwarded-For", "198.51.100.1"))
	wantProblem(t, rec, 429)
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	// The budget is shared across the unauthenticated endpoints.
	wantProblem(t, e.call("POST", "/v1/auth/verify", `{}`, withAddr("203.0.113.9:5002")), 429)
	wantProblem(t, e.call("POST", "/v1/session/ops", sessionBody(map[string]any{"type": "fundHot", "amount": "1"}), withAddr("203.0.113.9:5003")), 429)
	if e.vaults.sessionCalls() != 0 {
		t.Fatal("limited request reached the service")
	}
	// Another IP is unaffected; healthz is not limited.
	if rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("203.0.113.10:1")); rec.Code != 200 {
		t.Fatalf("other ip = %d", rec.Code)
	}
	if rec := e.call("GET", "/healthz", nil, withAddr("203.0.113.9:5004")); rec.Code != 200 {
		t.Fatalf("healthz = %d", rec.Code)
	}
}

func TestIPLimiter_trustProxy(t *testing.T) {
	e := newEnv(t, func(c *configT, _ *depsT) { c.TrustProxy = true })
	for i := range 120 {
		xff := withHeader("X-Forwarded-For", "198.51.100.7")
		if rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("10.0.0.1:1"), xff); rec.Code != 200 {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}
	wantProblem(t, e.call("GET", "/v1/auth/nonce", nil, withAddr("10.0.0.2:1"), withHeader("X-Forwarded-For", "198.51.100.7")), 429)
	if rec := e.call("GET", "/v1/auth/nonce", nil, withAddr("10.0.0.1:1"), withHeader("X-Forwarded-For", "198.51.100.8")); rec.Code != 200 {
		t.Fatalf("different client behind proxy = %d", rec.Code)
	}
}

func TestReads_scopedToCallerVault(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	mine := vaultFor(owner)
	foreign := common.HexToAddress(addrB)
	tid := common.HexToHash(h32)
	e.store.tasks = []store.Task{
		{Vault: mine, TaskID: tid, SessionKey: common.HexToAddress(addrA), Budget: big.NewInt(100), Spent: big.NewInt(5), Expiry: 99, Status: "active"},
		{Vault: foreign, TaskID: common.HexToHash(h32b), Budget: big.NewInt(1), Spent: big.NewInt(0), Status: "active"},
	}
	e.store.approvals = []store.Approval{
		{Vault: mine, ID: 1, TaskID: tid, Merchant: foreign, Amount: big.NewInt(50), Status: 1},
		{Vault: mine, ID: 2, TaskID: tid, Merchant: foreign, Amount: big.NewInt(60), Status: 2},
		{Vault: foreign, ID: 3, Amount: big.NewInt(1), Status: 1},
	}
	e.store.orders = []store.Order{{OrderKey: tid, Buyer: mine, Merchant: foreign, Amount: big.NewInt(9), Status: "created"}, {OrderKey: common.HexToHash(h32b), Buyer: foreign, Amount: big.NewInt(1), Status: "created"}}
	e.store.payees = []store.Payee{{Vault: mine, Payee: foreign, Allowed: true}, {Vault: foreign, Payee: mine, Allowed: true}}

	count := func(path string) int {
		rec := e.call("GET", path, nil, withCookie(c))
		if rec.Code != 200 {
			t.Fatalf("%s = %d: %s", path, rec.Code, rec.Body.String())
		}
		var out struct{ Items []map[string]any }
		decode(t, rec, &out)
		return len(out.Items)
	}
	if n := count("/v1/tasks"); n != 1 {
		t.Fatalf("tasks = %d", n)
	}
	if n := count("/v1/approvals"); n != 2 {
		t.Fatalf("approvals = %d", n)
	}
	if n := count("/v1/approvals?status=pending"); n != 1 {
		t.Fatalf("pending approvals = %d", n)
	}
	if n := count("/v1/orders"); n != 1 {
		t.Fatalf("orders = %d", n)
	}
	if n := count("/v1/payees"); n != 1 {
		t.Fatalf("payees = %d", n)
	}
	wantProblem(t, e.call("GET", "/v1/approvals?status=bogus", nil, withCookie(c)), 400)

	rec := e.call("GET", "/v1/tasks/"+tid.Hex(), nil, withCookie(c))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"budget":"100"`) || !strings.Contains(rec.Body.String(), `"sessionKey":"`+common.HexToAddress(addrA).Hex()) {
		t.Fatalf("task: %d %s", rec.Code, rec.Body.String())
	}
	wantProblem(t, e.call("GET", "/v1/tasks/"+common.HexToHash(h32b).Hex(), nil, withCookie(c)), 404) // belongs to another vault
	wantProblem(t, e.call("GET", "/v1/tasks/zzz", nil, withCookie(c)), 404)
}

func TestReads_ownerWithoutVault(t *testing.T) {
	e := newEnv(t)
	c := e.login(t, newKey(t)) // no vault indexed
	p := wantProblem(t, e.call("GET", "/v1/vault", nil, withCookie(c)), 404)
	if !strings.Contains(strings.ToLower(p.Detail), "create") {
		t.Fatalf("detail should hint at POST /v1/vault: %q", p.Detail)
	}
	wantProblem(t, e.call("GET", "/v1/tasks/"+h32, nil, withCookie(c)), 404)
	wantProblem(t, e.call("GET", "/v1/stream", nil, withCookie(c)), 404)
	// Lists are empty arrays rather than 404.
	for _, path := range []string{"/v1/tasks", "/v1/approvals", "/v1/orders", "/v1/payees", "/v1/events"} {
		rec := e.call("GET", path, nil, withCookie(c))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"items":[]`) {
			t.Fatalf("%s = %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestEvents_afterCursor(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	for i := range 5 {
		e.store.addEvent(store.Event{Block: uint64(10 + i), LogIndex: 1, Vault: &v, Name: "TaskCreated", Address: v, Payload: []byte(`{"n":` + fmt.Sprint(i) + `}`)})
	}
	rec := e.call("GET", "/v1/events?after=11:1&limit=2", nil, withCookie(c))
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var out struct {
		Items []struct {
			ID    string
			Name  string
			Block uint64
		}
		Next string
	}
	decode(t, rec, &out)
	if len(out.Items) != 2 || out.Items[0].ID != "12:1" || out.Items[1].ID != "13:1" || out.Next != "13:1" {
		t.Fatalf("%s", rec.Body.String())
	}
	wantProblem(t, e.call("GET", "/v1/events?after=banana", nil, withCookie(c)), 400)
}

func TestHealthz(t *testing.T) {
	e := newEnv(t)
	e.store.cursor = 1200
	rec := e.call("GET", "/healthz", nil)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var out struct {
		ChainID uint64
		Head    uint64
		Indexed *int64
		Relayer string
	}
	decode(t, rec, &out)
	if out.ChainID != 44005 || out.Head != 1234 || out.Indexed == nil || *out.Indexed != 1200 ||
		out.Relayer != common.HexToAddress("0xaa").Hex() {
		t.Fatalf("%s", rec.Body.String())
	}
}
