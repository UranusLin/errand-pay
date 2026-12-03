package aevumair

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// Fix round 1 (review of S1-S14): one test per bug / ruling.

// I1: a re-search that fails with a clean 4xx (e.g. a same-day flight whose
// date is now in the past) is "no match": the row is refunded, not stuck in
// booking. Also R-c: already-booked on the first-ever call needs no lookup.
func TestFix_I1_reSearch4xxIsNoMatch(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.dc.failSearches(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_date"})
	e.fd.FailNextCreate(alreadyBookedErr())
	e.mustPass()
	v := e.view(key)
	if v.State != stCancelled || v.Failure != fOfferUnavailable || e.fd.CreateCalls() != 1 || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view %+v calls %d", v, e.fd.CreateCalls())
	}
	if n := e.dc.finds.Load(); n != 0 {
		t.Fatalf("%d lookups for an already-booked first call", n)
	}
}

// I1: give-up is checked before the re-search, so a pending re-search near
// the deadline ends cancelled (conclusive lookup: not unresolved).
func TestFix_I1_giveUpBeforeReSearch(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.AmbiguousOrderError{Reason: "timeout"}) // call 1: unknown, nothing created
	_ = e.pass()
	e.afterDelay()
	e.fd.FailNextCreate(alreadyBookedErr()) // call 2 (after a conclusive lookup)
	_ = e.pass()
	if v := e.view(key); v.State != stBooking || v.Failure != fRebooking {
		t.Fatalf("setup %+v", v)
	}
	e.dc.failSearches(errors.New("must not search"))
	e.clk.Advance(25 * time.Minute)
	_ = e.pass()
	if v := e.view(key); v.State != stCancelled || v.Failure != fOfferUnavailable || e.fd.CreateCalls() != 2 {
		t.Fatalf("view %+v", v)
	}
}

// I2: None from a lagging node for an order we learned from a confirmed log
// is transient: the booking proceeds and a paid booking is never cancelled.
func TestFix_I2_transientNoneIsNotTerminal(t *testing.T) {
	t.Run("booked", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.crashAt(fpBookedCommitted)
		_ = e.pass()
		e.w.mu.Lock()
		e.w.noneReads[key] = 2
		e.w.mu.Unlock()
		e.restart()
		e.converge(key, stFulfilled)
		if ords := e.fd.Orders(); len(ords) != 1 || e.fd.Cancelled(ords[0].ID) {
			t.Fatal("paid booking cancelled")
		}
	})
	t.Run("funded", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.w.mu.Lock()
		e.w.noneReads[key] = 3
		e.w.mu.Unlock()
		e.converge(key, stFulfilled)
		if len(e.ourOrders(key)) != 1 {
			t.Fatal("orders")
		}
	})
}

// I3: markFulfilled at exactly fulfillBy is allowed by the contract (only >
// reverts): fulfilled, Duffel booking kept.
func TestFix_I3_markFulfilledAtExactlyFulfillBy(t *testing.T) {
	e := newUnit(t)
	q := e.quote("off_tpe_1")
	key := e.pay(q)
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	head, _ := e.ch.Head(e.ctx)
	e.clk.Advance(time.Duration(q.Cart.FulfillBy-head.Time) * time.Second)
	e.restart()
	e.mustPass()
	if v := e.view(key); v.State != stFulfilled || e.fd.Cancelled(e.fd.Orders()[0].ID) {
		t.Fatalf("view %+v", v)
	}
}

