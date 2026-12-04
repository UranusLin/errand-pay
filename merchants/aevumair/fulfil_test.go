package aevumair

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// State-machine tests on the fake chain seam, a fake clock and duffel.Fake.
// Postgres is real (per-test schema); they skip when it is unreachable.

func TestUnit_happyPathThenRelease(t *testing.T) {
	e := newUnit(t)
	q := e.quote("off_tpe_1")
	if v := e.view(q.OrderKey); v.Status != "quoted" {
		t.Fatalf("before payment: %+v", v)
	}
	key := e.pay(q)
	if key != q.OrderKey {
		t.Fatalf("orderKey %s != quote orderKey %s", key, q.OrderKey)
	}
	e.mustPass()
	v := e.view(key)
	if v.State != stFulfilled || v.Status != "fulfilled" || v.BookingReference != "FAKE01" {
		t.Fatalf("after pass: %+v", v)
	}
	o, _ := e.ch.EscrowOrder(e.ctx, key, 0)
	if o.Status != EscrowFulfilled || o.ProofHash != crypto.Keccak256Hash([]byte("FAKE01")) {
		t.Fatalf("escrow: %+v", o)
	}
	if n := len(e.fd.Orders()); n != 1 {
		t.Fatalf("duffel orders = %d", n)
	}
	call := e.fd.Calls()[0]
	if call.IdempotencyKey != strings.TrimPrefix(key.Hex(), "0x") || call.TotalAmount != "268.00" || call.Currency != "USD" || call.Hold {
		t.Fatalf("create request: %+v", call)
	}
	if call.Passengers[0].ID != "pas_1" || call.Passengers[0].GivenName != e.cfg.Passenger.GivenName {
		t.Fatalf("passengers: %+v", call.Passengers)
	}

	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.state(key) != stFulfilled || e.w.sendCount("release") != 0 {
		t.Fatal("released inside the dispute window")
	}
	e.clk.Advance(24*time.Hour + time.Second)
	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if v := e.view(key); v.State != stReleased || v.Status != "released" || v.ReleaseTx == nil {
		t.Fatalf("after window: %+v", v)
	}
	if err := e.s.ReleaseOnce(e.ctx); err != nil || e.w.sendCount("release") != 1 {
		t.Fatalf("release re-sent: %v %d", err, e.w.sendCount("release"))
	}
}

func TestUnit_sameLogTwiceBooksOnce(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.mustPass()
	// Rewind the cursor: the same log is delivered again.
	if _, err := e.pool.Exec(e.ctx, `UPDATE air_cursor SET last_block = 0 WHERE merchant = $1`, e.cfg.Merchant.Bytes()); err != nil {
		t.Fatal(err)
	}
	e.restart()
	e.mustPass()
	e.mustPass()
	if n := len(e.fd.Orders()); n != 1 || e.fd.CreateCalls() != 1 {
		t.Fatalf("orders=%d calls=%d", n, e.fd.CreateCalls())
	}
	if e.state(key) != stFulfilled || e.w.sendCount("markFulfilled") != 1 {
		t.Fatalf("state=%s marks=%d", e.state(key), e.w.sendCount("markFulfilled"))
	}
}

func TestUnit_mismatchesAreRefundedWithoutBooking(t *testing.T) {
	for name, tamper := range map[string]func(e *unitEnv, q QuoteResponse) common.Hash{
		"amount": func(e *unitEnv, q QuoteResponse) common.Hash {
			return e.w.createOrder(e.vault, e.cfg.Merchant, q.Cart.OrderID, big.NewInt(1), q.Cart.FulfillBy)
		},
		"buyer": func(e *unitEnv, q QuoteResponse) common.Hash {
			amt, _ := new(big.Int).SetString(q.Cart.Amount, 10)
			return e.w.createOrder(common.Address{0x99}, e.cfg.Merchant, q.Cart.OrderID, amt, q.Cart.FulfillBy)
		},
		"fulfillBy": func(e *unitEnv, q QuoteResponse) common.Hash {
			amt, _ := new(big.Int).SetString(q.Cart.Amount, 10)
			return e.w.createOrder(e.vault, e.cfg.Merchant, q.Cart.OrderID, amt, q.Cart.FulfillBy+3600)
		},
		"no quote": func(e *unitEnv, q QuoteResponse) common.Hash {
			return e.w.createOrder(e.vault, e.cfg.Merchant, common.Hash{0x42}, big.NewInt(5), q.Cart.FulfillBy)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newUnit(t)
			q := e.quote("off_tpe_1")
			key := tamper(e, q)
			e.mustPass()
			v := e.view(key)
			if v.State != stCancelled || v.Status != "cancelled" || v.Failure == "" || v.CancelTx == nil {
				t.Fatalf("view: %+v", v)
			}
			if e.w.status(key) != EscrowRefunded {
				t.Fatalf("escrow status %d", e.w.status(key))
			}
			if e.fd.CreateCalls() != 0 {
				t.Fatal("booked a mismatched order")
			}
		})
	}
}

