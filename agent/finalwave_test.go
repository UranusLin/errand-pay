package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// terminalStatus returns the last status step's payload.
func (h *runHarness) terminalStatus() map[string]any {
	h.t.Helper()
	sts := h.payloads(agent.StepStatus)
	if len(sts) == 0 {
		h.t.Fatal("no status steps")
	}
	return sts[len(sts)-1]
}

func (h *runHarness) countEvent(event string) int {
	n := 0
	for _, p := range h.payloads(agent.StepStatus) {
		if p["event"] == event {
			n++
		}
	}
	return n
}

// Final wave G3: an owner cancel while the payment is in flight (relay row
// queued, not mined) keeps the payment fact: the terminal status step
// carries it and the failure text links it.
func TestFinal_cancelDuringPayKeepsPaymentFact(t *testing.T) {
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1")})
	h.relay.outcome = func(int, vaultops.SessionOpRequest) string { return "hold:paid" }
	h.start()
	var relayID string
	waitFor(t, "payment submitted", func() bool {
		for _, p := range h.payloads(agent.StepPayment) {
			if p["status"] == "submitted" {
				relayID, _ = p["relayTxId"].(string)
				return true
			}
		}
		return false
	})
	if err := h.svc.Cancel(context.Background(), ownerA, h.id); err != nil {
		t.Fatal(err)
	}
	h.wait()
	tk := h.wantStatus(agent.StatusCancelled)
	want := fmt.Sprintf("cancelled by the owner; a payment is in flight (relay tx %s): check it before paying again", relayID)
	if _, err := uuid.Parse(relayID); err != nil || tk.Failure != want {
		t.Fatalf("failure = %q, want %q", tk.Failure, want)
	}
	last := h.terminalStatus()
	pay, _ := last["payment"].(map[string]any)
	if last["event"] != "cancelled" || last["message"] != want || pay["state"] != "in_flight" || pay["relayTxId"] != relayID {
		t.Fatalf("terminal status step = %v", last)
	}
	if n := h.countEvent("cancelled"); n != 1 {
		t.Fatalf("%d cancelled steps", n)
	}
}

// G3: a cancel while parked on the owner's approval names the approval and
// says how to release the reserved budget.
func TestFinal_cancelWhileParkedNamesApproval(t *testing.T) {
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_big"), pay("q_off_big")})
	h.a.items = []commerce.FlightItem{flight("off_big", "180.00")}
	h.start()
	waitFor(t, "parked", func() bool { return h.task().Status == agent.StatusWaitingApproval })
	if err := h.svc.Cancel(context.Background(), ownerA, h.id); err != nil {
		t.Fatal(err)
	}
	h.wait()
	tk := h.wantStatus(agent.StatusCancelled)
	var relayID string
	for _, p := range h.payloads(agent.StepPayment) {
		if p["status"] == "needs_approval" {
			relayID, _ = p["relayTxId"].(string)
		}
	}
	want := fmt.Sprintf("cancelled by the owner; a payment is waiting for approval (approval 1, relay tx %s). "+
		"Reject it from the Approvals page to release the reserved budget.", relayID)
	if tk.Failure != want {
		t.Fatalf("failure = %q\nwant      %q", tk.Failure, want)
	}
	last := h.terminalStatus()
	pay, _ := last["payment"].(map[string]any)
	if last["event"] != "cancelled" || pay["state"] != "needs_approval" || pay["approvalId"] != float64(1) || pay["relayTxId"] != relayID {
		t.Fatalf("terminal status step = %v", last)
	}
}

// G3: a close on chain after a paid payment keeps the order.
func TestFinal_closeOnChainAfterPaymentKeepsOrder(t *testing.T) {
	b := newBlocker()
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), b.step})
	watch(t, h) // the resync starts the signed task
	<-b.entered
	go func() { time.Sleep(20 * time.Millisecond); close(b.release) }()
	h.events.publish(store.Event{Name: "TaskClosed", Vault: &runVault, Payload: json.RawMessage(`{"taskId":"` + h.chain.Hex() + `"}`)})
	waitFor(t, "cancelled", func() bool { return h.task().Status == agent.StatusCancelled })
	h.wait()
	tk := h.wantStatus(agent.StatusCancelled)
	var key string
	for _, p := range h.payloads(agent.StepPayment) {
		if p["status"] == "paid" {
			key, _ = p["orderKey"].(string)
		}
	}
	want := "the owner closed the task on chain; a payment was made (order " + key + "): check the order"
	if len(key) != 66 || tk.Failure != want {
		t.Fatalf("failure = %q, want %q", tk.Failure, want)
	}
	last := h.terminalStatus()
	pay, _ := last["payment"].(map[string]any)
	if last["event"] != "cancelled" || pay["state"] != "paid" || !strings.EqualFold(fmt.Sprint(pay["orderKey"]), key) {
		t.Fatalf("terminal status step = %v", last)
	}
}

