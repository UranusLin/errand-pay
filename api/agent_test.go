package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/store"
)

const (
	merchA = "0x00000000000000000000000000000000000000a1"
	merchB = "0x00000000000000000000000000000000000000a2"
	okKey  = "0x1111111111111111111111111111111111111111111111111111111111111111"
)

// fakeAgent implements api.Agent in memory.
type fakeAgent struct {
	mu        sync.Mutex
	tasks     map[uuid.UUID]agent.Task
	steps     map[uuid.UUID][]agent.Step
	merchants []agent.MerchantInfo

	capErr      error
	draftErr    error
	confirmErr  error
	cancelErr   error
	draftCalls  int
	capCalls    int
	getIDs      []uuid.UUID
	stepIDs     []uuid.UUID
	cancelIDs   []uuid.UUID
	confirmIn   []agent.ConfirmInput
	lastPrompt  string
	draftOwners []common.Address

	now           func() time.Time // fake clock for draft caps
	draftTimes    []draftRec
	perOwnerCap   int
	globalCap     int
	capDraftCalls int
	merchantCalls int
	listErrs      int    // next ListSteps calls that fail
	rate          string // DemoRate ("" = 0.01)
	taskErrs      int    // next TaskByID calls that fail
}

type draftRec struct {
	owner common.Address
	at    time.Time
}

func newFakeAgent() *fakeAgent {
	return &fakeAgent{tasks: map[uuid.UUID]agent.Task{}, steps: map[uuid.UUID][]agent.Step{}, now: time.Now, perOwnerCap: 30, globalCap: 500}
}

func (f *fakeAgent) CheckDraftCaps(_ context.Context, owner common.Address) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.capDraftCalls++
	since := f.now().Add(-24 * time.Hour)
	mine, all := 0, 0
	for _, d := range f.draftTimes {
		if d.at.Before(since) {
			continue
		}
		all++
		if d.owner == owner {
			mine++
		}
	}
	if mine >= f.perOwnerCap {
		return agent.ErrDraftsDaily
	}
	if all >= f.globalCap {
		return agent.ErrDraftsGlobal
	}
	return nil
}

func (f *fakeAgent) CheckRunCaps(context.Context, common.Address) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.capCalls++
	return f.capErr
}

func (f *fakeAgent) DraftIntent(_ context.Context, owner common.Address, prompt string) (uuid.UUID, agent.Draft, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.draftCalls++
	f.lastPrompt = prompt
	f.draftOwners = append(f.draftOwners, owner)
	f.draftTimes = append(f.draftTimes, draftRec{owner, f.now()})
	if f.draftErr != nil {
		return uuid.Nil, agent.Draft{}, f.draftErr
	}
	id := uuid.New()
	f.tasks[id] = agent.Task{
		ID: id, Owner: owner, Status: agent.StatusDraft, Prompt: prompt, CreatedAt: time.Now(),
		Constraints: json.RawMessage(`{"constraints":{"kind":"flight","origin":"TPE"},"budgetUsd":"300.00","questions":[]}`),
	}
	return id, agent.Draft{
		Constraints: commerce.Constraints{Kind: "flight", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, MaxStops: 1},
		BudgetUSD:   "300.00",
		Merchants: []agent.MerchantInfo{
			{Name: "Aevum Air", Address: common.HexToAddress(merchA), BaseURL: "http://secret-host.internal:8090", Rate: "0.01", Allowlisted: true},
			{Name: "Shady Air", Address: common.HexToAddress(merchB), BaseURL: "http://other-secret.internal", Rate: "0.02", RateMismatch: true},
		},
	}, nil
}

func (f *fakeAgent) Confirm(_ context.Context, owner common.Address, id uuid.UUID, in agent.ConfirmInput) (agent.PreparedCreate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.confirmIn = append(f.confirmIn, in)
	if f.confirmErr != nil {
		return agent.PreparedCreate{}, f.confirmErr
	}
	if t, ok := f.tasks[id]; !ok || t.Owner != owner {
		return agent.PreparedCreate{}, agent.ErrNotFound
	}
	return agent.PreparedCreate{
		TaskID: common.HexToHash("0x77"), SessionKey: common.HexToAddress("0x00000000000000000000000000000000000000c3"),
		Intent: eip712.Intent{
			Budget: big.NewInt(3_000_000), MaxPerPurchase: big.NewInt(2_000_000), Expiry: 1796000000,
			Merchants: []common.Address{common.HexToAddress(merchA), common.HexToAddress(merchB)},
		},
		IntentHash: common.HexToHash("0x99"),
		Prepared:   json.RawMessage(`{"typedData":{"primaryType":"OwnerOp"},"nonce":"4","deadline":"1796000000","data":"0xdeadbeef"}`),
	}, nil
}

func (f *fakeAgent) Cancel(_ context.Context, owner common.Address, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelIDs = append(f.cancelIDs, id)
	if f.cancelErr != nil {
		return f.cancelErr
	}
	t, ok := f.tasks[id]
	if !ok || t.Owner != owner {
		return agent.ErrNotFound
	}
	if t.Status.Terminal() {
		return agent.ErrBadTransition
	}
	t.Status = agent.StatusCancelled
	f.tasks[id] = t
	return nil
}

func (f *fakeAgent) TaskByID(_ context.Context, owner common.Address, id uuid.UUID) (agent.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getIDs = append(f.getIDs, id)
	if f.taskErrs > 0 {
		f.taskErrs--
		return agent.Task{}, errBoom
	}
	t, ok := f.tasks[id]
	if !ok || t.Owner != owner {
		return agent.Task{}, agent.ErrNotFound
	}
	return t, nil
}

func (f *fakeAgent) TasksByOwner(_ context.Context, owner common.Address, limit int) ([]agent.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []agent.Task
	for _, t := range f.tasks {
		if t.Owner == owner {
			out = append(out, t)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeAgent) ListSteps(_ context.Context, id uuid.UUID, after, limit int) ([]agent.Step, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stepIDs = append(f.stepIDs, id)
	if f.listErrs > 0 {
		f.listErrs--
		return nil, errBoom
	}
	var out []agent.Step
	for _, s := range f.steps[id] {
		if s.Seq > after && len(out) < limit {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeAgent) Merchants(context.Context) ([]agent.MerchantInfo, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.merchantCalls++
	return append([]agent.MerchantInfo(nil), f.merchants...), nil
}

func (f *fakeAgent) DemoRate() string {
	if f.rate != "" {
		return f.rate
	}
	return "0.01"
}

// ---- helpers ----

func (f *fakeAgent) addTask(owner common.Address, st agent.Status) uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.New()
	exp := time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)
	ct := common.HexToHash("0x77")
	sa := common.HexToAddress("0x00000000000000000000000000000000000000c3")
	f.tasks[id] = agent.Task{
		ID: id, Owner: owner, Status: st, Prompt: "fly", ChainTaskID: &ct, SessionAddress: &sa, ExpiresAt: &exp,
		Constraints: json.RawMessage(`{"kind":"flight"}`), CreatedAt: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), HasSessionKey: true,
	}
	return id
}

func (f *fakeAgent) addStep(id uuid.UUID, seq int, kind agent.StepKind) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps[id] = append(f.steps[id], agent.Step{Task: id, Seq: seq, Kind: kind, Payload: json.RawMessage(fmt.Sprintf(`{"n":%d}`, seq)), CreatedAt: time.Now()})
}

