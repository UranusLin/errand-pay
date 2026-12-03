package agent_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
	"github.com/UranusLin/errand-pay/merchants/aevumair"
)

const testChainID = 44005

var (
	runVault = common.HexToAddress("0xc0000000000000000000000000000000000000aa")
	runCons  = commerce.Constraints{Kind: "flight", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, MaxStops: 1}
)

// ---- fake vault (chain state) ----------------------------------------------

type fakeVault struct {
	mu        sync.Mutex
	head      uint64
	tasks     map[common.Hash]agent.OnchainTask
	rules     agent.VaultRules
	today     *big.Int
	payees    map[common.Address]bool
	approvals map[uint64]agent.OnchainApproval
	orders    map[common.Hash]agent.EscrowOrderState
	receipts  map[common.Hash]uint64
	nextAp    uint64
	failReads bool
}

func newFakeVault() *fakeVault {
	return &fakeVault{
		head: uint64(fixedNow.Unix()), tasks: map[common.Hash]agent.OnchainTask{},
		rules: agent.VaultRules{DailyLimit: big.NewInt(100_000_000), AutoApproveThreshold: big.NewInt(1_500_000)},
		today: big.NewInt(100_000_000), payees: map[common.Address]bool{},
		approvals: map[uint64]agent.OnchainApproval{}, orders: map[common.Hash]agent.EscrowOrderState{}, receipts: map[common.Hash]uint64{},
	}
}

func (f *fakeVault) HeadTime(context.Context) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.head, nil
}

func (f *fakeVault) advance(secs uint64) {
	f.mu.Lock()
	f.head += secs
	f.mu.Unlock()
}

func (f *fakeVault) Task(_ context.Context, _ common.Address, id common.Hash) (agent.OnchainTask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failReads {
		return agent.OnchainTask{}, errors.New("rpc down")
	}
	t, ok := f.tasks[id]
	if !ok {
		return agent.OnchainTask{}, nil
	}
	t.Budget, t.Spent, t.MaxPerPurchase = new(big.Int).Set(t.Budget), new(big.Int).Set(t.Spent), new(big.Int).Set(t.MaxPerPurchase)
	return t, nil
}

func (f *fakeVault) Rules(context.Context, common.Address) (agent.VaultRules, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rules, nil
}

func (f *fakeVault) RemainingToday(context.Context, common.Address) (*big.Int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return new(big.Int).Set(f.today), nil
}

func (f *fakeVault) IsPayee(_ context.Context, _, who common.Address) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.payees[who], nil
}

func (f *fakeVault) Approval(_ context.Context, _ common.Address, id uint64) (agent.OnchainApproval, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.approvals[id], nil
}

func (f *fakeVault) EscrowOrder(_ context.Context, key common.Hash, _ uint64) (agent.EscrowOrderState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.orders[key], nil
}

func (f *fakeVault) ApprovalRequested(_ context.Context, _ common.Address, tx common.Hash) (uint64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.receipts[tx]
	return id, ok, nil
}

func (f *fakeVault) charge(taskID common.Hash, amount *big.Int) {
	t := f.tasks[taskID]
	t.Spent = new(big.Int).Add(t.Spent, amount)
	f.tasks[taskID] = t
}

func (f *fakeVault) fund(cart eip712.Cart) {
	f.orders[agent.OrderKeyOf(runVault, cart.OrderID)] = agent.EscrowOrderState{Buyer: runVault, Merchant: cart.Merchant, Amount: cart.Amount, Status: 1}
}

// resolve sets an approval's status (2 approved, 3 rejected); approving funds the escrow.
func (f *fakeVault) resolve(id uint64, status uint8) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.approvals[id]
	a.Status = status
	f.approvals[id] = a
	if status == agent.ApprovalApproved {
		f.orders[agent.OrderKeyOf(runVault, a.OrderID)] = agent.EscrowOrderState{Buyer: runVault, Merchant: a.Merchant, Amount: a.Amount, Status: 1}
	} else {
		t := f.tasks[a.TaskID]
		t.Spent = new(big.Int).Sub(t.Spent, a.Amount)
		f.tasks[a.TaskID] = t
	}
}