func TestUnit_cleanBookingFailuresCancel(t *testing.T) {
	for name, script := range map[string]func(e *unitEnv){
		"offer gone, no identical offer": func(e *unitEnv) { e.fd.Expire("off_tpe_1") },
		"validation error": func(e *unitEnv) {
			e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_phone_number"})
		},
		"price changed": func(e *unitEnv) { e.fd.SetPrice("off_tpe_1", "300.00") },
		"hold also fails": func(e *unitEnv) {
			e.fd.FailInstantOnly()
			e.fd.Expire("off_tpe_1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newUnit(t)
			key := e.pay(e.quote("off_tpe_1"))
			script(e)
			e.converge(key, stCancelled)
			v := e.view(key)
			if v.State != stCancelled || v.Failure == "" {
				t.Fatalf("view: %+v", v)
			}
			if e.w.status(key) != EscrowRefunded || len(e.fd.Orders()) != 0 {
				t.Fatalf("escrow=%d orders=%d", e.w.status(key), len(e.fd.Orders()))
			}
		})
	}
}

func TestUnit_instantFailsThenHoldSucceeds(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailInstantOnly()
	e.mustPass()
	v := e.view(key)
	if v.State != stFulfilled || !v.Hold {
		t.Fatalf("view: %+v", v)
	}
	calls := e.fd.Calls()
	if len(calls) != 2 || calls[0].Hold || !calls[1].Hold || calls[0].IdempotencyKey != calls[1].IdempotencyKey {
		t.Fatalf("calls: %+v", calls)
	}
	if len(e.fd.Orders()) != 1 {
		t.Fatalf("orders: %d", len(e.fd.Orders()))
	}
}

