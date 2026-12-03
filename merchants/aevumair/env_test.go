package aevumair

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// ---- fake clock ----

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// ---- fake escrow world (mirrors contracts/src/Escrow.sol rules) ----

type fakeWorld struct {
	mu     sync.Mutex
	clk    *clock
	window uint64
	head   uint64
	orders map[common.Hash]*EscrowOrder
	logs   []OrderCreated
	vaults map[common.Address]bool
	sends  []string // "action:merchant:orderKey"
	// timeoutAfterApply[action] > 0: the next such send is applied on chain but
	// reports ErrTxTimeout (receipt not seen in time).
	timeoutAfterApply map[string]int
	sendErr           map[string]error    // returned without applying
	noneReads         map[common.Hash]int // next n reads of the order answer None (lagging node)
}

func newWorld(clk *clock) *fakeWorld {
	return &fakeWorld{
		clk: clk, window: 86400, head: 100, orders: map[common.Hash]*EscrowOrder{},
		vaults: map[common.Address]bool{}, noneReads: map[common.Hash]int{}, timeoutAfterApply: map[string]int{}, sendErr: map[string]error{},
	}
}

func (w *fakeWorld) now() uint64 { return uint64(w.clk.Now().Unix()) }

// createOrder is Escrow.createOrder called by buyer (a vault).
func (w *fakeWorld) createOrder(buyer, merchant common.Address, orderID common.Hash, amount *big.Int, fulfillBy uint64) common.Hash {
	w.mu.Lock()
	defer w.mu.Unlock()
	key := orderKeyOf(buyer, orderID)
	if _, ok := w.orders[key]; ok {
		panic("OrderExists")
	}
	w.head++
	w.orders[key] = &EscrowOrder{OrderID: orderID, Buyer: buyer, Merchant: merchant, Amount: new(big.Int).Set(amount), FulfillBy: fulfillBy, Status: EscrowFunded}
	w.logs = append(w.logs, OrderCreated{
		OrderKey: key, Buyer: buyer, Merchant: merchant, OrderID: orderID, Amount: new(big.Int).Set(amount), FulfillBy: fulfillBy,
		Block: w.head, TxHash: crypto.Keccak256Hash(key[:], []byte("tx")), LogIndex: 0,
	})
	return key
}

func (w *fakeWorld) status(key common.Hash) EscrowStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	if o, ok := w.orders[key]; ok {
		return o.Status
	}
	return EscrowNone
}

func (w *fakeWorld) dispute(key common.Hash) {
	w.mu.Lock()
	defer w.mu.Unlock()
	o := w.orders[key]
	if o.Status != EscrowFulfilled || w.now() >= o.FulfilledAt+w.window {
		panic("cannot dispute")
	}
	o.Status = EscrowDisputed
}

func (w *fakeWorld) refund(key common.Hash) {
	w.mu.Lock()
	defer w.mu.Unlock()
	o := w.orders[key]
	if o.Status != EscrowFunded || w.now() <= o.FulfillBy {
		panic("cannot refund")
	}
	o.Status = EscrowRefunded
}

// mine advances the head by one block (no transactions).
func (w *fakeWorld) mine() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.head++
}

func (w *fakeWorld) sendCount(action string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, s := range w.sends {
		if strings.HasPrefix(s, action+":") {
			n++
		}
	}
	return n
}

func revert(name string) error { return &chain.RevertError{Name: name} }

// fakeChain is one merchant's view of the world (the Chain seam).
type fakeChain struct {
	w        *fakeWorld
	merchant common.Address
	start    uint64
}

var _ Chain = (*fakeChain)(nil)

func (c *fakeChain) Head(context.Context) (Head, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	return Head{Number: c.w.head, Time: c.w.now()}, nil
}

func (c *fakeChain) OrderCreatedLogs(_ context.Context, from, to uint64) ([]OrderCreated, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if to-from+1 > maxLogRange {
		return nil, fmt.Errorf("fake: range %d..%d exceeds %d blocks", from, to, maxLogRange)
	}
	var out []OrderCreated
	for _, l := range c.w.logs {
		if l.Block >= from && l.Block <= to && l.Merchant == c.merchant {
			out = append(out, l)
		}
	}
	return out, nil
}

func (c *fakeChain) EscrowOrder(_ context.Context, key common.Hash, _ uint64) (EscrowOrder, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if c.w.noneReads[key] > 0 { // a lagging node answering from before the order existed
		c.w.noneReads[key]--
		return EscrowOrder{Amount: new(big.Int)}, nil
	}
	if o, ok := c.w.orders[key]; ok {
		cp := *o
		cp.Amount = new(big.Int).Set(o.Amount)
		return cp, nil
	}
	return EscrowOrder{Amount: new(big.Int)}, nil
}

func (c *fakeChain) IsFactoryVault(_ context.Context, v common.Address) (bool, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	return c.w.vaults[v], nil
}

