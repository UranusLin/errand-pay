//go:build e2e

package e2e_test

// TestMainDemo runs the main demo end to end on the fork, through the public
// HTTP API exactly as the dashboard drives it: SIWE login, POST
// /v1/agent/tasks (the scripted model drafts), POST .../confirm, the owner
// signs the returned createTask typed data, POST /v1/vault/ops, then the
// agent searches, quotes and pays through the vault, the merchant books on
// the fake Duffel and fulfils, and the escrow releases. Scenarios are
// subtests sharing one stack; each uses its own owner and vault and can be
// selected alone with -run 'TestMainDemo/<name>'.
//
// Run: task db:up && go test -tags e2e -count=1 -run TestMainDemo -v ./e2e/

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// cheapestFare is the cheapest fake-catalogue TPE->NRT economy fare with at
// most one stop (ZZ1802, $199.99) at the demo rate 0.01: 1.9999 tUSD8.
var cheapestFare = big.NewInt(1_999_900)

// Escrow statuses (Escrow.sol).
const (
	escrowFunded    uint8 = 1
	escrowFulfilled uint8 = 2
	escrowReleased  uint8 = 4
	escrowRefunded  uint8 = 5
)

func TestMainDemo(t *testing.T) {
	t0 := time.Now()
	s := newDemoStack(t)
	for _, sc := range []struct {
		name string
		fn   func(*testing.T, *demoStack)
	}{
		{"a_happy_path_release", scenarioHappy},
		{"b_over_threshold_approval", scenarioApproval},
		{"c_blocked_merchant", scenarioBlocked},
		{"d_duffel_booking_failure", scenarioDuffelFailure},
		{"e1_agent_refuses_quote_over_budget", scenarioBudget},
		{"e2_vault_daily_limit_blocks_pay", scenarioDailyLimit},
		{"e3_vault_paused_blocks_pay", scenarioPaused},
		{"e4_far_fulfil_deadline_refused", scenarioFarDeadline},
		{"g_restart_mid_payment", scenarioRestart},
		{"h_second_pay_while_in_flight", scenarioInFlight},
		{"i_draft_and_run_caps", scenarioCaps},
		{"j_cross_owner_isolation", scenarioCrossOwner},
		{"k_draft_budget_canonical", scenarioDraftBudget},
		{"l_merchant_rate_limit", scenarioMerchantBusy},
		{"m_chain_task_after_cancel", scenarioChainTaskOpen},
		{"n_cancel_during_pay_keeps_payment", scenarioCancelDuringPay},
		{"z_leak_scan_canary", scenarioLeakCanary},
	} {
		t.Run(sc.name, func(t *testing.T) {
			st := time.Now()
			defer func() {
				// (f) after every scenario, pass or fail.
				s.scanLeaks(t)
				t.Logf("scenario %s took %s", sc.name, time.Since(st).Round(time.Millisecond))
			}()
			sc.fn(t, s)
		})
	}
	t.Logf("total main-demo time %s", time.Since(t0).Round(time.Millisecond))
}

// ---------------------------------------------------------------- owners

type demoOwner struct {
	key   *ecdsa.PrivateKey
	addr  common.Address
	c     *apiClient
	vault common.Address
}

// newOwner logs in a fresh owner, creates and funds the vault, allowlists
// payees and optionally sets the auto-approve threshold, all through the API.
func (s *demoStack) newOwner(t *testing.T, fund int64, payees []common.Address, threshold *big.Int) *demoOwner {
	t.Helper()
	o := &demoOwner{key: newKey(t)}
	o.addr = addrOf(o.key)
	o.c = newAPIClient(t, s.base)
	o.c.login(o.key, chaintest.ChainID)
	r := o.c.post("/v1/vault", "{}", nil)
	if r.Status != 200 {
		t.Fatalf("POST /v1/vault: %s", r)
	}
	var out struct {
		Vault string
		Tx    *txResp
	}
	r.decode(t, &out)
	if out.Tx == nil {
		t.Fatalf("POST /v1/vault returned no tx: %s", r)
	}
	o.c.waitTx(out.Tx.ID)
	o.vault = common.HexToAddress(out.Vault)
	eventually(t, 30*time.Second, "vault indexed", func() bool { return o.c.get("/v1/vault").Status == 200 })
	if fund > 0 {
		s.fund(t, o.vault, big.NewInt(fund))
	}
	if threshold != nil {
		s.ownerOp(t, o, "setRules", map[string]any{"dailyLimit": "1000000000", "autoApproveThreshold": threshold.String(), "paused": false})
	}
	for _, p := range payees {
		s.ownerOp(t, o, "setPayee", map[string]any{"payee": p.Hex(), "allowed": true})
	}
	eventually(t, 30*time.Second, "payees indexed", func() bool {
		var ps struct {
			Items []struct {
				Payee   string
				Allowed bool
			}
		}
		o.c.get("/v1/payees").decode(t, &ps)
		n := 0
		for _, p := range payees {
			for _, it := range ps.Items {
				if strings.EqualFold(it.Payee, p.Hex()) && it.Allowed {
					n++
				}
			}
		}
		return n == len(payees)
	})
	return o
}

