package aevumair

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"log/slog"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/bindings/testbind"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// Integration tests: local anvil (chaintest), real contracts and bindings, a
// real vault created by the factory and funded with MockTUSD8, carts paid
// through the vault with a session key. Skip when anvil or Postgres is missing.

const ownerKeyHex = "59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d" // anvil dev key #1

type chainEnv struct {
	t        *testing.T
	ctx      context.Context
	c        *chain.Client
	deployer *ecdsa.PrivateKey
	ownerK   *ecdsa.PrivateKey
	sessK    *ecdsa.PrivateKey
	owner    common.Address
	vault    common.Address
	vaultB   *bindings.AgentVault
	tok      *testbind.MockTUSD8
	taskID   common.Hash
	intent   common.Hash
	nonce    int64
	fd       *duffel.Fake
	pool     *pgxpool.Pool
	cfg      Config
	s        *Service
	logs     *syncBuffer
}

func chainOffer(id string, holdable bool) duffel.Offer {
	o := testOffer(id)
	day := time.Now().UTC().AddDate(0, 1, 0).Format("2006-01-02")
	o.Slices[0].LocalDepartAt = day + "T08:30:00"
	o.Slices[0].LocalArriveAt = day + "T12:45:00"
	o.ExpiresAt = time.Now().Add(2 * time.Hour)
	o.Holdable = holdable
	return o
}

func newChainEnv(t *testing.T, offers ...duffel.Offer) *chainEnv {
	t.Helper()
	rpc, key := chaintest.StartAnvil(t)
	pool := storetest.New(t).Pool()
	dep := chaintest.DeployAll(t, rpc, key)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	c, err := chain.Dial(ctx, config.Config{RPCURL: rpc, ChainID: chaintest.ChainID, DeploymentsPath: chaintest.WriteDeployments(t, dep)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Eth.Close)
	if len(offers) == 0 {
		offers = []duffel.Offer{chainOffer("off_tpe_1", true)}
	}
	ownerK, err := crypto.HexToECDSA(ownerKeyHex)
	if err != nil {
		t.Fatal(err)
	}
	e := &chainEnv{
		t: t, ctx: ctx, c: c, deployer: key, ownerK: ownerK, sessK: mustKey(t),
		owner: crypto.PubkeyToAddress(ownerK.PublicKey), fd: duffel.NewFake(offers), pool: pool,
		cfg: testConfig(t, testMerchantKeyHex), logs: &syncBuffer{},
	}
	e.cfg.TxTimeout = 30 * time.Second
	e.cfg.ReconcileDelay = 50 * time.Millisecond
	if e.tok, err = testbind.NewMockTUSD8(dep.Token, c.Eth); err != nil {
		t.Fatal(err)
	}

	e.mine(c.Vaults.CreateVault(e.auth(key), e.owner))
	vault, deployed, err := c.VaultOf(ctx, e.owner)
	if err != nil || !deployed {
		t.Fatalf("vault: %v", err)
	}
	e.vault = vault
	if e.vaultB, err = c.Vault(vault); err != nil {
		t.Fatal(err)
	}
	e.mine(e.tok.Mint(e.auth(key), vault, big.NewInt(1000_000_000)))
	e.mine(e.vaultB.SetPayee(e.auth(ownerK), e.cfg.Merchant, true))
	e.taskID = common.Hash{0xaa, 0x01}
	intent := bindings.VaultTypesIntent{
		TaskId: e.taskID, SessionKey: crypto.PubkeyToAddress(e.sessK.PublicKey),
		Budget: big.NewInt(500_000_000), HotAllowance: big.NewInt(0), Expiry: e.headTime() + 7*86400,
		Merchants: []common.Address{e.cfg.Merchant}, MaxPerPurchase: big.NewInt(100_000_000),
	}
	e.mine(e.vaultB.CreateTask(e.auth(ownerK), intent))
	if e.intent, err = e.vaultB.IntentHashOf(&bind.CallOpts{Context: ctx}, intent); err != nil {
		t.Fatal(err)
	}
	e.s = e.newService()
	return e
}

func (e *chainEnv) newService() *Service {
	e.t.Helper()
	log := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ch := NewEVMChain(e.c, e.cfg.MerchantKey, EVMOptions{TxTimeout: e.cfg.TxTimeout, ReceiptPoll: 20 * time.Millisecond, Logger: log})
	s, err := New(Deps{Config: e.cfg, DB: e.pool, Duffel: e.fd, Chain: ch, Now: time.Now, Logger: log})
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *chainEnv) auth(k *ecdsa.PrivateKey) *bind.TransactOpts {
	a := chaintest.Auth(e.t, k)
	a.Context = e.ctx
	return a
}

func (e *chainEnv) mine(tx *types.Transaction, err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatalf("tx: %v (%v)", err, chain.DecodeRevert(revertDataOf(err)))
	}
	r, err := bind.WaitMined(e.ctx, e.c.Eth, tx)
	if err != nil {
		e.t.Fatal(err)
	}
	if r.Status != types.ReceiptStatusSuccessful {
		e.t.Fatalf("tx %s reverted", tx.Hash())
	}
}