func (c *fakeChain) DisputeWindow() uint64 { return c.w.window }
func (c *fakeChain) StartBlock() uint64    { return c.start }

func (c *fakeChain) send(action string, key common.Hash, apply func(o *EscrowOrder) error) (common.Hash, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if err := c.w.sendErr[action]; err != nil {
		delete(c.w.sendErr, action)
		return common.Hash{}, err
	}
	o, ok := c.w.orders[key]
	if !ok {
		return common.Hash{}, revert("BadStatus")
	}
	if err := apply(o); err != nil {
		return common.Hash{}, err
	}
	c.w.head++
	c.w.sends = append(c.w.sends, action+":"+c.merchant.Hex()+":"+key.Hex())
	tx := crypto.Keccak256Hash([]byte(fmt.Sprintf("%s%d", action, len(c.w.sends))))
	if c.w.timeoutAfterApply[action] > 0 {
		c.w.timeoutAfterApply[action]--
		return common.Hash{}, fmt.Errorf("%w: %s", ErrTxTimeout, tx.Hex())
	}
	return tx, nil
}

func (c *fakeChain) MarkFulfilled(_ context.Context, key, proof common.Hash) (common.Hash, error) {
	return c.send("markFulfilled", key, func(o *EscrowOrder) error {
		if o.Status != EscrowFunded {
			return revert("BadStatus")
		}
		if o.Merchant != c.merchant {
			return revert("NotMerchant")
		}
		if c.w.now() > o.FulfillBy {
			return revert("DeadlinePassed")
		}
		o.Status, o.FulfilledAt, o.ProofHash = EscrowFulfilled, c.w.now(), proof
		return nil
	})
}

func (c *fakeChain) Cancel(_ context.Context, key common.Hash) (common.Hash, error) {
	return c.send("cancel", key, func(o *EscrowOrder) error {
		if o.Status != EscrowFunded && o.Status != EscrowDisputed {
			return revert("BadStatus")
		}
		if o.Merchant != c.merchant {
			return revert("NotMerchant")
		}
		o.Status = EscrowRefunded
		return nil
	})
}

func (c *fakeChain) Release(_ context.Context, key common.Hash) (common.Hash, error) {
	return c.send("release", key, func(o *EscrowOrder) error {
		if o.Status != EscrowFulfilled {
			return revert("BadStatus")
		}
		if c.w.now() < o.FulfilledAt+c.w.window {
			return revert("WindowOpen")
		}
		o.Status = EscrowReleased
		return nil
	})
}

// ---- unit environment ----

var errCrash = errors.New("test: simulated crash")

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type unitEnv struct {
	t     *testing.T
	ctx   context.Context
	clk   *clock
	w     *fakeWorld
	ch    *fakeChain
	fd    *duffel.Fake
	dc    *countingDuffel // wraps fd: counts lookups, scripts search errors
	pool  *pgxpool.Pool
	cfg   Config
	s     *Service
	vault common.Address
	logs  *syncBuffer
}

func unitOffer(id, price string, holdable bool) duffel.Offer {
	o := testOffer(id)
	o.TotalAmount = price
	o.Holdable = holdable
	o.ExpiresAt = newClock().Now().Add(2 * time.Hour)
	return o
}

func testConfig(t testing.TB, keyHex string) Config {
	t.Helper()
	e := baseEnv()
	e["AIR_MERCHANT_PK"] = keyHex
	e["AIR_CONFIRMATIONS"] = "0"
	c, err := LoadConfigFrom(envMap(e))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// newUnit runs on a fake clock fixed at 2026-12-02T00:00Z: no decision
// depends on the wall clock or the database's now() (see newUnitAt).
func newUnit(t *testing.T, offers ...duffel.Offer) *unitEnv {
	t.Helper()
	if len(offers) == 0 {
		offers = []duffel.Offer{unitOffer("off_tpe_1", "268.00", true)}
	}
	clk := newClock()
	w := newWorld(clk)
	pool := storetest.New(t).Pool()
	return newUnitOn(t, pool, w, duffel.NewFake(offers), testMerchantKeyHex)
}

func newUnitOn(t *testing.T, pool *pgxpool.Pool, w *fakeWorld, fd *duffel.Fake, keyHex string) *unitEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	cfg := testConfig(t, keyHex)
	vault := crypto.PubkeyToAddress(mustKey(t).PublicKey)
	w.mu.Lock()
	w.vaults[vault] = true
	w.mu.Unlock()
	e := &unitEnv{
		t: t, ctx: ctx, clk: w.clk, w: w, fd: fd, dc: &countingDuffel{Fake: fd}, pool: pool, cfg: cfg, vault: vault, logs: &syncBuffer{},
		ch: &fakeChain{w: w, merchant: cfg.Merchant, start: 50},
	}
	e.s = e.newService()
	return e
}