// I3: deadline missed -> cancelling; the Duffel booking is NOT cancelled
// before the escrow is seen refunded. A pending markFulfilled that mines
// meanwhile turns the row fulfilled and keeps the booking.
func TestFix_I3_lateMarkFulfilledWinsOverRefund(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.clk.Advance(31 * time.Minute)
	e.w.sendErr["cancel"] = errors.New("rpc down")
	e.restart()
	_ = e.pass()
	if v := e.view(key); v.State != stCancelling || v.Failure != fDeadlineMissed {
		t.Fatalf("setup %+v", v)
	}
	ord := e.fd.Orders()[0]
	if e.fd.Cancelled(ord.ID) {
		t.Fatal("Duffel booking cancelled before the escrow was refunded")
	}
	// The timed-out markFulfilled mines (it was sent before fulfillBy).
	e.w.mu.Lock()
	o := e.w.orders[key]
	o.Status, o.FulfilledAt, o.ProofHash = EscrowFulfilled, o.FulfillBy, crypto.Keccak256Hash([]byte(ord.BookingReference))
	e.w.mu.Unlock()
	e.clk.Advance(10 * time.Second) // past the failed cancel's backoff
	e.mustPass()
	if v := e.view(key); v.State != stFulfilled || e.fd.Cancelled(ord.ID) || e.w.sendCount("cancel") != 0 {
		t.Fatalf("view %+v", v)
	}
}

// I4: an order that surfaces after an unknown-outcome give-up is cancelled
// by the sweep; a conclusive not-found resolves the row.
func TestFix_I4_sweepCancelsSurfacedOrder(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreateAfterCommit(errors.New("timeout")) // order exists, outcome unknown
	e.fd.SetFindInconclusive(true)
	for i := 0; i < 28 && e.state(key) != stStuck; i++ {
		e.clk.Advance(time.Minute)
		_ = e.pass()
	}
	v := e.view(key)
	if v.State != stStuck || v.Failure != fUnknownRefunded || e.w.status(key) != EscrowRefunded {
		t.Fatalf("setup %+v", v)
	}
	errsBefore := strings.Count(e.logs.String(), "level=ERROR")
	if err := e.s.SweepOnce(e.ctx); err != nil { // still inconclusive: nothing happens
		t.Fatal(err)
	}
	e.fd.SetFindInconclusive(false)
	e.clk.Advance(6 * time.Minute) // past the sweep's backoff
	if err := e.s.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	ord := e.fd.Orders()[0]
	if v := e.view(key); v.State != stCancelled || !e.fd.Cancelled(ord.ID) || v.BookingReference != ord.BookingReference {
		t.Fatalf("after sweep %+v cancelled=%t", v, e.fd.Cancelled(ord.ID))
	}
	if n := strings.Count(e.logs.String(), "level=ERROR") - errsBefore; n != 1 {
		t.Fatalf("sweep logged %d errors", n)
	}
	if err := e.s.SweepOnce(e.ctx); err != nil || strings.Count(e.logs.String(), "level=ERROR")-errsBefore != 1 {
		t.Fatal("resolved row swept again")
	}
}

func TestFix_I4_sweepResolvesNotFound(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpCreateAuthorised) // a call was authorised, never made
	_ = e.pass()
	e.fd.SetFindInconclusive(true)
	e.restart()
	for i := 0; i < 28 && e.state(key) != stStuck; i++ {
		e.clk.Advance(time.Minute)
		_ = e.pass()
	}
	e.fd.SetFindInconclusive(false)
	if err := e.s.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if v := e.view(key); v.State != stCancelled || len(e.fd.Orders()) != 0 {
		t.Fatalf("view %+v", v)
	}
}

// R-a: the create guard does not depend on the instance lock. A stale read
// cannot re-open it, and two workers with the same key on one database
// (no advisory lock) never both reach CreateOrder for a row.
func TestFix_Ra_staleReadCannotReopenCreateGuard(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpCreateAuthorised) // create_calls = 1, no order
	_ = e.pass()
	r, err := e.s.store.order(e.ctx, key)
	if err != nil || r.CreateCalls != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	// Worker A: conclusive not-found, clears, authorises call 2.
	if err := e.s.store.updateCalls(e.ctx, key, 1, `lookup_clear = true`); err != nil {
		t.Fatal(err)
	}
	if err := e.s.store.authoriseCreate(e.ctx, key); err != nil {
		t.Fatal(err)
	}
	// Worker B acts on its stale read (create_calls = 1).
	if err := e.s.store.updateCalls(e.ctx, key, r.CreateCalls, `lookup_clear = true`); !errors.Is(err, errConflict) {
		t.Fatalf("stale clear: %v", err)
	}
	if err := e.s.store.authoriseCreate(e.ctx, key); !errors.Is(err, errConflict) {
		t.Fatalf("second authorise: %v", err)
	}
}