func (e *chainEnv) headTime() uint64 {
	h, err := e.c.Eth.HeaderByNumber(e.ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return h.Time
}

func (e *chainEnv) quote(offerID string) QuoteResponse {
	e.t.Helper()
	q, err := e.s.quote(e.ctx, QuoteRequest{OfferID: offerID, Vault: e.vault, TaskID: e.taskID, IntentHash: e.intent})
	if err != nil {
		e.t.Fatalf("quote: %v", err)
	}
	return q
}

// payCart pays a merchant-signed cart through the vault with the session key.
func (e *chainEnv) payCart(cart eip712.Cart, sig []byte) {
	e.t.Helper()
	digest, err := eip712.CartDigest(eip712.VaultDomain(chaintest.ChainID, e.vault), cart)
	if err != nil {
		e.t.Fatal(err)
	}
	e.nonce++
	deadline := e.headTime() + 3600
	sd, err := eip712.SessionOpDigest(eip712.VaultDomain(chaintest.ChainID, e.vault), e.taskID, eip712.ActionPayCart(digest), big.NewInt(e.nonce), deadline)
	if err != nil {
		e.t.Fatal(err)
	}
	ssig, err := eip712.Sign(sd, e.sessK)
	if err != nil {
		e.t.Fatal(err)
	}
	a := bindings.AgentVaultSessionAuth{TaskId: e.taskID, Nonce: big.NewInt(e.nonce), Deadline: deadline, Signature: ssig}
	e.mine(e.vaultB.PayCart(e.auth(e.deployer), a, bindings.VaultTypesCart{
		TaskId: cart.TaskID, IntentHash: cart.IntentHash, OrderId: cart.OrderID, Merchant: cart.Merchant,
		Amount: cart.Amount, ItemsHash: cart.ItemsHash, FulfillBy: cart.FulfillBy, Expiry: cart.Expiry,
	}, sig))
}

func (e *chainEnv) pay(q QuoteResponse) common.Hash {
	e.t.Helper()
	cart, err := q.Cart.EIP712()
	if err != nil {
		e.t.Fatal(err)
	}
	e.payCart(cart, q.MerchantSig)
	return q.OrderKey
}

func (e *chainEnv) balance(a common.Address) *big.Int {
	e.t.Helper()
	b, err := e.tok.BalanceOf(&bind.CallOpts{Context: e.ctx}, a)
	if err != nil {
		e.t.Fatal(err)
	}
	return b
}

func (e *chainEnv) merchantNonce() uint64 {
	e.t.Helper()
	n, err := e.c.Eth.NonceAt(e.ctx, e.cfg.Merchant, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *chainEnv) escrow(key common.Hash) bindings.EscrowOrder {
	e.t.Helper()
	o, err := e.c.Escrow.GetOrder(&bind.CallOpts{Context: e.ctx}, key)
	if err != nil {
		e.t.Fatal(err)
	}
	return o
}

func (e *chainEnv) view(key common.Hash) OrderView {
	e.t.Helper()
	v, err := e.s.orderView(e.ctx, key)
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *chainEnv) converge(key common.Hash, want string) {
	e.t.Helper()
	for i := 0; i < 30; i++ {
		_ = e.s.FulfilOnce(e.ctx)
		if e.view(key).State == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	v := e.view(key)
	e.t.Fatalf("did not reach %s: %+v", want, v)
}

func (e *chainEnv) increaseTime(secs uint64) {
	e.t.Helper()
	if err := e.c.Eth.Client().CallContext(e.ctx, nil, "evm_increaseTime", secs); err != nil {
		e.t.Fatal(err)
	}
	if err := e.c.Eth.Client().CallContext(e.ctx, nil, "evm_mine"); err != nil {
		e.t.Fatal(err)
	}
}

func TestFulfil_bookOnceAndMarkFulfilled(t *testing.T) {
	e := newChainEnv(t)
	c := NewClient(httpServer(t, e.s), nil)
	q, err := c.Quote(e.ctx, QuoteRequest{OfferID: "off_tpe_1", Vault: e.vault, TaskID: e.taskID, IntentHash: e.intent})
	if err != nil {
		t.Fatal(err)
	}
	key := e.pay(q) // the vault verifies the merchant signature on chain
	e.converge(key, stFulfilled)
	// Deliver the same log again: rewind the cursor and restart.
	if _, err := e.pool.Exec(e.ctx, `UPDATE air_cursor SET last_block = -1 WHERE merchant = $1`, e.cfg.Merchant.Bytes()); err != nil {
		t.Fatal(err)
	}
	e.s = e.newService()
	for i := 0; i < 3; i++ {
		if err := e.s.FulfilOnce(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(e.fd.Orders()); n != 1 || e.fd.CreateCalls() != 1 {
		t.Fatalf("orders=%d calls=%d", n, e.fd.CreateCalls())
	}
	o := e.escrow(key)
	ref := e.fd.Orders()[0].BookingReference
	if o.Status != uint8(EscrowFulfilled) || common.Hash(o.ProofHash) != crypto.Keccak256Hash([]byte(ref)) {
		t.Fatalf("escrow %+v", o)
	}
	if n := e.merchantNonce(); n != 1 {
		t.Fatalf("merchant sent %d transactions", n)
	}
	v, err := c.Order(e.ctx, key)
	if err != nil || v.Status != "fulfilled" || v.BookingReference != ref || v.FulfilTx == nil {
		t.Fatalf("order view %+v %v", v, err)
	}
}

func TestFulfil_amountMismatchIsCancelled(t *testing.T) {
	e := newChainEnv(t)
	q := e.quote("off_tpe_1")
	cart, err := q.Cart.EIP712()
	if err != nil {
		t.Fatal(err)
	}
	// A cart with the quote's orderId but another amount (signed by the merchant
	// key, so the vault accepts it): the escrow amount no longer matches the quote.
	cart.Amount = new(big.Int).Add(cart.Amount, big.NewInt(1))
	digest, _ := eip712.CartDigest(eip712.VaultDomain(chaintest.ChainID, e.vault), cart)
	sig, err := eip712.Sign(digest, e.cfg.MerchantKey)
	if err != nil {
		t.Fatal(err)
	}
	before := e.balance(e.vault)
	e.payCart(cart, sig)
	e.converge(q.OrderKey, stCancelled)
	if e.fd.CreateCalls() != 0 {
		t.Fatal("booked a mismatched order")
	}
	if got := e.balance(e.vault); got.Cmp(before) != 0 {
		t.Fatalf("vault balance %s, want %s", got, before)
	}
	if o := e.escrow(q.OrderKey); o.Status != uint8(EscrowRefunded) {
		t.Fatalf("escrow status %d", o.Status)
	}
	if v := e.view(q.OrderKey); v.Status != "cancelled" || v.Failure == "" {
		t.Fatalf("view %+v", v)
	}
}

func TestFulfil_bookingFailureRefundsBuyer(t *testing.T) {
	e := newChainEnv(t)
	q := e.quote("off_tpe_1")
	before := e.balance(e.vault)
	key := e.pay(q)
	if got := e.balance(e.vault); got.Cmp(before) >= 0 {
		t.Fatal("payment did not leave the vault")
	}
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "invalid_state_error", Code: "invalid_phone_number"})
	e.converge(key, stCancelled)
	if got := e.balance(e.vault); got.Cmp(before) != 0 {
		t.Fatalf("vault balance %s, want %s", got, before)
	}
	if v := e.view(key); v.CancelTx == nil || v.Failure == "" || len(e.fd.Orders()) != 0 {
		t.Fatalf("view %+v", v)
	}
}

func TestFulfil_restartInBookingStateDoesNotDoubleBook(t *testing.T) {
	for _, fp := range []string{fpCreateAuthorised, fpOrderCreated} {
		t.Run(fp, func(t *testing.T) {
			e := newChainEnv(t)
			key := e.pay(e.quote("off_tpe_1"))
			e.s.failpoint = func(n string) error {
				if n == fp {
					return errCrash
				}
				return nil
			}
			if err := e.s.FulfilOnce(e.ctx); !errors.Is(err, errCrash) {
				t.Fatalf("pass: %v", err)
			}
			if v := e.view(key); v.State != stBooking {
				t.Fatalf("state %s", v.State)
			}
			e.s = e.newService()
			e.converge(key, stFulfilled)
			if len(e.fd.Orders()) != 1 || e.fd.CreateCalls() != 1 {
				t.Fatalf("orders=%d calls=%d", len(e.fd.Orders()), e.fd.CreateCalls())
			}
		})
	}
	t.Run("ambiguous after commit", func(t *testing.T) {
		e := newChainEnv(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.fd.FailNextCreateAfterCommit(errors.New("read timeout"))
		_ = e.s.FulfilOnce(e.ctx)
		e.s = e.newService()
		e.converge(key, stFulfilled)
		if len(e.fd.Orders()) != 1 {
			t.Fatalf("orders=%d", len(e.fd.Orders()))
		}
	})
}

func TestFulfil_instantFailsThenHoldSucceeds(t *testing.T) {
	e := newChainEnv(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailInstantOnly()
	e.converge(key, stFulfilled)
	v := e.view(key)
	calls := e.fd.Calls()
	if !v.Hold || len(e.fd.Orders()) != 1 || len(calls) != 2 || calls[0].Hold || !calls[1].Hold {
		t.Fatalf("view %+v calls %+v", v, calls)
	}
}

func TestFulfil_crashAfterMarkFulfilledMinedIsNotResent(t *testing.T) {
	e := newChainEnv(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.s.failpoint = func(n string) error {
		if n == fpFulfilSent {
			return errCrash
		}
		return nil
	}
	if err := e.s.FulfilOnce(e.ctx); !errors.Is(err, errCrash) {
		t.Fatalf("pass: %v", err)
	}
	if e.view(key).State != stBooked || e.escrow(key).Status != uint8(EscrowFulfilled) {
		t.Fatal("setup: markFulfilled not mined or row already updated")
	}
	e.s = e.newService()
	if err := e.s.FulfilOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	v := e.view(key)
	if v.State != stFulfilled || e.merchantNonce() != 1 {
		t.Fatalf("state=%s nonce=%d", v.State, e.merchantNonce())
	}
}

func TestRelease_afterWindowOnly(t *testing.T) {
	e := newChainEnv(t)
	q := e.quote("off_tpe_1")
	key := e.pay(q)
	e.converge(key, stFulfilled)
	amount, _ := new(big.Int).SetString(q.Cart.Amount, 10)
	before := e.balance(e.cfg.Merchant)

	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.increaseTime(chaintest.DisputeWindow - 100)
	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.view(key).State != stFulfilled || e.merchantNonce() != 1 {
		t.Fatal("released inside the dispute window")
	}
	e.increaseTime(200)
	// The worker deferred the row to the window end in wall time; anvil's
	// clock jumped instead, so make the row due now.
	if _, err := e.pool.Exec(e.ctx, `UPDATE air_orders SET next_attempt_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if v := e.view(key); v.State != stReleased || v.ReleaseTx == nil {
		t.Fatalf("view %+v", v)
	}
	if got := e.balance(e.cfg.Merchant); got.Cmp(new(big.Int).Add(before, amount)) != 0 {
		t.Fatalf("merchant balance %s, want %s + %s", got, before, amount)
	}
	if o := e.escrow(key); o.Status != uint8(EscrowReleased) {
		t.Fatalf("escrow %d", o.Status)
	}
}

// The EVM sender maps a deterministic revert to *chain.RevertError (no retries).
func TestEVMChain_deterministicRevert(t *testing.T) {
	e := newChainEnv(t)
	ch := NewEVMChain(e.c, e.cfg.MerchantKey, EVMOptions{TxTimeout: 10 * time.Second, ReceiptPoll: 20 * time.Millisecond})
	_, err := ch.Release(e.ctx, common.Hash{0x01})
	var rev *chain.RevertError
	if !errors.As(err, &rev) || rev.Name != "BadStatus" {
		t.Fatalf("err = %v", err)
	}
	if e.merchantNonce() != 0 {
		t.Fatal("a reverting call was sent")
	}
}