func TestUnit_holdNotAvailableCancels(t *testing.T) {
	e := newUnit(t, unitOffer("off_tpe_1", "268.00", false))
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailInstantOnly()
	e.mustPass()
	if v := e.view(key); v.State != stCancelled || len(e.fd.Orders()) != 0 || e.fd.CreateCalls() != 2 {
		t.Fatalf("view=%+v orders=%d calls=%d", v, len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

func TestUnit_ambiguousCreateIsReconciledNotResent(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreateAfterCommit(errors.New("timeout"))
	_ = e.pass()
	_ = e.pass() // inside AIR_RECONCILE_DELAY: neither lookup nor create
	if e.state(key) != stBooking || e.fd.CreateCalls() != 1 {
		t.Fatalf("state %s calls %d", e.state(key), e.fd.CreateCalls())
	}
	e.converge(key, stFulfilled)
	if len(e.fd.Orders()) != 1 || e.fd.CreateCalls() != 1 {
		t.Fatalf("orders=%d calls=%d", len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

func TestUnit_unknownErrorIsTreatedAsAmbiguous(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(errors.New("something odd"))
	e.fd.SetFindInconclusive(true)
	_ = e.pass()
	_ = e.pass()
	if e.state(key) != stBooking || e.fd.CreateCalls() != 1 {
		t.Fatalf("state=%s calls=%d", e.state(key), e.fd.CreateCalls())
	}
	e.fd.SetFindInconclusive(false)
	e.converge(key, stFulfilled)
	if len(e.fd.Orders()) != 1 || e.fd.CreateCalls() != 2 {
		t.Fatalf("orders=%d calls=%d", len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

func TestUnit_rateLimitedRetriesWithBackoff(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 429, Code: "rate_limit_exceeded"})
	_ = e.pass()
	if e.state(key) != stBooking {
		t.Fatalf("state %s", e.state(key))
	}
	_ = e.pass() // still inside the backoff: no call
	if e.fd.CreateCalls() != 1 {
		t.Fatalf("retried inside backoff: %d", e.fd.CreateCalls())
	}
	e.converge(key, stFulfilled)
	if len(e.fd.Orders()) != 1 || e.fd.CreateCalls() != 2 {
		t.Fatalf("orders=%d calls=%d", len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

// Kill the worker between every pair of steps, restart, converge: exactly one
// Duffel order and one markFulfilled.
func TestUnit_crashMatrixConverges(t *testing.T) {
	for _, fp := range []string{fpBookingCommitted, fpCreateAuthorised, fpOrderCreated, fpBookedCommitted, fpFulfilSent} {
		t.Run(fp, func(t *testing.T) {
			e := newUnit(t)
			key := e.pay(e.quote("off_tpe_1"))
			e.crashAt(fp)
			if err := e.pass(); !errors.Is(err, errCrash) {
				t.Fatalf("pass did not hit %s: %v", fp, err)
			}
			e.restart()
			e.converge(key, stFulfilled)
			if n := len(e.fd.Orders()); n != 1 {
				t.Fatalf("duffel orders = %d", n)
			}
			if n := e.w.sendCount("markFulfilled"); n != 1 {
				t.Fatalf("markFulfilled sent %d times", n)
			}
		})
	}
}

func TestUnit_restartInBooking_orderFoundIsAdopted(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpOrderCreated)
	_ = e.pass()
	e.restart()
	e.mustPass() // too soon after the create call: no lookup yet
	if e.state(key) != stBooking {
		t.Fatalf("looked up before AIR_RECONCILE_DELAY: %s", e.state(key))
	}
	e.afterDelay()
	e.mustPass()
	if e.state(key) != stFulfilled || e.fd.CreateCalls() != 1 || len(e.fd.Orders()) != 1 {
		t.Fatalf("state=%s calls=%d", e.state(key), e.fd.CreateCalls())
	}
}

func TestUnit_restartInBooking_conclusiveNotFoundCreatesOnce(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpCreateAuthorised)
	_ = e.pass()
	if e.fd.CreateCalls() != 0 {
		t.Fatal("create ran before crash point")
	}
	e.restart()
	e.afterDelay()
	e.mustPass()
	if e.state(key) != stFulfilled || e.fd.CreateCalls() != 1 || len(e.fd.Orders()) != 1 {
		t.Fatalf("state=%s calls=%d", e.state(key), e.fd.CreateCalls())
	}
}

func TestUnit_restartInBooking_inconclusiveNeverCreatesThenStuck(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpCreateAuthorised)
	_ = e.pass()
	e.fd.SetFindInconclusive(true)
	e.restart()
	for i := 0; i < 5; i++ {
		_ = e.pass()
		e.clk.Advance(time.Minute)
	}
	if e.state(key) != stBooking || e.fd.CreateCalls() != 0 {
		t.Fatalf("state=%s calls=%d", e.state(key), e.fd.CreateCalls())
	}
	e.clk.Advance(22 * time.Minute) // chain time past fulfillBy - (tx timeout + 2m): give up
	_ = e.pass()
	_ = e.pass()
	v := e.view(key)
	if v.State != stStuck || v.Status != "stuck" || v.Failure == "" {
		t.Fatalf("view: %+v", v)
	}
	if e.fd.CreateCalls() != 0 || len(e.fd.Orders()) != 0 {
		t.Fatal("a Duffel order was created on an inconclusive lookup")
	}
	// Escrow.cancel is allowed for the merchant in Funded: the buyer is refunded.
	if e.w.status(key) != EscrowRefunded || v.CancelTx == nil {
		t.Fatalf("escrow %d cancelTx %v", e.w.status(key), v.CancelTx)
	}
	if n := strings.Count(e.logs.String(), "level=ERROR"); n != 1 {
		t.Fatalf("ERROR logged %d times:\n%s", n, e.logs.String())
	}
	_ = e.pass()
	if n := strings.Count(e.logs.String(), "level=ERROR"); n != 1 || e.fd.CreateCalls() != 0 {
		t.Fatalf("stuck row was worked again")
	}
}

func TestUnit_receiptTimeoutIsRecheckedNotResent(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.w.timeoutAfterApply["markFulfilled"] = 1
	if err := e.pass(); !errors.Is(err, ErrTxTimeout) {
		t.Fatalf("pass: %v", err)
	}
	if e.state(key) != stBooked {
		t.Fatalf("state %s", e.state(key))
	}
	e.converge(key, stFulfilled)
	if n := e.w.sendCount("markFulfilled"); n != 1 {
		t.Fatalf("markFulfilled sent %d times", n)
	}
	if v := e.view(key); v.FulfilTx != nil {
		t.Fatalf("unknown tx hash recorded as %s", v.FulfilTx)
	}
}

func TestUnit_lateFundingIsRefundedWithoutBooking(t *testing.T) {
	e := newUnit(t)
	q := e.quote("off_tpe_1")
	e.clk.Advance(29 * time.Minute) // within 2 minutes of fulfillBy
	key := e.pay(q)
	e.mustPass()
	if v := e.view(key); v.State != stCancelled || e.fd.CreateCalls() != 0 || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view=%+v calls=%d", v, e.fd.CreateCalls())
	}
}

// Deadline missed after booking: refund, then cancel the booking; a
// successful Duffel cancel ends cancelled (not stuck).
func TestUnit_deadlinePassedAfterBookingIsRefundedAndCancelled(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.clk.Advance(31 * time.Minute)
	e.restart()
	_ = e.pass()
	_ = e.pass()
	v := e.view(key)
	if v.State != stCancelled || v.Failure != fDeadlineMissed {
		t.Fatalf("view: %+v", v)
	}
	if e.w.status(key) != EscrowRefunded {
		t.Fatalf("escrow %d", e.w.status(key))
	}
	ords := e.fd.Orders()
	if len(ords) != 1 || !e.fd.Cancelled(ords[0].ID) {
		t.Fatalf("Duffel order not cancelled: %+v", ords)
	}
	if e.w.sendCount("markFulfilled") != 0 {
		t.Fatal("markFulfilled sent after the deadline")
	}
}

func TestUnit_buyerRefundBeforeFulfilIsStuck(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.clk.Advance(31 * time.Minute)
	e.w.refund(key) // permissionless after fulfillBy
	e.restart()
	_ = e.pass()
	if e.state(key) != stBooked { // one observation is not enough (stale node?)
		t.Fatalf("acted on a single observation: %s", e.state(key))
	}
	e.w.mine()
	e.clk.Advance(10 * time.Second)
	_ = e.pass()
	v := e.view(key)
	if v.State != stCancelled || v.Failure != fUnpaidCancelled || !e.fd.Cancelled(e.fd.Orders()[0].ID) {
		t.Fatalf("view: %+v", v)
	}
	if e.w.sendCount("cancel") != 0 || e.w.sendCount("markFulfilled") != 0 {
		t.Fatal("sent a transaction for a refunded order")
	}
}

func TestUnit_disputedIsLeftAlone(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.mustPass()
	e.w.dispute(key)
	e.clk.Advance(48 * time.Hour)
	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if v := e.view(key); v.State != stFulfilled || v.Status != "disputed" || e.w.sendCount("release") != 0 {
		t.Fatalf("view: %+v", v)
	}
}

func TestUnit_cursorBatchesAndConfirmations(t *testing.T) {
	e := newUnit(t)
	q := e.quote("off_tpe_1")
	e.w.mu.Lock()
	e.w.head = 3000 // > 2 batches past startBlock 50
	e.w.mu.Unlock()
	key := e.pay(q)
	e.cfg.Confirmations = 2
	e.restart()
	e.mustPass()
	if _, err := e.s.store.order(e.ctx, key); err == nil {
		t.Fatal("log ingested before it had 2 confirmations")
	}
	e.w.mu.Lock()
	e.w.head += 2
	want := int64(e.w.head) - 2
	e.w.mu.Unlock()
	e.mustPass()
	if e.state(key) != stFulfilled {
		t.Fatalf("state %s", e.state(key))
	}
	cur, err := e.s.store.cursor(e.ctx)
	if err != nil || cur != want {
		t.Fatalf("cursor=%d want %d err=%v", cur, want, err)
	}
}

// Two merchant instances (two keys) on one database never see each other's rows.
func TestUnit_twoMerchantsShareDatabase(t *testing.T) {
	pool := storetest.New(t).Pool()
	w := newWorld(newClock())
	a := newUnitOn(t, pool, w, duffel.NewFake([]duffel.Offer{unitOffer("off_tpe_1", "268.00", false)}), testMerchantKeyHex)
	b := newUnitOn(t, pool, w, duffel.NewFake([]duffel.Offer{unitOffer("off_tpe_1", "268.00", false)}),
		"7c852118294e51e653712a81e05800f419141751be58f605c371e15141b007a6") // anvil dev key #3
	b.vault = a.vault
	qa, qb := a.quote("off_tpe_1"), b.quote("off_tpe_1")
	if n, err := a.s.store.liveQuotes(a.ctx, a.vault); err != nil || n != 1 {
		t.Fatalf("a live quotes = %d %v (b's quote for the same vault must not count)", n, err)
	}
	ka, kb := a.pay(qa), b.pay(qb)
	a.mustPass()
	b.mustPass()
	if a.state(ka) != stFulfilled || b.state(kb) != stFulfilled {
		t.Fatalf("a=%s b=%s", a.state(ka), b.state(kb))
	}
	if len(a.fd.Orders()) != 1 || len(b.fd.Orders()) != 1 {
		t.Fatal("cross-booking")
	}
	if _, err := a.s.orderView(a.ctx, kb); !errors.Is(err, errNotFound) {
		t.Fatalf("a sees b's order: %v", err)
	}
	if _, err := b.s.orderView(b.ctx, qa.OrderKey); !errors.Is(err, errNotFound) {
		t.Fatalf("b sees a's quote: %v", err)
	}
	var cursors, quotes int
	if err := pool.QueryRow(a.ctx, `SELECT count(*) FROM air_cursor`).Scan(&cursors); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(a.ctx, `SELECT count(*) FROM air_quotes`).Scan(&quotes); err != nil {
		t.Fatal(err)
	}
	if cursors != 2 || quotes != 2 {
		t.Fatalf("cursors=%d quotes=%d", cursors, quotes)
	}
}

// TestLogs_noTokenNoKey runs flows that log (including failures) and checks the
// Duffel token and the merchant key never reach the log.
func TestLogs_noTokenNoKey(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreateAfterCommit(errors.New("boom"))
	_ = e.pass()
	e.converge(key, stFulfilled)
	k2 := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Code: "offer_expired"})
	e.mustPass()
	_ = k2
	e.s.logStartup()
	out := e.logs.String()
	if out == "" {
		t.Fatal("nothing logged")
	}
	for _, secret := range []string{"abc123secret", "duffel_test_", testMerchantKeyHex, testMerchantKeyHex[:20], new(big.Int).SetBytes(crypto.FromECDSA(e.cfg.MerchantKey)).String()} {
		if strings.Contains(strings.ToLower(out), strings.ToLower(secret)) {
			t.Fatalf("log contains secret %q:\n%s", secret, out)
		}
	}
}

// Crash after markFulfilled was mined, then the buyer disputes before the
// worker comes back: the row is fulfilled (paid, under dispute), not stuck.
func TestUnit_crashAfterFulfilThenDisputeIsNotStuck(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpFulfilSent)
	_ = e.pass()
	e.w.dispute(key)
	e.restart()
	e.mustPass()
	v := e.view(key)
	if v.State != stFulfilled || v.Status != "disputed" || e.w.sendCount("markFulfilled") != 1 {
		t.Fatalf("view %+v", v)
	}
	if ords := e.fd.Orders(); len(ords) != 1 || e.fd.Cancelled(ords[0].ID) {
		t.Fatal("booking cancelled for a paid order")
	}
}

func TestUnit_crashAfterCancelMinedIsNotResent(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_phone_number"})
	e.crashAt(fpCancelSent)
	if err := e.pass(); !errors.Is(err, errCrash) {
		t.Fatalf("pass: %v", err)
	}
	e.restart()
	e.mustPass()
	v := e.view(key)
	if v.State != stCancelled || v.Status != "cancelled" || e.w.sendCount("cancel") != 1 || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view %+v cancels %d", v, e.w.sendCount("cancel"))
	}
	if len(e.fd.Orders()) != 0 {
		t.Fatal("booked")
	}
}

func TestUnit_crashAfterReleaseMinedIsNotResent(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.mustPass()
	e.clk.Advance(24*time.Hour + time.Second)
	e.crashAt(fpReleaseSent)
	if err := e.s.ReleaseOnce(e.ctx); !errors.Is(err, errCrash) {
		t.Fatalf("release: %v", err)
	}
	e.restart()
	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if v := e.view(key); v.State != stReleased || e.w.sendCount("release") != 1 {
		t.Fatalf("view %+v releases %d", v, e.w.sendCount("release"))
	}
}

func TestUnit_crashAfterHoldChosenBooksOnce(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailInstantOnly()
	e.crashAt(fpHoldChosen)
	if err := e.pass(); !errors.Is(err, errCrash) {
		t.Fatalf("pass: %v", err)
	}
	e.restart()
	e.converge(key, stFulfilled)
	if v := e.view(key); !v.Hold || len(e.fd.Orders()) != 1 || e.fd.CreateCalls() != 2 || e.w.sendCount("markFulfilled") != 1 {
		t.Fatalf("view %+v orders %d calls %d", v, len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

// After a definite rejection (429) no order can exist, so giving up on an
// inconclusive lookup refunds the buyer and ends cancelled, not stuck.
// After a definite rejection (429) no order can exist: no lookup is made
// (R-c), and running out of time ends cancelled (too_late_to_book), not stuck.
func TestUnit_giveUpAfterRateLimitIsCancelledNotStuck(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 429, Code: "rate_limit_exceeded", RetryAfter: 30 * time.Minute})
	_ = e.pass()
	e.clk.Advance(25 * time.Minute) // past fulfillBy - (150s + 90s + 2m)
	_ = e.pass()
	v := e.view(key)
	if v.State != stCancelled || v.Failure != fTooLateToBook || e.fd.CreateCalls() != 1 || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view %+v calls %d", v, e.fd.CreateCalls())
	}
	if n := e.dc.finds.Load(); n != 0 {
		t.Fatalf("%d lookups after a definite rejection", n)
	}
}

// ---- live Duffel behaviour: one order per offer request, airline errors ----

// airlineErr is what the client returns for 502 airline_internal on the
// order POST: ambiguous, wrapping the *APIError (IsAirlineError informational).
func airlineErr() error {
	return &duffel.AmbiguousOrderError{Reason: "HTTP 502", Err: &duffel.APIError{Status: 502, Type: "airline_error", Code: duffel.CodeAirlineInternal}}
}

// ourOrders asserts exactly one live (not cancelled) Duffel order for key.
func (e *unitEnv) ourOrders(key common.Hash) []duffel.Order {
	var live []duffel.Order
	for _, o := range e.fd.OrdersByIdempotencyKey(idempotencyKey(key)) {
		if !o.Cancelled() {
			live = append(live, o)
		}
	}
	return live
}

func alreadyBookedErr() error {
	return &duffel.APIError{Status: 422, Type: "validation_error", Code: duffel.CodeAlreadyBooked}
}

func TestUnit_offerGoneRebooksIdenticalOffer(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "invalid_state_error", Code: "offer_expired"})
	e.converge(key, stFulfilled)
	v := e.view(key)
	if !strings.HasPrefix(v.DuffelOfferID, "off_tpe_1.s") || len(e.liveOrders()) != 1 {
		t.Fatalf("view %+v orders %d", v, len(e.liveOrders()))
	}
	if c := e.fd.Calls(); c[len(c)-1].OfferID != v.DuffelOfferID || c[len(c)-1].TotalAmount != "268.00" {
		t.Fatalf("booked call %+v", c[len(c)-1])
	}
}