func (f *fakeAgent) setStatus(id uuid.UUID, st agent.Status) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[id]
	t.Status = st
	f.tasks[id] = t
}

func agentEnv(t *testing.T, fa *fakeAgent, mut ...func(*configT, *depsT)) *env {
	t.Helper()
	e := newEnv(t, append([]func(*configT, *depsT){func(_ *configT, d *depsT) {
		d.Agent = fa
		d.AgentPollInterval = 10 * time.Millisecond
	}}, mut...)...)
	fa.now = e.clock.Now
	return e
}

func post(e *env, path string, body any, c *http.Cookie, mod ...func(*http.Request)) *httptest.ResponseRecorder {
	return e.call("POST", path, body, append([]func(*http.Request){withCookie(c)}, mod...)...)
}

// ---- tests ----

func TestAgentAPI_requiresSessionAndOrigin(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	for _, rt := range [][2]string{
		{"GET", "/v1/agent/tasks"},
		{"GET", "/v1/agent/tasks/" + id.String()},
		{"GET", "/v1/agent/tasks/" + id.String() + "/steps"},
		{"GET", "/v1/agent/tasks/" + id.String() + "/stream"},
		{"GET", "/v1/agent/merchants"},
		{"GET", "/v1/agent/orders/" + okKey},
		{"POST", "/v1/agent/tasks"},
		{"POST", "/v1/agent/tasks/" + id.String() + "/confirm"},
		{"POST", "/v1/agent/tasks/" + id.String() + "/cancel"},
	} {
		wantProblem(t, e.call(rt[0], rt[1], nil), 401)
	}
	// Cross-origin POSTs are refused before the agent is touched.
	bad := withHeader("Origin", "https://evil.example")
	for _, p := range []string{"/v1/agent/tasks", "/v1/agent/tasks/" + id.String() + "/confirm", "/v1/agent/tasks/" + id.String() + "/cancel"} {
		wantProblem(t, post(e, p, map[string]any{"prompt": "x"}, c, bad), 403)
	}
	if fa.draftCalls != 0 || len(fa.cancelIDs) != 0 || len(fa.confirmIn) != 0 {
		t.Fatal("agent called on a cross-origin request")
	}
	// The configured origin is fine.
	if rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c, withHeader("Origin", origin)); rec.Code != 200 {
		t.Fatalf("same origin: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAgentAPI_unavailableWhenAgentNil(t *testing.T) {
	e := newEnv(t, func(_ *configT, d *depsT) { d.AgentMissing = []string{"ANTHROPIC_API_KEY", "ERRAND_AGENT_KEY_SECRET"} })
	c, _ := e.session(t)
	id := uuid.New().String()
	for _, rt := range [][2]string{
		{"GET", "/v1/agent/tasks"},
		{"GET", "/v1/agent/tasks/" + id},
		{"GET", "/v1/agent/tasks/" + id + "/steps"},
		{"GET", "/v1/agent/tasks/" + id + "/stream"},
		{"GET", "/v1/agent/merchants"},
		{"GET", "/v1/agent/orders/" + okKey},
		{"POST", "/v1/agent/tasks"},
		{"POST", "/v1/agent/tasks/" + id + "/confirm"},
		{"POST", "/v1/agent/tasks/" + id + "/cancel"},
	} {
		rec := e.call(rt[0], rt[1], map[string]any{"prompt": "x"}, withCookie(c))
		p := wantProblem(t, rec, 503)
		if p.Type != "urn:errand:problem:agent-unavailable" {
			t.Fatalf("%v: type %q", rt, p.Type)
		}
		if !strings.Contains(p.Detail, "ANTHROPIC_API_KEY") || !strings.Contains(p.Detail, "ERRAND_AGENT_KEY_SECRET") {
			t.Fatalf("detail does not name the variables: %q", p.Detail)
		}
	}
	if rec := e.call("GET", "/healthz", nil); rec.Code != 200 {
		t.Fatalf("healthz %d", rec.Code)
	}
	if rec := e.call("GET", "/v1/vault", nil, withCookie(c)); rec.Code != 200 {
		t.Fatalf("existing owner route broke: %d", rec.Code)
	}
}

func TestAgentAPI_draftHappyPath(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT 12/20 under 300"}, c)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret-host") || strings.Contains(body, "other-secret") || strings.Contains(strings.ToLower(body), "baseurl") {
		t.Fatalf("base URL leaked: %s", body)
	}
	var out struct {
		ID    string `json:"id"`
		Draft struct {
			Constraints map[string]any `json:"constraints"`
			BudgetUSD   string         `json:"budgetUsd"`
			Merchants   []struct {
				Name         string `json:"name"`
				Merchant     string `json:"merchant"`
				Rate         string `json:"rate"`
				Allowlisted  bool   `json:"allowlisted"`
				RateMismatch bool   `json:"rateMismatch"`
			} `json:"merchants"`
			Questions []string `json:"questions"`
			Warnings  []string `json:"warnings"`
		} `json:"draft"`
	}
	decode(t, rec, &out)
	if _, err := uuid.Parse(out.ID); err != nil || out.Draft.BudgetUSD != "300.00" || out.Draft.Constraints["origin"] != "TPE" {
		t.Fatalf("bad draft %+v", out)
	}
	if len(out.Draft.Merchants) != 2 || out.Draft.Merchants[0].Merchant != common.HexToAddress(merchA).Hex() || !out.Draft.Merchants[0].Allowlisted ||
		!out.Draft.Merchants[1].RateMismatch || out.Draft.Questions == nil || out.Draft.Warnings == nil {
		t.Fatalf("bad merchants %+v", out.Draft)
	}
	if fa.draftOwners[0] != owner {
		t.Fatal("owner must come from the session")
	}
}

// Prelive wave G1: the draft, the merchant list and the confirm response all
// report the server's one demo rate, whatever the merchants advertise.
func TestAgentAPI_rateFromOneSource(t *testing.T) {
	fa := newFakeAgent()
	fa.rate = "0.02"
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT 12/20 under 300"}, c)
	var d struct {
		ID    string `json:"id"`
		Draft struct {
			Rate string `json:"rate"`
		} `json:"draft"`
	}
	decode(t, rec, &d)
	rec = e.call("GET", "/v1/agent/merchants", nil, withCookie(c))
	var m struct {
		Rate  string `json:"rate"`
		Items []any  `json:"items"`
	}
	decode(t, rec, &m)
	id := fa.addTask(owner, agent.StatusDraft)
	rec = post(e, "/v1/agent/tasks/"+id.String()+"/confirm", confirmBody(), c)
	var cf struct {
		Rate string `json:"rate"`
	}
	decode(t, rec, &cf)
	if d.Draft.Rate != "0.02" || m.Rate != "0.02" || cf.Rate != "0.02" {
		t.Fatalf("rates: draft %q merchants %q confirm %q", d.Draft.Rate, m.Rate, cf.Rate)
	}
}