// G3: without a payment a cancel is unchanged: the fixed text, no status step.
func TestFinal_cancelWithoutPaymentUnchanged(t *testing.T) {
	b := newBlocker()
	h := newRunHarness(t, []step{b.step})
	h.start()
	<-b.entered
	go func() { time.Sleep(20 * time.Millisecond); close(b.release) }()
	if err := h.svc.Cancel(context.Background(), ownerA, h.id); err != nil {
		t.Fatal(err)
	}
	h.wait()
	tk := h.wantStatus(agent.StatusCancelled)
	if tk.Failure != "cancelled by the owner" || h.countEvent("cancelled") != 0 {
		t.Fatalf("failure %q, steps %v", tk.Failure, h.kinds())
	}
}

// Final wave G17: after ERRAND_AGENT_KEY_SECRET was rotated a resumed run
// cannot open its session key: one ERROR naming the variable, and the task
// fails with the payment note (the payment it made is not lost).
func TestFinal_rotatedKeySecretFailsWithPaymentNote(t *testing.T) {
	b := newBlocker()
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), b.step})
	h.start()
	<-b.entered
	go func() { time.Sleep(50 * time.Millisecond); close(b.release) }()
	rotated := newKeyVault(t)
	h.deps.Keys, h.deps.Runner.Keys = rotated, rotated
	h.restart(nil)
	if err := h.svc.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wait()
	tk := h.wantStatus(agent.StatusFailed)
	var key string
	for _, p := range h.payloads(agent.StepPayment) {
		if p["status"] == "paid" {
			key, _ = p["orderKey"].(string)
		}
	}
	want := "the session key could not be opened; create a new task; a payment was made (order " + key + "): check the order"
	if len(key) != 66 || tk.Failure != want {
		t.Fatalf("failure = %q, want %q", tk.Failure, want)
	}
	last := h.terminalStatus()
	if pay, _ := last["payment"].(map[string]any); last["event"] != "failed" || pay["state"] != "paid" {
		t.Fatalf("terminal status step = %v", last)
	}
	logs := h.logs.String()
	if n := strings.Count(logs, "level=ERROR"); n != 1 || !strings.Contains(logs, "ERRAND_AGENT_KEY_SECRET") {
		t.Fatalf("want one ERROR naming ERRAND_AGENT_KEY_SECRET, got:\n%s", logs)
	}
	if len(h.model.Requests()) != 0 {
		t.Fatal("the model was called without a session key")
	}
}

// Final wave G4: the write-ahead "submitting" step is written only while the
// task is live. A task that ended meanwhile (here: cancelled behind the run's
// back) gets no payment step, nothing is signed or relayed, and the run ends
// without writing over the terminal status.
func TestFinal_writeAheadOnlyWhileLive(t *testing.T) {
	var h *runHarness
	cancelThenPay := func(r agent.ModelRequest) (agent.ModelResponse, error) {
		if err := h.st.SetStatus(context.Background(), h.id, agent.StatusCancelled, "cancelled by the owner"); err != nil {
			t.Error(err)
		}
		return pay("q_off_a1")(r)
	}
	h = newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), cancelThenPay, finish("gave_up")})
	h.start()
	h.wait()
	tk := h.wantStatus(agent.StatusCancelled)
	if tk.Failure != "cancelled by the owner" {
		t.Fatalf("failure = %q", tk.Failure)
	}
	if calls, _ := h.relay.count(); calls != 0 {
		t.Fatalf("relayed %d session ops for an ended task", calls)
	}
	if ps := h.payloads(agent.StepPayment); len(ps) != 0 {
		t.Fatalf("payment steps on an ended task: %v", ps)
	}
	if n := h.countEvent("failed"); n != 0 || len(h.model.Requests()) != 3 {
		t.Fatalf("after the refused write-ahead: steps %v, %d model calls", h.kinds(), len(h.model.Requests()))
	}
}

// Final wave G5: a relay row that ended failed or dropped is checked against
// chain truth before the payment is unlocked: a funded escrow order for the
// cart means paid (e.g. an earlier broadcast of the same op was mined).
func TestFinal_failedRowButOrderFundedIsPaid(t *testing.T) {
	for _, kind := range []string{"fail:CartUsed", "drop"} {
		t.Run(kind, func(t *testing.T) {
			h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), orderOf(), finish("booked")})
			bookedOrders(h.a)
			h.relay.outcome = func(_ int, req vaultops.SessionOpRequest) string {
				cart := req.Action.(vaultops.PayCart).Cart
				h.vault.mu.Lock()
				h.vault.charge(cart.TaskID, cart.Amount)
				h.vault.fund(cart)
				h.vault.mu.Unlock()
				return kind
			}
			h.start()
			h.wait()
			h.wantStatus(agent.StatusSucceeded)
			ps := h.payloads(agent.StepPayment)
			if last := ps[len(ps)-1]; last["status"] != "paid" || last["orderKey"] == nil {
				t.Fatalf("payments %v", ps)
			}
			for _, p := range ps {
				if p["status"] == "rejected" || p["status"] == "not_submitted" {
					t.Fatalf("unlocked before reading the chain: %v", ps)
				}
			}
		})
	}
}