func TestFix_Ra_twoWorkersNoLockOneOrderEach(t *testing.T) {
	e := newUnit(t, unitOffer("off_tpe_1", "268.00", true))
	e.fd.AllowDoubleBooking(true) // a double booking would be observable
	var keys []common.Hash
	for i := 0; i < 4; i++ {
		keys = append(keys, e.pay(e.quote("off_tpe_1")))
	}
	e.fd.FailNextCreateAfterCommit(errors.New("timeout"))
	a, b := e.s, e.newService()
	for round := 0; round < 30; round++ {
		var wg sync.WaitGroup
		for _, s := range []*Service{a, b} {
			wg.Add(1)
			go func(s *Service) {
				defer wg.Done()
				_ = s.FulfilOnce(e.ctx)
			}(s)
		}
		wg.Wait()
		e.clk.Advance(10 * time.Second)
	}
	for _, k := range keys {
		if n := len(e.fd.OrdersByIdempotencyKey(idempotencyKey(k))); n != 1 {
			t.Fatalf("order %s: %d Duffel orders", k.Hex(), n)
		}
		if st := e.state(k); st != stFulfilled {
			t.Fatalf("order %s: %s", k.Hex(), st)
		}
	}
}

// R-c: the three skip cases make no lookup; the other cases still look up.
func TestFix_Rc_lookupSkippedOnlyWhenProvablyUnneeded(t *testing.T) {
	t.Run("never called", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.crashAt(fpBookingCommitted)
		_ = e.pass()
		e.restart()
		e.mustPass()
		if e.state(key) != stFulfilled || e.dc.finds.Load() != 0 {
			t.Fatalf("state %s finds %d", e.state(key), e.dc.finds.Load())
		}
	})
	t.Run("definite rejection", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.fd.FailNextCreate(&duffel.APIError{Status: 429, Code: "rate_limit_exceeded"})
		_ = e.pass()
		e.restart()
		e.converge(key, stFulfilled)
		if e.dc.finds.Load() != 0 {
			t.Fatalf("finds %d", e.dc.finds.Load())
		}
	})
	t.Run("unknown outcome still looks up", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.fd.FailNextCreateAfterCommit(errors.New("timeout"))
		e.converge(key, stFulfilled)
		if e.dc.finds.Load() == 0 || len(e.ourOrders(key)) != 1 {
			t.Fatalf("finds %d", e.dc.finds.Load())
		}
	})
	t.Run("restart after an authorised call still looks up", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.crashAt(fpCreateAuthorised)
		_ = e.pass()
		e.restart()
		e.converge(key, stFulfilled)
		if e.dc.finds.Load() == 0 {
			t.Fatal("no lookup")
		}
	})
}

// M2: already-booked on a later call waits AIR_RECONCILE_DELAY before the
// lookup (an earlier ambiguous order may not be listed yet).
func TestFix_M2_alreadyBookedOnLaterCallWaitsDelay(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.AmbiguousOrderError{Reason: "timeout"})
	_ = e.pass()
	e.afterDelay()
	e.fd.FailNextCreate(alreadyBookedErr())
	_ = e.pass()
	finds := e.dc.finds.Load()
	e.clk.Advance(e.cfg.ReconcileDelay / 2)
	_ = e.pass()
	if e.dc.finds.Load() != finds || e.state(key) != stBooking {
		t.Fatal("looked up inside the reconcile delay")
	}
	e.converge(key, stFulfilled)
	if v := e.view(key); !v.Rebooked || len(e.ourOrders(key)) != 1 {
		t.Fatalf("view %+v", v)
	}
}