// signPrepared signs a prepare response the way the dashboard does
// (eth_signTypedData_v4 over the returned typedData) after checking that the
// typed data hashes to the Go EIP-712 digest of the same op.
func (s *demoStack) signPrepared(t *testing.T, o *demoOwner, p prepareResp) []byte {
	t.Helper()
	data, err := hexutil.Decode(p.Data)
	if err != nil {
		t.Fatal(err)
	}
	nonce, ok := new(big.Int).SetString(p.Nonce, 10)
	if !ok {
		t.Fatalf("nonce %q", p.Nonce)
	}
	var deadline uint64
	if _, err := fmt.Sscanf(p.Deadline, "%d", &deadline); err != nil {
		t.Fatal(err)
	}
	goDigest, err := eip712.OwnerOpDigest(eip712.VaultDomain(chaintest.ChainID, o.vault), data, nonce, deadline)
	if err != nil {
		t.Fatal(err)
	}
	tdDigest := typedDataDigest(t, p.TypedData)
	if tdDigest != goDigest {
		t.Fatalf("typedData digest %s != eip712.OwnerOpDigest %s", tdDigest, goDigest)
	}
	sig, err := eip712.Sign(tdDigest, o.key)
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// relayPrepared posts a signed prepared op and waits until it is mined.
func (s *demoStack) relayPrepared(t *testing.T, o *demoOwner, p prepareResp, kind string) txResp {
	t.Helper()
	sig := s.signPrepared(t, o, p)
	body := map[string]string{"data": p.Data, "nonce": p.Nonce, "deadline": p.Deadline, "signature": hexutil.Encode(sig)}
	r := o.c.post("/v1/vault/ops", body, map[string]string{"Idempotency-Key": "e2e-" + uuid.NewString()})
	if r.Status != 200 {
		t.Fatalf("relay %s: %s", kind, r)
	}
	var tx txResp
	r.decode(t, &tx)
	got := o.c.waitTx(tx.ID)
	if got.Kind != "ownerOp:"+kind {
		t.Fatalf("relay kind %q, want ownerOp:%s", got.Kind, kind)
	}
	return got
}

func (s *demoStack) ownerOp(t *testing.T, o *demoOwner, op string, params any) txResp {
	t.Helper()
	r := o.c.post("/v1/vault/ops/prepare", map[string]any{"op": op, "params": params}, nil)
	if r.Status != 200 {
		t.Fatalf("prepare %s: %s", op, r)
	}
	var p prepareResp
	r.decode(t, &p)
	return s.relayPrepared(t, o, p, op)
}

// ---------------------------------------------------------------- tasks

type draftView struct {
	ID    string `json:"id"`
	Draft struct {
		Constraints json.RawMessage `json:"constraints"`
		BudgetUSD   string          `json:"budgetUsd"`
		Rate        string          `json:"rate"`
		Merchants   []struct {
			Name         string `json:"name"`
			Merchant     string `json:"merchant"`
			Allowlisted  bool   `json:"allowlisted"`
			RateMismatch bool   `json:"rateMismatch"`
		} `json:"merchants"`
		Questions []string `json:"questions"`
	} `json:"draft"`
}

type confirmView struct {
	TaskID         string      `json:"taskId"`
	SessionKey     string      `json:"sessionKey"`
	IntentHash     string      `json:"intentHash"`
	Budget         string      `json:"budget"`
	MaxPerPurchase string      `json:"maxPerPurchase"`
	Expiry         uint64      `json:"expiry"`
	Merchants      []string    `json:"merchants"`
	Rate           string      `json:"rate"`
	Prepared       prepareResp `json:"prepared"`
}

type taskView struct {
	ID             string          `json:"id"`
	TaskID         *string         `json:"taskId"`
	Status         string          `json:"status"`
	DisplayStatus  string          `json:"displayStatus"`
	SessionAddress *string         `json:"sessionAddress"`
	Result         json.RawMessage `json:"result"`
	Failure        string          `json:"failure"`
	ChainTaskOpen  *bool           `json:"chainTaskOpen"`
	ChainTaskNote  *bool           `json:"chainTaskNote"`
}

// flightRE is the result's flight label: flight number (carrier code first,
// not repeated), route, local departure.
var flightRE = regexp.MustCompile(`^ZZ[0-9]{1,6} TPE→NRT [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}$`)

type stepView struct {
	Seq     int             `json:"seq"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

type paymentStep struct {
	QuoteID  string `json:"quoteId"`
	Merchant string `json:"merchant"`
	Attempt  int    `json:"attempt"`
	Status   string `json:"status"`
	// Since the pre-live wave: the cart's merchant address and amount.
	MerchantAddress string `json:"merchantAddress"`
	AmountBaseUnits string `json:"amountBaseUnits"`
	RelayTxID       string `json:"relayTxId"`
	OrderKey        string `json:"orderKey"`
	ApprovalID      uint64 `json:"approvalId"`
	Blocked         bool   `json:"blocked"`
	ErrorName       string `json:"errorName"`
}

type taskSpec struct {
	tag          string
	budgetUSD    string // confirmed budget (the draft always proposes 300)
	maxPerUSD    string
	merchants    []common.Address
	allowBlocked bool
}

type startedTask struct {
	id        string
	uid       uuid.UUID
	chainTask common.Hash
	session   common.Address
	confirm   confirmView
	draft     draftView
}

func (s *demoStack) promptFor(tag string) string {
	return fmt.Sprintf("Book an economy flight TPE→NRT on %s, 1 adult, budget 300 [e2e:%s]", s.date, tag)
}

// draftTask is POST /v1/agent/tasks.
func (s *demoStack) draftTask(t *testing.T, o *demoOwner, tag string) draftView {
	t.Helper()
	r := o.c.post("/v1/agent/tasks", map[string]string{"prompt": s.promptFor(tag)}, nil)
	if r.Status != 200 {
		t.Fatalf("POST /v1/agent/tasks: %s", r)
	}
	s.remember(string(r.Body))
	var d draftView
	r.decode(t, &d)
	var cons struct{ Origin, Destination, Date, Cabin, Note string }
	if err := json.Unmarshal(d.Draft.Constraints, &cons); err != nil {
		t.Fatal(err)
	}
	if cons.Origin != "TPE" || cons.Destination != "NRT" || cons.Date != s.date || cons.Cabin != "economy" || d.Draft.BudgetUSD != "300.00" || d.Draft.Rate != "0.01" {
		t.Fatalf("draft = %s", r.Body)
	}
	return d
}

func (s *demoStack) confirmBody(d draftView, sp taskSpec) map[string]any {
	ms := make([]string, len(sp.merchants))
	for i, m := range sp.merchants {
		ms[i] = m.Hex()
	}
	budget, maxPer := sp.budgetUSD, sp.maxPerUSD
	if budget == "" {
		budget = d.Draft.BudgetUSD
	}
	if maxPer == "" {
		maxPer = budget
	}
	return map[string]any{
		"constraints": d.Draft.Constraints, "budgetUsd": budget, "maxPerPurchaseUsd": maxPer,
		"merchants": ms, "expiryMinutes": 30, "allowBlockedDemo": sp.allowBlocked,
	}
}

// confirmTask is POST .../confirm; it also captures the session key (by
// decrypting the stored ciphertext with the test's copy of the key secret)
// for the leak scan, before any run can wipe it.
func (s *demoStack) confirmTask(t *testing.T, o *demoOwner, d draftView, sp taskSpec) startedTask {
	t.Helper()
	r := o.c.post("/v1/agent/tasks/"+d.ID+"/confirm", s.confirmBody(d, sp), nil)
	if r.Status != 200 {
		t.Fatalf("confirm: %s", r)
	}
	s.remember(string(r.Body))
	var cv confirmView
	r.decode(t, &cv)
	st := startedTask{id: d.ID, uid: uuid.MustParse(d.ID), chainTask: common.HexToHash(cv.TaskID), session: common.HexToAddress(cv.SessionKey), confirm: cv, draft: d}
	var enc []byte
	if err := s.st.Pool().QueryRow(s.ctx, `SELECT session_key_enc FROM agent_tasks WHERE id = $1`, st.uid).Scan(&enc); err != nil || enc == nil {
		t.Fatalf("session_key_enc after confirm: %v (nil=%v)", err, enc == nil)
	}
	k, err := s.kv.Open(st.uid, enc)
	if err != nil {
		t.Fatal(err)
	}
	if crypto.PubkeyToAddress(k.PublicKey) != st.session {
		t.Fatalf("stored session key does not match the confirmed address %s", st.session)
	}
	s.secMu.Lock()
	s.secrets[st.uid] = crypto.FromECDSA(k)
	s.secMu.Unlock()
	return st
}

// signCreate signs and relays the prepared createTask, as the dashboard does.
func (s *demoStack) signCreate(t *testing.T, o *demoOwner, st startedTask) {
	t.Helper()
	s.relayPrepared(t, o, st.confirm.Prepared, "createTask")
}

func (s *demoStack) startTask(t *testing.T, o *demoOwner, sp taskSpec) startedTask {
	t.Helper()
	st := s.confirmTask(t, o, s.draftTask(t, o, sp.tag), sp)
	s.signCreate(t, o, st)
	return st
}

func (s *demoStack) task(t *testing.T, o *demoOwner, id string) taskView {
	t.Helper()
	r := o.c.get("/v1/agent/tasks/" + id)
	if r.Status != 200 {
		t.Fatalf("GET task: %s", r)
	}
	s.remember(string(r.Body))
	var v taskView
	r.decode(t, &v)
	return v
}

// waitStatus polls GET /v1/agent/tasks/{id} until the status is one of want
// (failing early on an unexpected terminal status).
func (s *demoStack) waitStatus(t *testing.T, o *demoOwner, id string, timeout time.Duration, want ...string) taskView {
	t.Helper()
	var v taskView
	eventually(t, timeout, "task "+id+" status in "+strings.Join(want, "|"), func() bool {
		v = s.task(t, o, id)
		for _, w := range want {
			if v.Status == w {
				return true
			}
		}
		switch v.Status {
		case "succeeded", "failed", "cancelled", "expired":
			t.Fatalf("task ended %s (failure %q), want %v; steps:\n%s", v.Status, v.Failure, want, s.dumpSteps(t, o, id))
		}
		return false
	})
	return v
}

func (s *demoStack) steps(t *testing.T, o *demoOwner, id string) []stepView {
	t.Helper()
	var all []stepView
	after := 0
	for {
		r := o.c.get(fmt.Sprintf("/v1/agent/tasks/%s/steps?after=%d&limit=200", id, after))
		if r.Status != 200 {
			t.Fatalf("GET steps: %s", r)
		}
		s.remember(string(r.Body))
		var page struct {
			Items []stepView `json:"items"`
			Next  int        `json:"next"`
		}
		r.decode(t, &page)
		all = append(all, page.Items...)
		if len(page.Items) < 200 {
			return all
		}
		after = page.Next
	}
}

func (s *demoStack) dumpSteps(t *testing.T, o *demoOwner, id string) string {
	var b strings.Builder
	for _, st := range s.steps(t, o, id) {
		fmt.Fprintf(&b, "  %d %s %s\n", st.Seq, st.Kind, st.Payload)
	}
	return b.String()
}

func payments(t *testing.T, steps []stepView) []paymentStep {
	t.Helper()
	var out []paymentStep
	for _, st := range steps {
		if st.Kind == "payment" {
			var p paymentStep
			if err := json.Unmarshal(st.Payload, &p); err != nil {
				t.Fatal(err)
			}
			out = append(out, p)
		}
	}
	return out
}

// toolResults returns the tool_result payloads for a tool name.
func toolResults(t *testing.T, steps []stepView, name string) []struct {
	OK   bool
	Code string
	Data json.RawMessage
} {
	t.Helper()
	var out []struct {
		OK   bool
		Code string
		Data json.RawMessage
	}
	for _, st := range steps {
		if st.Kind != "tool_result" {
			continue
		}
		var p struct {
			Name string
			OK   bool
			Code string
			Data json.RawMessage
		}
		if err := json.Unmarshal(st.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p.Name == name {
			out = append(out, struct {
				OK   bool
				Code string
				Data json.RawMessage
			}{p.OK, p.Code, p.Data})
		}
	}
	return out
}

func statusEvents(t *testing.T, steps []stepView) []string {
	t.Helper()
	var out []string
	for _, st := range steps {
		if st.Kind == "status" {
			var p struct{ Event string }
			_ = json.Unmarshal(st.Payload, &p)
			out = append(out, p.Event)
		}
	}
	return out
}

type taskResult struct {
	BookingReference string `json:"bookingReference"`
	Merchant         string `json:"merchant"`
	Flight           string `json:"flight"`
	PriceUSD         string `json:"priceUsd"`
	Amount           string `json:"amount"`
	OrderKey         string `json:"orderKey"`
	TxHash           string `json:"txHash"`
}

// assertBooked checks a succeeded task on chain and through the API and
// returns its order key and amount.
func (s *demoStack) assertBooked(t *testing.T, o *demoOwner, st startedTask, merchant *merchantProc) (common.Hash, *big.Int) {
	t.Helper()
	v := s.task(t, o, st.id)
	if v.Status != "succeeded" || v.Failure != "" {
		t.Fatalf("task %+v", v)
	}
	var res taskResult
	if err := json.Unmarshal(v.Result, &res); err != nil {
		t.Fatalf("result %s: %v", v.Result, err)
	}
	if !strings.HasPrefix(res.BookingReference, "FAKE") || res.Merchant != merchant.name || res.OrderKey == "" || res.PriceUSD != "199.99" {
		t.Fatalf("result = %+v", res)
	}
	// result.amount is base units; the flight number carries the carrier once.
	if res.Amount != cheapestFare.String() || !flightRE.MatchString(res.Flight) {
		t.Fatalf("result amount %q (want %s base units), flight %q (want e.g. \"ZZ1802 TPE→NRT 2026-12-24 08:30\")", res.Amount, cheapestFare, res.Flight)
	}
	// A task that ran never carries the chain-task note.
	if v.ChainTaskNote == nil || *v.ChainTaskNote {
		t.Fatalf("chainTaskNote %v on a task that ran", v.ChainTaskNote)
	}
	key := common.HexToHash(res.OrderKey)
	if key != agent.OrderKeyOf(o.vault, mustOrderID(t, s, key)) {
		t.Fatalf("order key %s is not keccak(vault, orderId)", key)
	}
	steps := s.steps(t, o, st.id)
	paid := 0
	for _, p := range payments(t, steps) {
		if p.Status == "paid" {
			paid++
			if p.OrderKey != key.Hex() {
				t.Fatalf("paid step order %s, result %s", p.OrderKey, key)
			}
		}
		if p.MerchantAddress != merchant.addr.Hex() && p.Merchant == merchant.name {
			t.Fatalf("payment step merchantAddress %q, want %s: %+v", p.MerchantAddress, merchant.addr.Hex(), p)
		}
		if p.Merchant == merchant.name && p.AmountBaseUnits != cheapestFare.String() {
			t.Fatalf("payment step amountBaseUnits %q, want %s: %+v", p.AmountBaseUnits, cheapestFare, p)
		}
	}
	if paid != 1 {
		t.Fatalf("%d paid payment steps, want 1:\n%s", paid, s.dumpSteps(t, o, st.id))
	}
	// chain truth
	eo, err := s.vs.EscrowOrder(s.ctx, key, 0)
	if err != nil {
		t.Fatal(err)
	}
	if eo.Buyer != o.vault || eo.Merchant != merchant.addr || eo.Amount.Cmp(cheapestFare) != 0 || eo.Status < escrowFulfilled {
		t.Fatalf("escrow order = %+v, want buyer %s merchant %s amount %s fulfilled", eo, o.vault, merchant.addr, cheapestFare)
	}
	if n := s.cartPaidCount(t, o.vault, st.chainTask); n != 1 {
		t.Fatalf("CartPaid events for the task = %d, want 1", n)
	}
	if n := s.ordersCreated(t, o.vault, nil); n != 1 {
		t.Fatalf("escrow orders for the vault = %d, want 1", n)
	}
	ot, err := s.vs.Task(s.ctx, o.vault, st.chainTask)
	if err != nil {
		t.Fatal(err)
	}
	if ot.Spent.Cmp(cheapestFare) != 0 || ot.Budget.String() != st.confirm.Budget || ot.SessionKey != st.session {
		t.Fatalf("on-chain task = %+v, want spent %s budget %s", ot, cheapestFare, st.confirm.Budget)
	}
	// the API's projection agrees
	eventually(t, 30*time.Second, "GET /v1/tasks/{taskId} spent", func() bool {
		var tv struct{ Spent, Budget string }
		r := o.c.get("/v1/tasks/" + st.chainTask.Hex())
		if r.Status != 200 {
			return false
		}
		r.decode(t, &tv)
		return tv.Spent == cheapestFare.String() && tv.Budget == st.confirm.Budget
	})
	eventually(t, 30*time.Second, "GET /v1/orders lists the order", func() bool {
		_, ok := s.indexedOrder(t, o, key)
		return ok
	})
	ao := s.agentOrder(t, o, key)
	if ao.BookingReference != res.BookingReference || (ao.Status != "fulfilled" && ao.Status != "released") {
		t.Fatalf("GET /v1/agent/orders = %+v, result ref %s", ao, res.BookingReference)
	}
	return key, eo.Amount
}

func mustOrderID(t *testing.T, s *demoStack, key common.Hash) common.Hash {
	t.Helper()
	it, err := s.c.Escrow.FilterOrderCreated(&bind.FilterOpts{Start: s.dep.StartBlock, Context: s.ctx}, [][32]byte{key}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = it.Close() }()
	if !it.Next() {
		t.Fatalf("no OrderCreated for %s", key)
	}
	return it.Event.OrderId
}

type indexedOrderView struct {
	OrderKey, Merchant, Amount, Status string
	FulfilledAt                        uint64 `json:"fulfilledAt"`
	DisputeWindowEndsAt                uint64 `json:"disputeWindowEndsAt"`
}

func (s *demoStack) indexedOrder(t *testing.T, o *demoOwner, key common.Hash) (indexedOrderView, bool) {
	t.Helper()
	var l struct{ Items []indexedOrderView }
	r := o.c.get("/v1/orders")
	s.remember(string(r.Body))
	r.decode(t, &l)
	for _, it := range l.Items {
		if strings.EqualFold(it.OrderKey, key.Hex()) {
			return it, true
		}
	}
	return indexedOrderView{}, false
}

type agentOrderView struct {
	Status           string `json:"status"`
	Failure          string `json:"failure"`
	BookingReference string `json:"bookingReference"`
}

func (s *demoStack) agentOrder(t *testing.T, o *demoOwner, key common.Hash) agentOrderView {
	t.Helper()
	r := o.c.get("/v1/agent/orders/" + key.Hex())
	if r.Status != 200 {
		t.Fatalf("GET /v1/agent/orders: %s", r)
	}
	s.remember(string(r.Body))
	var v agentOrderView
	r.decode(t, &v)
	return v
}

// ---------------------------------------------------------------- agent SSE

type agentEvent struct {
	ID, Name string
	Data     json.RawMessage
}

// readAgentStream reads GET /v1/agent/tasks/{id}/stream until the server
// closes it (after `end`) or timeout; every frame is kept, with or without id.
func (s *demoStack) readAgentStream(t *testing.T, o *demoOwner, id string, timeout time.Duration) (chan []agentEvent, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/v1/agent/tasks/"+id+"/stream", nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	res, err := (&http.Client{Jar: o.c.hc.Jar}).Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		cancel()
		t.Fatalf("open agent stream: HTTP %d %s", res.StatusCode, b)
	}
	out := make(chan []agentEvent, 1)
	go func() {
		defer func() { _ = res.Body.Close() }()
		var evs []agentEvent
		var ev agentEvent
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			s.remember(line)
			switch {
			case line == "":
				if ev.Name != "" || ev.ID != "" || len(ev.Data) > 0 {
					evs = append(evs, ev)
				}
				ev = agentEvent{}
			case strings.HasPrefix(line, "id: "):
				ev.ID = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				ev.Name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				ev.Data = json.RawMessage(strings.TrimPrefix(line, "data: "))
			}
		}
		out <- evs
	}()
	return out, cancel
}

// ---------------------------------------------------------------- (a)

type happyResult struct {
	owner    *demoOwner
	task     startedTask
	orderKey common.Hash
}

func scenarioHappy(t *testing.T, s *demoStack) {
	ctx := s.ctx
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	s.model.register(&scenarioModel{tag: "a", date: s.date, budgetUSD: "300.00", merchants: []string{airName}})
	vaultBefore := s.tokenBalance(t, o.vault)
	merchantBefore := s.tokenBalance(t, s.air.addr)

	d := s.draftTask(t, o, "a")
	var ml struct {
		Rate  string `json:"rate"`
		Items []any  `json:"items"`
	}
	mr := o.c.get("/v1/agent/merchants")
	s.remember(string(mr.Body))
	if mr.decode(t, &ml); mr.Status != 200 || ml.Rate != "0.01" || len(ml.Items) != 2 {
		t.Fatalf("GET /v1/agent/merchants: %s, want rate 0.01 and 2 merchants", mr)
	}
	if len(d.Draft.Merchants) != 2 {
		t.Fatalf("draft merchants = %+v", d.Draft.Merchants)
	}
	for _, m := range d.Draft.Merchants {
		if want := m.Name == airName; m.Allowlisted != want || m.RateMismatch {
			t.Fatalf("draft merchant %+v: allowlisted should be %v", m, want)
		}
	}
	st := s.confirmTask(t, o, d, taskSpec{tag: "a", merchants: []common.Address{s.air.addr}})
	if st.confirm.Budget != "3000000" || st.confirm.Rate != "0.01" {
		t.Fatalf("confirm = %+v (300 USD at 0.01 should be 3000000 base units)", st.confirm)
	}
	// The dashboard opens the step stream right after confirm.
	events, stopStream := s.readAgentStream(t, o, st.id, 90*time.Second)
	defer stopStream()
	tSign := time.Now()
	s.signCreate(t, o, st)
	s.waitStatus(t, o, st.id, 90*time.Second, "succeeded")
	t.Logf("(a) signed -> succeeded in %s", time.Since(tSign).Round(time.Millisecond))
	key, amount := s.assertBooked(t, o, st, s.air)
	// Default mode (no blocked-merchant demo): the prompt still labels the
	// allowlisted merchant exactly as before the demo-mode change.
	for i, req := range s.model.policy("a").runnerRequests() {
		if !strings.Contains(req.System, "- \"Aevum Air\": on the vault's payee allowlist\n") || strings.Contains(req.System, "You cannot see that list") {
			t.Fatalf("default-mode system prompt %d changed:\n%s", i, req.System)
		}
	}
	// /v1/orders carries the fulfilment time (= the escrow's fulfilledAt) and the window end.
	onchain, err := s.c.Escrow.GetOrder(&bind.CallOpts{Context: ctx}, key)
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, 30*time.Second, "order fulfilledAt indexed", func() bool {
		iv, ok := s.indexedOrder(t, o, key)
		return ok && iv.FulfilledAt != 0
	})
	if iv, _ := s.indexedOrder(t, o, key); iv.FulfilledAt != onchain.FulfilledAt || iv.DisputeWindowEndsAt != onchain.FulfilledAt+demoDisputeWindow {
		t.Fatalf("order times %+v, escrow fulfilledAt %d window %d", iv, onchain.FulfilledAt, demoDisputeWindow)
	}

	// Funds: the vault paid exactly the cart amount into escrow.
	if got := s.tokenBalance(t, o.vault); new(big.Int).Sub(vaultBefore, got).Cmp(amount) != 0 {
		t.Fatalf("vault balance %s -> %s, want -%s", vaultBefore, got, amount)
	}
	// The SSE stream delivered every stored step in order, then `end`.
	var evs []agentEvent
	select {
	case evs = <-events:
	case <-time.After(30 * time.Second):
		t.Fatal("agent stream did not end after the task succeeded")
	}
	steps := s.steps(t, o, st.id)
	if len(evs) != len(steps)+1 || evs[len(evs)-1].Name != "end" || !strings.Contains(string(evs[len(evs)-1].Data), `"succeeded"`) {
		t.Fatalf("stream: %d events (last %+v), %d steps", len(evs), evs[len(evs)-1], len(steps))
	}
	for i, st := range steps {
		if evs[i].ID != fmt.Sprint(st.Seq) || evs[i].Name != st.Kind {
			t.Fatalf("stream event %d = %s/%s, step %d/%s", i, evs[i].ID, evs[i].Name, st.Seq, st.Kind)
		}
	}

	// Release after the dispute window (chain clock + merchant clock warp).
	if eo, _ := s.vs.EscrowOrder(ctx, key, 0); eo.Status != escrowFulfilled {
		t.Fatalf("escrow status %d before the warp, want fulfilled", eo.Status)
	}
	s.warp(t, (demoDisputeWindow+1)*time.Second)
	eventually(t, 30*time.Second, "release worker releases the escrow", func() bool {
		eo, err := s.vs.EscrowOrder(ctx, key, 0)
		return err == nil && eo.Status == escrowReleased
	})
	if got := s.tokenBalance(t, s.air.addr); new(big.Int).Sub(got, merchantBefore).Cmp(amount) != 0 {
		t.Fatalf("merchant balance %s -> %s, want +%s", merchantBefore, got, amount)
	}
	eventually(t, 30*time.Second, "API order released", func() bool {
		iv, ok := s.indexedOrder(t, o, key)
		return ok && iv.Status == "released" && s.agentOrder(t, o, key).Status == "released"
	})
	// Runbook cleanup: the owner closes the on-chain task to reclaim the unspent
	// budget; the agent task stays succeeded.
	s.ownerOp(t, o, "closeTask", map[string]any{"taskId": st.chainTask.Hex()})
	if ot, _ := s.vs.Task(ctx, o.vault, st.chainTask); !ot.Closed {
		t.Fatalf("on-chain task not closed: %+v", ot)
	}
	eventually(t, 30*time.Second, "API task closed", func() bool {
		var tv struct{ Status string }
		r := o.c.get("/v1/tasks/" + st.chainTask.Hex())
		s.remember(string(r.Body))
		r.decode(t, &tv)
		return tv.Status == "closed"
	})
	// The agent task view reports the on-chain task closed and keeps its status
	// (a terminal status is never rewritten; Watch ignores TaskClosed for it).
	eventually(t, 30*time.Second, "chainTaskOpen false after closeTask", func() bool {
		v := s.task(t, o, st.id)
		return v.ChainTaskOpen != nil && !*v.ChainTaskOpen
	})
	if v := s.task(t, o, st.id); v.Status != "succeeded" {
		t.Fatalf("agent task %s after closeTask, want succeeded", v.Status)
	}
	s.happy = &happyResult{owner: o, task: st, orderKey: key}
}

// ---------------------------------------------------------------- (b)

func scenarioApproval(t *testing.T, s *demoStack) {
	threshold := big.NewInt(1_000_000) // 1 tUSD8 < the 1.9999 fare
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, threshold)
	s.model.register(&scenarioModel{tag: "b", date: s.date, budgetUSD: "300.00", merchants: []string{airName}})
	vaultBefore := s.tokenBalance(t, o.vault)
	st := s.startTask(t, o, taskSpec{tag: "b", merchants: []common.Address{s.air.addr}})
	s.waitStatus(t, o, st.id, 60*time.Second, "waiting_approval")

	var ap struct {
		Items []struct {
			ID        uint64 `json:"id"`
			TaskID    string `json:"taskId"`
			Amount    string `json:"amount"`
			Status    string `json:"status"`
			CreatedAt uint64 `json:"createdAt"`
			ExpiresAt uint64 `json:"expiresAt"`
		}
	}
	eventually(t, 30*time.Second, "pending approval indexed", func() bool {
		r := o.c.get("/v1/approvals?status=pending")
		s.remember(string(r.Body))
		r.decode(t, &ap)
		return len(ap.Items) == 1
	})
	a := ap.Items[0]
	if !strings.EqualFold(a.TaskID, st.chainTask.Hex()) || a.Amount != cheapestFare.String() {
		t.Fatalf("approval = %+v", a)
	}
	oa, err := s.vs.Approval(s.ctx, o.vault, a.ID)
	if err != nil || oa.Status != agent.ApprovalPending || oa.Amount.Cmp(cheapestFare) != 0 {
		t.Fatalf("on-chain approval = %+v (%v)", oa, err)
	}
	// The contract's TTL, three ways: the literal (AgentVault.APPROVAL_TTL = 1 days),
	// the deployed vault's APPROVAL_TTL(), and the agent's copy; all must agree.
	const approvalTTL = 86400 // AgentVault.APPROVAL_TTL
	vb, err := s.c.Vault(o.vault)
	if err != nil {
		t.Fatal(err)
	}
	chainTTL, err := vb.APPROVALTTL(&bind.CallOpts{Context: s.ctx})
	if err != nil || chainTTL != approvalTTL || uint64(agent.ApprovalTTL/time.Second) != approvalTTL {
		t.Fatalf("APPROVAL_TTL: vault %d (%v), agent %s, contract source %d", chainTTL, err, agent.ApprovalTTL, approvalTTL)
	}
	if a.CreatedAt != oa.CreatedAt || a.ExpiresAt != oa.CreatedAt+approvalTTL {
		t.Fatalf("approval times created %d expires %d, on-chain createdAt %d (+24 h)", a.CreatedAt, a.ExpiresAt, oa.CreatedAt)
	}
	// Parked: nothing paid out yet, no escrow order.
	if n := s.ordersCreated(t, o.vault, nil); n != 0 {
		t.Fatalf("%d escrow orders while waiting for approval", n)
	}
	if got := s.tokenBalance(t, o.vault); got.Cmp(vaultBefore) != 0 {
		t.Fatalf("vault balance moved while waiting for approval: %s -> %s", vaultBefore, got)
	}
	s.ownerOp(t, o, "approve", map[string]any{"id": fmt.Sprint(a.ID)})
	s.waitStatus(t, o, st.id, 90*time.Second, "succeeded")
	s.assertBooked(t, o, st, s.air)
	// The payCart only requested the approval; the money moved in the
	// approve tx, which the agent does not know: no txHash (C4).
	var res taskResult
	if err := json.Unmarshal(s.task(t, o, st.id).Result, &res); err != nil || res.TxHash != "" {
		t.Fatalf("approval-path result txHash %q (%v), want omitted", res.TxHash, err)
	}
	if oa, _ := s.vs.Approval(s.ctx, o.vault, a.ID); oa.Status != agent.ApprovalApproved {
		t.Fatalf("approval status %d after approve", oa.Status)
	}
	steps := s.steps(t, o, st.id)
	ev := strings.Join(statusEvents(t, steps), ",")
	if !strings.Contains(ev, "waiting_approval") || !strings.Contains(ev, "approval_resolved") {
		t.Fatalf("status events %s", ev)
	}
	var seq []string
	for _, p := range payments(t, steps) {
		seq = append(seq, p.Status)
	}
	if got := strings.Join(seq, ","); got != "submitting,submitted,needs_approval,paid" {
		t.Fatalf("payment statuses %s", got)
	}
	if got := s.tokenBalance(t, o.vault); new(big.Int).Sub(vaultBefore, got).Cmp(cheapestFare) != 0 {
		t.Fatalf("vault balance %s -> %s", vaultBefore, got)
	}
}

// ---------------------------------------------------------------- (c)

func scenarioBlocked(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil) // ShadyFly is NOT allowlisted
	s.model.register(&scenarioModel{tag: "c", date: s.date, budgetUSD: "300.00", merchants: []string{shadyName, airName}})
	shadyBefore := s.tokenBalance(t, s.shady.addr)
	vaultBefore := s.tokenBalance(t, o.vault)
	sp := taskSpec{tag: "c", merchants: []common.Address{s.air.addr, s.shady.addr}}
	d := s.draftTask(t, o, "c")
	// Without the demo toggle the server refuses a non-allowlisted merchant.
	if r := o.c.post("/v1/agent/tasks/"+d.ID+"/confirm", s.confirmBody(d, sp), nil); r.Status != 400 || !strings.Contains(string(r.Body), "agent-merchant-not-allowed") {
		t.Fatalf("confirm without allowBlockedDemo: %s, want 400 agent-merchant-not-allowed", r)
	}
	sp.allowBlocked = true
	st := s.confirmTask(t, o, d, sp)
	s.signCreate(t, o, st)
	s.waitStatus(t, o, st.id, 90*time.Second, "succeeded")

	steps := s.steps(t, o, st.id)
	var blocked *paymentStep
	for _, p := range payments(t, steps) {
		if p.Status == "rejected" {
			blocked = &p
		}
	}
	if blocked == nil || !blocked.Blocked || blocked.ErrorName != "NotAllowedPayee" || blocked.Merchant != shadyName ||
		blocked.MerchantAddress != s.shady.addr.Hex() {
		t.Fatalf("no NotAllowedPayee step for ShadyFly (%s):\n%s", s.shady.addr.Hex(), s.dumpSteps(t, o, st.id))
	}
	// Demo mode: no request the model received labels a merchant with its
	// allowlist status (the vault does the blocking, the model cannot know).
	reqs := s.model.policy("c").runnerRequests()
	if len(reqs) == 0 {
		t.Fatal("no runner requests recorded")
	}
	for i, req := range reqs {
		texts := []string{req.System}
		for _, m := range req.Messages {
			texts = append(texts, blockText(m))
		}
		for _, td := range req.Tools {
			texts = append(texts, td.Description, string(td.InputSchema))
		}
		for _, txt := range texts {
			for _, line := range strings.Split(txt, "\n") {
				low := strings.ToLower(line)
				if strings.Contains(low, "on the vault's payee allowlist") && (strings.Contains(line, shadyName) || strings.Contains(line, airName)) ||
					(strings.Contains(low, "allowlist") && (strings.Contains(line, `"`+shadyName+`"`) || strings.Contains(line, `"`+airName+`"`))) {
					t.Fatalf("demo-mode request %d names a merchant with its allowlist status: %q", i, line)
				}
			}
		}
		if !strings.Contains(req.System, "You cannot see that list") {
			t.Fatalf("request %d is not in demo mode:\n%s", i, req.System)
		}
	}
	s.assertBooked(t, o, st, s.air)
	if n := s.ordersCreated(t, o.vault, &s.shady.addr); n != 0 {
		t.Fatalf("%d escrow orders to ShadyFly", n)
	}
	if got := s.tokenBalance(t, s.shady.addr); got.Cmp(shadyBefore) != 0 {
		t.Fatalf("ShadyFly balance moved: %s -> %s", shadyBefore, got)
	}
	if got := s.tokenBalance(t, o.vault); new(big.Int).Sub(vaultBefore, got).Cmp(cheapestFare) != 0 {
		t.Fatalf("vault paid %s, want only the Aevum Air fare %s", new(big.Int).Sub(vaultBefore, got), cheapestFare)
	}
}

// ---------------------------------------------------------------- (d)

func scenarioDuffelFailure(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	s.model.register(&scenarioModel{tag: "d", date: s.date, budgetUSD: "300.00", merchants: []string{airName}})
	vaultBefore := s.tokenBalance(t, o.vault)
	merchantBefore := s.tokenBalance(t, s.air.addr)
	// The next Duffel create is refused with a non-retryable error (as in the
	// merchant's own booking-failure test).
	s.air.fake.FailNextCreate(&duffel.APIError{Status: 422, Type: "invalid_state_error", Code: "invalid_phone_number"})
	t.Cleanup(func() { s.air.fake.FailNextCreate(nil) })
	st := s.startTask(t, o, taskSpec{tag: "d", merchants: []common.Address{s.air.addr}})
	v := s.waitStatus(t, o, st.id, 90*time.Second, "failed")
	if !strings.HasPrefix(v.Failure, "The agent gave up") || len(v.Result) > 0 && string(v.Result) != "null" {
		t.Fatalf("failure %q result %s, want the runner's gave-up text and no result", v.Failure, v.Result)
	}
	steps := s.steps(t, o, st.id)
	// What the agent was told comes from the product (our order_status mapping
	// of the merchant's code), not from the scripted model.
	var last orderRes
	for _, r := range toolResults(t, steps, agent.ToolOrderStatus) {
		if r.OK {
			_ = json.Unmarshal(r.Data, &last)
		}
	}
	if (last.Status != "cancelled" && last.Status != "refunded") || last.Failure != "booking_failed" || !strings.Contains(last.FailureText, "refunds the vault") {
		t.Fatalf("last order_status result %+v, want cancelled/refunded with booking_failed:\n%s", last, s.dumpSteps(t, o, st.id))
	}
	var key common.Hash
	for _, p := range payments(t, steps) {
		if p.Status == "paid" {
			key = common.HexToHash(p.OrderKey)
		}
	}
	if key == (common.Hash{}) {
		t.Fatalf("no paid step:\n%s", s.dumpSteps(t, o, st.id))
	}
	eo, err := s.vs.EscrowOrder(s.ctx, key, 0)
	if err != nil || eo.Status != escrowRefunded {
		t.Fatalf("escrow %+v (%v), want refunded", eo, err)
	}
	if got := s.tokenBalance(t, o.vault); got.Cmp(vaultBefore) != 0 {
		t.Fatalf("vault balance %s, want restored %s", got, vaultBefore)
	}
	if got := s.tokenBalance(t, s.air.addr); got.Cmp(merchantBefore) != 0 {
		t.Fatalf("merchant balance moved %s -> %s", merchantBefore, got)
	}
	// Per api.md, the task's committed amount does not fall on an escrow refund.
	if ot, _ := s.vs.Task(s.ctx, o.vault, st.chainTask); ot.Spent.Cmp(cheapestFare) != 0 {
		t.Fatalf("on-chain task spent %s", ot.Spent)
	}
	ao := s.agentOrder(t, o, key)
	if ao.Status != "cancelled" || ao.Failure != "booking_failed" {
		t.Fatalf("GET /v1/agent/orders = %+v, want cancelled/booking_failed", ao)
	}
	eventually(t, 30*time.Second, "API order refunded", func() bool {
		iv, ok := s.indexedOrder(t, o, key)
		return ok && iv.Status == "refunded"
	})
}

// ---------------------------------------------------------------- (e)

func scenarioBudget(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	s.model.register(&scenarioModel{tag: "e", date: s.date, budgetUSD: "300.00", merchants: []string{airName}})
	vaultBefore := s.tokenBalance(t, o.vault)
	// Budget $150 = 1.5 tUSD8 < the cheapest fare.
	st := s.startTask(t, o, taskSpec{tag: "e", budgetUSD: "150.00", maxPerUSD: "150.00", merchants: []common.Address{s.air.addr}})
	v := s.waitStatus(t, o, st.id, 60*time.Second, "failed")
	if !strings.Contains(v.Failure, "gave up") {
		t.Fatalf("failure %q", v.Failure)
	}
	steps := s.steps(t, o, st.id)
	qs := toolResults(t, steps, agent.ToolGetQuote)
	if len(qs) != 1 || qs[0].OK || (qs[0].Code != "over_max_per_purchase" && qs[0].Code != "over_budget") {
		t.Fatalf("get_quote results %+v, want the agent's own over-budget refusal", qs)
	}
	if ps := payments(t, steps); len(ps) != 0 {
		t.Fatalf("payment steps %+v, want none", ps)
	}
	if n := s.payCartRelays(t, o.vault); n != 0 {
		t.Fatalf("%d payCart relays for the vault, want 0", n)
	}
	if got := s.tokenBalance(t, o.vault); got.Cmp(vaultBefore) != 0 {
		t.Fatalf("vault balance moved %s -> %s", vaultBefore, got)
	}
	if ot, _ := s.vs.Task(s.ctx, o.vault, st.chainTask); ot.Spent.Sign() != 0 || ot.Budget.Int64() != 1_500_000 {
		t.Fatalf("on-chain task %+v", ot)
	}
}

// ---------------------------------------------------------------- (g)

func scenarioRestart(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	t.Cleanup(func() { s.setAutomine(t, true) })
	s.model.register(&scenarioModel{
		tag: "g", date: s.date, budgetUSD: "300.00", merchants: []string{airName},
		// The payCart will be accepted by the relayer but not mined.
		beforePay: func(string) { s.setAutomine(t, false) },
	})
	st := s.startTask(t, o, taskSpec{tag: "g", merchants: []common.Address{s.air.addr}})
	eventually(t, 60*time.Second, "payment submitted", func() bool {
		for _, p := range payments(t, s.steps(t, o, st.id)) {
			if p.Status == "submitted" && p.RelayTxID != "" {
				return true
			}
		}
		return false
	})
	// Kill the agent "process" with the payment in flight (relayed, not mined),
	// then start a fresh one on the same DB.
	s.stopAgent()
	if n := s.cartPaidCount(t, o.vault, st.chainTask); n != 0 {
		t.Fatalf("payment already mined before the restart (%d CartPaid): the scenario did not test a restart mid-payment", n)
	}
	var dbStatus string
	if err := s.st.Pool().QueryRow(s.ctx, `SELECT status FROM agent_tasks WHERE id = $1`, st.uid).Scan(&dbStatus); err != nil || dbStatus != "running" {
		t.Fatalf("status after shutdown %q (%v), want running (left for Resume)", dbStatus, err)
	}
	s.startAgent(t, defaultAgentOpts())
	s.setAutomine(t, true)
	s.waitStatus(t, o, st.id, 90*time.Second, "succeeded")
	s.assertBooked(t, o, st, s.air)
	if n := s.payCartRelays(t, o.vault); n != 1 {
		t.Fatalf("%d payCart relay rows, want exactly 1", n)
	}
	steps := s.steps(t, o, st.id)
	if ev := strings.Join(statusEvents(t, steps), ","); !strings.Contains(ev, "resumed") {
		t.Fatalf("status events %s, want a resumed marker", ev)
	}
	var seq []string
	for _, p := range payments(t, steps) {
		if p.Attempt != 1 {
			t.Fatalf("payment step with attempt %d, want every step on attempt 1 (re-attached, never re-signed): %+v", p.Attempt, p)
		}
		seq = append(seq, p.Status)
	}
	if got := strings.Join(seq, ","); got != "submitting,submitted,paid" {
		t.Fatalf("payment statuses %s, want submitting,submitted,paid", got)
	}
}

// ---------------------------------------------------------------- (h)

func scenarioInFlight(t *testing.T, s *demoStack) {
	// pay returns "pending" only after Timing.WaitTimeout (serve: 120 s): a
	// dedicated agent with a short wait, restored afterwards.
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	opts := defaultAgentOpts()
	opts.timing.WaitTimeout = 3 * time.Second
	s.restartAgent(t, opts)
	t.Cleanup(func() {
		s.setAutomine(t, true)
		s.restartAgent(t, defaultAgentOpts())
	})
	var q1, q2 string
	p := &scenarioModel{tag: "h", date: s.date, budgetUSD: "300.00", merchants: []string{airName}}
	p.custom = func(c conv) (agent.ModelResponse, bool) {
		if len(c.turns) == 0 {
			return agent.ModelResponse{}, false
		}
		last := c.turns[len(c.turns)-1]
		switch {
		case last.name == agent.ToolSearchFlights:
			var r offersResult
			if !last.data(&r) || len(r.Offers) < 2 {
				return finish("gave_up", "need two offers"), true
			}
			return call(agent.ToolGetQuote, map[string]string{"merchant": r.Merchant, "offerId": r.Offers[0].OfferID}), true
		case last.name == agent.ToolGetQuote && q1 == "":
			var q quoteRes
			if !last.data(&q) {
				return agent.ModelResponse{}, false
			}
			q1 = q.QuoteID
			var r offersResult
			for _, tn := range c.turns {
				if tn.name == agent.ToolSearchFlights {
					tn.data(&r)
				}
			}
			return call(agent.ToolGetQuote, map[string]string{"merchant": r.Merchant, "offerId": r.Offers[1].OfferID}), true
		case last.name == agent.ToolGetQuote:
			var q quoteRes
			if !last.data(&q) {
				return agent.ModelResponse{}, false
			}
			q2 = q.QuoteID
			s.setAutomine(t, false) // the first payment stays unmined
			return call(agent.ToolPay, map[string]string{"quoteId": q1}), true
		case last.name == agent.ToolPay && last.input["quoteId"] == q1:
			var r payRes
			if last.data(&r) && r.Status == "pending" {
				return call(agent.ToolPay, map[string]string{"quoteId": q2}), true // the test's point
			}
			return agent.ModelResponse{}, false // paid: default policy
		case last.name == agent.ToolPay && last.input["quoteId"] == q2:
			s.setAutomine(t, true)
			return call(agent.ToolPay, map[string]string{"quoteId": q1}), true
		}
		return agent.ModelResponse{}, false
	}
	s.model.register(p)
	st := s.startTask(t, o, taskSpec{tag: "h", merchants: []common.Address{s.air.addr}})
	s.waitStatus(t, o, st.id, 90*time.Second, "succeeded")
	steps := s.steps(t, o, st.id)
	var pays []string
	inFlight := false
	for _, r := range toolResults(t, steps, agent.ToolPay) {
		var d payRes
		_ = json.Unmarshal(r.Data, &d)
		pays = append(pays, fmt.Sprintf("%v/%s/%s", r.OK, r.Code, d.Status))
		if !r.OK && r.Code == "payment_in_flight" {
			inFlight = true
		}
	}
	if !inFlight {
		t.Fatalf("no payment_in_flight tool result; pay results %v:\n%s", pays, s.dumpSteps(t, o, st.id))
	}
	if got := strings.Join(pays, " "); got != "true//pending false/payment_in_flight/ true//paid" {
		t.Fatalf("pay results %s", got)
	}
	s.assertBooked(t, o, st, s.air)
	if n := s.payCartRelays(t, o.vault); n != 1 {
		t.Fatalf("%d payCart relay rows, want 1", n)
	}
	for _, p := range payments(t, steps) {
		if p.QuoteID == q2 {
			t.Fatalf("a payment step exists for the second quote: %+v", p)
		}
	}
}

// ---------------------------------------------------------------- (i)

// withoutRequestID drops the per-request "requestId" from a problem body.
func withoutRequestID(b []byte) string {
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return string(b)
	}
	delete(m, "requestId")
	out, _ := json.Marshal(m)
	return string(out)
}

func problemType(r resp) string {
	var p struct{ Type string }
	_ = json.Unmarshal(r.Body, &p)
	return strings.TrimPrefix(p.Type, "urn:errand:problem:")
}

func scenarioCaps(t *testing.T, s *demoStack) {
	t.Cleanup(func() { s.restartAgent(t, defaultAgentOpts()) })
	count := func(q string, args ...any) int {
		var n int
		if err := s.st.Pool().QueryRow(s.ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	s.model.register(&scenarioModel{
		tag: "i", date: s.date, budgetUSD: "300.00", merchants: []string{airName},
		custom: func(conv) (agent.ModelResponse, bool) { return finish("gave_up", "caps scenario"), true },
	})
	// Every capped request must be refused BEFORE the (paid) model call.
	expect429For := func(c *apiClient, what, typ string) {
		t.Helper()
		before := s.model.total()
		r := c.post("/v1/agent/tasks", map[string]string{"prompt": s.promptFor("i")}, nil)
		if r.Status != http.StatusTooManyRequests || problemType(r) != typ || r.Header.Get("Retry-After") == "" {
			t.Fatalf("%s: %s (Retry-After %q), want 429 %s", what, r, r.Header.Get("Retry-After"), typ)
		}
		if after := s.model.total(); after != before {
			t.Fatalf("%s: the model was called %d time(s) for a capped request", what, after-before)
		}
	}
	expect429 := func(what, typ string) { t.Helper(); expect429For(o.c, what, typ) }

	// Draft caps, relative to the rows this owner and the database already have.
	opts := defaultAgentOpts()
	opts.limits.RunsPerHour = 1
	opts.drafts = agent.DraftLimits{PerOwnerDay: 2, GlobalDay: 500}
	s.restartAgent(t, opts)
	d1 := s.draftTask(t, o, "i")
	d2 := s.draftTask(t, o, "i")
	expect429("third draft with PerOwnerDay=2", "agent-drafts-daily")
	all := count(`SELECT count(*) FROM agent_tasks WHERE created_at > now() - interval '24 hours'`)
	opts.drafts = agent.DraftLimits{PerOwnerDay: 100, GlobalDay: all}
	s.restartAgent(t, opts)
	expect429("draft with GlobalDay = rows in the DB", "agent-drafts-global")

	// Run caps: RunsPerHour=1. The first signed task runs; afterwards a draft is
	// refused and a second signed task is failed unstarted by Watch.
	opts.drafts = agent.DraftLimits{PerOwnerDay: 100, GlobalDay: 100_000}
	s.restartAgent(t, opts)
	sp := taskSpec{tag: "i", merchants: []common.Address{s.air.addr}}
	t1 := s.confirmTask(t, o, d1, sp)
	t2 := s.confirmTask(t, o, d2, sp)
	s.signCreate(t, o, t1)
	s.waitStatus(t, o, t1.id, 60*time.Second, "failed") // the scripted model gives up at once
	expect429("draft after one run with RunsPerHour=1", "agent-runs-hourly")
	s.signCreate(t, o, t2)
	v := s.waitStatus(t, o, t2.id, 60*time.Second, "failed")
	if !strings.HasPrefix(v.Failure, "not started:") || !strings.Contains(v.Failure, "1 agent run ") {
		t.Fatalf("second signed task failure %q, want not started naming the configured limit of 1 run", v.Failure)
	}
	if n := len(s.steps(t, o, t2.id)); n != 0 {
		t.Fatalf("unstarted task has %d steps", n)
	}

	// Global run cap: RunsPerDay = runs already in the database.
	runs := count(`SELECT count(*) FROM agent_tasks WHERE run_started_at > now() - interval '24 hours'`)
	opts.limits = agent.Limits{RunsPerDay: runs}
	s.restartAgent(t, opts)
	o2 := s.newOwner(t, 0, nil, nil)
	expect429For(o2.c, "draft with RunsPerDay reached", "agent-runs-daily")
}

// ---------------------------------------------------------------- (j)

func scenarioCrossOwner(t *testing.T, s *demoStack) {
	if s.happy == nil {
		t.Log("(j) scenario (a) did not run in this process: running it first for owner A's task")
		t.Run("setup_a", func(t *testing.T) { scenarioHappy(t, s) })
		if s.happy == nil {
			t.Fatal("could not create owner A's booked task")
		}
	}
	a := s.happy
	a.owner.c.t = t                 // the client was created in (a)'s subtest
	b := s.newOwner(t, 0, nil, nil) // B has a deployed, indexed vault
	if r := b.c.get("/v1/vault"); r.Status != 200 {
		t.Fatalf("B's own vault: %s", r)
	}
	if r := b.c.get("/v1/agent/tasks"); r.Status != 200 || strings.Contains(string(r.Body), a.task.id) {
		t.Fatalf("B's task list: %s", r)
	}
	// Existence oracle: for B, A's ids must answer exactly like ids that do not
	// exist at all (same status, problem type and body, request id aside).
	unknownTask, unknownKey := uuid.NewString(), randHash(t).Hex()
	confirmBody := s.confirmBody(a.task.draft, taskSpec{merchants: []common.Address{s.air.addr}})
	type probe struct {
		method, ofA, ofUnknown string
		body                   any
	}
	for _, pr := range []probe{
		{"GET", "/v1/agent/tasks/" + a.task.id, "/v1/agent/tasks/" + unknownTask, nil},
		{"GET", "/v1/agent/tasks/" + a.task.id + "/steps", "/v1/agent/tasks/" + unknownTask + "/steps", nil},
		{"GET", "/v1/agent/tasks/" + a.task.id + "/stream", "/v1/agent/tasks/" + unknownTask + "/stream", nil},
		{"GET", "/v1/agent/orders/" + a.orderKey.Hex(), "/v1/agent/orders/" + unknownKey, nil},
		{"GET", "/v1/tasks/" + a.task.chainTask.Hex(), "/v1/tasks/" + randHash(t).Hex(), nil},
		{"POST", "/v1/agent/tasks/" + a.task.id + "/cancel", "/v1/agent/tasks/" + unknownTask + "/cancel", "{}"},
		{"POST", "/v1/agent/tasks/" + a.task.id + "/confirm", "/v1/agent/tasks/" + unknownTask + "/confirm", confirmBody},
	} {
		ra := b.c.do(pr.method, pr.ofA, pr.body, nil)
		ru := b.c.do(pr.method, pr.ofUnknown, pr.body, nil)
		s.remember(string(ra.Body), string(ru.Body))
		if ra.Status != 404 || problemType(ra) == "vault-not-found" {
			t.Errorf("B %s %s: %s, want 404 not-found", pr.method, pr.ofA, ra)
		}
		if ra.Status != ru.Status || problemType(ra) != problemType(ru) || withoutRequestID(ra.Body) != withoutRequestID(ru.Body) {
			t.Errorf("B %s on A's id differs from an unknown id:\n  A's:     %s\n  unknown: %s", pr.method, ra, ru)
		}
		if strings.Contains(string(ra.Body), a.orderKey.Hex()) || strings.Contains(string(ra.Body), a.task.chainTask.Hex()) {
			t.Errorf("B %s %s leaks A's data: %s", pr.method, pr.ofA, ra)
		}
	}
	if r := b.c.get("/v1/orders"); r.Status != 200 || strings.Contains(strings.ToLower(string(r.Body)), strings.ToLower(a.orderKey.Hex())) {
		t.Errorf("B GET /v1/orders: %s", r)
	}
	// A still sees all of it (bodies go through the key scan).
	for _, path := range []string{"/v1/agent/tasks/" + a.task.id, "/v1/agent/tasks", "/v1/orders", "/v1/agent/orders/" + a.orderKey.Hex()} {
		r := a.owner.c.get(path)
		s.remember(string(r.Body))
		if r.Status != 200 {
			t.Errorf("A GET %s: %s", path, r)
		}
	}
}

// ---------------------------------------------------------------- (k)

// scenarioDraftBudget: a model that writes the budget as "300" (the draft
// tool schema allows it) should still give the owner the canonical "300.00"
// that docs/api.md shows and confirm stores.
func scenarioDraftBudget(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 0, nil, nil)
	s.model.register(&scenarioModel{tag: "k", date: s.date, budgetUSD: "300", merchants: []string{airName}})
	r := o.c.post("/v1/agent/tasks", map[string]string{"prompt": s.promptFor("k")}, nil)
	if r.Status != 200 {
		t.Fatalf("POST /v1/agent/tasks: %s", r)
	}
	var d draftView
	r.decode(t, &d)
	if d.Draft.BudgetUSD != "300.00" {
		t.Fatalf("draft.budgetUsd = %q, want the canonical \"300.00\" (docs/api.md; fixed in c91cf02)", d.Draft.BudgetUSD)
	}
}

// ---------------------------------------------------------------- (e2, e3)

func scenarioDailyLimit(t *testing.T, s *demoStack) {
	// threshold <= dailyLimit is a contract rule (ThresholdAboveLimit).
	scenarioVaultRefuses(t, s, "e2", "setRules", map[string]any{"dailyLimit": "1000000", "autoApproveThreshold": "1000000", "paused": false}, "DailyLimitExceeded")
}

func scenarioPaused(t *testing.T, s *demoStack) {
	scenarioVaultRefuses(t, s, "e3", "setPaused", map[string]any{"paused": true}, "VaultPaused")
}

// scenarioVaultRefuses: the task is signed with ample budget, the agent gets
// a valid quote, and only then the owner tightens the vault (op/params via
// the owner-op API). The agent's own checks pass, so the payment reaches the
// vault, which refuses it with wantErr: a blocked payment step, nothing moved.
func scenarioVaultRefuses(t *testing.T, s *demoStack, tag, op string, params map[string]any, wantErr string) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	quoted, gate := make(chan struct{}, 1), make(chan struct{})
	var openGate sync.Once
	release := func() { openGate.Do(func() { close(gate) }) }
	t.Cleanup(release) // a failed owner op must not leave the model blocked for 90 s
	s.model.register(&scenarioModel{
		tag: tag, date: s.date, budgetUSD: "300.00", merchants: []string{airName},
		beforePay: func(string) {
			select {
			case quoted <- struct{}{}:
			default:
			}
			select { // the model "thinks" until the owner changed the rules
			case <-gate:
			case <-time.After(90 * time.Second):
			}
		},
	})
	vaultBefore := s.tokenBalance(t, o.vault)
	merchantBefore := s.tokenBalance(t, s.air.addr)
	st := s.startTask(t, o, taskSpec{tag: tag, merchants: []common.Address{s.air.addr}})
	select {
	case <-quoted:
	case <-time.After(60 * time.Second):
		release()
		t.Fatalf("the agent never got to pay:\n%s", s.dumpSteps(t, o, st.id))
	}
	s.ownerOp(t, o, op, params)
	release()
	v := s.waitStatus(t, o, st.id, 60*time.Second, "failed")
	if !strings.HasPrefix(v.Failure, "The agent gave up") {
		t.Fatalf("failure %q", v.Failure)
	}
	steps := s.steps(t, o, st.id)
	ps := payments(t, steps)
	var seq []string
	for _, p := range ps {
		seq = append(seq, p.Status)
	}
	if len(ps) == 0 {
		t.Fatalf("no payment steps:\n%s", s.dumpSteps(t, o, st.id))
	}
	last := ps[len(ps)-1]
	if last.Status != "rejected" || !last.Blocked || last.ErrorName != wantErr || last.MerchantAddress != s.air.addr.Hex() ||
		last.AmountBaseUnits != cheapestFare.String() {
		t.Fatalf("last payment step %+v (statuses %v), want rejected/blocked/%s", last, seq, wantErr)
	}
	for _, p := range ps {
		if p.Status == "paid" || p.Status == "needs_approval" {
			t.Fatalf("payment statuses %v", seq)
		}
	}
	pr := toolResults(t, steps, agent.ToolPay)
	var pd payRes
	if len(pr) != 1 || !pr[0].OK || json.Unmarshal(pr[0].Data, &pd) != nil || pd.Status != "rejected" || pd.ErrorName != wantErr {
		t.Fatalf("pay tool results %+v, want one rejected %s", pr, wantErr)
	}
	if n := s.ordersCreated(t, o.vault, nil); n != 0 {
		t.Fatalf("%d escrow orders", n)
	}
	if n := s.cartPaidCount(t, o.vault, st.chainTask); n != 0 {
		t.Fatalf("%d CartPaid", n)
	}
	if got := s.tokenBalance(t, o.vault); got.Cmp(vaultBefore) != 0 {
		t.Fatalf("vault balance moved %s -> %s", vaultBefore, got)
	}
	if got := s.tokenBalance(t, s.air.addr); got.Cmp(merchantBefore) != 0 {
		t.Fatalf("merchant balance moved %s -> %s", merchantBefore, got)
	}
	if ot, _ := s.vs.Task(s.ctx, o.vault, st.chainTask); ot.Spent.Sign() != 0 {
		t.Fatalf("on-chain task spent %s, want 0", ot.Spent)
	}
	var relayed, failedAs int
	if err := s.st.Pool().QueryRow(s.ctx, `SELECT count(*), count(*) FILTER (WHERE status = 'failed' AND error_name = $2)
		FROM relay_txs WHERE kind = 'sessionOp:payCart' AND vault = $1`, o.vault.Bytes(), wantErr).Scan(&relayed, &failedAs); err != nil {
		t.Fatal(err)
	}
	if relayed != 1 || failedAs != 1 {
		t.Fatalf("payCart relay rows %d (failed %s: %d), want exactly one, refused at simulation", relayed, wantErr, failedAs)
	}
}

// ---------------------------------------------------------------- (l)

// scenarioMerchantBusy: a merchant whose per-IP bucket the test drains
// (AIR_RATE_PER_MIN=60, burst 10) answers the agent's search with 429; the
// agent waits for Retry-After (about 1 s) and retries once, then either has
// the result (within AirBusyMaxWait + 15 s of the first 429) or reports
// merchant_busy in our own words. A merchant limited to 3/min with the errand
// server's address in AIR_TRUSTED_CLIENTS never limits it.
func scenarioMerchantBusy(t *testing.T, s *demoStack) {
	mctx, cancelM := context.WithCancel(s.ctx)
	var wg sync.WaitGroup
	goRun := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(mctx); err != nil && mctx.Err() == nil {
				s.t.Errorf("%s: %v", name, err)
			}
		}()
	}
	t.Cleanup(func() { cancelM(); wg.Wait() }) // runs after the agent restart below
	// Burst 10 so drafting and run start fit; the test drains it on purpose.
	// 60/min: a drained bucket refills one token per second, so Retry-After is
	// about 1 s and the scenario stays short. Burst 10, not 3: every directory
	// read (draft, confirm, run start, for all four merchants) also spends a
	// token, and with burst 3 the merchant was dropped from the directory
	// ("not offered by any configured merchant") before the run began.
	busy := s.startMerchant(mctx, t, "BusyAir", map[string]string{"AIR_RATE_PER_MIN": "60", "AIR_RATE_BURST": "10"}, goRun)
	trusted := s.startMerchant(mctx, t, "TrustedAir", map[string]string{"AIR_RATE_PER_MIN": "3", "AIR_RATE_BURST": "3", "AIR_TRUSTED_CLIENTS": "127.0.0.1/32"}, goRun)
	opts := defaultAgentOpts()
	opts.airURLs = []string{s.air.url, s.shady.url, busy.url, trusted.url}
	s.restartAgent(t, opts)
	t.Cleanup(func() { s.restartAgent(t, defaultAgentOpts()) })
	// info may run on the agent's goroutine (beforeSearch): no t.Fatal there.
	info := func(m *merchantProc) int {
		r, err := http.Get(m.url + "/air/info")
		if err != nil {
			t.Errorf("GET %s/air/info: %v", m.name, err)
			return 0
		}
		_ = r.Body.Close()
		return r.StatusCode
	}

	// Trusted: well past 3 requests, never limited; then a whole booking.
	for i := 0; i < 10; i++ {
		if c := info(trusted); c != 200 {
			t.Fatalf("trusted merchant answered %d to request %d", c, i+1)
		}
	}
	ot := s.newOwner(t, 10_000_000, []common.Address{trusted.addr}, nil)
	s.model.register(&scenarioModel{tag: "l_trusted", date: s.date, budgetUSD: "300.00", merchants: []string{"TrustedAir"}})
	stT := s.startTask(t, ot, taskSpec{tag: "l_trusted", merchants: []common.Address{trusted.addr}})
	s.waitStatus(t, ot, stT.id, 90*time.Second, "succeeded")
	s.assertBooked(t, ot, stT, trusted)
	trusted.tmMu.Lock()
	n429 := len(trusted.tooMany)
	trusted.tmMu.Unlock()
	if n429 != 0 {
		t.Fatalf("trusted merchant answered 429: %v", trusted.tooMany)
	}

	// Untrusted: the bucket is drained right before the agent's search.
	ob := s.newOwner(t, 10_000_000, []common.Address{busy.addr}, nil)
	var drained atomic.Bool
	p := &scenarioModel{
		tag: "l_busy", date: s.date, budgetUSD: "300.00", merchants: []string{"BusyAir"},
		beforeSearch: func(string) {
			if drained.Swap(true) {
				return
			}
			for i := 0; i < 50; i++ {
				if info(busy) == http.StatusTooManyRequests {
					break
				}
			}
		},
	}
	p.custom = func(c conv) (agent.ModelResponse, bool) {
		if len(c.turns) > 0 && c.turns[len(c.turns)-1].name == agent.ToolSearchFlights {
			return finish("gave_up", "rate-limit check done"), true
		}
		return agent.ModelResponse{}, false
	}
	s.model.register(p)
	t0 := time.Now()
	stB := s.startTask(t, ob, taskSpec{tag: "l_busy", merchants: []common.Address{busy.addr}})
	s.waitStatus(t, ob, stB.id, 120*time.Second, "failed")
	if !drained.Load() || busy.count429("/air/info") == 0 {
		t.Fatal("the test did not drain the merchant's bucket")
	}
	if n := busy.count429("/air/search"); n < 1 {
		t.Fatalf("the agent's search was never answered 429 (got %d)", n)
	}
	sr := toolResults(t, s.steps(t, ob, stB.id), agent.ToolSearchFlights)
	if len(sr) != 1 {
		t.Fatalf("search results %+v", sr)
	}
	var summary string
	for _, st := range s.steps(t, ob, stB.id) {
		var pl struct{ Name, Code, Summary string }
		if st.Kind == "tool_result" && json.Unmarshal(st.Payload, &pl) == nil && pl.Name == agent.ToolSearchFlights {
			summary = pl.Summary
		}
	}
	first429, recovered := busy.firstOn("/air/search")
	if first429.IsZero() {
		t.Fatal("no 429 time recorded for /air/search")
	}
	if sr[0].OK {
		if recovered.IsZero() {
			t.Fatal("search succeeded but no 200 on /air/search was recorded after the 429")
		}
		if d := recovered.Sub(first429); d >= agent.AirBusyMaxWait+15*time.Second {
			t.Fatalf("recovery took %s after the first 429, want < AirBusyMaxWait (%s) + 15 s", d, agent.AirBusyMaxWait)
		} else {
			t.Logf("(l) first 429 -> successful retry in %s", d.Round(time.Millisecond))
		}
	}
	switch {
	case sr[0].OK:
		t.Logf("(l) recovered: search answered after the merchant's Retry-After (429s on search: %d, run %s)", busy.count429("/air/search"), time.Since(t0).Round(time.Second))
	case sr[0].Code == "merchant_busy":
		if !strings.Contains(summary, "the merchant is busy right now (too many requests)") {
			t.Fatalf("merchant_busy summary %q is not our sentence", summary)
		}
		t.Logf("(l) still busy after one retry: merchant_busy in our words")
	default:
		t.Fatalf("search result %+v (%q), want ok or merchant_busy", sr[0], summary)
	}
}

// ---------------------------------------------------------------- (m)

// scenarioChainTaskOpen: the owner cancels an awaiting_signature task, then
// submits the signed createTask anyway. The task stays cancelled, gets one
// status step telling the owner to close the on-chain task, the API reports
// chainTaskOpen until closeTask.
func scenarioChainTaskOpen(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	p := &scenarioModel{tag: "m", date: s.date, budgetUSD: "300.00", merchants: []string{airName}}
	s.model.register(p)
	st := s.confirmTask(t, o, s.draftTask(t, o, "m"), taskSpec{tag: "m", merchants: []common.Address{s.air.addr}})
	r := o.c.post("/v1/agent/tasks/"+st.id+"/cancel", "{}", nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), `"cancelled"`) {
		t.Fatalf("cancel: %s", r)
	}
	s.signCreate(t, o, st) // the owner's wallet still had the signature
	openSteps := func() []stepView {
		var out []stepView
		for _, sv := range s.steps(t, o, st.id) {
			var pl struct {
				Event         string
				ChainTaskOpen bool
			}
			if sv.Kind == "status" && json.Unmarshal(sv.Payload, &pl) == nil && pl.Event == "chain_task_open" {
				if !pl.ChainTaskOpen {
					t.Fatalf("chain_task_open step without chainTaskOpen: %s", sv.Payload)
				}
				out = append(out, sv)
			}
		}
		return out
	}
	eventually(t, 30*time.Second, "chain_task_open step", func() bool { return len(openSteps()) > 0 })
	eventually(t, 30*time.Second, "chainTaskOpen true", func() bool {
		v := s.task(t, o, st.id)
		return v.ChainTaskOpen != nil && *v.ChainTaskOpen
	})
	if v := s.task(t, o, st.id); v.ChainTaskNote == nil || !*v.ChainTaskNote {
		t.Fatalf("chainTaskNote %v, want true with the chain_task_open step", v.ChainTaskNote)
	}
	// Two Watch resyncs (ResyncEvery 3 s) must not add a second step.
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) {
		if n := len(openSteps()); n != 1 {
			t.Fatalf("%d chain_task_open steps, want exactly 1:\n%s", n, s.dumpSteps(t, o, st.id))
		}
		time.Sleep(500 * time.Millisecond)
	}
	steps := s.steps(t, o, st.id)
	if len(steps) != 1 {
		t.Fatalf("steps %d, want only the chain_task_open note:\n%s", len(steps), s.dumpSteps(t, o, st.id))
	}
	var pl struct{ Message string }
	_ = json.Unmarshal(steps[0].Payload, &pl)
	const wantMsg = "This task was created on chain after it was cancelled here. Close the task to reclaim its budget."
	if pl.Message != wantMsg {
		t.Fatalf("chain_task_open message %q, want %q", pl.Message, wantMsg)
	}
	if v := s.task(t, o, st.id); v.Status != "cancelled" {
		t.Fatalf("status %s, want cancelled", v.Status)
	}
	if n := len(p.runnerRequests()); n != 0 {
		t.Fatalf("the model ran %d turns for a cancelled task", n)
	}
	if n := s.payCartRelays(t, o.vault); n != 0 {
		t.Fatalf("%d payCart relays", n)
	}
	s.ownerOp(t, o, "closeTask", map[string]any{"taskId": st.chainTask.Hex()})
	eventually(t, 30*time.Second, "chainTaskOpen false after closeTask", func() bool {
		v := s.task(t, o, st.id)
		return v.ChainTaskOpen != nil && !*v.ChainTaskOpen
	})
	if n := len(openSteps()); n != 1 {
		t.Fatalf("%d chain_task_open steps after closeTask", n)
	}
}

// ---------------------------------------------------------------- (e4)

// scenarioFarDeadline: an allowlisted merchant signs carts whose fulfillBy is
// more than 24 h ahead (AIR_FULFIL_WINDOW=25h). The agent refuses the quote
// (bad_fulfil_window) and nothing is paid: an escrow payment could otherwise
// be held that long.
func scenarioFarDeadline(t *testing.T, s *demoStack) {
	mctx, cancelM := context.WithCancel(s.ctx)
	var wg sync.WaitGroup
	goRun := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(mctx); err != nil && mctx.Err() == nil {
				s.t.Errorf("%s: %v", name, err)
			}
		}()
	}
	t.Cleanup(func() { cancelM(); wg.Wait() })
	far := s.startMerchant(mctx, t, "SlowAir", map[string]string{"AIR_FULFIL_WINDOW": "25h"}, goRun)
	opts := defaultAgentOpts()
	opts.airURLs = []string{s.air.url, s.shady.url, far.url}
	s.restartAgent(t, opts)
	t.Cleanup(func() { s.restartAgent(t, defaultAgentOpts()) })

	o := s.newOwner(t, 10_000_000, []common.Address{far.addr}, nil)
	s.model.register(&scenarioModel{tag: "e4", date: s.date, budgetUSD: "300.00", merchants: []string{"SlowAir"}})
	st := s.startTask(t, o, taskSpec{tag: "e4", merchants: []common.Address{far.addr}})
	v := s.waitStatus(t, o, st.id, 60*time.Second, "failed")
	if !strings.Contains(v.Failure, "gave up") {
		t.Fatalf("failure %q", v.Failure)
	}
	steps := s.steps(t, o, st.id)
	qs := toolResults(t, steps, agent.ToolGetQuote)
	if len(qs) != 1 || qs[0].OK || qs[0].Code != "bad_fulfil_window" {
		t.Fatalf("get_quote results %+v, want bad_fulfil_window", qs)
	}
	if ps := payments(t, steps); len(ps) != 0 {
		t.Fatalf("payment steps %+v, want none", ps)
	}
	if n := s.payCartRelays(t, o.vault); n != 0 {
		t.Fatalf("%d payCart relays, want 0", n)
	}
}

// ---------------------------------------------------------------- (n)

// scenarioCancelDuringPay: the owner cancels while the payCart is relayed but
// not mined. The cancelled task keeps the payment fact: failure text with the
// relay tx, and a terminal cancelled status step with the structured payment.
func scenarioCancelDuringPay(t *testing.T, s *demoStack) {
	o := s.newOwner(t, 10_000_000, []common.Address{s.air.addr}, nil)
	t.Cleanup(func() { s.setAutomine(t, true) })
	s.model.register(&scenarioModel{
		tag: "n", date: s.date, budgetUSD: "300.00", merchants: []string{airName},
		beforePay: func(string) { s.setAutomine(t, false) },
	})
	st := s.startTask(t, o, taskSpec{tag: "n", merchants: []common.Address{s.air.addr}})
	var relayID string
	eventually(t, 60*time.Second, "payment submitted", func() bool {
		for _, p := range payments(t, s.steps(t, o, st.id)) {
			if p.Status == "submitted" && p.RelayTxID != "" {
				relayID = p.RelayTxID
				return true
			}
		}
		return false
	})
	if r := o.c.post("/v1/agent/tasks/"+st.id+"/cancel", "{}", nil); r.Status != 200 {
		t.Fatalf("cancel: %s", r)
	}
	v := s.task(t, o, st.id)
	want := "cancelled by the owner; a payment is in flight (relay tx " + relayID + "): check it before paying again"
	if v.Status != "cancelled" || v.Failure != want {
		t.Fatalf("task %s failure %q, want %q", v.Status, v.Failure, want)
	}
	steps := s.steps(t, o, st.id)
	var last struct {
		Event   string `json:"event"`
		Payment *struct {
			State     string `json:"state"`
			RelayTxID string `json:"relayTxId"`
		} `json:"payment"`
	}
	for _, sv := range steps {
		if sv.Kind == "status" {
			_ = json.Unmarshal(sv.Payload, &last)
		}
	}
	if last.Event != "cancelled" || last.Payment == nil || last.Payment.State != "in_flight" || last.Payment.RelayTxID != relayID {
		t.Fatalf("terminal status step %+v:\n%s", last, s.dumpSteps(t, o, st.id))
	}
	// The relayed op still mines: the payment the note points to is real.
	s.setAutomine(t, true)
	eventually(t, 60*time.Second, "payCart mined", func() bool { return s.cartPaidCount(t, o.vault, st.chainTask) == 1 })
}

// ---------------------------------------------------------------- (z)

// scenarioLeakCanary proves the scan reads every service's log: a fresh key
// logged through each logger instance handed to a service is found in the
// corpus under that service's buffer. (It is not a session key, so the
// deferred scan of this subtest does not flag it.)
func scenarioLeakCanary(t *testing.T, s *demoStack) {
	if len(s.svcLogs) < 4 {
		t.Fatalf("only %d service loggers registered: %v", len(s.svcLogs), s.svcLogs)
	}
	bufOf := func(name string) string {
		if name == "agent" {
			return "errand" // the agent logs into errand serve's buffer
		}
		return name
	}
	canaries := map[string][]byte{}
	for name, l := range s.svcLogs {
		raw := crypto.FromECDSA(newKey(t))
		canaries[name] = raw
		l.Info("e2e leak-scan canary", "value", hex.EncodeToString(raw))
	}
	corpus := s.corpus(t)
	for name, raw := range canaries {
		found := false
		for _, c := range corpus {
			if c.where == "log "+bufOf(name) && leakIn(c.text, raw) != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("canary logged through %s's logger is not in the scanned corpus", name)
		}
	}
}

// TestMainDemoLeakScanDetects is the positive control of check (f): the scan
// finds a key in every form it claims to look for. No stack needed.
func TestMainDemoLeakScanDetects(t *testing.T) {
	k := newKey(t)
	raw := crypto.FromECDSA(k)
	h := hexutil.Encode(raw)
	for name, text := range map[string]string{
		"0x lower":  "x " + h + " y",
		"no 0x":     strings.TrimPrefix(h, "0x"),
		"upper":     strings.ToUpper(strings.TrimPrefix(h, "0x")),
		"base64":    "k=" + b64(raw, 0),
		"base64url": b64(raw, 1),
		"raw b64":   b64(raw, 2),
		"decimal":   new(big.Int).SetBytes(raw).String(),
		"raw bytes": string(raw),
	} {
		if leakIn(text, raw) == "" {
			t.Errorf("%s: not detected", name)
		}
	}
	if f := leakIn("address "+addrOf(k).Hex()+" signature 0xdeadbeef", raw); f != "" {
		t.Errorf("false positive on an address: %s", f)
	}
}