// ---- fake relay (vaultops + relayer) ----------------------------------------------

type fakeRelay struct {
	mu      sync.Mutex
	vault   *fakeVault
	sess    common.Address
	outcome func(n int, req vaultops.SessionOpRequest) string // paid | approval | fail:Name | drop | infra | hold:<paid|approval>
	calls   int
	waits   int
	byKey   map[string]relayer.Result
	byID    map[uuid.UUID]relayer.Result
	held    map[uuid.UUID]func() relayer.Result
	release chan struct{}
	reqs    []vaultops.SessionOpRequest
	// beforeAccept / afterAccept run around the relayer accepting a row (a
	// non-nil error is returned to the caller; afterAccept's row is kept).
	beforeAccept func(ctx context.Context) error
	afterAccept  func(ctx context.Context) error
}

func newFakeRelay(v *fakeVault, sess common.Address) *fakeRelay {
	return &fakeRelay{
		vault: v, sess: sess, byKey: map[string]relayer.Result{}, byID: map[uuid.UUID]relayer.Result{},
		held: map[uuid.UUID]func() relayer.Result{}, release: make(chan struct{}),
		outcome: func(_ int, req vaultops.SessionOpRequest) string { return v.contractOutcome(req) },
	}
}

// contractOutcome mirrors payCart: above the auto-approve threshold it queues an approval.
func (f *fakeVault) contractOutcome(req vaultops.SessionOpRequest) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if req.Action.(vaultops.PayCart).Cart.Amount.Cmp(f.rules.AutoApproveThreshold) > 0 {
		return "approval"
	}
	return "paid"
}

func (f *fakeRelay) apply(kind string, cart eip712.Cart, res relayer.Result) relayer.Result {
	f.vault.mu.Lock()
	defer f.vault.mu.Unlock()
	switch kind {
	case "paid":
		f.vault.charge(cart.TaskID, cart.Amount)
		f.vault.fund(cart)
		res.Status = relayer.StatusMined
	case "approval":
		f.vault.charge(cart.TaskID, cart.Amount)
		f.vault.nextAp++
		id := f.vault.nextAp
		f.vault.approvals[id] = agent.OnchainApproval{TaskID: cart.TaskID, OrderID: cart.OrderID, Merchant: cart.Merchant, Amount: cart.Amount, CreatedAt: f.vault.head, Status: agent.ApprovalPending}
		f.vault.receipts[res.TxHash] = id
		res.Status = relayer.StatusMined
	}
	return res
}

func (f *fakeRelay) RelaySessionOp(ctx context.Context, req vaultops.SessionOpRequest) (relayer.Result, error) {
	signer, err := vaultops.SessionSigner(testChainID, req)
	if err != nil || signer != f.sess {
		return relayer.Result{}, vaultops.ErrBadSigner
	}
	if f.beforeAccept != nil {
		if err := f.beforeAccept(ctx); err != nil {
			return relayer.Result{}, err
		}
	}
	res, err := f.accept(req)
	if err == nil && f.afterAccept != nil {
		if err := f.afterAccept(ctx); err != nil {
			return relayer.Result{}, err
		}
	}
	return res, err
}