func TestUnit_rebookRequiresIdenticalPrice(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(alreadyBookedErr())
	e.fd.SetPrice("off_tpe_1", "250.00") // the fresh search is cheaper: not identical
	e.converge(key, stCancelled)
	if len(e.fd.Orders()) != 0 || e.w.status(key) != EscrowRefunded || e.view(key).Failure != fOfferUnavailable {
		t.Fatalf("view %+v", e.view(key))
	}
}

// Two quotes from the same Duffel offer request: the second booking gets
// offer_request_already_booked, finds no order of its own, re-searches and
// books an identical fresh offer. One order per escrow order.
func TestUnit_secondQuoteOfSameOfferRequestRebooks(t *testing.T) {
	e := newUnit(t)
	k1 := e.pay(e.quote("off_tpe_1"))
	k2 := e.pay(e.quote("off_tpe_1"))
	e.converge(k1, stFulfilled)
	e.converge(k2, stFulfilled)
	v1, v2 := e.view(k1), e.view(k2)
	if len(e.liveOrders()) != 2 || v1.DuffelOfferID == v2.DuffelOfferID || v1.BookingReference == v2.BookingReference {
		t.Fatalf("v1 %+v v2 %+v orders %d", v1, v2, len(e.liveOrders()))
	}
}

func TestUnit_alreadyBookedByOurOwnOrderIsAdopted(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	// First call: outcome unknown, nothing created; the lookup clears the way.
	// Second call: our order is committed but Duffel answers already-booked.
	e.fd.FailNextCreate(&duffel.AmbiguousOrderError{Reason: "timeout"})
	e.fd.FailNextCreateAfterCommitWith(alreadyBookedErr())
	e.converge(key, stFulfilled)
	if v := e.view(key); len(e.ourOrders(key)) != 1 || e.w.sendCount("cancel") != 0 || len(e.fd.Orders()) != 1 || v.Rebooked || v.DuffelOfferID != "off_tpe_1" || e.fd.CreateCalls() != 2 {
		t.Fatalf("view %+v orders %d calls %d", v, len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

func TestUnit_airlineErrorWithoutOrderCancelsAfterLookup(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(airlineErr())
	e.mustPass()
	if e.state(key) != stBooking { // not straight to cancelling: one lookup decides
		t.Fatalf("state %s", e.state(key))
	}
	e.afterDelay()
	e.mustPass()
	if v := e.view(key); v.State != stCancelled || e.fd.CreateCalls() != 1 || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view %+v calls %d", v, e.fd.CreateCalls())
	}
}

func TestUnit_airlineErrorWithCommittedOrderIsAdopted(t *testing.T) {
	for name, err := range map[string]error{
		"ambiguous 502": airlineErr(),
		"plain 502":     &duffel.APIError{Status: 502, Type: "airline_error", Code: duffel.CodeAirlineInternal},
	} {
		t.Run(name, func(t *testing.T) {
			e := newUnit(t)
			key := e.pay(e.quote("off_tpe_1"))
			e.fd.FailNextCreateAfterCommitWith(err)
			_ = e.pass()
			e.afterDelay()
			e.mustPass()
			if v := e.view(key); v.State != stFulfilled || len(e.ourOrders(key)) != 1 || e.fd.CreateCalls() != 1 || e.w.sendCount("cancel") != 0 {
				t.Fatalf("view %+v orders %d", v, len(e.fd.Orders()))
			}
		})
	}
}

// Residual, documented: a committed order hidden behind a clean 4xx (which
// contradicts Duffel's API semantics) is treated as not created: the buyer is
// refunded and the order is left for manual reconciliation.
func TestUnit_committedOrderBehindClean4xxIsTheDocumentedResidual(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreateAfterCommitWith(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_phone_number"})
	e.mustPass()
	if v := e.view(key); v.State != stCancelled || len(e.ourOrders(key)) != 1 {
		t.Fatalf("view %+v", v)
	}
}

func TestUnit_airlineErrorInconclusiveEndsStuck(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(airlineErr())
	e.mustPass()
	e.fd.SetFindInconclusive(true)
	for i := 0; i < 28; i++ {
		e.clk.Advance(time.Minute)
		_ = e.pass()
	}
	if v := e.view(key); v.State != stStuck || e.fd.CreateCalls() != 1 || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view %+v calls %d", v, e.fd.CreateCalls())
	}
}

// A found order that was cancelled is not adopted.
func TestUnit_foundCancelledOrderIsNotAdopted(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpOrderCreated)
	_ = e.pass()
	ords := e.fd.Orders()
	if len(ords) != 1 {
		t.Fatalf("orders %d", len(ords))
	}
	if err := e.fd.CancelOrder(e.ctx, ords[0].ID); err != nil {
		t.Fatal(err)
	}
	e.restart()
	e.converge(key, stFulfilled)
	live := e.liveOrders()
	if len(live) != 1 || live[0].ID == ords[0].ID || e.view(key).BookingReference != live[0].BookingReference {
		t.Fatalf("live %+v view %+v", live, e.view(key))
	}
}

// already-booked on the re-searched offer: our create may have landed, so a
// lookup decides (here: adopted, no cancel).
func TestUnit_alreadyBookedAfterRebookIsLookedUp(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "invalid_state_error", Code: "offer_expired"})
	e.fd.FailNextCreateAfterCommitWith(alreadyBookedErr())
	e.converge(key, stFulfilled)
	if v := e.view(key); len(e.ourOrders(key)) != 1 || e.w.sendCount("cancel") != 0 || !strings.HasPrefix(v.DuffelOfferID, "off_tpe_1.s") {
		t.Fatalf("view %+v orders %d", v, len(e.ourOrders(key)))
	}
}

