package aevumair

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// Fix round 2.

// newUnitAt is newUnit with the fake clock at start and offers dated
// relative to it (departure start+18 days, offer expiry start+48h).
func newUnitAt(t *testing.T, start time.Time) *unitEnv {
	t.Helper()
	o := unitOffer("off_tpe_1", "268.00", true)
	day := start.UTC().AddDate(0, 0, 18).Format("2006-01-02")
	o.Slices[0].LocalDepartAt, o.Slices[0].LocalArriveAt = day+"T08:30:00", day+"T12:45:00"
	o.ExpiresAt = start.Add(48 * time.Hour)
	w := newWorld(&clock{t: start})
	return newUnitOn(t, storetest.New(t).Pool(), w, duffel.NewFake([]duffel.Offer{o}), testMerchantKeyHex)
}

// 1: the core flow does not depend on the real date: a fake clock far in the
// past and far in the future both work.
func TestRound2_coreFlowIndependentOfRealTime(t *testing.T) {
	for name, start := range map[string]time.Time{
		"far past":   time.Date(2001, 3, 4, 5, 6, 7, 0, time.UTC),
		"far future": time.Date(2099, 6, 1, 12, 0, 0, 0, time.UTC),
	} {
		t.Run(name, func(t *testing.T) {
			e := newUnitAt(t, start)
			q := e.quote("off_tpe_1")
			key := e.pay(q)
			e.mustPass()
			if v := e.view(key); v.State != stFulfilled {
				t.Fatalf("view %+v", v)
			}
			e.clk.Advance(24*time.Hour + time.Second)
			if err := e.s.ReleaseOnce(e.ctx); err != nil {
				t.Fatal(err)
			}
			if v := e.view(key); v.State != stReleased {
				t.Fatalf("view %+v", v)
			}
			// A booking failure path too (refund + cancel), and the sweep.
			key2 := e.pay(e.quote("off_tpe_1"))
			e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_phone_number"})
			e.converge(key2, stCancelled)
			if err := e.s.SweepOnce(e.ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// 2: a failed Duffel cancel is retried by the sweep until it succeeds; each
// failure logs an ERROR with the booking reference.
func TestRound2_deadlineCancelRetriedBySweep(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.clk.Advance(31 * time.Minute)
	e.dc.set(func(c *countingDuffel) { c.cancelFails = 2 })
	e.restart()
	_ = e.pass()
	v := e.view(key)
	if v.State != stStuck || v.Failure != fDeadlineMissed || e.w.status(key) != EscrowRefunded {
		t.Fatalf("after refund %+v", v)
	}
	if err := e.s.SweepOnce(e.ctx); err != nil { // second failure
		t.Fatal(err)
	}
	if n := strings.Count(e.logs.String(), "Duffel cancel of an unpaid booking failed"); n != 1 ||
		!strings.Contains(e.logs.String(), "bookingReference=FAKE01") {
		t.Fatalf("failed-attempt ERROR logged %d times\n%s", n, e.logs.String())
	}
	if err := e.s.SweepOnce(e.ctx); err != nil { // inside the backoff: nothing
		t.Fatal(err)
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

// 2: the follow-up ends after 24 h with ONE final ERROR and a visible code.
func TestRound2_unpaidCancelGivesUpAfterWindow(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.clk.Advance(31 * time.Minute)
	e.w.refund(key) // the buyer refunded: the booking is unpaid
	e.dc.set(func(c *countingDuffel) { c.cancelFails = 1 << 20 })
	e.restart()
	_ = e.pass()
	e.w.mine()
	e.clk.Advance(10 * time.Second)
	_ = e.pass()
	if v := e.view(key); v.State != stStuck || v.Failure != fUnpaidCancelPending {
		t.Fatalf("view %+v", v)
	}
	for i := 0; i < 30; i++ {
		_ = e.s.SweepOnce(e.ctx)
		e.clk.Advance(time.Hour)
	}
	v := e.view(key)
	if v.State != stStuck || v.Failure != fManualCancel || v.FailureText == "" {
		t.Fatalf("view %+v", v)
	}
	if n := strings.Count(e.logs.String(), "manual reconciliation needed"); n != 1 {
		t.Fatalf("final ERROR logged %d times", n)
	}
}

// 2: an unpaid booking whose cancel fails is retried and ends cancelled.
func TestRound2_unpaidCancelRetriedThenCancelled(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.clk.Advance(31 * time.Minute)
	e.w.refund(key)
	e.dc.set(func(c *countingDuffel) { c.cancelFails = 1 })
	e.restart()
	_ = e.pass()
	e.w.mine()
	e.clk.Advance(10 * time.Second)
	_ = e.pass()
	if err := e.s.SweepOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	if v := e.view(key); v.State != stCancelled || v.Failure != fUnpaidCancelled || !e.fd.Cancelled(e.fd.Orders()[0].ID) {
		t.Fatalf("view %+v", v)
	}
}

// 3: the redactor is byte-safe around runes whose lower case has another
// byte length, case-insensitive, and covers the database password.
func TestRound2_redactorRunesAndDBPassword(t *testing.T) {
	cfg := testConfig(t, testMerchantKeyHex)
	cfg.DatabaseURL = "postgres://errand:hunter2-db-pass@db.internal:5432/errand"
	var buf syncBuffer
	log := cfg.RedactLogger(slog.New(slog.NewTextHandler(&buf, nil)))
	msgs := []string{
		"İİİ" + cfg.DuffelToken + "ẞẞ",
		"Ⱥ" + strings.ToUpper(cfg.DuffelToken) + "ı",
		"dsn postgres://errand:hunter2-db-pass@db",
		"key " + strings.ToUpper(testMerchantKeyHex),
	}
	for _, m := range msgs {
		log.Error(m, "err", errors.New(m), "s", m)
	}
	out := buf.String()
	for _, sec := range []string{"abc123secret", "ABC123SECRET", "hunter2-db-pass", testMerchantKeyHex[:20], strings.ToUpper(testMerchantKeyHex[:20])} {
		if strings.Contains(out, sec) {
			t.Fatalf("leaked %q:\n%s", sec, out)
		}
	}
	if !strings.Contains(out, "İİİ[REDACTED]ẞẞ") {
		t.Fatalf("runes around the secret mangled:\n%s", out)
	}
	if got := cfg.Redact("x hunter2-db-pass y"); got != "x [REDACTED] y" {
		t.Fatalf("Redact: %q", got)
	}
	if dbPassword("host=h user=u password='p w' dbname=d") != "p w" || dbPassword("host=h password=abc") != "abc" {
		t.Fatal("key=value DSN password")
	}
}

// 3: an order answer without id/reference is bounded by the give-up.
func TestRound2_orderWithoutReferenceIsBounded(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.dc.set(func(c *countingDuffel) { c.emptyOrders = true })
	terminal := func() bool { st := e.state(key); return st == stStuck || st == stCancelled }
	for i := 0; i < 40 && !terminal(); i++ {
		_ = e.pass()
		e.clk.Advance(time.Minute)
	}
	// Bounded: it ends refunded (via the create deadline when lookups are
	// conclusive, or the give-up when they are not), never loops forever.
	if v := e.view(key); !terminal() || e.w.status(key) != EscrowRefunded {
		t.Fatalf("view %+v", v)
	}
}

// 3: a normal read clears an earlier odd observation.
func TestRound2_normalReadClearsOddStatus(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.crashAt(fpBookedCommitted)
	_ = e.pass()
	e.w.mu.Lock()
	e.w.noneReads[key] = 1
	e.w.mu.Unlock()
	e.restart()
	_ = e.pass()
	if r, _ := e.s.store.order(e.ctx, key); r.OddStatus != "none" {
		t.Fatalf("odd not recorded: %q", r.OddStatus)
	}
	e.w.sendErr["markFulfilled"] = errors.New("rpc down") // stay booked after the normal read
	e.clk.Advance(10 * time.Second)
	_ = e.pass()
	if r, _ := e.s.store.order(e.ctx, key); r.Status != stBooked || r.OddStatus != "" || r.OddBlock != 0 {
		t.Fatalf("odd not cleared: %+v", r)
	}
}

// 3: a refund failing on transient errors logs ONE ERROR after 10 attempts.
func TestRound2_refundFailuresEscalateOnce(t *testing.T) {
	e := newUnit(t)
	key := e.pay(e.quote("off_tpe_1"))
	e.fd.FailNextCreate(&duffel.APIError{Status: 422, Type: "validation_error", Code: "invalid_phone_number"})
	for i := 0; i < 14; i++ {
		e.w.sendErr["cancel"] = errors.New("rpc down")
		_ = e.pass()
		e.clk.Advance(2 * time.Minute)
	}
	if e.state(key) != stCancelling {
		t.Fatalf("state %s", e.state(key))
	}
	if n := strings.Count(e.logs.String(), "refund keeps failing"); n != 1 {
		t.Fatalf("escalation logged %d times\n%s", n, e.logs.String())
	}
	e.converge(key, stCancelled)
}

// M6: a fulfilled row is not retried before its dispute window ends;
// disputed rows back off 10 min; a transient release error backs off.
func TestRound2_releaseScheduling(t *testing.T) {
	nextAt := func(e *unitEnv, key [32]byte) time.Time {
		var at time.Time
		if err := e.pool.QueryRow(e.ctx, `SELECT next_attempt_at FROM air_orders WHERE order_key = $1`, key[:]).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	t.Run("window", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.mustPass()
		if err := e.s.ReleaseOnce(e.ctx); err != nil {
			t.Fatal(err)
		}
		if at := nextAt(e, key); at.Sub(e.clk.Now()) < 23*time.Hour {
			t.Fatalf("next attempt %s, now %s", at, e.clk.Now())
		}
		rows, _ := e.s.store.ordersIn(e.ctx, e.clk.Now().Add(time.Hour), stFulfilled)
		if len(rows) != 0 {
			t.Fatal("row due inside the window")
		}
	})
	t.Run("disputed", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.mustPass()
		e.w.dispute(key)
		e.clk.Advance(25 * time.Hour)
		_ = e.s.ReleaseOnce(e.ctx)
		if d := nextAt(e, key).Sub(e.clk.Now()); d != 10*time.Minute {
			t.Fatalf("disputed backoff %s", d)
		}
	})
	t.Run("transient release error", func(t *testing.T) {
		e := newUnit(t)
		key := e.pay(e.quote("off_tpe_1"))
		e.mustPass()
		e.clk.Advance(25 * time.Hour)
		e.w.sendErr["release"] = errors.New("rpc down")
		if err := e.s.ReleaseOnce(e.ctx); err == nil {
			t.Fatal("no error")
		}
		if !nextAt(e, key).After(e.clk.Now()) || e.state(key) != stFulfilled {
			t.Fatal("no backoff after a transient release error")
		}
	})
}