// Prelive wave H: GET /v1/agent/tasks/{id} says whether the indexed on-chain
// task is open.
func TestAgentAPI_chainTaskOpen(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusCancelled)
	fa.mu.Lock()
	tk := fa.tasks[id]
	tk.Vault = vaultFor(owner)
	fa.tasks[id] = tk
	fa.mu.Unlock()
	get := func() map[string]any {
		var out map[string]any
		decode(t, e.call("GET", "/v1/agent/tasks/"+id.String(), nil, withCookie(c)), &out)
		return out
	}
	if v := get(); v["chainTaskOpen"] != false {
		t.Fatalf("not indexed: %v", v["chainTaskOpen"])
	}
	e.store.mu.Lock()
	e.store.tasks = []store.Task{{Vault: vaultFor(owner), TaskID: common.HexToHash("0x77"), Budget: big.NewInt(1), Spent: big.NewInt(0), Status: "open"}}
	e.store.mu.Unlock()
	if v := get(); v["chainTaskOpen"] != true {
		t.Fatalf("open: %v", v["chainTaskOpen"])
	}
	e.store.mu.Lock()
	e.store.tasks[0].Status = "closed"
	e.store.mu.Unlock()
	if v := get(); v["chainTaskOpen"] != false {
		t.Fatalf("closed: %v", v["chainTaskOpen"])
	}
	// The list view does not carry it.
	var list struct{ Items []map[string]any }
	decode(t, e.call("GET", "/v1/agent/tasks", nil, withCookie(c)), &list)
	if _, ok := list.Items[0]["chainTaskOpen"]; ok {
		t.Fatal("list items must not carry chainTaskOpen")
	}
	if _, ok := list.Items[0]["chainTaskNote"]; ok {
		t.Fatal("list items must not carry chainTaskNote")
	}
}

// Final wave C2: chainTaskNote is true only when the task has the
// chain_task_open status step (created on chain after it ended here); it is
// an explicit false otherwise, also while the chain task is open.
func TestAgentAPI_chainTaskNote(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	get := func(id uuid.UUID) map[string]any {
		var out map[string]any
		decode(t, e.call("GET", "/v1/agent/tasks/"+id.String(), nil, withCookie(c)), &out)
		return out
	}
	open := fa.addTask(owner, agent.StatusCancelled)
	noted := fa.addTask(owner, agent.StatusCancelled)
	fa.mu.Lock()
	for _, id := range []uuid.UUID{open, noted} {
		tk := fa.tasks[id]
		tk.Vault = vaultFor(owner)
		fa.tasks[id] = tk
	}
	fa.steps[open] = []agent.Step{{Seq: 1, Kind: agent.StepStatus, Payload: json.RawMessage(`{"event":"failed"}`)}}
	fa.steps[noted] = []agent.Step{{Seq: 1, Kind: agent.StepStatus, Payload: json.RawMessage(`{"event":"chain_task_open","chainTaskOpen":true}`)}}
	fa.mu.Unlock()
	e.store.mu.Lock()
	e.store.tasks = []store.Task{{Vault: vaultFor(owner), TaskID: common.HexToHash("0x77"), Budget: big.NewInt(1), Spent: big.NewInt(0), Status: "open"}}
	e.store.mu.Unlock()
	if v := get(open); v["chainTaskNote"] != false || v["chainTaskOpen"] != true {
		t.Fatalf("open chain task without the note: %v", v)
	}
	if v := get(noted); v["chainTaskNote"] != true {
		t.Fatalf("noted task: %v", v)
	}
}

func TestAgentAPI_draftPromptValidation(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, _ := e.session(t)
	for name, prompt := range map[string]string{"empty": "", "blank": "   ", "long": strings.Repeat("a", 501), "control": "a\x00b"} {
		rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": prompt}, c)
		p := wantProblem(t, rec, 400)
		if p.Type != "urn:errand:problem:validation-failed" || !strings.Contains(rec.Body.String(), `"field":"prompt"`) {
			t.Fatalf("%s: %s", name, rec.Body.String())
		}
	}
	if fa.draftCalls != 0 || fa.capCalls != 0 {
		t.Fatal("an invalid prompt must not reach caps or the model")
	}
	// A prompt error surfacing from the service is mapped the same way.
	fa.draftErr = &agent.PromptError{Reason: "empty"}
	wantProblem(t, post(e, "/v1/agent/tasks", map[string]any{"prompt": "ok"}, c), 400)
	fa.draftErr = errBoom
	rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "ok"}, c)
	wantProblem(t, rec, 500)
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatal("internal error text leaked")
	}
}

func TestAgentAPI_confirmBodyCannotCarryOwnerOrVault(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusDraft)
	wantProblem(t, post(e, "/v1/agent/tasks", map[string]any{"prompt": "x", "owner": addrB}, c), 400)
	wantProblem(t, post(e, "/v1/agent/tasks", map[string]any{"prompt": "x", "vault": addrB}, c), 400)
	for _, extra := range []string{"owner", "vault"} {
		body := map[string]any{"budgetUsd": "300.00", "maxPerPurchaseUsd": "200.00", "merchants": []string{merchA}, "expiryMinutes": 30, extra: addrB}
		wantProblem(t, post(e, "/v1/agent/tasks/"+id.String()+"/confirm", body, c), 400)
	}
	wantProblem(t, post(e, "/v1/agent/tasks/"+id.String()+"/cancel", map[string]any{"owner": addrB}, c), 400)
	if fa.draftCalls != 0 || len(fa.confirmIn) != 0 || len(fa.cancelIDs) != 0 {
		t.Fatal("service reached despite owner/vault in the body")
	}
}

func confirmBody() map[string]any {
	return map[string]any{
		"constraints": map[string]any{"kind": "flight", "origin": "TPE", "destination": "NRT", "date": "2026-12-20", "cabin": "economy", "adults": 1, "maxStops": 1, "note": ""},
		"budgetUsd":   "300.00", "maxPerPurchaseUsd": "200.00", "merchants": []string{merchA, merchB}, "expiryMinutes": 30, "allowBlockedDemo": true,
	}
}

func TestAgentAPI_confirmHappyPath(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusDraft)
	rec := post(e, "/v1/agent/tasks/"+id.String()+"/confirm", confirmBody(), c)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		TaskID, SessionKey, IntentHash, Budget, MaxPerPurchase, Rate string
		Expiry                                                       uint64
		Merchants                                                    []string
		Prepared                                                     map[string]any
	}
	decode(t, rec, &out)
	if out.TaskID != common.HexToHash("0x77").Hex() || out.Budget != "3000000" || out.MaxPerPurchase != "2000000" || out.Expiry != 1796000000 ||
		out.Rate != "0.01" || len(out.Merchants) != 2 || out.Merchants[0] != common.HexToAddress(merchA).Hex() || out.IntentHash == "" || out.SessionKey == "" {
		t.Fatalf("bad confirm %+v", out)
	}
	for _, k := range []string{"typedData", "nonce", "deadline", "data"} {
		if _, ok := out.Prepared[k]; !ok || len(out.Prepared) != 4 {
			t.Fatalf("prepared shape %v", out.Prepared)
		}
	}
	if got := fa.confirmIn[0]; got.BudgetUSD != "300.00" || !got.AllowBlockedDemo || got.ExpiryMinutes != 30 || len(got.Merchants) != 2 {
		t.Fatalf("input not forwarded: %+v", got)
	}
}

