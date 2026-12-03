package agent_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// setBlockedDemo rewrites the harness task's confirmed allowBlockedDemo (the
// intent hash covers only the on-chain intent fields, not the input).
func (h *runHarness) setBlockedDemo(on bool) {
	h.t.Helper()
	v := "false"
	if on {
		v = "true"
	}
	if _, err := h.st.Pool().Exec(context.Background(),
		`UPDATE agent_tasks SET intent = jsonb_set(intent, '{input,allowBlockedDemo}', $2::jsonb) WHERE id = $1`, h.id, v); err != nil {
		h.t.Fatal(err)
	}
}

const demoNote = "You cannot see that list. Compare prices across all listed merchants and try the cheapest suitable offer first"

// allowlistHint reports text that tells the model a merchant's allowlist status.
func allowlistHint(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "allowlist") || strings.Contains(l, "payee")
}

// In the blocked-purchase demo nothing the model sees before the vault blocks
// the payment says which merchant is allowlisted: not the system prompt, not
// search, check_budget or quote results, and not the resume summary. After a
// restart the same mode is in force.
func TestDemo_noAllowlistHintBeforeTheBlock(t *testing.T) {
	b := newBlocker()
	h := newRunHarness(t, []step{
		search("Shady Air"), search("Aevum Air"), call(agent.ToolCheckBudget, map[string]any{}),
		quote("Shady Air", "off_x1"), pay("q_off_x1"), b.step,
	})
	bookedOrders(h.a)
	h.relay.outcome = func(_ int, req vaultops.SessionOpRequest) string {
		if req.Action.(vaultops.PayCart).Cart.Merchant == h.x.addr {
			return "fail:NotAllowedPayee"
		}
		return "paid"
	}
	h.start()
	<-b.entered
	// The scripted model holds its lock while a step runs: read the first
	// conversation only after the restart released it.
	m1 := h.model
	go func() { time.Sleep(50 * time.Millisecond); close(b.release) }()
	h.restart([]step{quote("Aevum Air", "off_a1"), pay("q_off_a1"), orderOf(), finish("booked")})
	for i, r := range m1.Requests() {
		if !strings.Contains(r.System, demoNote) || strings.Contains(r.System, "on the vault's payee allowlist") {
			t.Fatalf("request %d system prompt:\n%s", i, r.System)
		}
	}
	// Requests 1..4 carry the results of search, search, check_budget, get_quote.
	for i := 1; i <= 4; i++ {
		if res := lastResult(t, m1, i); res.IsError || allowlistHint(res.Text) {
			t.Fatalf("tool result %d before the block leaks allowlist status: %+v", i, res)
		}
	}
	if res := lastResult(t, m1, 5); !strings.Contains(res.Text, "NotAllowedPayee") {
		t.Fatalf("blocked pay result = %s", res.Text)
	}
	if err := h.svc.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wait()
	h.wantStatus(agent.StatusSucceeded)
	first := h.model.Requests()[0]
	if !strings.Contains(first.System, demoNote) || strings.Contains(first.System, "on the vault's payee allowlist") {
		t.Fatalf("resumed system prompt lost the demo mode:\n%s", first.System)
	}
	summary := first.Messages[0].Content[0].Text
	if !strings.HasPrefix(summary, "Resuming") || strings.Contains(strings.ToLower(summary), "allowlist") {
		t.Fatalf("resume summary = %q", summary)
	}
}

// Without the demo flag the prompt keeps the allowlist labels (a payee the
// owner removed after confirm is still labelled) and has no demo paragraph.
func TestDemo_defaultModeKeepsLabels(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	h.setBlockedDemo(false)
	h.start()
	h.wait()
	sys := h.model.Requests()[0].System
	if !strings.Contains(sys, `"Aevum Air": on the vault's payee allowlist`) || !strings.Contains(sys, `"Shady Air": not on the vault's payee allowlist`) ||
		strings.Contains(sys, demoNote) {
		t.Fatalf("default system prompt:\n%s", sys)
	}
}

// Prelive wave F3: with no relay id known yet the in-flight text says
// "relay tx pending" (not the nil UUID); the structured payment field keeps
// the idempotency key.
func TestFailureText_inFlightWithoutRelayID(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	seed(t, h, agent.StepStatus, map[string]any{"event": "run_started"})
	key := agent.PayIdempotencyKey(h.id, "q1", 1)
	seed(t, h, agent.StepPayment, map[string]any{"quoteId": "q1", "merchant": "Aevum Air", "status": "submitting", "idempotencyKey": key, "attempt": 1})
	for range 3 {
		seed(t, h, agent.StepStatus, map[string]any{"event": "resumed"})
	}
	h.start()
	h.wait()
	tk := h.wantStatus(agent.StatusFailed)
	if !inFlightPendingNote.MatchString(tk.Failure) ||
		strings.Contains(tk.Failure, "00000000-0000") {
		t.Fatalf("failure = %q", tk.Failure)
	}
	if p := terminalPayment(t, h); p["state"] != "in_flight" || p["idempotencyKey"] != key || p["relayTxId"] != nil {
		t.Fatalf("terminal payment = %v", p)
	}
}

// Prelive wave F4: the "resumed" marker goes through AppendStepIfLive, which
// never writes to a task that is not running or waiting_approval.
func TestStore_appendStepIfLiveSkipsFinishedTasks(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	live := running(t, s, v, ownerA)
	ok, err := s.AppendStepIfLive(ctx, live, agent.StepStatus, map[string]any{"event": "resumed"})
	if err != nil || !ok {
		t.Fatalf("live task: %v %v", ok, err)
	}
	if err := s.SetStatus(ctx, live, agent.StatusCancelled, "cancelled by the owner"); err != nil {
		t.Fatal(err)
	}
	ok, err = s.AppendStepIfLive(ctx, live, agent.StepStatus, map[string]any{"event": "resumed"})
	if err != nil || ok {
		t.Fatalf("cancelled task: %v %v", ok, err)
	}
	steps, err := s.ListSteps(ctx, live, 0, 10)
	if err != nil || len(steps) != 1 {
		t.Fatalf("steps = %d (%v), want only the one written while live", len(steps), err)
	}
	if _, err := s.AppendStepIfLive(ctx, uuid.New(), agent.StepStatus, map[string]any{}); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("unknown task: %v", err)
	}
}
