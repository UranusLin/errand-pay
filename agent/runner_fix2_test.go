package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// ---- item 1: write-ahead payment intent --------------------------------------------------

func TestFix2_crashAfterRelayAcceptedBeforeStep(t *testing.T) {
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), quote("Aevum Air", "off_a2"), pay("q_off_a1")})
	shortWait(h)
	twoOffers(h)
	h.relay.outcome = func(int, vaultops.SessionOpRequest) string { return "hold:paid" }
	accepted := make(chan struct{})
	h.relay.afterAccept = func(ctx context.Context) error { close(accepted); <-ctx.Done(); return ctx.Err() }
	h.start()
	<-accepted
	h.restart([]step{pay("q_off_a2"), finish("gave_up")}) // the process "crashes" before the submitted step
	h.relay.afterAccept = nil
	pays := h.payloads(agent.StepPayment)
	if len(pays) != 1 || pays[0]["status"] != "submitting" || pays[0]["idempotencyKey"] == "" || pays[0]["attempt"] != float64(1) {
		t.Fatalf("write-ahead step = %v", pays)
	}
	if err := h.svc.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wait()
	if b := lastResult(t, h.model, 1); !b.IsError || !strings.Contains(b.Text, "payment_in_flight") {
		t.Fatalf("pay(B) after restart = %s", b.Text)
	}
	if calls, _ := h.relay.count(); calls != 1 {
		t.Fatalf("relay submissions = %d, want 1", calls)
	}
}

func TestFix2_crashBeforeRelayReceivedResolvesNotSubmitted(t *testing.T) {
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), quote("Aevum Air", "off_a2"), pay("q_off_a1")})
	twoOffers(h)
	bookedOrders(h.a)
	entered := make(chan struct{})
	h.relay.beforeAccept = func(ctx context.Context) error { close(entered); <-ctx.Done(); return ctx.Err() }
	h.start()
	<-entered
	h.restart([]step{pay("q_off_a2"), orderOf(), finish("booked")})
	h.relay.beforeAccept = nil
	if err := h.svc.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wait()
	h.wantStatus(agent.StatusSucceeded)
	if calls, _ := h.relay.count(); calls != 1 {
		t.Fatalf("relay submissions = %d, want 1 (B only)", calls)
	}
	var statuses []string
	for _, p := range h.payloads(agent.StepPayment) {
		statuses = append(statuses, fmt.Sprint(p["quoteId"], ":", p["status"]))
	}
	want := "q_off_a1:submitting q_off_a1:not_submitted q_off_a2:submitting q_off_a2:submitted q_off_a2:paid"
	if strings.Join(statuses, " ") != want {
		t.Fatalf("payment steps = %v", statuses)
	}
}

// ---- item 3: every run-ending cap carries the payment note --------------------------------

func TestFix2_overSearchAfterPaymentNamesIt(t *testing.T) {
	steps := []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1")}
	for range 9 {
		steps = append(steps, search("Aevum Air"))
	}
	h := newRunHarness(t, steps)
	h.start()
	h.wait()
	tk := h.wantStatus(agent.StatusFailed)
	// Searches 7, 8 and 9 (calls 9, 10, 11) get search_limit; the 10th search (call 12) ends the run.
	for _, i := range []int{9, 10, 11} {
		if b := lastResult(t, h.model, i); !b.IsError || !strings.Contains(b.Text, "search_limit") {
			t.Fatalf("call %d = %s", i, b.Text)
		}
	}
	if n := len(h.model.Requests()); n != 12 {
		t.Fatalf("requests = %d", n)
	}
	if !strings.Contains(tk.Failure, "6 flight searches") || !paidNote.MatchString(tk.Failure) {
		t.Fatalf("failure = %q", tk.Failure)
	}
}

// ---- item 4: recoverRun cannot re-panic -----------------------------------------------------

type statusPanicStore struct{ *agent.Store }

func (statusPanicStore) SetStatus(context.Context, uuid.UUID, agent.Status, string, ...[]byte) error {
	panic("store exploded")
}

func TestFix2_recoverRunSurvivesItsOwnPanic(t *testing.T) {
	h := newRunHarness(t, []step{panicStep})
	h.deps.Runner.Store = statusPanicStore{h.st}
	h.svc = h.newService()
	h.start()
	h.wait() // the process is still alive
	if !strings.Contains(h.logs.String(), "agent run recovery failed") {
		t.Fatalf("logs = %s", h.logs.String())
	}
}