func TestAgentAPI_confirmErrorMapping(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusDraft)
	cases := []struct {
		name   string
		err    error
		status int
		typ    string
		want   string
	}{
		{"validation", &agent.ValidationError{Fields: []agent.FieldError{{Field: "budgetUsd", Message: "bad"}, {Field: "merchants", Message: "none"}}}, 400, "validation-failed", `"field":"merchants"`},
		{"not allowlisted", &agent.NotAllowlistedError{Merchants: []common.Address{common.HexToAddress(merchB)}}, 400, "agent-merchant-not-allowed", common.HexToAddress(merchB).Hex()},
		{"no vault", agent.ErrNoVault, 409, "vault-not-deployed", ""},
		{"status", &agent.StatusError{Status: agent.StatusRunning}, 409, "agent-task-status", "running"},
		{"expired", agent.ErrIntentExpired, 409, "agent-intent-expired", ""},
		{"conflict", agent.ErrConflict, 409, "agent-conflict", ""},
		{"bad transition", agent.ErrBadTransition, 409, "agent-task-status", "status"},
		{"unknown merchant", fmt.Errorf("%w: %w", agent.ErrUnknownMerchant, &agent.ValidationError{Fields: []agent.FieldError{{Field: "merchants", Message: "not offered by any configured merchant: [0xabc]"}}}), 400, "agent-merchant-not-allowed", "0xabc"},
		// Same text without the typed error: no text matching, plain validation.
		{"untyped merchants text", &agent.ValidationError{Fields: []agent.FieldError{{Field: "merchants", Message: "not offered by any configured merchant: [0xabc]"}}}, 400, "validation-failed", `"field":"merchants"`},
		{"merchants invalid otherwise", &agent.ValidationError{Fields: []agent.FieldError{{Field: "merchants", Message: "must list 1 to 4 merchants"}}}, 400, "validation-failed", `"field":"merchants"`},
		{"not found", agent.ErrNotFound, 404, "not-found", ""},
		{"other", errBoom, 500, "internal", ""},
	}
	for _, tc := range cases {
		fa.confirmErr = tc.err
		rec := post(e, "/v1/agent/tasks/"+id.String()+"/confirm", confirmBody(), c)
		p := wantProblem(t, rec, tc.status)
		if p.Type != "urn:errand:problem:"+tc.typ || !strings.Contains(rec.Body.String(), tc.want) || strings.Contains(rec.Body.String(), "password") {
			t.Fatalf("%s: %s", tc.name, rec.Body.String())
		}
	}
	// A foreign or unknown id is a 404 from the service.
	fa.confirmErr = nil
	wantProblem(t, post(e, "/v1/agent/tasks/"+uuid.New().String()+"/confirm", confirmBody(), c), 404)
	wantProblem(t, post(e, "/v1/agent/tasks/not-a-uuid/confirm", confirmBody(), c), 404)
}

func TestAgentAPI_capsReturn429WithDistinctTypes(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, _ := e.session(t)
	for _, tc := range []struct {
		err error
		typ string
	}{{agent.ErrRunsHourly, "agent-runs-hourly"}, {agent.ErrRunsDaily, "agent-runs-daily"}} {
		fa.capErr = tc.err
		rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c)
		p := wantProblem(t, rec, 429)
		if p.Type != "urn:errand:problem:"+tc.typ || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("%s: type %q retry-after %q", tc.typ, p.Type, rec.Header().Get("Retry-After"))
		}
	}
	if fa.draftCalls != 0 {
		t.Fatal("DraftIntent must not run once a cap is hit")
	}
	fa.capErr = agent.ErrRunnerDisabled
	wantProblem(t, post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c), 503)
}