// Final wave M9: Duffel's order_creation_already_attempted means an earlier
// create may have landed: ambiguous (reconcile by lookup), never a clean
// cancel. Here the earlier create did land, so it is adopted, not refunded.
func TestUnit_orderCreationAlreadyAttemptedIsAmbiguous(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreateAfterCommitWith(&duffel.APIError{Status: 422, Type: "validation_error", Code: "order_creation_already_attempted"})
	_ = e.pass()
	if st := e.state(key); st != stBooking {
		t.Fatalf("state after order_creation_already_attempted = %s, want booking (reconciling)", st)
	}
	e.converge(key, stFulfilled)
	if len(e.fd.Orders()) != 1 || e.fd.CreateCalls() != 1 {
		t.Fatalf("orders=%d calls=%d", len(e.fd.Orders()), e.fd.CreateCalls())
	}
}

// arbiterRefund is Escrow.resolve(orderKey, false) by the arbiter: Disputed -> Refunded.
func (w *fakeWorld) arbiterRefund(key common.Hash) {
	w.mu.Lock()
	defer w.mu.Unlock()
	o := w.orders[key]
	if o.Status != EscrowDisputed {
		panic("cannot resolve")
	}
	o.Status = EscrowRefunded
}

// Final wave M6: a dispute the arbiter resolved with a refund leaves a booking
// nobody pays for: the Duffel order is cancelled (unpaid-booking path).
func TestUnit_disputeRefundedCancelsBooking(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.mustPass()
	e.w.dispute(key)
	e.w.arbiterRefund(key)
	e.clk.Advance(48 * time.Hour)
	if err := e.s.ReleaseOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	ords := e.fd.Orders()
	v := e.view(key)
	if v.State != stCancelled || v.Failure != fDisputeRefunded || len(ords) != 1 || !e.fd.Cancelled(ords[0].ID) {
		t.Fatalf("view %+v, orders %d", v, len(ords))
	}
}

