package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

var (
	ownerA = common.HexToAddress("0xa000000000000000000000000000000000000001")
	ownerB = common.HexToAddress("0xb000000000000000000000000000000000000002")
	vaultA = common.HexToAddress("0xc000000000000000000000000000000000000003")
)

func newStore(t *testing.T) *agent.Store {
	t.Helper()
	return agent.NewStore(storetest.New(t))
}

func draft(t *testing.T, s *agent.Store, owner common.Address) uuid.UUID {
	t.Helper()
	id, err := s.CreateDraft(context.Background(), owner, vaultA, "book a flight", json.RawMessage(`{"budget":"100"}`))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

var chainSeq byte

func awaiting(t *testing.T, s *agent.Store, v *agent.KeyVault, owner common.Address) (uuid.UUID, []byte) {
	t.Helper()
	id := draft(t, s, owner)
	addr, enc, err := v.Generate(id)
	if err != nil {
		t.Fatal(err)
	}
	chainSeq++
	err = s.MarkAwaitingSignature(context.Background(), id, agent.Awaiting{
		ChainTaskID: common.Hash{chainSeq}, Intent: json.RawMessage(`{"i":1}`), IntentHash: common.Hash{9},
		SessionAddress: addr, SessionKeyEnc: enc, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, enc
}

func running(t *testing.T, s *agent.Store, v *agent.KeyVault, owner common.Address) uuid.UUID {
	t.Helper()
	id, _ := awaiting(t, s, v, owner)
	if err := s.MarkRunning(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestStore_lifecycleAndReads(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id, enc := awaiting(t, s, v, ownerA)

	task, err := s.TaskByID(ctx, ownerA, id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != agent.StatusAwaitingSignature || task.Owner != ownerA || task.Vault != vaultA ||
		task.ChainTaskID == nil || *task.ChainTaskID != (common.Hash{chainSeq}) || !task.HasSessionKey || task.ExpiresAt == nil {
		t.Fatalf("%+v", task)
	}
	got, err := s.SessionKeyEnc(ctx, id)
	if err != nil || string(got) != string(enc) {
		t.Fatalf("SessionKeyEnc: %v", err)
	}
	byChain, err := s.TaskByChainID(ctx, common.Hash{chainSeq})
	if err != nil || byChain.ID != id {
		t.Fatalf("TaskByChainID: %v", err)
	}
	if _, err := s.TaskByChainID(ctx, common.Hash{0xff}); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	// Re-confirm of awaiting_signature is allowed.
	addr, enc2, _ := v.Generate(id)
	if err := s.MarkAwaitingSignature(ctx, id, agent.Awaiting{
		ChainTaskID: common.Hash{chainSeq}, Intent: json.RawMessage(`{}`),
		SessionAddress: addr, SessionKeyEnc: enc2, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("re-confirm: %v", err)
	}
	if err := s.MarkRunning(ctx, id); err != nil {
		t.Fatal(err)
	}
	task, _ = s.TaskByID(ctx, ownerA, id)
	if task.Status != agent.StatusRunning || task.RunStartedAt == nil {
		t.Fatalf("%+v", task)
	}
	// Not allowed once running.
	if err := s.MarkAwaitingSignature(ctx, id, agent.Awaiting{ChainTaskID: common.Hash{1}, SessionKeyEnc: enc}); !errors.Is(err, agent.ErrBadTransition) {
		t.Fatalf("err = %v", err)
	}
	if err := s.MarkRunning(ctx, id); !errors.Is(err, agent.ErrBadTransition) {
		t.Fatalf("MarkRunning twice: %v", err)
	}
	if err := s.SetResult(ctx, id, json.RawMessage(`{"order":"x"}`)); err != nil {
		t.Fatal(err)
	}
	task, _ = s.TaskByID(ctx, ownerA, id)
	if string(task.Result) != `{"order": "x"}` {
		t.Fatalf("result %s", task.Result)
	}
}

func TestStore_chainTaskIDUnique(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id, _ := awaiting(t, s, v, ownerA)
	id2 := draft(t, s, ownerA)
	_, enc, _ := v.Generate(id2)
	err := s.MarkAwaitingSignature(ctx, id2, agent.Awaiting{ChainTaskID: common.Hash{chainSeq}, SessionKeyEnc: enc})
	if !errors.Is(err, agent.ErrChainTaskIDInUse) {
		t.Fatalf("err = %v (first task %s)", err, id)
	}
}

func TestStore_statusTransitionTable(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	all := []agent.Status{
		agent.StatusDraft, agent.StatusAwaitingSignature, agent.StatusRunning, agent.StatusWaitingApproval,
		agent.StatusSucceeded, agent.StatusFailed, agent.StatusCancelled, agent.StatusExpired,
	}
	// reach builds a task in the given status.
	reach := func(st agent.Status) uuid.UUID {
		switch st {
		case agent.StatusDraft:
			return draft(t, s, ownerA)
		case agent.StatusAwaitingSignature:
			id, _ := awaiting(t, s, v, ownerA)
			return id
		}
		id := running(t, s, v, ownerA)
		switch st {
		case agent.StatusWaitingApproval:
			must(t, s.SetStatus(ctx, id, agent.StatusWaitingApproval, ""))
		case agent.StatusSucceeded, agent.StatusFailed, agent.StatusCancelled, agent.StatusExpired:
			must(t, s.SetStatus(ctx, id, st, ""))
		}
		return id
	}
	allowed := map[agent.Status][]agent.Status{
		agent.StatusDraft:             {agent.StatusCancelled, agent.StatusExpired},
		agent.StatusAwaitingSignature: {agent.StatusCancelled, agent.StatusExpired},
		agent.StatusRunning:           {agent.StatusWaitingApproval, agent.StatusSucceeded, agent.StatusFailed, agent.StatusCancelled, agent.StatusExpired},
		agent.StatusWaitingApproval:   {agent.StatusRunning, agent.StatusSucceeded, agent.StatusFailed, agent.StatusCancelled, agent.StatusExpired},
	}
	for _, from := range all {
		for _, to := range all {
			id := reach(from)
			err := s.SetStatus(ctx, id, to, "")
			ok := false
			for _, a := range allowed[from] {
				ok = ok || a == to
			}
			if ok && err != nil {
				t.Errorf("%s -> %s: unexpected %v", from, to, err)
			}
			if !ok && !errors.Is(err, agent.ErrBadTransition) {
				t.Errorf("%s -> %s: err = %v, want ErrBadTransition", from, to, err)
			}
		}
	}
	if err := s.SetStatus(ctx, uuid.New(), agent.StatusCancelled, ""); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("missing task: %v", err)
	}
	if err := s.SetStatus(ctx, draft(t, s, ownerA), agent.Status("bogus"), ""); !errors.Is(err, agent.ErrBadTransition) {
		t.Fatalf("bogus: %v", err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestStore_terminalStatusClearsKey(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	for _, st := range []agent.Status{agent.StatusSucceeded, agent.StatusFailed, agent.StatusCancelled, agent.StatusExpired} {
		id := running(t, s, v, ownerA)
		if _, err := s.SessionKeyEnc(ctx, id); err != nil {
			t.Fatal(err)
		}
		must(t, s.SetStatus(ctx, id, st, "boom"))
		if _, err := s.SessionKeyEnc(ctx, id); !errors.Is(err, agent.ErrNoSessionKey) {
			t.Errorf("%s: key survived: %v", st, err)
		}
		task, _ := s.TaskByID(ctx, ownerA, id)
		if task.HasSessionKey || task.RunEndedAt == nil || task.Failure != "boom" {
			t.Errorf("%s: %+v", st, task)
		}
	}
	// Cancelling before the run also clears it.
	id, _ := awaiting(t, s, v, ownerA)
	must(t, s.SetStatus(ctx, id, agent.StatusCancelled, ""))
	if _, err := s.SessionKeyEnc(ctx, id); !errors.Is(err, agent.ErrNoSessionKey) {
		t.Fatalf("key survived cancel: %v", err)
	}
}

func TestStore_checkConstraintRejectsTerminalWithKey(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id := running(t, s, v, ownerA)
	_, err := s.Pool().Exec(ctx, `UPDATE agent_tasks SET status = 'succeeded' WHERE id = $1`, id)
	if err == nil {
		t.Fatal("terminal status with a session key accepted by the database")
	}
}

func TestStore_wipeSessionKey(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id := running(t, s, v, ownerA)
	must(t, s.WipeSessionKey(ctx, id))
	if _, err := s.SessionKeyEnc(ctx, id); !errors.Is(err, agent.ErrNoSessionKey) {
		t.Fatalf("err = %v", err)
	}
	must(t, s.WipeSessionKey(ctx, id)) // idempotent
	if err := s.WipeSessionKey(ctx, uuid.New()); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestStore_ownerScoping(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	id := draft(t, s, ownerA)
	if _, err := s.TaskByID(ctx, ownerB, id); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.TaskByID(ctx, ownerA, id); err != nil {
		t.Fatal(err)
	}
	draft(t, s, ownerB)
	draft(t, s, ownerA)
	list, err := s.TasksByOwner(ctx, ownerA, 10)
	if err != nil || len(list) != 2 {
		t.Fatalf("%v %d", err, len(list))
	}
	if list[0].CreatedAt.Before(list[1].CreatedAt) {
		t.Fatal("not newest first")
	}
	if l, _ := s.TasksByOwner(ctx, ownerA, 1); len(l) != 1 {
		t.Fatalf("limit ignored: %d", len(l))
	}
}

func TestStore_taskJSONNeverContainsCiphertext(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id := running(t, s, v, ownerA)
	enc, _ := s.SessionKeyEnc(ctx, id)
	task, _ := s.TaskByID(ctx, ownerA, id)
	list, _ := s.TasksByOwner(ctx, ownerA, 10)
	byChain, _ := s.TaskByChainID(ctx, *task.ChainTaskID)
	for _, x := range []any{task, list, byChain} {
		b, _ := json.Marshal(x)
		for _, needle := range []string{
			strings.ToLower(strings.TrimSpace(string(enc))), "sessionKeyEnc", "session_key_enc",
		} {
			if strings.Contains(strings.ToLower(string(b)), strings.ToLower(needle)) {
				t.Fatalf("task JSON mentions %q: %s", needle, b)
			}
		}
		for _, form := range []string{hexOf(enc), b64Of(enc)} {
			if strings.Contains(string(b), form) {
				t.Fatalf("task JSON contains ciphertext: %s", b)
			}
		}
	}
}

func TestStore_appendStepSeqIsGaplessUnderConcurrency(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	id := draft(t, s, ownerA)
	const n = 40
	var wg sync.WaitGroup
	seqs := make(chan int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seq, err := s.AppendStep(ctx, id, agent.StepThought, map[string]any{"i": i})
			if err != nil {
				t.Error(err)
				return
			}
			seqs <- seq
		}()
	}
	wg.Wait()
	close(seqs)
	seen := map[int]bool{}
	for q := range seqs {
		if seen[q] {
			t.Fatalf("duplicate seq %d", q)
		}
		seen[q] = true
	}
	for i := 1; i <= n; i++ {
		if !seen[i] {
			t.Fatalf("gap: seq %d missing", i)
		}
	}
	// A second task starts at 1.
	if seq, _ := s.AppendStep(ctx, draft(t, s, ownerA), agent.StepStatus, nil); seq != 1 {
		t.Fatalf("seq = %d", seq)
	}
}

func TestStore_appendStepErrors(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if _, err := s.AppendStep(ctx, uuid.New(), agent.StepStatus, nil); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.AppendStep(ctx, draft(t, s, ownerA), agent.StepKind("nope"), nil); err == nil {
		t.Fatal("bad kind accepted")
	}
}

func TestStore_listSteps(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	id := draft(t, s, ownerA)
	for i := 0; i < 5; i++ {
		if _, err := s.AppendStep(ctx, id, agent.StepStatus, map[string]any{"i": i}); err != nil {
			t.Fatal(err)
		}
	}
	steps, err := s.ListSteps(ctx, id, 2, 2)
	if err != nil || len(steps) != 2 || steps[0].Seq != 3 || steps[1].Seq != 4 {
		t.Fatalf("%v %+v", err, steps)
	}
	if steps[0].Kind != agent.StepStatus || string(steps[0].Payload) != `{"i": 2}` {
		t.Fatalf("%+v", steps[0])
	}
	rest, _ := s.ListSteps(ctx, id, 4, 100)
	if len(rest) != 1 || rest[0].Seq != 5 {
		t.Fatalf("%+v", rest)
	}
}

func TestStep_payloadRedaction(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id := draft(t, s, ownerA)
	_, enc, _ := v.Generate(id)
	key, _ := v.Open(id, enc)
	raw := cryptoFromECDSA(key)

	payload := map[string]any{
		"tool": "pay", "privateKey": hexOf(raw),
		"args":      map[string]any{"memo": "use 0x" + hexOf(raw) + " please", "b64": b64Of(raw)},
		"signature": "0x" + strings.Repeat("cd", 65),
	}
	seq, err := s.AppendStepWithSecrets(ctx, id, agent.StepToolCall, payload, raw)
	if err != nil {
		t.Fatal(err)
	}
	// Even a plain AppendStep strips secret-named fields.
	if _, err := s.AppendStep(ctx, id, agent.StepToolCall, map[string]any{"apiKey": "k"}); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := s.Pool().QueryRow(ctx, `SELECT string_agg(payload::text, ' ') FROM agent_steps WHERE task = $1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{hexOf(raw), b64Of(raw), `"privateKey"`, `"apiKey"`} {
		if strings.Contains(strings.ToLower(stored), strings.ToLower(leak)) {
			t.Fatalf("table leaked %q: %s (seq %d)", leak, stored, seq)
		}
	}
	if !strings.Contains(stored, strings.Repeat("cd", 65)) || !strings.Contains(stored, `"tool": "pay"`) {
		t.Fatalf("redaction removed too much: %s", stored)
	}
}

func TestStep_payloadSizeCap(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	id := draft(t, s, ownerA)
	huge := map[string]any{"text": strings.Repeat("a", 5<<20), "other": []any{strings.Repeat("b", 100000), "short"}, "n": 3}
	if _, err := s.AppendStep(ctx, id, agent.StepToolResult, huge); err != nil {
		t.Fatal(err)
	}
	// Many mid-size strings still fit under the cap.
	many := make([]any, 5000)
	for i := range many {
		many[i] = strings.Repeat("z", 200)
	}
	if _, err := s.AppendStep(ctx, id, agent.StepToolResult, map[string]any{"many": many}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListSteps(ctx, id, 0, 10)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%v %d", err, len(rows))
	}
	for _, r := range rows {
		if len(r.Payload) > 32<<10 {
			t.Fatalf("payload %d bytes", len(r.Payload))
		}
	}
	if !strings.Contains(string(rows[0].Payload), "…[truncated]") || !strings.Contains(string(rows[0].Payload), `"short"`) {
		t.Fatalf("%.200s", rows[0].Payload)
	}
}

func TestStore_quotesAreTaskScoped(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	t1, t2 := draft(t, s, ownerA), draft(t, s, ownerA)
	q := agent.Quote{
		QuoteID: "q1", Merchant: common.Address{5}, BaseURL: "http://air",
		Cart: json.RawMessage(`{"total":"10"}`), MerchantSig: []byte{1, 2, 3}, Item: json.RawMessage(`{"flight":"X"}`),
	}
	must(t, s.SaveQuote(ctx, t1, q))
	got, err := s.GetQuote(ctx, t1, "q1")
	if err != nil || got.Merchant != q.Merchant || string(got.MerchantSig) != "\x01\x02\x03" || got.BaseURL != "http://air" {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := s.GetQuote(ctx, t2, "q1"); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("cross-task quote visible: %v", err)
	}
	if err := s.SaveQuote(ctx, t1, q); !errors.Is(err, agent.ErrQuoteExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := s.SaveQuote(ctx, uuid.New(), q); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("unknown task: %v", err)
	}
}

func TestStore_countRuns(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	a1 := running(t, s, v, ownerA)
	running(t, s, v, ownerA)
	running(t, s, v, ownerB)
	awaiting(t, s, v, ownerA) // never ran: not counted
	if _, err := s.Pool().Exec(ctx, `UPDATE agent_tasks SET run_started_at = now() - interval '30 hours' WHERE id = $1`, a1); err != nil {
		t.Fatal(err)
	}
	day := time.Now().Add(-24 * time.Hour)
	if n, err := s.CountRunsSince(ctx, ownerA, day); err != nil || n != 1 {
		t.Fatalf("owner count %d %v", n, err)
	}
	if n, err := s.CountRunsSince(ctx, ownerA, day.Add(-12*time.Hour)); err != nil || n != 2 {
		t.Fatalf("owner count wide %d %v", n, err)
	}
	if n, err := s.CountRunsSinceAll(ctx, day); err != nil || n != 2 {
		t.Fatalf("all count %d %v", n, err)
	}
}