func TestAgentAPI_ownerRateLimits(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	// POST /v1/agent/tasks: 6/min per owner.
	for i := range 6 {
		if rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c); rec.Code != 200 {
			t.Fatalf("request %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c)
	p := wantProblem(t, rec, 429)
	if p.Type != "urn:errand:problem:rate-limited-owner" || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("%+v", p)
	}
	// Confirm and cancel keep their own 20/min bucket, untouched by the drafts.
	id := fa.addTask(owner, agent.StatusDraft)
	for i := range 20 {
		if rec := post(e, "/v1/agent/tasks/"+id.String()+"/confirm", confirmBody(), c); rec.Code != 200 {
			t.Fatalf("confirm %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	wantProblem(t, post(e, "/v1/agent/tasks/"+id.String()+"/confirm", confirmBody(), c), 429)
	// The bucket refills with the clock.
	e.clock.Advance(time.Minute)
	if rec := post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c); rec.Code != 200 {
		t.Fatalf("after refill: %d", rec.Code)
	}
}

func TestAgentAPI_draftCaps(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	k1, k2 := newKey(t), newKey(t)
	e.registerVault(k1)
	e.registerVault(k2)
	c, c2 := e.login(t, k1), e.login(t, k2)
	draft := func(c *http.Cookie) *httptest.ResponseRecorder {
		e.clock.Advance(11 * time.Second) // stay under the 6/min bucket
		return post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c)
	}
	for i := range 30 {
		if rec := draft(c); rec.Code != 200 {
			t.Fatalf("draft %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	calls := fa.draftCalls
	rec := draft(c)
	p := wantProblem(t, rec, 429)
	if p.Type != "urn:errand:problem:agent-drafts-daily" || rec.Header().Get("Retry-After") != "3600" {
		t.Fatalf("31st draft: %+v retry-after %q", p, rec.Header().Get("Retry-After"))
	}
	if fa.draftCalls != calls {
		t.Fatal("DraftIntent called past the per-owner cap")
	}
	// Another owner is unaffected.
	if rec := draft(c2); rec.Code != 200 {
		t.Fatalf("other owner: %d %s", rec.Code, rec.Body.String())
	}
	// Rows older than 24 h stop counting (fake clock).
	e.clock.Advance(25 * time.Hour)
	c, c2 = e.login(t, k1), e.login(t, k2) // the old cookies expired
	if rec := draft(c); rec.Code != 200 {
		t.Fatalf("after 25h: %d %s", rec.Code, rec.Body.String())
	}
	// Global cap.
	fa.globalCap = 1
	calls = fa.draftCalls
	rec = draft(c2)
	p = wantProblem(t, rec, 429)
	if p.Type != "urn:errand:problem:agent-drafts-global" || rec.Header().Get("Retry-After") != "3600" || fa.draftCalls != calls {
		t.Fatalf("global: %+v", p)
	}
	// Order: prompt validation first, then run caps, then draft caps.
	fa.capErr = agent.ErrRunsHourly
	capCalls := fa.capDraftCalls
	if p := wantProblem(t, draft(c), 429); p.Type != "urn:errand:problem:agent-runs-hourly" || fa.capDraftCalls != capCalls {
		t.Fatalf("run caps must come before draft caps: %+v", p)
	}
	fa.capErr = nil
	before := fa.capDraftCalls
	wantProblem(t, post(e, "/v1/agent/tasks", map[string]any{"prompt": ""}, c), 400)
	if fa.capDraftCalls != before {
		t.Fatal("an invalid prompt reached the draft cap check")
	}
}

func TestAgentAPI_otherOwners404(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, _ := e.session(t)
	foreign := fa.addTask(common.HexToAddress(addrB), agent.StatusRunning)
	fa.addStep(foreign, 1, agent.StepStatus)
	unknown := uuid.New()
	var want string
	for i, tc := range []struct{ method, suffix string }{{"GET", ""}, {"GET", "/steps"}, {"GET", "/stream"}, {"POST", "/cancel"}, {"POST", "/confirm"}} {
		for _, id := range []uuid.UUID{foreign, unknown} {
			var rec *httptest.ResponseRecorder
			switch {
			case tc.method == "GET":
				rec = e.call("GET", "/v1/agent/tasks/"+id.String()+tc.suffix, nil, withCookie(c))
			case tc.suffix == "/confirm":
				rec = post(e, "/v1/agent/tasks/"+id.String()+tc.suffix, confirmBody(), c)
			default:
				rec = post(e, "/v1/agent/tasks/"+id.String()+tc.suffix, nil, c)
			}
			p := wantProblem(t, rec, 404)
			// Identical body for foreign and unknown ids (apart from the request id).
			body := p.Type + "|" + p.Title + "|" + p.Detail
			if tc.suffix == "" && id == foreign {
				want = body
			}
			if body != want {
				t.Fatalf("%d %s: body %q differs from %q", i, tc.suffix, body, want)
			}
		}
	}
	fa.mu.Lock()
	stepIDs := append([]uuid.UUID(nil), fa.stepIDs...)
	fa.mu.Unlock()
	for _, id := range stepIDs {
		if id == foreign {
			t.Fatal("steps read for a foreign task")
		}
	}
	for _, id := range fa.cancelIDs {
		if id == foreign {
			// Cancel is only reached after the owner-scoped lookup said yes; the fake
			// refuses foreign ids, and the handler must not have called it at all.
			t.Fatal("Cancel called with a foreign id")
		}
	}
	if rec := e.call("GET", "/v1/agent/tasks", nil, withCookie(c)); strings.Contains(rec.Body.String(), foreign.String()) {
		t.Fatal("list leaks a foreign task")
	}
}

func TestAgentAPI_taskViews(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusSucceeded)
	fa.mu.Lock()
	tk := fa.tasks[id]
	tk.Result = json.RawMessage(`{"bookingReference":"ABC123"}`)
	tk.Intent = json.RawMessage(`{"intent":{},"input":{"budgetUsd":"300.00"},"rate":"0.01"}`)
	fa.tasks[id] = tk
	fa.mu.Unlock()
	rec := e.call("GET", "/v1/agent/tasks/"+id.String(), nil, withCookie(c))
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var v map[string]any
	decode(t, rec, &v)
	for _, k := range []string{"id", "taskId", "status", "displayStatus", "prompt", "constraints", "budgetUsd", "sessionAddress", "expiresAt", "createdAt", "result"} {
		if _, ok := v[k]; !ok {
			t.Fatalf("missing %q in %v", k, v)
		}
	}
	for _, k := range []string{"owner", "vault", "intent", "sessionKeyEnc", "hasSessionKey", "runStartedAt"} {
		if _, ok := v[k]; ok {
			t.Fatalf("view exposes %q", k)
		}
	}
	if v["status"] != "succeeded" || v["displayStatus"] != "succeeded" || v["budgetUsd"] != "300.00" || v["sessionAddress"] != common.HexToAddress("0x00000000000000000000000000000000000000c3").Hex() {
		t.Fatalf("%v", v)
	}
	// displayStatus: running past expiry shows expired, terminal stays.
	run := fa.addTask(owner, agent.StatusRunning)
	e.clock.Advance(4 * time.Hour) // 14:00, past the 13:00 expiry
	rec = e.call("GET", "/v1/agent/tasks/"+run.String(), nil, withCookie(c))
	decode(t, rec, &v)
	if v["status"] != "running" || v["displayStatus"] != "expired" {
		t.Fatalf("running past expiry: %v", v)
	}
	rec = e.call("GET", "/v1/agent/tasks/"+id.String(), nil, withCookie(c))
	decode(t, rec, &v)
	if v["displayStatus"] != "succeeded" {
		t.Fatalf("terminal must not become expired: %v", v)
	}
	// Drafts expose the reviewable fields, not the storage wrapper.
	rec = post(e, "/v1/agent/tasks", map[string]any{"prompt": "TPE to NRT"}, c)
	var d struct{ ID string }
	decode(t, rec, &d)
	rec = e.call("GET", "/v1/agent/tasks/"+d.ID, nil, withCookie(c))
	decode(t, rec, &v)
	if v["budgetUsd"] != "300.00" || v["constraints"].(map[string]any)["origin"] != "TPE" || v["taskId"] != nil {
		t.Fatalf("draft view %v", v)
	}
	// list
	rec = e.call("GET", "/v1/agent/tasks?limit=2", nil, withCookie(c))
	var l struct{ Items []map[string]any }
	decode(t, rec, &l)
	if rec.Code != 200 || len(l.Items) != 2 {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "limit=-1"} {
		wantProblem(t, e.call("GET", "/v1/agent/tasks?"+q, nil, withCookie(c)), 400)
	}
}

func TestAgentAPI_stepsPagination(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	for i := 1; i <= 5; i++ {
		fa.addStep(id, i, agent.StepToolCall)
	}
	type page struct {
		Items []struct {
			Seq     int             `json:"seq"`
			Kind    string          `json:"kind"`
			Payload json.RawMessage `json:"payload"`
		} `json:"items"`
		Next int `json:"next"`
	}
	get := func(q string) page {
		rec := e.call("GET", "/v1/agent/tasks/"+id.String()+"/steps"+q, nil, withCookie(c))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
		}
		var p page
		decode(t, rec, &p)
		return p
	}
	p := get("?limit=2")
	if len(p.Items) != 2 || p.Items[0].Seq != 1 || p.Next != 2 || p.Items[0].Kind != "tool_call" || string(p.Items[0].Payload) != `{"n":1}` {
		t.Fatalf("%+v", p)
	}
	p = get("?after=2&limit=2")
	if len(p.Items) != 2 || p.Items[0].Seq != 3 || p.Next != 4 {
		t.Fatalf("%+v", p)
	}
	p = get("?after=5")
	if len(p.Items) != 0 || p.Next != 5 {
		t.Fatalf("empty page %+v", p)
	}
	for _, q := range []string{"after=-1", "after=abc", "after=99999999999999999999", "after=2147483648", "limit=0", "limit=201", "limit=x", "after=1.5"} {
		wantProblem(t, e.call("GET", "/v1/agent/tasks/"+id.String()+"/steps?"+q, nil, withCookie(c)), 400)
	}
}

// ---- SSE ----

type agentSSE struct {
	t      *testing.T
	resp   *http.Response
	lines  chan string
	cancel context.CancelFunc
}

func openAgentStream(t *testing.T, e *env, c *http.Cookie, id uuid.UUID, query, lastID string) *agentSSE {
	t.Helper()
	s, status := tryAgentStream(t, e, c, id, query, lastID)
	if status != 200 {
		t.Fatalf("stream status %d", status)
	}
	return s
}

func tryAgentStream(t *testing.T, e *env, c *http.Cookie, id uuid.UUID, query, lastID string) (*agentSSE, int) {
	t.Helper()
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/v1/agent/tasks/"+id.String()+"/stream"+query, nil)
	req.AddCookie(c)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	if resp.StatusCode != 200 {
		return nil, resp.StatusCode
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("content-type %q", resp.Header.Get("Content-Type"))
	}
	// Proxies (and Next's /api rewrite) must neither transform (gzip) nor buffer the stream.
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache, no-store, no-transform" {
		t.Fatalf("cache-control %q", cc)
	}
	if xb := resp.Header.Get("X-Accel-Buffering"); xb != "no" {
		t.Fatalf("x-accel-buffering %q", xb)
	}
	s := &agentSSE{t: t, resp: resp, lines: make(chan string, 256), cancel: cancel}
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			s.lines <- sc.Text()
		}
		close(s.lines)
	}()
	return s, 200
}

func (s *agentSSE) line(d time.Duration) (string, bool) {
	select {
	case l, ok := <-s.lines:
		return l, ok
	case <-time.After(d):
		return "", false
	}
}