// ---- restart cap: consecutive no-progress resumes only ---------------------------------------

func seed(t *testing.T, h *runHarness, kind agent.StepKind, payload map[string]any) {
	t.Helper()
	if _, err := h.st.AppendStep(context.Background(), h.id, kind, payload); err != nil {
		t.Fatal(err)
	}
}

func TestFix2_restartCapCountsOnlyNoProgress(t *testing.T) {
	t.Run("deploy restarts with progress keep running", func(t *testing.T) {
		h := newRunHarness(t, []step{finish("gave_up")})
		seed(t, h, agent.StepStatus, map[string]any{"event": "run_started"})
		for range 3 {
			seed(t, h, agent.StepStatus, map[string]any{"event": "resumed"})
			seed(t, h, agent.StepThought, map[string]any{"turn": 1, "text": "x"})
		}
		h.start()
		h.wait()
		tk := h.wantStatus(agent.StatusFailed)
		if !strings.Contains(tk.Failure, "gave up") {
			t.Fatalf("failure = %q", tk.Failure)
		}
	})
	t.Run("crash loop fails with the payment note", func(t *testing.T) {
		h := newRunHarness(t, []step{finish("gave_up")})
		seed(t, h, agent.StepStatus, map[string]any{"event": "run_started"})
		key := "0x" + strings.Repeat("ab", 32)
		seed(t, h, agent.StepPayment, map[string]any{"quoteId": "q1", "merchant": "Aevum Air", "status": "paid", "orderKey": key, "attempt": 1})
		for range 3 {
			seed(t, h, agent.StepStatus, map[string]any{"event": "resumed"})
		}
		h.start()
		h.wait()
		tk := h.wantStatus(agent.StatusFailed)
		if !strings.Contains(tk.Failure, "restarted") || !strings.HasSuffix(tk.Failure, "; a payment was made (order "+key+"): check the order") {
			t.Fatalf("failure = %q", tk.Failure)
		}
		if p := terminalPayment(t, h); p["state"] != "paid" || p["orderKey"] != key {
			t.Fatalf("terminal payment = %v", p)
		}
	})
	t.Run("restarts while parked on an approval are progress", func(t *testing.T) {
		// Prelive wave F1: a run parked on the owner's approval writes no
		// steps, so deploy restarts while it waits must not trip the cap.
		h := newRunHarness(t, []step{finish("gave_up")})
		seed(t, h, agent.StepStatus, map[string]any{"event": "run_started"})
		relay := uuid.New().String()
		seed(t, h, agent.StepPayment, map[string]any{"quoteId": "q1", "merchant": "Aevum Air", "status": "needs_approval", "approvalId": 7, "relayTxId": relay, "attempt": 1})
		for range 3 {
			seed(t, h, agent.StepStatus, map[string]any{"event": "resumed"})
		}
		h.start()
		h.wait()
		tk := h.wantStatus(agent.StatusFailed)
		if strings.Contains(tk.Failure, "restarted") || !strings.Contains(tk.Failure, "gave up") {
			t.Fatalf("failure = %q (a parked run must not be stopped by the restart cap)", tk.Failure)
		}
	})
}

// ---- failure-text contract ------------------------------------------------------------------

var (
	paidNote     = regexp.MustCompile(`; a payment was made \(order 0x[0-9a-f]{64}\): check the order$`)
	inFlightNote = regexp.MustCompile(`; a payment is in flight \(relay tx [0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\): check it before paying again$`)
	// inFlightPendingNote is the same text before a relay row is known.
	inFlightPendingNote = regexp.MustCompile(`; a payment is in flight \(relay tx pending\): check it before paying again$`)
)

func terminalPayment(t *testing.T, h *runHarness) map[string]any {
	t.Helper()
	sts := h.payloads(agent.StepStatus)
	last := sts[len(sts)-1]
	p, _ := last["payment"].(map[string]any)
	return p
}