// M3: a cancelled order listed before a live one with the same key does not
// hide the live one: it is adopted.
func TestFix_M3_cancelledThenLiveListingAdoptsLive(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpOrderCreated) // order A is live
	_ = e.pass()
	e.fd.AllowDoubleBooking(true)
	b, err := e.fd.CreateOrder(e.ctx, duffel.OrderRequest{
		OfferID: "off_tpe_1", Passengers: e.s.passengers([]string{"pas_1"}), TotalAmount: "268.00", Currency: "USD",
		IdempotencyKey: idempotencyKey(key),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.fd.CancelOrder(e.ctx, b.ID); err != nil { // newest match is cancelled
		t.Fatal(err)
	}
	e.restart()
	e.converge(key, stFulfilled)
	if v := e.view(key); v.BookingReference != "FAKE01" {
		t.Fatalf("adopted %s, want the live FAKE01", v.BookingReference)
	}
}

// M4: a re-search hit identical in flight number, departure and price but
// different in another item field (arrival, stops) is rejected.
func TestFix_M4_reSearchComparesEveryItemField(t *testing.T) {
	for name, mut := range map[string]func(o *duffel.Offer){
		"arrival": func(o *duffel.Offer) { o.Slices[0].LocalArriveAt = "2026-12-20T13:45:00" },
		"stops":   func(o *duffel.Offer) { o.Slices[0].Stops = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			alt := unitOffer("off_alt", "268.00", true)
			mut(&alt)
			e := newUnit(t, unitOffer("off_tpe_1", "268.00", true), alt)
			key := e.pay(e.quote("off_tpe_1"))
			e.fd.Expire("off_tpe_1")
			e.converge(key, stCancelled)
			if v := e.view(key); v.Failure != fOfferUnavailable || len(e.fd.Orders()) != 0 {
				t.Fatalf("view %+v", v)
			}
		})
	}
	t.Run("identical alternative is booked", func(t *testing.T) {
		e := newUnit(t, unitOffer("off_tpe_1", "268.00", true), unitOffer("off_alt", "268.00", true))
		key := e.pay(e.quote("off_tpe_1"))
		e.fd.Expire("off_tpe_1")
		e.converge(key, stFulfilled)
		if v := e.view(key); !v.Rebooked || v.QuotedOfferID != "off_tpe_1" || !strings.HasPrefix(v.DuffelOfferID, "off_alt.s") {
			t.Fatalf("view %+v", v)
		}
	})
}

// M5: the public failure is a code with a fixed sentence, never raw text.
func TestFix_M5_failureIsACode(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_phone_number", Message: "internal detail xyz"})
	e.converge(key, stCancelled)
	v := e.view(key)
	if v.Failure != fBookingFailed || v.FailureText == "" || strings.Contains(v.FailureText, "xyz") || strings.Contains(v.FailureText, "phone") {
		t.Fatalf("view %+v", v)
	}
	for code := range failureTexts {
		if failureText(code) == "" {
			t.Fatalf("no text for %s", code)
		}
	}
}

// M10: the Duffel token reaches a real duffel.New client (the test server
// sees it) and never reaches the log, including on upstream errors.
func TestLogs_realClientTokenNotLogged(t *testing.T) {
	const token = "duffel_test_SECRETTOKENVALUE123"
	var sawToken atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), token) {
			sawToken.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"errors":[{"type":"api_error","code":"internal_server_error","title":"boom","message":"Authorization: Bearer ` + token + `"}],"meta":{"status":500}}`))
	}))
	t.Cleanup(srv.Close)
	dc, err := duffel.New(token, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := newUnit(t)
	e.cfg.DuffelToken = token
	s, err := New(Deps{
		Config: e.cfg, DB: e.pool, Duffel: dc, Chain: e.ch, Now: e.clk.Now,
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	u := httpServer(t, s)
	_ = do(t, "POST", u+"/air/search", searchBody(nil))
	_ = do(t, "POST", u+"/air/quote", quoteBody("off_x", e.vault))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = s.SweepOnce(ctx)
	s.logStartup()
	if !sawToken.Load() {
		t.Fatal("token never reached the HTTP client: the test proves nothing")
	}
	if strings.Contains(e.logs.String(), "SECRETTOKEN") {
		t.Fatalf("token in log:\n%s", e.logs.String())
	}
}