func (f *fakeRelay) accept(req vaultops.SessionOpRequest) (relayer.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.calls
	f.calls++
	if _, ok := f.byKey[req.IdempotencyKey]; ok {
		// Like the relayer: a re-signed op (new nonce) under a used key is a conflict.
		return relayer.Result{}, relayer.ErrIdempotencyConflict
	}
	f.reqs = append(f.reqs, req)
	kind := f.outcome(n, req)
	if kind == "infra" {
		return relayer.Result{}, errors.New("rpc: connection refused")
	}
	pc := req.Action.(vaultops.PayCart)
	res := relayer.Result{ID: uuid.New(), Status: relayer.StatusSent, TxHash: common.BytesToHash(uuid.New().NodeID()), BlockNumber: 10}
	res.TxHash = crypto.Keccak256Hash(res.ID[:])
	switch {
	case kind == "paid" || kind == "approval":
		res = f.apply(kind, pc.Cart, res)
	case strings.HasPrefix(kind, "fail:"):
		res.Status, res.ErrorName = relayer.StatusFailed, strings.TrimPrefix(kind, "fail:")
		res.ErrorDetail = "execution reverted: " + res.ErrorName + "()"
	case kind == "drop":
		res.Status = relayer.StatusDropped
	case strings.HasPrefix(kind, "hold:"):
		final, cart, r := strings.TrimPrefix(kind, "hold:"), pc.Cart, res
		f.held[res.ID] = func() relayer.Result {
			if name, ok := strings.CutPrefix(final, "fail:"); ok {
				r.Status, r.ErrorName = relayer.StatusFailed, name
				return r
			}
			return f.apply(final, cart, r)
		}
	}
	f.byKey[req.IdempotencyKey] = res
	f.byID[res.ID] = res
	return res, nil
}

