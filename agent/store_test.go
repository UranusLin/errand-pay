package agent_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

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

func randHash(t *testing.T) common.Hash {
	t.Helper()
	var h common.Hash
	if _, err := rand.Read(h[:]); err != nil {
		t.Fatal(err)
	}
	return h
}

type awaitInfo struct {
	ID    uuid.UUID
	Enc   []byte
	Chain common.Hash
	Addr  common.Address
}

func awaitingInfo(t *testing.T, s *agent.Store, v *agent.KeyVault, owner common.Address) awaitInfo {
	t.Helper()
	id := draft(t, s, owner)
	addr, enc, err := v.Generate(id)
	if err != nil {
		t.Fatal(err)
	}
	chain := randHash(t)
	err = s.MarkAwaitingSignature(context.Background(), id, agent.Awaiting{
		Constraints: json.RawMessage(`{"confirmed":1}`), ChainTaskID: chain, Intent: json.RawMessage(`{"i":1}`), IntentHash: common.Hash{9},
		SessionAddress: addr, SessionKeyEnc: enc, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return awaitInfo{id, enc, chain, addr}
}

func awaiting(t *testing.T, s *agent.Store, v *agent.KeyVault, owner common.Address) (uuid.UUID, []byte) {
	t.Helper()
	a := awaitingInfo(t, s, v, owner)
	return a.ID, a.Enc
}

func running(t *testing.T, s *agent.Store, v *agent.KeyVault, owner common.Address) uuid.UUID {
	t.Helper()
	a := awaitingInfo(t, s, v, owner)
	if err := s.MarkRunning(context.Background(), a.ID, a.Chain, a.Addr); err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func TestStore_lifecycleAndReads(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	a := awaitingInfo(t, s, v, ownerA)
	id, enc := a.ID, a.Enc

	task, err := s.TaskByID(ctx, ownerA, id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != agent.StatusAwaitingSignature || task.Owner != ownerA || task.Vault != vaultA ||
		task.ChainTaskID == nil || *task.ChainTaskID != a.Chain || !task.HasSessionKey || task.ExpiresAt == nil {
		t.Fatalf("%+v", task)
	}
	got, err := s.SessionKeyEnc(ctx, id)
	if err != nil || string(got) != string(enc) {
		t.Fatalf("SessionKeyEnc: %v", err)
	}
	byChain, err := s.TaskByChainID(ctx, a.Chain)
	if err != nil || byChain.ID != id {
		t.Fatalf("TaskByChainID: %v", err)
	}
	if _, err := s.TaskByChainID(ctx, randHash(t)); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if err := s.MarkRunning(ctx, id, a.Chain, a.Addr); err != nil {
		t.Fatal(err)
	}
	task, _ = s.TaskByID(ctx, ownerA, id)
	if task.Status != agent.StatusRunning || task.RunStartedAt == nil {
		t.Fatalf("%+v", task)
	}
	// Not allowed once running.
	if err := s.MarkAwaitingSignature(ctx, id, agent.Awaiting{Constraints: json.RawMessage(`{}`), ChainTaskID: a.Chain, SessionAddress: a.Addr, SessionKeyEnc: enc}); !errors.Is(err, agent.ErrBadTransition) {
		t.Fatalf("err = %v", err)
	}
	if err := s.MarkRunning(ctx, id, a.Chain, a.Addr); !errors.Is(err, agent.ErrBadTransition) {
		t.Fatalf("MarkRunning twice: %v", err)
	}
	if err := s.MarkRunning(ctx, uuid.New(), a.Chain, a.Addr); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("MarkRunning unknown: %v", err)
	}
	if err := s.SetResult(ctx, id, json.RawMessage(`{"order":"x"}`)); err != nil {
		t.Fatal(err)
	}
	task, _ = s.TaskByID(ctx, ownerA, id)
	if string(task.Result) != `{"order": "x"}` {
		t.Fatalf("result %s", task.Result)
	}
}

func TestStore_reconfirmReplacesKeyAndMarkRunningChecksIt(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	a := awaitingInfo(t, s, v, ownerA)
	// Re-confirm: new key and address, same chain id.
	addr2, enc2, _ := v.Generate(a.ID)
	if err := s.MarkAwaitingSignature(ctx, a.ID, agent.Awaiting{
		Constraints: json.RawMessage(`{"confirmed":2}`), ChainTaskID: a.Chain, Intent: json.RawMessage(`{}`),
		SessionAddress: addr2, SessionKeyEnc: enc2, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("re-confirm: %v", err)
	}
	task, _ := s.TaskByID(ctx, ownerA, a.ID)
	if string(task.Constraints) != `{"confirmed": 2}` { // jsonb normalises spacing
		t.Fatalf("constraints not overwritten: %s", task.Constraints)
	}
	if task.SessionAddress == nil || *task.SessionAddress != addr2 {
		t.Fatalf("stored address %v, want %s", task.SessionAddress, addr2)
	}
	if got, _ := s.SessionKeyEnc(ctx, a.ID); !bytes.Equal(got, enc2) || bytes.Equal(got, a.Enc) {
		t.Fatal("re-confirm did not replace the ciphertext")
	}
	// The chain confirmed the OLD address: must not run.
	if err := s.MarkRunning(ctx, a.ID, a.Chain, a.Addr); !errors.Is(err, agent.ErrSessionMismatch) {
		t.Fatalf("old address: %v", err)
	}
	if err := s.MarkRunning(ctx, a.ID, randHash(t), addr2); !errors.Is(err, agent.ErrSessionMismatch) {
		t.Fatalf("other chain id: %v", err)
	}
	task, _ = s.TaskByID(ctx, ownerA, a.ID)
	if task.Status != agent.StatusAwaitingSignature {
		t.Fatalf("status %s", task.Status)
	}
	if err := s.MarkRunning(ctx, a.ID, a.Chain, addr2); err != nil {
		t.Fatal(err)
	}
}

func TestStore_markAwaitingSignatureValidates(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	id := draft(t, s, ownerA)
	addr, enc, _ := v.Generate(id)
	good := agent.Awaiting{Constraints: json.RawMessage(`{}`), ChainTaskID: randHash(t), SessionAddress: addr, SessionKeyEnc: enc}
	for name, mut := range map[string]func(*agent.Awaiting){
		"empty key":         func(a *agent.Awaiting) { a.SessionKeyEnc = nil },
		"no constraints":    func(a *agent.Awaiting) { a.Constraints = nil },
		"array constraints": func(a *agent.Awaiting) { a.Constraints = json.RawMessage(`[]`) },
		"zero addr":         func(a *agent.Awaiting) { a.SessionAddress = common.Address{} },
		"zero chain":        func(a *agent.Awaiting) { a.ChainTaskID = common.Hash{} },
	} {
		bad := good
		mut(&bad)
		if err := s.MarkAwaitingSignature(ctx, id, bad); !errors.Is(err, agent.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.MarkAwaitingSignature(ctx, id, good); err != nil {
		t.Fatal(err)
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
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "23514" || pe.ConstraintName != "agent_tasks_terminal_no_key" {
		t.Fatalf("want check violation agent_tasks_terminal_no_key, got %v", err)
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
	s, ctx := newStore(t), context.Background()
	id := draft(t, s, ownerA)
	key, raw := testKey(t)

	hx := hexOf(raw)
	dec := new(big.Int).SetBytes(raw).String()
	minHex := "0x" + strings.TrimLeft(hx, "0")
	if minHex == "0x"+hx || strings.Contains(hx, minHex[2:]) && len(minHex)-2 == len(hx) {
		t.Fatal("test key must start with a zero nibble")
	}
	var arr [32]byte
	copy(arr[:], raw)
	forms := map[string]any{
		"ecdsa key":      key,
		"[32]byte":       arr,
		"[]byte":         raw,
		"big.Int":        new(big.Int).SetBytes(raw),
		"decimal string": dec,
		"%x":             fmt.Sprintf("%x", new(big.Int).SetBytes(raw)),
		"minimal 0x hex": minHex,
		"hex 0x":         "0x" + hx,
		"hex upper":      strings.ToUpper(hx),
		"map key":        map[string]any{hx: "v"},
		"nested":         map[string]any{"a": []any{map[string]any{"b": []any{arr, "x"}}}},
		"long string":    "prefix " + minHex + " suffix " + dec,
		"b64 url":        base64.URLEncoding.EncodeToString(raw),
		"b64 raw std":    base64.RawStdEncoding.EncodeToString(raw),
		"sessionKey":     map[string]any{"sessionKey": "anything"},
		"struct":         struct{ Note string }{"key " + b64Of(raw)},
	}
	for name, form := range forms {
		payload := map[string]any{
			"tool": "pay", "plain": "keep me", "signature": "0x" + strings.Repeat("cd", 65),
			"merchantSig": "0xabcdef", "sessionAddress": "0x1111111111111111111111111111111111111111",
			"form": form,
		}
		seq, err := s.AppendStepWithSecrets(ctx, id, agent.StepToolCall, payload, raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var stored string
		if err := s.Pool().QueryRow(ctx, `SELECT payload::text FROM agent_steps WHERE task = $1 AND seq = $2`, id, seq).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		assertNoKey(t, name, stored, raw)
		for _, keep := range []string{strings.Repeat("cd", 65), "0xabcdef", "keep me", "0x1111111111111111111111111111111111111111"} {
			if !strings.Contains(stored, keep) {
				t.Errorf("%s: redaction removed %q: %s", name, keep, stored)
			}
		}
	}
	// A plain AppendStep still strips secret-named fields.
	seq, err := s.AppendStep(ctx, id, agent.StepToolCall, map[string]any{"apiKey": "k", "ok": 1})
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	_ = s.Pool().QueryRow(ctx, `SELECT payload::text FROM agent_steps WHERE task = $1 AND seq = $2`, id, seq).Scan(&stored)
	if strings.Contains(strings.ToLower(stored), "apikey") {
		t.Fatalf("apiKey stored: %s", stored)
	}
}

// assertNoKey fails when text contains any known encoding of raw.
func assertNoKey(t *testing.T, name, text string, raw []byte) {
	t.Helper()
	hx := hexOf(raw)
	lower := strings.ToLower(text)
	needles := []string{
		hx, strings.TrimLeft(hx, "0"), new(big.Int).SetBytes(raw).String(),
		base64.StdEncoding.EncodeToString(raw), base64.URLEncoding.EncodeToString(raw),
		base64.RawStdEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(raw),
	}
	for _, n := range needles {
		if strings.Contains(lower, strings.ToLower(n)) {
			t.Errorf("%s: stored payload contains %q: %s", name, n, text)
		}
	}
	if strings.Contains(text, string(raw)) {
		t.Errorf("%s: raw bytes stored", name)
	}
	// byte-array form: first six key bytes as consecutive numbers.
	nums := make([]string, 6)
	for i := range nums {
		nums[i] = strconv.Itoa(int(raw[i]))
	}
	if strings.Contains(text, strings.Join(nums, ", ")) {
		t.Errorf("%s: byte array stored: %s", name, text)
	}
}

func TestStore_failureAndResultAreRedacted(t *testing.T) {
	s, v, ctx := newStore(t), newVault(t), context.Background()
	_, raw := testKey(t)
	hx := hexOf(raw)

	id := running(t, s, v, ownerA)
	must(t, s.SetResult(ctx, id, json.RawMessage(`{"order":"x","privateKey":"p","note":"k=0x`+hx+`","signature":"0xabc"}`), raw))
	must(t, s.SetStatus(ctx, id, agent.StatusFailed, "boom "+hx+" "+strings.Repeat("é", 800), raw))
	task, _ := s.TaskByID(ctx, ownerA, id)
	b, _ := json.Marshal(task)
	assertNoKey(t, "task json", string(b), raw)
	if strings.Contains(string(b), "privateKey") || !strings.Contains(string(b), "0xabc") || !strings.Contains(string(b), `"order"`) {
		t.Fatalf("result handling wrong: %s", b)
	}
	if task.Failure != "[redacted]" {
		t.Fatalf("failure %q", task.Failure)
	}

	// Long failure text is capped at 500 runes.
	id2 := running(t, s, v, ownerA)
	must(t, s.SetStatus(ctx, id2, agent.StatusFailed, strings.Repeat("é", 800)))
	t2, _ := s.TaskByID(ctx, ownerA, id2)
	if n := len([]rune(t2.Failure)); n > 500+len([]rune("…[truncated]")) || n < 500 {
		t.Fatalf("failure runes = %d", n)
	}
	// Oversized result is capped; invalid JSON rejected.
	big := `{"x":"` + strings.Repeat("a", 100000) + `"}`
	must(t, s.SetResult(ctx, id2, json.RawMessage(big)))
	t2, _ = s.TaskByID(ctx, ownerA, id2)
	if len(t2.Result) > 32<<10 {
		t.Fatalf("result %d bytes", len(t2.Result))
	}
	if err := s.SetResult(ctx, id2, json.RawMessage(`{bad`)); !errors.Is(err, agent.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestStep_nulBytesAreStripped(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	id := draft(t, s, ownerA)
	if _, err := s.AppendStep(ctx, id, agent.StepThought, map[string]any{"a\x00b": "x\x00y"}); err != nil {
		t.Fatal(err)
	}
	steps, _ := s.ListSteps(ctx, id, 0, 10)
	if string(steps[0].Payload) != `{"ab": "xy"}` {
		t.Fatalf("%s", steps[0].Payload)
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
	shorts := make([]any, 20000)
	for i := range shorts {
		shorts[i] = "s"
	}
	if _, err := s.AppendStep(ctx, id, agent.StepToolResult, map[string]any{"shorts": shorts}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListSteps(ctx, id, 0, 10)
	if err != nil || len(rows) != 3 {
		t.Fatalf("%v %d", err, len(rows))
	}
	for _, r := range rows {
		if len(r.Payload) > 32<<10 {
			t.Fatalf("payload %d bytes", len(r.Payload))
		}
	}
	if p := string(rows[2].Payload); !strings.Contains(p, "more]") || strings.Contains(p, `"truncated": true`) {
		t.Fatalf("array not cut to a prefix: %.200s", p)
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