func mustKey(t testing.TB) *ecdsa.PrivateKey {
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (e *unitEnv) newService() *Service {
	e.t.Helper()
	s, err := New(Deps{
		Config: e.cfg, DB: e.pool, Duffel: e.dc, Chain: e.ch, Now: e.clk.Now,
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

// restart simulates a process restart: a fresh Service on the same database,
// Duffel account and chain.
func (e *unitEnv) restart() { e.s = e.newService() }

// crashAt makes the next pass abort at the named failpoint (once).
func (e *unitEnv) crashAt(name string) {
	var once sync.Once
	e.s.failpoint = func(n string) error {
		if n != name {
			return nil
		}
		err := error(nil)
		once.Do(func() { err = errCrash })
		return err
	}
}

func (e *unitEnv) quote(offerID string) QuoteResponse {
	e.t.Helper()
	q, err := e.s.quote(e.ctx, QuoteRequest{OfferID: offerID, Vault: e.vault, TaskID: common.Hash{0xaa}, IntentHash: common.Hash{0xbb}})
	if err != nil {
		e.t.Fatalf("quote: %v", err)
	}
	return q
}

// pay funds the quoted cart in escrow as the vault would.
func (e *unitEnv) pay(q QuoteResponse) common.Hash {
	e.t.Helper()
	amt, ok := new(big.Int).SetString(q.Cart.Amount, 10)
	if !ok {
		e.t.Fatalf("cart amount %q", q.Cart.Amount)
	}
	return e.w.createOrder(e.vault, q.Cart.Merchant, q.Cart.OrderID, amt, q.Cart.FulfillBy)
}

func (e *unitEnv) pass() error { return e.s.FulfilOnce(e.ctx) }

// afterDelay lets AIR_RECONCILE_DELAY pass (lookups after an unknown create).
func (e *unitEnv) afterDelay() { e.clk.Advance(e.cfg.ReconcileDelay) }

func (e *unitEnv) mustPass() {
	e.t.Helper()
	if err := e.pass(); err != nil {
		e.t.Fatalf("pass: %v", err)
	}
}

func (e *unitEnv) view(key common.Hash) OrderView {
	e.t.Helper()
	v, err := e.s.orderView(e.ctx, key)
	if err != nil {
		e.t.Fatalf("order view: %v", err)
	}
	return v
}

func (e *unitEnv) state(key common.Hash) string { return e.view(key).State }

// converge runs passes (ignoring errors) until the row reaches want.
func (e *unitEnv) converge(key common.Hash, want string) {
	e.t.Helper()
	for i := 0; i < 40; i++ {
		_ = e.pass()
		if e.state(key) == want {
			return
		}
		e.clk.Advance(10 * time.Second) // let backoffs elapse
	}
	v := e.view(key)
	e.t.Fatalf("row did not reach %s: state=%s failure=%q", want, v.State, v.Failure)
}

// liveOrders are the Fake's orders that were not cancelled.
func (e *unitEnv) liveOrders() []duffel.Order {
	var out []duffel.Order
	for _, o := range e.fd.Orders() {
		if !e.fd.Cancelled(o.ID) {
			out = append(out, o)
		}
	}
	return out
}

// countingDuffel wraps the Fake: counts FindOrderByIdempotencyKey calls and
// can make every SearchOffers fail.
type countingDuffel struct {
	*duffel.Fake
	finds       atomic.Int64
	mu          sync.Mutex
	searchErr   error
	cancelFails int  // next n CancelOrder calls fail
	emptyOrders bool // CreateOrder answers an order without id/reference
}

func (c *countingDuffel) CancelOrder(ctx context.Context, id string) error {
	c.mu.Lock()
	fail := c.cancelFails > 0
	if fail {
		c.cancelFails--
	}
	c.mu.Unlock()
	if fail {
		return &duffel.APIError{Status: 502, Type: "api_error", Code: "bad_gateway"}
	}
	return c.Fake.CancelOrder(ctx, id)
}

func (c *countingDuffel) CreateOrder(ctx context.Context, r duffel.OrderRequest) (duffel.Order, error) {
	c.mu.Lock()
	empty := c.emptyOrders
	c.mu.Unlock()
	if empty {
		return duffel.Order{}, nil
	}
	return c.Fake.CreateOrder(ctx, r)
}

func (c *countingDuffel) set(f func(c *countingDuffel)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(c)
}

func (c *countingDuffel) FindOrderByIdempotencyKey(ctx context.Context, key string) (duffel.FindResult, error) {
	c.finds.Add(1)
	return c.Fake.FindOrderByIdempotencyKey(ctx, key)
}

func (c *countingDuffel) SearchOffers(ctx context.Context, q duffel.OfferQuery) ([]duffel.Offer, error) {
	c.mu.Lock()
	err := c.searchErr
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return c.Fake.SearchOffers(ctx, q)
}

func (c *countingDuffel) failSearches(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.searchErr = err
}