func (f *fakeRelay) Wait(ctx context.Context, id uuid.UUID) (relayer.Result, error) {
	f.mu.Lock()
	f.waits++
	_, isHeld := f.held[id]
	res, ok := f.byID[id]
	f.mu.Unlock()
	if !ok {
		return relayer.Result{}, relayer.ErrNotFound
	}
	if !isHeld {
		return res, nil
	}
	select {
	case <-f.release:
	case <-ctx.Done():
		return relayer.Result{}, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if h, still := f.held[id]; still {
		final := h()
		delete(f.held, id)
		f.byID[id] = final
		for k, v := range f.byKey {
			if v.ID == id {
				f.byKey[k] = final
			}
		}
	}
	return f.byID[id], nil
}

func (f *fakeRelay) Lookup(_ context.Context, key string) (relayer.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r, ok := f.byKey[key]; ok {
		return r, nil
	}
	return relayer.Result{}, fmt.Errorf("lookup: %w", relayer.ErrNotFound)
}

func (f *fakeRelay) count() (calls, waits int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.waits
}

// ---- fake merchants ----------------------------------------------------------------

type fakeMerchant struct {
	name    string
	key     *ecdsa.PrivateKey
	addr    common.Address
	items   []commerce.FlightItem
	display string // merchant-provided display text (untrusted)
	tamper  func(*agent.AirQuoteResponse)
	qerr    error            // returned by Quote when set
	orders  []agent.AirOrder // statuses returned in sequence (last repeats)
	ordIdx  int
	search  func() (agent.AirSearchResponse, error)
}

type fakeAir struct {
	mu        sync.Mutex
	vault     *fakeVault
	headFn    func() uint64 // chain time for quotes (default: vault.head)
	byURL     map[string]*fakeMerchant
	searches  []agent.AirSearchRequest
	quotes    int
	orderHits int
}

func newMerchant(t *testing.T, name string) *fakeMerchant {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return &fakeMerchant{name: name, key: k, addr: crypto.PubkeyToAddress(k.PublicKey)}
}

func flight(offerID, price string) commerce.FlightItem {
	return commerce.FlightItem{
		OfferID: offerID, Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, Stops: 0,
		DepartAt: "2026-12-20T08:30:00Z", ArriveAt: "2026-12-20T12:45:00Z", Carrier: "ZZ", FlightNumber: "ZZ101", PriceUSD: price, Rate: "0.01",
	}
}

func (f *fakeAir) m(base string) (*fakeMerchant, error) {
	m, ok := f.byURL[base]
	if !ok {
		return nil, &agent.AirError{Reason: "unreachable"}
	}
	return m, nil
}

func (f *fakeAir) Search(_ context.Context, base string, req agent.AirSearchRequest) (agent.AirSearchResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches = append(f.searches, req)
	m, err := f.m(base)
	if err != nil {
		return agent.AirSearchResponse{}, err
	}
	if m.search != nil {
		return m.search()
	}
	var out agent.AirSearchResponse
	for _, it := range m.items {
		amt, _ := commerce.ToBaseUnits(it.PriceUSD, it.Rate)
		d := m.display
		if d == "" {
			d = "$" + it.PriceUSD
		}
		out.Offers = append(out.Offers, agent.AirOffer{OfferID: it.OfferID, Item: it, PriceUSD: it.PriceUSD, Amount: amt.String(), Display: d})
	}
	return out, nil
}

func (f *fakeAir) Quote(_ context.Context, base string, req agent.AirQuoteRequest) (agent.AirQuoteResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quotes++
	m, err := f.m(base)
	if err != nil {
		return agent.AirQuoteResponse{}, err
	}
	if m.qerr != nil {
		return agent.AirQuoteResponse{}, m.qerr
	}
	var item *commerce.FlightItem
	for i := range m.items {
		if m.items[i].OfferID == req.OfferID {
			item = &m.items[i]
		}
	}
	if item == nil {
		return agent.AirQuoteResponse{}, &agent.AirError{Status: 404, Type: "offer-not-found", Reason: "problem"}
	}
	var head uint64
	if f.headFn != nil {
		head = f.headFn()
	} else {
		head, _ = f.vault.HeadTime(context.Background())
	}
	qid := "q_" + req.OfferID
	amt, _ := commerce.ToBaseUnits(item.PriceUSD, item.Rate)
	cart := eip712.Cart{
		TaskID: req.TaskID, IntentHash: req.IntentHash, OrderID: commerce.OrderID(m.addr, qid), Merchant: m.addr,
		Amount: amt, ItemsHash: item.Hash(), FulfillBy: head + 3600, Expiry: head + 900,
	}
	resp := agent.AirQuoteResponse{
		QuoteID: qid, Item: *item, Display: "$" + item.PriceUSD,
		Cart: aevumair.CartView{
			TaskID: cart.TaskID, IntentHash: cart.IntentHash, OrderID: cart.OrderID, Merchant: cart.Merchant,
			Amount: cart.Amount.String(), ItemsHash: cart.ItemsHash, FulfillBy: cart.FulfillBy, Expiry: cart.Expiry,
		},
		ExpiresAt: time.Unix(int64(cart.Expiry), 0).UTC().Format(time.RFC3339),
	}
	resp.OrderKey = agent.OrderKeyOf(req.Vault, cart.OrderID)
	resp.MerchantSig = signCart(m.key, req.Vault, cart)
	if m.tamper != nil {
		m.tamper(&resp)
	}
	return resp, nil
}

func signCart(k *ecdsa.PrivateKey, vault common.Address, cart eip712.Cart) []byte {
	d, err := eip712.CartDigest(eip712.VaultDomain(testChainID, vault), cart)
	if err != nil {
		panic(err)
	}
	sig, err := eip712.Sign(d, k)
	if err != nil {
		panic(err)
	}
	return sig
}

func (f *fakeAir) Order(_ context.Context, base string, key common.Hash) (agent.AirOrder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orderHits++
	m, err := f.m(base)
	if err != nil {
		return agent.AirOrder{}, err
	}
	if len(m.orders) == 0 {
		return agent.AirOrder{OrderKey: key, Status: "fulfilled", BookingReference: "ABC123"}, nil
	}
	o := m.orders[min(m.ordIdx, len(m.orders)-1)]
	m.ordIdx++
	o.OrderKey = key
	return o, nil
}

// ---- fake events -------------------------------------------------------------------------

type fakeEvents struct {
	mu   sync.Mutex
	subs []chan store.Event
}

func (f *fakeEvents) Subscribe() (<-chan store.Event, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan store.Event, 16)
	f.subs = append(f.subs, ch)
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			for i, c := range f.subs {
				if c == ch {
					f.subs = append(f.subs[:i], f.subs[i+1:]...)
					close(ch)
				}
			}
		})
	}
}

func (f *fakeEvents) publish(ev store.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.subs {
		c <- ev
	}
}

// dropAll closes every subscription (the indexer's slow-consumer behaviour).
func (f *fakeEvents) dropAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.subs {
		close(c)
	}
	f.subs = nil
}