// G5: a dropped row while the task's chain budget holds the amount but no
// escrow order exists (an approval reservation the runner cannot identify)
// stays unresolved: never unlocked, never re-signed.
func TestFinal_droppedRowWithReservedBudgetStaysUnresolved(t *testing.T) {
	h := newRunHarness(t, []step{search("Aevum Air"), quote("Aevum Air", "off_a1"), pay("q_off_a1"), quote("Aevum Air", "off_a2"), pay("q_off_a2"), finish("gave_up")})
	h.relay.outcome = func(_ int, req vaultops.SessionOpRequest) string {
		cart := req.Action.(vaultops.PayCart).Cart
		h.vault.mu.Lock()
		h.vault.charge(cart.TaskID, cart.Amount)
		h.vault.mu.Unlock()
		return "drop"
	}
	h.start()
	h.wait()
	h.wantStatus(agent.StatusFailed)
	if calls, _ := h.relay.count(); calls != 1 {
		t.Fatalf("relay calls %d, want 1", calls)
	}
	if b := lastResult(t, h.model, 3); !b.IsError || !strings.Contains(b.Text, "payment_unavailable") {
		t.Fatalf("pay = %s", b.Text)
	}
	if b := lastResult(t, h.model, 5); !b.IsError || !strings.Contains(b.Text, "payment_in_flight") {
		t.Fatalf("second pay = %s", b.Text)
	}
	if pay, _ := h.terminalStatus()["payment"].(map[string]any); pay["state"] != "in_flight" {
		t.Fatalf("terminal status %v", h.terminalStatus())
	}
}

// flakyDir answers without some merchants for the first `misses` calls.
type flakyDir struct {
	mu     sync.Mutex
	full   []agent.MerchantInfo
	misses int
	calls  int
}

func (f *flakyDir) List(context.Context) ([]agent.MerchantInfo, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls <= f.misses {
		return append([]agent.MerchantInfo(nil), f.full[:1]...), []string{"merchant skipped: unreachable"}
	}
	return append([]agent.MerchantInfo(nil), f.full...), nil
}

// Final wave G7: at run start a merchant missing from the directory fan-out
// (a transient /air/info failure) is retried before the snapshot is taken.
func TestFinal_runStartRetriesMissingMerchant(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	dir := &flakyDir{full: []agent.MerchantInfo{
		{Name: "Aevum Air", Address: h.a.addr, BaseURL: "http://aevum", Rate: "0.01"},
		{Name: "Shady Air", Address: h.x.addr, BaseURL: "http://shady", Rate: "0.01"},
	}, misses: 2}
	h.deps.Merchants = dir
	h.deps.Runner.Timing.DirectoryRetry = time.Millisecond
	h.svc = h.newService()
	h.start()
	h.wait()
	started := h.payloads(agent.StepStatus)[0]
	if ms, _ := started["merchants"].([]any); started["event"] != "run_started" || len(ms) != 2 || dir.calls != 3 {
		t.Fatalf("run_started %v after %d directory calls", started, dir.calls)
	}
}

// G7: two merchants with the same display name are both kept, told apart by
// their short address.
func TestFinal_duplicateMerchantNamesKeptWithAddress(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	h.deps.Merchants = fakeDir{list: []agent.MerchantInfo{
		{Name: "Aevum Air", Address: h.a.addr, BaseURL: "http://aevum", Rate: "0.01"},
		{Name: "Aevum Air", Address: h.x.addr, BaseURL: "http://shady", Rate: "0.01"},
	}}
	h.svc = h.newService()
	h.start()
	h.wait()
	ms, _ := h.payloads(agent.StepStatus)[0]["merchants"].([]any)
	if len(ms) != 2 {
		t.Fatalf("merchants %v", ms)
	}
	second := ms[1].(map[string]any)["name"].(string)
	hx := h.x.addr.Hex()
	if ms[0].(map[string]any)["name"] != "Aevum Air" || second != "Aevum Air ("+hx[:6]+"…"+hx[38:]+")" {
		t.Fatalf("names %v", ms)
	}
	if sys := h.model.Requests()[0].System; !strings.Contains(sys, second) {
		t.Fatalf("system prompt lacks %q", second)
	}
}
