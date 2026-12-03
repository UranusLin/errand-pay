package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/store"
)

func taskCreated(h *runHarness, vault common.Address, session common.Address) store.Event {
	v := vault
	return store.Event{Name: "TaskCreated", Vault: &v, Payload: json.RawMessage(
		`{"taskId":"` + h.chain.Hex() + `","sessionKey":"` + session.Hex() + `","budget":"3000000","expiry":"1","intentHash":"0x00"}`)}
}

func watch(t *testing.T, h *runHarness) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = h.svc.Watch(ctx) }()
	waitFor(t, "subscription", func() bool { return h.events.subscribers() > 0 })
}

// hideOnChain makes the fake chain report the task as not created yet, so
// only the event (not the resync) can start it.
func hideOnChain(h *runHarness) agent.OnchainTask {
	h.vault.mu.Lock()
	defer h.vault.mu.Unlock()
	t := h.vault.tasks[h.chain]
	delete(h.vault.tasks, h.chain)
	return t
}

func TestWatch_taskCreatedStartsRun(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	onchain := hideOnChain(h)
	watch(t, h)
	time.Sleep(80 * time.Millisecond) // a resync while the task is not on chain: nothing happens
	if st := h.task().Status; st != agent.StatusAwaitingSignature {
		t.Fatalf("status before the event = %s", st)
	}
	h.vault.mu.Lock()
	h.vault.tasks[h.chain] = onchain
	h.vault.mu.Unlock()
	h.events.publish(taskCreated(h, runVault, h.sessAddr))
	waitFor(t, "run to finish", func() bool { return h.task().Status == agent.StatusFailed })
	h.wait()
	if n := len(h.model.Requests()); n != 1 {
		t.Fatalf("model requests = %d", n)
	}
}

func TestWatch_sessionMismatchFailsVisibly(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	hideOnChain(h)
	watch(t, h)
	h.events.publish(taskCreated(h, runVault, common.HexToAddress("0x0000000000000000000000000000000000000bad")))
	waitFor(t, "failed", func() bool { return h.task().Status == agent.StatusFailed })
	tk := h.wantStatus(agent.StatusFailed)
	if !strings.Contains(tk.Failure, "different session key") {
		t.Fatalf("failure = %q", tk.Failure)
	}
	if n := len(h.model.Requests()); n != 0 {
		t.Fatalf("model called %d times", n)
	}
}

func TestWatch_foreignVaultEventIgnored(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	hideOnChain(h)
	watch(t, h)
	other := common.HexToAddress("0x00000000000000000000000000000000000000ee")
	h.events.publish(taskCreated(h, other, common.HexToAddress("0x0000000000000000000000000000000000000bad")))
	h.events.publish(store.Event{Name: "TaskClosed", Vault: &other, Payload: json.RawMessage(`{"taskId":"` + h.chain.Hex() + `"}`)})
	time.Sleep(100 * time.Millisecond)
	if st := h.task().Status; st != agent.StatusAwaitingSignature {
		t.Fatalf("foreign event changed the task: %s", st)
	}
}

func TestWatch_resyncStartsMissedTaskAndResubscribes(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")})
	onchain := hideOnChain(h)
	watch(t, h)
	// TaskCreated is mined while the subscription is dropped (slow consumer).
	h.vault.mu.Lock()
	h.vault.tasks[h.chain] = onchain
	h.vault.mu.Unlock()
	h.events.dropAll()
	waitFor(t, "run after resync", func() bool { return h.task().Status == agent.StatusFailed })
	waitFor(t, "resubscribed", func() bool { return h.events.subscribers() > 0 })
}

func TestWatch_unsignedTaskExpires(t *testing.T) {
	h := newRunHarness(t, nil)
	hideOnChain(h)
	h.setNow(fixedNow.Add(2 * time.Hour))
	watch(t, h)
	waitFor(t, "expired", func() bool { return h.task().Status == agent.StatusExpired })
	h.wantStatus(agent.StatusExpired)
}

func TestWatch_runCapRefusesStart(t *testing.T) {
	h := newRunHarness(t, []step{finish("gave_up")}, withLimits(agent.Limits{RunsPerHour: 1}))
	other := awaitingInfo(t, h.st, h.kv, ownerA)
	if err := h.st.MarkRunning(context.Background(), other.ID, other.Chain, other.Addr); err != nil {
		t.Fatal(err)
	}
	h.setNow(time.Now())
	watch(t, h)
	waitFor(t, "failed", func() bool { return h.task().Status == agent.StatusFailed })
	tk := h.wantStatus(agent.StatusFailed)
	if !strings.Contains(tk.Failure, "last hour") || len(h.model.Requests()) != 0 {
		t.Fatalf("failure = %q, model calls %d", tk.Failure, len(h.model.Requests()))
	}
}

func TestService_startRequiresRunningTask(t *testing.T) {
	h := newRunHarness(t, nil)
	if err := h.svc.Start(context.Background(), h.id); err == nil {
		t.Fatal("started an awaiting_signature task")
	}
	noRunner := h.deps
	noRunner.Runner = nil
	svc, err := agent.NewService(noRunner)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(context.Background(), h.id); !errors.Is(err, agent.ErrRunnerDisabled) {
		t.Fatalf("err = %v", err)
	}
}

func TestService_secondStartIsNoop(t *testing.T) {
	b := newBlocker()
	h := newRunHarness(t, []step{b.step})
	h.start()
	<-b.entered
	if err := h.svc.Start(context.Background(), h.id); err != nil {
		t.Fatal(err)
	}
	close(b.release)
	h.wait()
	if n := len(h.model.Requests()); n != 1 {
		t.Fatalf("model requests = %d (a second goroutine ran)", n)
	}
}