func (f *fakeEvents) subscribers() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.subs)
}

// ---- log capture ------------------------------------------------------------------------

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// ---- harness ------------------------------------------------------------------------------

type runHarness struct {
	t        *testing.T
	svc      *agent.Service
	st       *agent.Store
	kv       *agent.KeyVault
	model    *agent.ScriptedModel
	vault    *fakeVault
	relay    *fakeRelay
	air      *fakeAir
	events   *fakeEvents
	logs     *syncBuf
	a, x     *fakeMerchant // allowlisted / not allowlisted
	id       uuid.UUID
	chain    common.Hash
	sessAddr common.Address
	keyRaw   []byte
	now      time.Time
	nowMu    sync.Mutex
	deps     agent.Deps
}

type runOpt func(*runHarness)

func withLimits(l agent.Limits) runOpt { return func(h *runHarness) { h.deps.Runner.Limits = l } }

// newRunHarness builds a service with fakes and one task in awaiting_signature
// (call h.markRunning or h.svc.Watch to start it). Merchants: "Aevum Air"
// (allowlisted) and "Shady Air" (not allowlisted, in the task via the demo flag).
func newRunHarness(t *testing.T, steps []func(agent.ModelRequest) (agent.ModelResponse, error), opts ...runOpt) *runHarness {
	t.Helper()
	h := &runHarness{t: t, st: newStore(t), kv: newKeyVault(t), vault: newFakeVault(), events: &fakeEvents{}, logs: &syncBuf{}, now: fixedNow}
	h.model = agent.NewScriptedModel(steps...)
	h.a, h.x = newMerchant(t, "Aevum Air"), newMerchant(t, "Shady Air")
	h.a.items = []commerce.FlightItem{flight("off_a2", "120.00"), flight("off_a1", "105.00")}
	h.x.items = []commerce.FlightItem{flight("off_x1", "99.00")}
	h.air = &fakeAir{vault: h.vault, byURL: map[string]*fakeMerchant{"http://aevum": h.a, "http://shady": h.x}}
	h.vault.payees[h.a.addr] = true
	h.createTask()
	h.relay = newFakeRelay(h.vault, h.sessAddr)
	h.deps = agent.Deps{
		Tasks: h.st, Keys: h.kv, Model: h.model, Ops: &fakeOps{},
		Merchants: fakeDir{list: []agent.MerchantInfo{
			{Name: "Aevum Air", Address: h.a.addr, BaseURL: "http://aevum", Rate: "0.01"},
			{Name: "Shady Air", Address: h.x.addr, BaseURL: "http://shady", Rate: "0.01"},
		}},
		Chain: fakeChain{vault: runVault, deployed: true}, Payees: fakePayees{},
		Now: h.clock, Log: slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Runner: &agent.RunnerDeps{
			Store: h.st, Keys: h.kv, Air: h.air, Relay: h.relay, Relayer: h.relay, Vault: h.vault, Events: h.events,
			ChainID: testChainID,
			Timing: agent.Timing{
				WaitTimeout: 2 * time.Second, OrderPollFor: 300 * time.Millisecond, OrderPollEvery: 10 * time.Millisecond,
				ParkPoll: 20 * time.Millisecond, ResyncEvery: 50 * time.Millisecond, CancelWait: 5 * time.Second, ChainLag: 5 * time.Millisecond,
				SubmitRecheck: 20 * time.Millisecond,
			},
		},
	}
	for _, o := range opts {
		o(h)
	}
	h.svc = h.newService()
	return h
}

func (h *runHarness) newService() *agent.Service {
	h.t.Helper()
	svc, err := agent.NewService(h.deps)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = svc.Shutdown(ctx)
	})
	return svc
}

func (h *runHarness) clock() time.Time {
	h.nowMu.Lock()
	defer h.nowMu.Unlock()
	return h.now
}

func (h *runHarness) advance(d time.Duration) {
	h.nowMu.Lock()
	h.now = h.now.Add(d)
	h.nowMu.Unlock()
}