// frames reads n id/event/data frames (skipping comments).
func (s *agentSSE) frames(n int) [][3]string {
	s.t.Helper()
	var out [][3]string
	var cur [3]string
	for len(out) < n {
		l, ok := s.line(3 * time.Second)
		if !ok {
			s.t.Fatalf("timed out or closed after %v", out)
		}
		switch {
		case strings.HasPrefix(l, "id: "):
			cur[0] = l[4:]
		case strings.HasPrefix(l, "event: "):
			cur[1] = l[7:]
		case strings.HasPrefix(l, "data: "):
			cur[2] = l[6:]
		case l == "" && cur[1] != "":
			out = append(out, cur)
			cur = [3]string{}
		}
	}
	return out
}

func (s *agentSSE) closed(d time.Duration) bool {
	deadline := time.After(d)
	for {
		select {
		case _, ok := <-s.lines:
			if !ok {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func ids(fr [][3]string) string {
	var o []string
	for _, f := range fr {
		o = append(o, f[0])
	}
	return strings.Join(o, ",")
}

func TestAgentAPI_stepsStreamResumesWithoutGapOrDup(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	for i := 1; i <= 4; i++ {
		fa.addStep(id, i, agent.StepThought)
	}
	// Last-Event-ID resume.
	s := openAgentStream(t, e, c, id, "", "2")
	fr := s.frames(2)
	if ids(fr) != "3,4" || fr[0][1] != "thought" || !strings.Contains(fr[0][2], `"seq":3`) || !strings.Contains(fr[0][2], `"payload":{"n":3}`) {
		t.Fatalf("resume from header: %v", fr)
	}
	// Steps arriving while streaming come once, in order.
	fa.addStep(id, 5, agent.StepToolCall)
	fa.addStep(id, 6, agent.StepToolResult)
	if got := ids(s.frames(2)); got != "5,6" {
		t.Fatalf("live: %s", got)
	}
	time.Sleep(60 * time.Millisecond) // several polls: nothing is repeated
	fa.addStep(id, 7, agent.StepPayment)
	if got := ids(s.frames(1)); got != "7" {
		t.Fatalf("no duplicates expected, got %s", got)
	}
	// ?after= resume; the header wins over the query.
	s2 := openAgentStream(t, e, c, id, "?after=5", "")
	if got := ids(s2.frames(2)); got != "6,7" {
		t.Fatalf("resume from query: %s", got)
	}
	s3 := openAgentStream(t, e, c, id, "?after=0", "6")
	if got := ids(s3.frames(1)); got != "7" {
		t.Fatalf("header must win: %s", got)
	}
	// Bad resume points are 400 before the stream opens.
	for _, q := range []string{"?after=-1", "?after=abc", "?after=99999999999999999999"} {
		wantProblem(t, e.call("GET", "/v1/agent/tasks/"+id.String()+"/stream"+q, nil, withCookie(c)), 400)
	}
	wantProblem(t, e.call("GET", "/v1/agent/tasks/"+id.String()+"/stream", nil, withCookie(c), withHeader("Last-Event-ID", "x")), 400)
}

func TestAgentAPI_streamEndsWithEndEventAfterFlushing(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	fa.addStep(id, 1, agent.StepStatus)
	s := openAgentStream(t, e, c, id, "", "")
	if got := ids(s.frames(1)); got != "1" {
		t.Fatal(got)
	}
	// Final step first, then the terminal status: the end event comes last.
	fa.addStep(id, 2, agent.StepStatus)
	fa.setStatus(id, agent.StatusSucceeded)
	fr := s.frames(2)
	if fr[0][0] != "2" || fr[1][1] != "end" || fr[1][2] != `{"status":"succeeded"}` {
		t.Fatalf("%v", fr)
	}
	if !s.closed(2 * time.Second) {
		t.Fatal("stream not closed after end")
	}
	// A terminal task: remaining steps are flushed, then end, then close.
	done := fa.addTask(owner, agent.StatusFailed)
	fa.addStep(done, 1, agent.StepStatus)
	s2 := openAgentStream(t, e, c, done, "", "")
	fr = s2.frames(2)
	if fr[0][0] != "1" || fr[1][1] != "end" || fr[1][2] != `{"status":"failed"}` {
		t.Fatalf("%v", fr)
	}
}

func TestAgentAPI_streamRetriesOneStoreError(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	fa.addStep(id, 1, agent.StepStatus)
	// One failing read (steps, then the task) is retried; the stream goes on.
	fa.mu.Lock()
	fa.listErrs = 1
	fa.mu.Unlock()
	s := openAgentStream(t, e, c, id, "", "")
	if got := ids(s.frames(1)); got != "1" {
		t.Fatalf("after one steps error: %s", got)
	}
	time.Sleep(100 * time.Millisecond) // several clean poll cycles
	fa.mu.Lock()
	fa.taskErrs = 1
	fa.mu.Unlock()
	fa.addStep(id, 2, agent.StepThought)
	if got := ids(s.frames(1)); got != "2" {
		t.Fatalf("after one task error: %s", got)
	}
	// Two in a row end it.
	fa.mu.Lock()
	fa.listErrs = 1000
	fa.mu.Unlock()
	if !s.closed(3 * time.Second) {
		t.Fatal("stream should end after two consecutive store errors")
	}
}

func TestAgentAPI_draftStreamEndsAfterMax(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa, func(_ *configT, d *depsT) { d.AgentDraftStreamMax = 150 * time.Millisecond })
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusDraft)
	s := openAgentStream(t, e, c, id, "", "")
	fr := s.frames(1)
	if fr[0][1] != "end" || fr[0][2] != `{"status":"draft"}` {
		t.Fatalf("%v", fr)
	}
	if !s.closed(2 * time.Second) {
		t.Fatal("not closed")
	}
	// A running task is not cut off.
	run := fa.addTask(owner, agent.StatusRunning)
	s2 := openAgentStream(t, e, c, run, "", "")
	time.Sleep(400 * time.Millisecond)
	fa.addStep(run, 1, agent.StepStatus)
	if got := ids(s2.frames(1)); got != "1" {
		t.Fatal(got)
	}
}

func TestAgentAPI_streamCapPerOwner(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	var open []*agentSSE
	for range 4 {
		open = append(open, openAgentStream(t, e, c, id, "", ""))
	}
	_, status := tryAgentStream(t, e, c, id, "", "")
	if status != 429 {
		t.Fatalf("5th stream: %d", status)
	}
	rec := e.call("GET", "/v1/agent/tasks/"+id.String()+"/stream", nil, withCookie(c))
	if rec.Code == 200 {
		t.Skip("recorder cannot hold a stream open")
	}
	// Closing one frees a slot.
	open[0].cancel()
	_ = open[0].resp.Body.Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s, st := tryAgentStream(t, e, c, id, "", "")
		if st == 200 {
			s.cancel()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("slot not released after a stream closed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Another owner has their own allowance.
	c2, o2 := e.session(t)
	id2 := fa.addTask(o2, agent.StatusRunning)
	openAgentStream(t, e, c2, id2, "", "")
}

func TestAgentAPI_streamStopsAtCookieExpiry(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	e.clock.Advance(12*time.Hour - 600*time.Millisecond) // the cookie is valid for a moment more
	s := openAgentStream(t, e, c, id, "", "")
	if !s.closed(3 * time.Second) {
		t.Fatal("stream outlived the session cookie")
	}
}

func TestAgentAPI_streamHeartbeat(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa, func(_ *configT, d *depsT) { d.HeartbeatInterval = 30 * time.Millisecond })
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	s := openAgentStream(t, e, c, id, "", "")
	for {
		l, ok := s.line(2 * time.Second)
		if !ok {
			t.Fatal("no heartbeat")
		}
		if strings.HasPrefix(l, ":") && strings.Contains(l, "keepalive") {
			return
		}
	}
}

func TestAgentAPI_cancel(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	c, owner := e.session(t)
	id := fa.addTask(owner, agent.StatusRunning)
	rec := post(e, "/v1/agent/tasks/"+id.String()+"/cancel", nil, c)
	var out struct{ Status string }
	decode(t, rec, &out)
	if rec.Code != 200 || out.Status != "cancelled" || len(fa.cancelIDs) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// Idempotent: already terminal is a 200 with the stored status, no second Cancel.
	rec = post(e, "/v1/agent/tasks/"+id.String()+"/cancel", nil, c)
	decode(t, rec, &out)
	if rec.Code != 200 || out.Status != "cancelled" || len(fa.cancelIDs) != 1 {
		t.Fatalf("second cancel: %d %s calls=%d", rec.Code, rec.Body.String(), len(fa.cancelIDs))
	}
	done := fa.addTask(owner, agent.StatusSucceeded)
	rec = post(e, "/v1/agent/tasks/"+done.String()+"/cancel", nil, c)
	decode(t, rec, &out)
	if rec.Code != 200 || out.Status != "succeeded" {
		t.Fatalf("terminal: %d %s", rec.Code, rec.Body.String())
	}
	// A task that finished between the read and the cancel reports where it ended.
	race := fa.addTask(owner, agent.StatusRunning)
	fa.cancelErr = agent.ErrBadTransition
	rec = post(e, "/v1/agent/tasks/"+race.String()+"/cancel", nil, c)
	if rec.Code != 200 {
		t.Fatalf("race: %d %s", rec.Code, rec.Body.String())
	}
	fa.cancelErr = errBoom
	wantProblem(t, post(e, "/v1/agent/tasks/"+race.String()+"/cancel", nil, c), 500)
}

// ---- merchants and orders ----

func (e *env) addOrder(vault common.Address, key common.Hash, merchant string) {
	e.store.mu.Lock()
	defer e.store.mu.Unlock()
	e.store.orders = append(e.store.orders, store.Order{OrderKey: key, Buyer: vault, Merchant: common.HexToAddress(merchant), Amount: big.NewInt(1)})
}

func TestAgentAPI_merchantsList(t *testing.T) {
	fa := newFakeAgent()
	fa.merchants = []agent.MerchantInfo{
		{Name: "Aevum Air", Address: common.HexToAddress(merchA), BaseURL: "http://secret-host.internal", Rate: "0.010"},
		{Name: "Shady Air", Address: common.HexToAddress(merchB), BaseURL: "http://other-secret.internal", Rate: "0.02"},
	}
	e := agentEnv(t, fa)
	k := newKey(t)
	v := e.registerVault(k)
	c := e.login(t, k)
	e.store.payees = []store.Payee{
		{Vault: v, Payee: common.HexToAddress(merchA), Allowed: true},
		{Vault: v, Payee: common.HexToAddress(merchB), Allowed: false},
		{Vault: common.HexToAddress(addrB), Payee: common.HexToAddress(merchB), Allowed: true},
	}
	rec := e.call("GET", "/v1/agent/merchants", nil, withCookie(c))
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(strings.ToLower(rec.Body.String()), "baseurl") {
		t.Fatalf("base URL leaked: %s", rec.Body.String())
	}
	var out struct {
		Items []struct {
			Name, Merchant, Rate string
			Allowlisted          bool
			RateMismatch         bool
		}
	}
	decode(t, rec, &out)
	if len(out.Items) != 2 || out.Items[0].Merchant != common.HexToAddress(merchA).Hex() || !out.Items[0].Allowlisted || out.Items[0].RateMismatch ||
		out.Items[1].Allowlisted || !out.Items[1].RateMismatch {
		t.Fatalf("%+v", out)
	}
	// 60/min per owner.
	for i := 0; i < 59; i++ {
		if r := e.call("GET", "/v1/agent/merchants", nil, withCookie(c)); r.Code != 200 {
			t.Fatalf("call %d: %d", i, r.Code)
		}
	}
	wantProblem(t, e.call("GET", "/v1/agent/merchants", nil, withCookie(c)), 429)
}

func merchantServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestAgentAPI_ordersProxy(t *testing.T) {
	var gotPath atomic.Value
	var hits atomic.Int32
	good := merchantServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotPath.Store(r.URL.Path)
		_, _ = w.Write([]byte(`{"orderKey":"x","status":"booking","state":"booked","bookingReference":"ABC123","quotedOfferId":"off_q","duffelOfferId":"off_d","rebooked":true,"failure":"rebooking","failureText":"MERCHANT TEXT","hold":true,"fulfilTx":"0x1"}`))
	})
	wrong := merchantServer(t, func(http.ResponseWriter, *http.Request) { t.Error("the wrong merchant was called") })
	fa := newFakeAgent()
	fa.merchants = []agent.MerchantInfo{
		{Name: "Shady", Address: common.HexToAddress(merchB), BaseURL: wrong.URL},
		{Name: "Aevum Air", Address: common.HexToAddress(merchA), BaseURL: good.URL},
	}
	e := agentEnv(t, fa)
	k := newKey(t)
	v := e.registerVault(k)
	c := e.login(t, k)
	key := common.HexToHash("0xabc1")
	e.addOrder(v, key, merchA)
	e.addOrder(common.HexToAddress(addrB), common.HexToHash("0xabc2"), merchA) // someone else's order

	rec := e.call("GET", "/v1/agent/orders/"+key.Hex(), nil, withCookie(c))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	decode(t, rec, &out)
	if out["status"] != "booking" || out["bookingReference"] != "ABC123" || out["quotedOfferId"] != "off_q" || out["duffelOfferId"] != "off_d" ||
		out["rebooked"] != true || out["failure"] != "rebooking" {
		t.Fatalf("%v", out)
	}
	if len(out) != 6 || strings.Contains(rec.Body.String(), "MERCHANT TEXT") {
		t.Fatalf("unexpected fields: %v", out)
	}
	if gotPath.Load() != "/air/orders/"+key.Hex() {
		t.Fatalf("merchant path %v", gotPath.Load())
	}
	// Foreign, unknown and malformed keys are the same 404 and never reach a merchant.
	before := hits.Load()
	var bodies []string
	for _, k := range []string{common.HexToHash("0xabc2").Hex(), common.HexToHash("0xdead").Hex(), "0xnothex", "0x12"} {
		rec := e.call("GET", "/v1/agent/orders/"+k, nil, withCookie(c))
		p := wantProblem(t, rec, 404)
		bodies = append(bodies, p.Type+p.Detail)
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Fatalf("404 bodies differ: %v", bodies)
		}
	}
	if hits.Load() != before {
		t.Fatal("merchant called for a foreign order")
	}
}