// M6: when that Duffel cancel fails, the row is stuck and the sweep retries.
func TestUnit_disputeRefundedCancelRetriedBySweep(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.mustPass()
	e.w.dispute(key)
	e.w.arbiterRefund(key)
	e.dc.set(func(c *countingDuffel) { c.cancelFails = 1 })
	e.restart()
	e.clk.Advance(48 * time.Hour)
	_ = e.s.ReleaseOnce(e.ctx)
	if v := e.view(key); v.State != stStuck || v.Failure != fUnpaidCancelPending {
		t.Fatalf("view %+v", v)
	}
	e.clk.Advance(6 * time.Minute)
	if err := e.s.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	ord := e.fd.Orders()[0]
	if v := e.view(key); v.State != stCancelled || !e.fd.Cancelled(ord.ID) {
		t.Fatalf("after retry %+v", v)
	}
}

// Final wave M2: a fresh merchant database (no cursor, no quotes) starts its
// log cursor at head - confirmations instead of the deployment block: no
// order of its own can exist before its first quote.
func TestUnit_freshDatabaseStartsCursorAtHead(t *testing.T) {
	e := newUnit(t)
	// An order from before this database existed (another deployment's
	// database, say) sits below the head: it is not scanned.
	old := e.w.createOrder(e.vault, e.cfg.Merchant, common.Hash{0x43}, big.NewInt(5), e.w.now()+3600)
	e.w.mu.Lock()
	e.w.head = 3000
	e.w.mu.Unlock()
	if err := e.s.PollOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	cur, err := e.s.store.cursor(e.ctx)
	if err != nil || cur != 3000 {
		t.Fatalf("cursor=%d err=%v, want 3000 (head - 0 confirmations)", cur, err)
	}
	if _, err := e.s.store.order(e.ctx, old); err == nil {
		t.Fatal("an order below the starting head was ingested")
	}
	if !strings.Contains(e.logs.String(), "level=INFO") || !strings.Contains(e.logs.String(), "starting the order log cursor at the chain head") {
		t.Fatalf("no INFO about the cursor start:\n%s", e.logs.String())
	}
	// Orders after that are seen as usual.
	key := e.pay(e.quote("off_tpe_1"))
	e.mustPass()
	if e.state(key) != stFulfilled {
		t.Fatalf("state %s", e.state(key))
	}
}

// M2: an escrow order with no matching quote that is already Released or
// Refunded on chain when it is ingested (an old order of an earlier database)
// is recorded as ignored: no cancel, no ERROR, not stuck.
func TestUnit_unquotedSettledOrderIsIgnored(t *testing.T) {
	for _, st := range []EscrowStatus{EscrowRefunded, EscrowReleased} {
		t.Run(st.String(), func(t *testing.T) {
			e := newUnit(t)
			q := e.quote("off_tpe_1") // a quote exists: the cursor starts at the deployment block
			key := e.w.createOrder(e.vault, e.cfg.Merchant, common.Hash{0x42}, big.NewInt(5), q.Cart.FulfillBy)
			e.w.mu.Lock()
			e.w.orders[key].Status = st
			e.w.mu.Unlock()
			e.mustPass()
			v := e.view(key)
			if v.State != stCancelled || v.CancelTx != nil || e.w.sendCount("cancel") != 0 {
				t.Fatalf("view %+v", v)
			}
			if strings.Contains(e.logs.String(), "level=ERROR") {
				t.Fatalf("ERROR logged:\n%s", e.logs.String())
			}
		})
	}
}