func (h *runHarness) createTask() {
	t := h.t
	ctx := context.Background()
	canon, err := runCons.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	id, err := h.st.CreateDraft(ctx, ownerA, runVault, "Book an economy flight TPE to NRT on 12/20, budget 300", canon)
	if err != nil {
		t.Fatal(err)
	}
	addr, enc, err := h.kv.Generate(id)
	if err != nil {
		t.Fatal(err)
	}
	key, err := h.kv.Open(id, enc)
	if err != nil {
		t.Fatal(err)
	}
	h.id, h.sessAddr, h.keyRaw = id, addr, crypto.FromECDSA(key)
	h.chain = randHash(t)
	expiry := uint64(fixedNow.Add(time.Hour).Unix())
	intent := eip712.Intent{
		TaskID: h.chain, SessionKey: addr, Budget: big.NewInt(3_000_000), HotAllowance: new(big.Int), Expiry: expiry,
		Merchants: []common.Address{h.a.addr, h.x.addr}, MaxPerPurchase: big.NewInt(2_000_000), ConstraintsHash: runCons.Hash(),
	}
	ih, err := eip712.IntentStructHash(intent)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := json.Marshal(agent.IntentRecord{
		Intent: agent.IntentFields{
			TaskID: h.chain, SessionKey: addr, Budget: "3000000", HotAllowance: "0", Expiry: expiry,
			Merchants: intent.Merchants, MaxPerPurchase: "2000000", ConstraintsHash: runCons.Hash(),
		},
		Input: agent.ConfirmInput{Constraints: runCons, BudgetUSD: "300.00", MaxPerPurchaseUSD: "200.00", Merchants: intent.Merchants, ExpiryMinutes: 60, AllowBlockedDemo: true},
		Rate:  "0.01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.st.MarkAwaitingSignature(ctx, id, agent.Awaiting{
		Constraints: canon, ChainTaskID: h.chain, Intent: rec, IntentHash: ih, SessionAddress: addr, SessionKeyEnc: enc,
		ExpiresAt: time.Unix(int64(expiry), 0),
	}); err != nil {
		t.Fatal(err)
	}
	h.vault.tasks[h.chain] = agent.OnchainTask{
		SessionKey: addr, Budget: big.NewInt(3_000_000), Spent: new(big.Int),
		MaxPerPurchase: big.NewInt(2_000_000), Expiry: expiry, IntentHash: ih,
	}
}

// markRunning does what Watch does on TaskCreated, then starts the run.
func (h *runHarness) start() {
	h.t.Helper()
	ctx := context.Background()
	if err := h.st.MarkRunning(ctx, h.id, h.chain, h.sessAddr); err != nil {
		h.t.Fatal(err)
	}
	if err := h.svc.Start(ctx, h.id); err != nil {
		h.t.Fatal(err)
	}
}

func (h *runHarness) wait() {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := h.svc.WaitRun(ctx, h.id); err != nil {
		h.t.Fatalf("run did not end: %v", err)
	}
}

func (h *runHarness) task() agent.Task {
	h.t.Helper()
	tk, err := h.st.TaskByID(context.Background(), ownerA, h.id)
	if err != nil {
		h.t.Fatal(err)
	}
	return tk
}

func (h *runHarness) steps() []agent.Step {
	h.t.Helper()
	st, err := h.st.ListSteps(context.Background(), h.id, 0, 1000)
	if err != nil {
		h.t.Fatal(err)
	}
	return st
}

func (h *runHarness) kinds() []string {
	var out []string
	for _, s := range h.steps() {
		k := string(s.Kind)
		var p map[string]any
		_ = json.Unmarshal(s.Payload, &p)
		switch s.Kind {
		case agent.StepToolCall, agent.StepToolResult:
			k += ":" + fmt.Sprint(p["name"])
		case agent.StepStatus:
			k += ":" + fmt.Sprint(p["event"])
		case agent.StepPayment:
			k += ":" + fmt.Sprint(p["status"])
		}
		out = append(out, k)
	}
	return out
}