func TestFix2_failureTextContract(t *testing.T) {
	t.Run("in flight", func(t *testing.T) {
		h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), panicStep})
		shortWait(h)
		h.relay.outcome = func(int, vaultops.SessionOpRequest) string { return "hold:paid" }
		h.start()
		h.wait()
		tk := h.wantStatus(agent.StatusFailed)
		if !inFlightNote.MatchString(tk.Failure) {
			t.Fatalf("failure = %q", tk.Failure)
		}
		relay := h.payloads(agent.StepPayment)[1]["relayTxId"]
		if p := terminalPayment(t, h); p["state"] != "in_flight" || p["relayTxId"] != relay {
			t.Fatalf("terminal payment = %v", p)
		}
	})
	t.Run("paid", func(t *testing.T) {
		steps := []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1")}
		h := newRunHarness(t, append(steps, budgets(20)...), withLimits(agent.Limits{MaxTurns: 3}))
		h.start()
		h.wait()
		tk := h.wantStatus(agent.StatusFailed)
		if !paidNote.MatchString(tk.Failure) {
			t.Fatalf("failure = %q", tk.Failure)
		}
		if p := terminalPayment(t, h); p["state"] != "paid" || !strings.HasPrefix(fmt.Sprint(p["orderKey"]), "0x") {
			t.Fatalf("terminal payment = %v", p)
		}
	})
}

// ---- resume summary shows the latest price ---------------------------------------------------

func TestFix2_resumeSummaryLatestPrice(t *testing.T) {
	b := newBlocker()
	var h *runHarness
	h = newRunHarness(t, []step{search("Aevum Air"), func(r agent.ModelRequest) (agent.ModelResponse, error) {
		h.a.items = []commerce.FlightItem{flight("off_a1", "110.00")}
		return search("Aevum Air")(r)
	}, b.step})
	h.a.items = []commerce.FlightItem{flight("off_a1", "105.00")}
	h.start()
	<-b.entered
	go func() { time.Sleep(50 * time.Millisecond); close(b.release) }()
	h.restart([]step{finish("gave_up")})
	if err := h.svc.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wait()
	txt := h.model.Requests()[0].Messages[0].Content[0].Text
	if !strings.Contains(txt, `Offer "off_a1" from "Aevum Air": ZZ101, $110.00`) || strings.Contains(txt, "$105.00") {
		t.Fatalf("summary = %q", txt)
	}
}

// ---- close vs finish(booked): deterministic ordering -------------------------------------------

func TestFix2_closeDuringFinishKeepsBooking(t *testing.T) {
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), orderOf(), finish("booked")})
	bookedOrders(h.a)
	h.deps.Runner.Timing.CancelWait = 5 * time.Second
	h.svc = h.newService()
	watch(t, h)
	// The close arrives after finish(booked) was decided and before the status is written.
	agent.SetBeforeFinishWrite(func(ctx context.Context) {
		h.events.publish(store.Event{Name: "TaskClosed", Vault: &runVault, Payload: json.RawMessage(`{"taskId":"` + h.chain.Hex() + `"}`)})
		<-ctx.Done() // the watcher has cancelled the run
	})
	t.Cleanup(func() { agent.SetBeforeFinishWrite(nil) })
	waitFor(t, "terminal", func() bool { return h.task().Status.Terminal() })
	h.wait()
	time.Sleep(50 * time.Millisecond) // let the watcher's cancel write land (it must lose)
	tk := h.wantStatus(agent.StatusSucceeded)
	if len(tk.Result) == 0 {
		t.Fatal("result missing")
	}
	// The losing cancel (the run had paid) leaves no terminal step behind.
	if n := h.countEvent("cancelled"); n != 0 {
		t.Fatalf("%d cancelled steps on a succeeded task: %v", n, h.kinds())
	}
}

func TestFix2_closeBeforeFinishLeavesNoResult(t *testing.T) {
	var h *runHarness
	closing := func(r agent.ModelRequest) (agent.ModelResponse, error) {
		h.events.publish(store.Event{Name: "TaskClosed", Vault: &runVault, Payload: json.RawMessage(`{"taskId":"` + h.chain.Hex() + `"}`)})
		waitFor(t, "cancelled", func() bool { return h.task().Status == agent.StatusCancelled })
		return finish("booked")(r)
	}
	h = newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), orderOf(), closing})
	bookedOrders(h.a)
	h.deps.Runner.Timing.CancelWait = 100 * time.Millisecond
	h.svc = h.newService()
	watch(t, h)
	waitFor(t, "cancelled", func() bool { return h.task().Status == agent.StatusCancelled })
	h.wait()
	tk := h.wantStatus(agent.StatusCancelled)
	if len(tk.Result) != 0 {
		t.Fatalf("result on a cancelled task: %s", tk.Result)
	}
}