func TestAgentAPI_ordersProxyFailures(t *testing.T) {
	leak := "UPSTREAM-SECRET-TRACE postgres://user:pw@10.0.0.9"
	var hmu sync.RWMutex
	var cur http.HandlerFunc
	setHandler := func(h http.HandlerFunc) { hmu.Lock(); cur = h; hmu.Unlock() }
	srv := merchantServer(t, func(w http.ResponseWriter, r *http.Request) { hmu.RLock(); h := cur; hmu.RUnlock(); h(w, r) })
	fa := newFakeAgent()
	fa.merchants = []agent.MerchantInfo{{Name: "Aevum Air", Address: common.HexToAddress(merchA), BaseURL: srv.URL}}
	e := agentEnv(t, fa, func(_ *configT, d *depsT) { d.HTTPClient = &http.Client{Timeout: 300 * time.Millisecond} })
	k := newKey(t)
	v := e.registerVault(k)
	c := e.login(t, k)
	key := common.HexToHash("0xabc1")
	e.addOrder(v, key, merchA)
	get := func() *httptest.ResponseRecorder {
		return e.call("GET", "/v1/agent/orders/"+key.Hex(), nil, withCookie(c))
	}
	check502 := func(name string) {
		t.Helper()
		rec := get()
		p := wantProblem(t, rec, 502)
		if p.Type != "urn:errand:problem:merchant-unavailable" || strings.Contains(rec.Body.String(), "UPSTREAM") || strings.Contains(rec.Body.String(), "postgres") || strings.Contains(rec.Body.String(), "127.0.0.1") {
			t.Fatalf("%s: %s", name, rec.Body.String())
		}
	}
	setHandler(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500); _, _ = w.Write([]byte(leak)) })
	check502("500")
	setHandler(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(leak)) })
	check502("not json")
	setHandler(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"booked","pad":"` + strings.Repeat("a", 70<<10) + `"}`))
	})
	check502("oversize")
	setHandler(func(_ http.ResponseWriter, _ *http.Request) { time.Sleep(time.Second) })
	check502("timeout")
	setHandler(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/x", http.StatusFound)
	})
	check502("redirect")
	setHandler(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"status":"\u0007bad"}`)) })
	check502("control chars in status")
	// Unknown failure codes are not forwarded.
	setHandler(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"cancelled","failure":"` + leak + `","bookingReference":"` + strings.Repeat("z", 100) + `"}`))
	})
	rec := get()
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "UPSTREAM") || !strings.Contains(rec.Body.String(), `"failure":"other"`) || strings.Contains(rec.Body.String(), "zzzz") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// The merchant's own 404 is a 404 for the caller, not a 502 (past the 5 s
	// cache of the answer above).
	e.clock.Advance(6 * time.Second)
	setHandler(func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	wantProblem(t, get(), 404)
	// No directory entry for the indexed merchant.
	other := common.HexToHash("0xabc9")
	e.addOrder(v, other, merchB)
	key = other
	check502("no directory entry")
	key = common.HexToHash("0xabc1")
	// Unreachable merchant.
	e.clock.Advance(6 * time.Second)
	srv.Close()
	check502("down")
	_ = errors.New
}

// Prelive wave B: the order proxy answers from a 5 s per-order cache; errors
// are not cached and ownership is checked before the cache.
func TestAgentAPI_ordersProxyCache(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	srv := merchantServer(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if fail.Load() {
			w.WriteHeader(500)
			return
		}
		_, _ = w.Write([]byte(`{"status":"booking"}`))
	})
	fa := newFakeAgent()
	fa.merchants = []agent.MerchantInfo{{Name: "Aevum Air", Address: common.HexToAddress(merchA), BaseURL: srv.URL}}
	e := agentEnv(t, fa)
	k := newKey(t)
	v := e.registerVault(k)
	c := e.login(t, k)
	key := common.HexToHash("0xabc1")
	e.addOrder(v, key, merchA)
	get := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		return e.call("GET", "/v1/agent/orders/"+key.Hex(), nil, withCookie(cookie))
	}
	for i := range 3 {
		if rec := get(c); rec.Code != 200 {
			t.Fatalf("call %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("merchant hits within 5 s = %d, want 1", hits.Load())
	}
	// Another owner never gets the cached answer.
	other := e.login(t, newKey(t))
	wantProblem(t, get(other), 404)
	e.clock.Advance(5 * time.Second)
	fail.Store(true)
	wantProblem(t, get(c), 502)
	wantProblem(t, get(c), 502) // a failure is not cached
	if hits.Load() != 3 {
		t.Fatalf("merchant hits = %d, want 3", hits.Load())
	}
}

func TestAgentAPI_directoryCacheAndIsolation(t *testing.T) {
	srvA := merchantServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"status":"booked"}`)) })
	srvB := merchantServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"status":"funded"}`)) })
	fa := newFakeAgent()
	fa.merchants = []agent.MerchantInfo{
		{Name: "A", Address: common.HexToAddress(merchA), BaseURL: srvA.URL, Rate: "0.01"},
		{Name: "B", Address: common.HexToAddress(merchB), BaseURL: srvB.URL, Rate: "0.01"},
	}
	e := agentEnv(t, fa)
	k := newKey(t)
	v := e.registerVault(k)
	c := e.login(t, k)
	ka, kb := common.HexToHash("0xa1"), common.HexToHash("0xb1")
	e.addOrder(v, ka, merchA)
	e.addOrder(v, kb, merchB)
	order := func(key common.Hash) (int, string) {
		rec := e.call("GET", "/v1/agent/orders/"+key.Hex(), nil, withCookie(c))
		var o struct{ Status string }
		_ = json.Unmarshal(rec.Body.Bytes(), &o)
		return rec.Code, o.Status
	}
	if code, st := order(ka); code != 200 || st != "booked" {
		t.Fatalf("A: %d %s", code, st)
	}
	order(kb)
	e.call("GET", "/v1/agent/merchants", nil, withCookie(c))
	if fa.merchantCalls != 1 {
		t.Fatalf("directory read %d times within the TTL, want 1", fa.merchantCalls)
	}
	e.clock.Advance(29 * time.Second)
	order(ka)
	if fa.merchantCalls != 1 {
		t.Fatalf("29 s: %d reads", fa.merchantCalls)
	}
	// After the TTL the directory is read again; A's /air/info now fails, so A is
	// missing from the fresh list. Its order endpoint is up: the cached entry
	// still resolves it, B is unaffected, and the merchants list drops A.
	e.clock.Advance(2 * time.Second)
	fa.mu.Lock()
	fa.merchants = fa.merchants[1:]
	fa.mu.Unlock()
	if code, st := order(ka); code != 200 || st != "booked" {
		t.Fatalf("A with info down: %d %s", code, st)
	}
	if code, st := order(kb); code != 200 || st != "funded" {
		t.Fatalf("B: %d %s", code, st)
	}
	if fa.merchantCalls != 2 {
		t.Fatalf("reads = %d, want 2", fa.merchantCalls)
	}
	rec := e.call("GET", "/v1/agent/merchants", nil, withCookie(c))
	if strings.Contains(rec.Body.String(), common.HexToAddress(merchA).Hex()) {
		t.Fatalf("a merchant whose info failed must not be listed: %s", rec.Body.String())
	}
}

func TestAgentAPI_ordersRateLimitAndNoVault(t *testing.T) {
	fa := newFakeAgent()
	e := agentEnv(t, fa)
	k := newKey(t) // no vault indexed
	c := e.login(t, k)
	wantProblem(t, e.call("GET", "/v1/agent/orders/"+common.HexToHash("0x1").Hex(), nil, withCookie(c)), 404)
	for i := 0; i < 59; i++ {
		e.call("GET", "/v1/agent/orders/"+common.HexToHash("0x1").Hex(), nil, withCookie(c))
	}
	wantProblem(t, e.call("GET", "/v1/agent/orders/"+common.HexToHash("0x1").Hex(), nil, withCookie(c)), 429)
}

var _ api.Agent = (*fakeAgent)(nil)