func (h *runHarness) payloads(kind agent.StepKind) []map[string]any {
	var out []map[string]any
	for _, s := range h.steps() {
		if s.Kind == kind {
			var p map[string]any
			if err := json.Unmarshal(s.Payload, &p); err != nil {
				h.t.Fatal(err)
			}
			out = append(out, p)
		}
	}
	return out
}

func (h *runHarness) wantStatus(want agent.Status) agent.Task {
	h.t.Helper()
	tk := h.task()
	if tk.Status != want {
		h.t.Fatalf("status = %s (failure %q), want %s; steps %v", tk.Status, tk.Failure, want, h.kinds())
	}
	if want.Terminal() && tk.HasSessionKey {
		h.t.Fatalf("session key not wiped on %s", want)
	}
	return tk
}

// waitFor polls cond up to 10 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// ---- script helpers ------------------------------------------------------------------------

type step = func(agent.ModelRequest) (agent.ModelResponse, error)

func call(tool string, input any) step {
	return func(agent.ModelRequest) (agent.ModelResponse, error) {
		b, err := json.Marshal(input)
		if err != nil {
			return agent.ModelResponse{}, err
		}
		return agent.ModelResponse{
			Content: []agent.Block{
				{Type: "thinking", Raw: json.RawMessage(`{"type":"thinking","thinking":"","signature":"sig-` + tool + `"}`)},
				{Type: "text", Text: "Calling " + tool + "."},
				{Type: "tool_use", ToolUseID: "toolu_" + tool, ToolName: tool, Input: b},
			},
			StopReason: "tool_use", InputTokens: 1000, OutputTokens: 100,
		}, nil
	}
}

func say(text string) step {
	return func(agent.ModelRequest) (agent.ModelResponse, error) {
		return agent.ModelResponse{Content: []agent.Block{{Type: "text", Text: text}}, StopReason: "end_turn", InputTokens: 100, OutputTokens: 10}, nil
	}
}

func search(m string) step { return call(agent.ToolSearchFlights, map[string]any{"merchant": m}) }
func quote(m, o string) step {
	return call(agent.ToolGetQuote, map[string]any{"merchant": m, "offerId": o})
}
func pay(q string) step { return call(agent.ToolPay, map[string]any{"quoteId": q}) }
func finish(outcome string) step {
	return call(agent.ToolFinish, map[string]any{"outcome": outcome, "summary": "done: " + outcome})
}

var orderKeyRE = regexp.MustCompile(`orderKey"?:? ?"?(0x[0-9a-fA-F]{64})`)

// orderOf returns a step calling order_status with the last orderKey the model
// was told (a pay result, or the resume summary).
func orderOf() step {
	return func(req agent.ModelRequest) (agent.ModelResponse, error) {
		key := ""
		for _, m := range req.Messages {
			for _, b := range m.Content {
				if mm := orderKeyRE.FindAllStringSubmatch(b.Text, -1); len(mm) > 0 {
					key = mm[len(mm)-1][1]
				}
			}
		}
		return call(agent.ToolOrderStatus, map[string]any{"orderKey": key})(req)
	}
}

// lastResult returns the text of the last tool_result the model received in request i.
func lastResult(t *testing.T, m *agent.ScriptedModel, i int) agent.Block {
	t.Helper()
	reqs := m.Requests()
	if i < 0 {
		i += len(reqs)
	}
	msgs := reqs[i].Messages
	last := msgs[len(msgs)-1]
	for j := len(last.Content) - 1; j >= 0; j-- {
		if last.Content[j].Type == "tool_result" {
			return last.Content[j]
		}
	}
	t.Fatalf("request %d has no tool_result in its last message", i)
	return agent.Block{}
}

func b64URL(b []byte) string    { return base64.URLEncoding.EncodeToString(b) }
func b64Raw(b []byte) string    { return base64.RawStdEncoding.EncodeToString(b) }
func b64RawURL(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (h *runHarness) setNow(t time.Time) {
	h.nowMu.Lock()
	h.now = t
	h.nowMu.Unlock()
}
