package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/store"
)

// Agent is the slice of the agent subsystem the HTTP API uses. cmd/errand
// adapts *agent.Service, *agent.Store and the merchant directory to it. A nil
// Deps.Agent means the agent is disabled or not configured.
type Agent interface {
	CheckRunCaps(ctx context.Context, owner common.Address) error
	// CheckDraftCaps bounds the paid draft calls (ErrDraftsDaily / ErrDraftsGlobal).
	CheckDraftCaps(ctx context.Context, owner common.Address) error
	DraftIntent(ctx context.Context, owner common.Address, prompt string) (uuid.UUID, agent.Draft, error)
	Confirm(ctx context.Context, owner common.Address, id uuid.UUID, in agent.ConfirmInput) (agent.PreparedCreate, error)
	Cancel(ctx context.Context, owner common.Address, id uuid.UUID) error
	// TaskByID and the step reads are owner-scoped by the caller: ListSteps is
	// only called after TaskByID succeeded for the same owner.
	TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (agent.Task, error)
	TasksByOwner(ctx context.Context, owner common.Address, limit int) ([]agent.Task, error)
	ListSteps(ctx context.Context, id uuid.UUID, afterSeq, limit int) ([]agent.Step, error)
	// Merchants is the raw directory (Allowlisted not set, base URLs included;
	// the API never returns the URLs).
	Merchants(ctx context.Context) ([]agent.MerchantInfo, []string)
	// DemoRate is the tUSD8-per-USD rate used for budget conversion.
	DemoRate() string
}

const (
	agentRequestsPerMinute = 20 // per owner: confirm and cancel
	agentDraftsPerMinute   = 6  // per owner: POST /v1/agent/tasks (a paid model call)
	agentReadsPerMinute    = 60 // per owner: merchants and orders (they reach merchants)

	maxStreamsPerOwner = 4
	defaultAgentPoll   = time.Second
	stepsPage          = 100
	maxStepsLimit      = 200
	maxTasksLimit      = 100
	agentDraftDeadline = 90 * time.Second

	merchantCacheTTL      = 30 * time.Second
	defaultDraftStreamMax = 10 * time.Minute

	orderProxyTimeout = 5 * time.Second
	// orderProxyCacheTTL: a merchant's order answer is reused this long (every
	// agent run and the dashboard share the merchant's per-IP limit).
	orderProxyCacheTTL = 5 * time.Second
	maxCachedOrders    = 1000
	orderProxyMaxBody  = 64 << 10
)

// Agent problem types (stable).
const (
	slugAgentUnavailable   = "agent-unavailable"
	slugAgentRunsHourly    = "agent-runs-hourly"
	slugAgentRunsDaily     = "agent-runs-daily"
	slugAgentDraftsDaily   = "agent-drafts-daily"
	slugAgentDraftsGlobal  = "agent-drafts-global"
	slugAgentMerchantDeny  = "agent-merchant-not-allowed"
	slugAgentIntentExpired = "agent-intent-expired"
	slugAgentStatus        = "agent-task-status"
	slugAgentConflict      = "agent-conflict"
	slugAgentStreams       = "agent-too-many-streams"
	slugValidation         = "validation-failed"
	slugMerchantDown       = "merchant-unavailable"
)

// agentAvailable answers 503 on every /v1/agent route when no agent is wired.
func (s *Server) agentAvailable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.agent == nil {
			detail := "the agent is not available on this server"
			if len(s.agentMissing) > 0 {
				detail = "the agent is not configured; missing: " + strings.Join(s.agentMissing, ", ")
			}
			problem(w, r, http.StatusServiceUnavailable, slugAgentUnavailable, "Service Unavailable", detail)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func notFoundTask(w http.ResponseWriter, r *http.Request) {
	problem(w, r, http.StatusNotFound, "not-found", "Not Found", "no such task")
}

func notFoundOrder(w http.ResponseWriter, r *http.Request) {
	problem(w, r, http.StatusNotFound, "not-found", "Not Found", "no such order")
}

// taskID parses {id}; a malformed id is the same 404 as an unknown one.
func taskID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		notFoundTask(w, r)
		return uuid.Nil, false
	}
	return id, true
}

// ownedTask loads the caller's task or writes the 404 (same body for unknown
// and foreign ids).
func (s *Server) ownedTask(w http.ResponseWriter, r *http.Request) (agent.Task, bool) {
	id, ok := taskID(w, r)
	if !ok {
		return agent.Task{}, false
	}
	t, err := s.agent.TaskByID(r.Context(), ownerOf(r), id)
	if errors.Is(err, agent.ErrNotFound) {
		notFoundTask(w, r)
		return agent.Task{}, false
	}
	if err != nil {
		s.serviceError(w, r, err)
		return agent.Task{}, false
	}
	return t, true
}

// ---- views ----

type merchantView struct {
	Name         string `json:"name"`
	Merchant     string `json:"merchant"`
	Rate         string `json:"rate"`
	Allowlisted  bool   `json:"allowlisted"`
	RateMismatch bool   `json:"rateMismatch"`
}

func newMerchantView(m agent.MerchantInfo) merchantView {
	return merchantView{Name: m.Name, Merchant: m.Address.Hex(), Rate: m.Rate, Allowlisted: m.Allowlisted, RateMismatch: m.RateMismatch}
}

type draftView struct {
	// Rate is the server's demo rate (tUSD8 per USD), the one confirm uses.
	Rate        string               `json:"rate"`
	Constraints commerce.Constraints `json:"constraints"`
	BudgetUSD   string               `json:"budgetUsd"`
	Merchants   []merchantView       `json:"merchants"`
	Questions   []string             `json:"questions"`
	Warnings    []string             `json:"warnings"`
}

func newDraftView(d agent.Draft, rate string) draftView {
	v := draftView{
		Rate: rate, Constraints: d.Constraints, BudgetUSD: d.BudgetUSD, Merchants: make([]merchantView, 0, len(d.Merchants)),
		Questions: d.Questions, Warnings: d.Warnings,
	}
	for _, m := range d.Merchants {
		v.Merchants = append(v.Merchants, newMerchantView(m))
	}
	if v.Questions == nil {
		v.Questions = []string{}
	}
	if v.Warnings == nil {
		v.Warnings = []string{}
	}
	return v
}

type agentTaskView struct {
	ID             string          `json:"id"`
	TaskID         *string         `json:"taskId"`
	Status         string          `json:"status"`
	DisplayStatus  string          `json:"displayStatus"`
	Prompt         string          `json:"prompt"`
	Constraints    json.RawMessage `json:"constraints"`
	BudgetUSD      string          `json:"budgetUsd,omitempty"`
	SessionAddress *string         `json:"sessionAddress"`
	ExpiresAt      *string         `json:"expiresAt"`
	CreatedAt      string          `json:"createdAt"`
	Result         json.RawMessage `json:"result,omitempty"`
	Failure        string          `json:"failure,omitempty"`
	// ChainTaskOpen (detail only): the indexed on-chain task exists and is
	// open (not closed or revoked).
	ChainTaskOpen *bool `json:"chainTaskOpen,omitempty"`
	// ChainTaskNote (detail only): the task has the chain_task_open status
	// step, i.e. it was created on chain after it ended here.
	ChainTaskNote *bool `json:"chainTaskNote,omitempty"`
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (s *Server) newTaskView(t agent.Task) agentTaskView {
	v := agentTaskView{
		ID: t.ID.String(), Status: string(t.Status), DisplayStatus: string(t.Status), Prompt: t.Prompt,
		Constraints: t.Constraints, CreatedAt: rfc3339(t.CreatedAt), Result: t.Result, Failure: t.Failure,
	}
	if t.ChainTaskID != nil {
		h := t.ChainTaskID.Hex()
		v.TaskID = &h
	}
	if t.SessionAddress != nil {
		a := t.SessionAddress.Hex()
		v.SessionAddress = &a
	}
	if t.ExpiresAt != nil {
		e := rfc3339(*t.ExpiresAt)
		v.ExpiresAt = &e
		if !t.Status.Terminal() && !s.now().Before(*t.ExpiresAt) {
			v.DisplayStatus = "expired"
		}
	}
	if len(v.Constraints) == 0 {
		v.Constraints = json.RawMessage("{}")
	}
	if t.Status == agent.StatusDraft {
		// A draft stores the model's proposal as {constraints, budgetUsd,
		// questions}; expose the two reviewable fields.
		var d struct {
			Constraints json.RawMessage `json:"constraints"`
			BudgetUSD   string          `json:"budgetUsd"`
		}
		if json.Unmarshal(t.Constraints, &d) == nil && len(d.Constraints) > 0 {
			v.Constraints, v.BudgetUSD = d.Constraints, d.BudgetUSD
		}
	} else if len(t.Intent) > 0 {
		if rec, err := agent.ParseIntentRecord(t.Intent); err == nil {
			v.BudgetUSD = rec.Input.BudgetUSD
		}
	}
	return v
}

type stepView struct {
	Seq       int             `json:"seq"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt string          `json:"createdAt"`
}

func newStepView(st agent.Step) stepView {
	p := st.Payload
	if len(p) == 0 {
		p = json.RawMessage("{}")
	}
	return stepView{Seq: st.Seq, Kind: string(st.Kind), Payload: p, CreatedAt: rfc3339(st.CreatedAt)}
}

// ---- POST /v1/agent/tasks ----

func (s *Server) handleAgentDraft(w http.ResponseWriter, r *http.Request) {
	var body struct{ Prompt string }
	if !decodeBody(w, r, &body, false) {
		return
	}
	owner := ownerOf(r)
	if err := agent.ValidatePrompt(body.Prompt); err != nil {
		s.agentInputError(w, r, err)
		return
	}
	if err := s.agent.CheckRunCaps(r.Context(), owner); err != nil {
		s.agentCapError(w, r, err)
		return
	}
	if err := s.agent.CheckDraftCaps(r.Context(), owner); err != nil {
		s.agentCapError(w, r, err)
		return
	}
	// The model call can outlast the server's plain-response write deadline.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(agentDraftDeadline + 10*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), agentDraftDeadline)
	defer cancel()
	id, d, err := s.agent.DraftIntent(ctx, owner, body.Prompt)
	if err != nil {
		s.agentInputError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id.String(), "draft": newDraftView(d, s.agent.DemoRate())})
}

func (s *Server) agentCapError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, agent.ErrRunsHourly):
		tooManyRequests(w, r, slugAgentRunsHourly, 900, "this owner already started the maximum number of agent runs in the last hour; try again later")
	case errors.Is(err, agent.ErrRunsDaily):
		tooManyRequests(w, r, slugAgentRunsDaily, 3600, "the service reached its daily limit of agent runs; try again later")
	case errors.Is(err, agent.ErrDraftsDaily):
		tooManyRequests(w, r, slugAgentDraftsDaily, 3600, "this owner already created the maximum number of task drafts in the last 24 hours; try again later")
	case errors.Is(err, agent.ErrDraftsGlobal):
		tooManyRequests(w, r, slugAgentDraftsGlobal, 3600, "the service reached its daily limit of task drafts; try again later")
	case errors.Is(err, agent.ErrRunnerDisabled):
		problem(w, r, http.StatusServiceUnavailable, slugAgentUnavailable, "Service Unavailable", "the agent runner is not configured")
	default:
		s.serviceError(w, r, err)
	}
}

// FieldProblem is one invalid input field.
type FieldProblem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// agentInputError maps the typed input errors of DraftIntent/Confirm; anything
// else is the generic service error.
func (s *Server) agentInputError(w http.ResponseWriter, r *http.Request, err error) {
	var pe *agent.PromptError
	var ve *agent.ValidationError
	var ne *agent.NotAllowlistedError
	var se *agent.StatusError
	switch {
	case errors.As(err, &pe):
		writeProblem(w, r, Problem{
			Type: slugValidation, Title: "Bad Request", Status: http.StatusBadRequest,
			Detail: "the request has invalid fields", Fields: []FieldProblem{{Field: "prompt", Message: pe.Reason}},
		})
	case errors.Is(err, agent.ErrUnknownMerchant):
		detail := "merchant not allowed: not offered by any configured merchant"
		if errors.As(err, &ve) && len(ve.Fields) > 0 {
			detail = "merchant not allowed: " + ve.Fields[0].Message
		}
		problem(w, r, http.StatusBadRequest, slugAgentMerchantDeny, "Bad Request", detail)
	case errors.As(err, &ve):
		fields := make([]FieldProblem, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, FieldProblem{Field: f.Field, Message: f.Message})
		}
		writeProblem(w, r, Problem{
			Type: slugValidation, Title: "Bad Request", Status: http.StatusBadRequest,
			Detail: "the request has invalid fields", Fields: fields,
		})
	case errors.As(err, &ne):
		addrs := make([]string, len(ne.Merchants))
		for i, a := range ne.Merchants {
			addrs[i] = a.Hex()
		}
		problem(w, r, http.StatusBadRequest, slugAgentMerchantDeny, "Bad Request",
			"merchants not on the vault's payee allowlist: "+strings.Join(addrs, ", "))
	case errors.Is(err, agent.ErrNoVault):
		problem(w, r, http.StatusConflict, "vault-not-deployed", "ErrVaultNotDeployed", "deploy the vault first (POST /v1/vault)")
	case errors.As(err, &se):
		problem(w, r, http.StatusConflict, slugAgentStatus, "Conflict",
			fmt.Sprintf("the task is %s; only draft or awaiting_signature tasks can be confirmed", se.Status))
	case errors.Is(err, agent.ErrBadTransition):
		// A concurrent cancel or expiry moved the task while it was confirmed.
		problem(w, r, http.StatusConflict, slugAgentStatus, "Conflict", "the task changed status while it was being confirmed (cancelled or expired); fetch it and start over if needed")
	case errors.Is(err, agent.ErrIntentExpired):
		problem(w, r, http.StatusConflict, slugAgentIntentExpired, "Conflict", "the prepared intent has expired; change the expiry or submit different input to start over")
	case errors.Is(err, agent.ErrConflict):
		problem(w, r, http.StatusConflict, slugAgentConflict, "Conflict", "the task was changed by a concurrent request; retry")
	case errors.Is(err, agent.ErrNotFound):
		notFoundTask(w, r)
	case errors.Is(err, agent.ErrRunnerDisabled):
		problem(w, r, http.StatusServiceUnavailable, slugAgentUnavailable, "Service Unavailable", "the agent runner is not configured")
	default:
		s.serviceError(w, r, err)
	}
}

// ---- POST /v1/agent/tasks/{id}/confirm ----

func (s *Server) handleAgentConfirm(w http.ResponseWriter, r *http.Request) {
	id, ok := taskID(w, r)
	if !ok {
		return
	}
	var in agent.ConfirmInput
	if !decodeBody(w, r, &in, false) {
		return
	}
	pc, err := s.agent.Confirm(r.Context(), ownerOf(r), id, in)
	if err != nil {
		s.agentInputError(w, r, err)
		return
	}
	merchants := make([]string, len(pc.Intent.Merchants))
	for i, m := range pc.Intent.Merchants {
		merchants[i] = m.Hex()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"taskId": pc.TaskID.Hex(), "sessionKey": pc.SessionKey.Hex(), "intentHash": pc.IntentHash.Hex(),
		"budget": bigStr(pc.Intent.Budget), "maxPerPurchase": bigStr(pc.Intent.MaxPerPurchase),
		"expiry": pc.Intent.Expiry, "merchants": merchants, "rate": s.agent.DemoRate(), "prepared": pc.Prepared,
	})
}

func bigStr(n *big.Int) string {
	if n == nil {
		return "0"
	}
	return n.String()
}

// ---- reads ----

func (s *Server) handleAgentTasks(w http.ResponseWriter, r *http.Request) {
	limit, ok := intParam(w, r, "limit", 1, maxTasksLimit, 20)
	if !ok {
		return
	}
	ts, err := s.agent.TasksByOwner(r.Context(), ownerOf(r), limit)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	items := make([]agentTaskView, 0, len(ts))
	for _, t := range ts {
		items = append(items, s.newTaskView(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAgentTask(w http.ResponseWriter, r *http.Request) {
	t, ok := s.ownedTask(w, r)
	if !ok {
		return
	}
	v := s.newTaskView(t)
	open := false
	if t.ChainTaskID != nil {
		ts, err := s.store.ListTasks(r.Context(), t.Vault)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		for _, ct := range ts {
			if ct.TaskID == *t.ChainTaskID {
				open = ct.Status == "open"
				break
			}
		}
	}
	v.ChainTaskOpen = &open
	note, err := s.hasChainTaskNote(r.Context(), t)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	v.ChainTaskNote = &note
	writeJSON(w, http.StatusOK, v)
}

// hasChainTaskNote reports whether the task has the chain_task_open status
// step. The watcher writes it only on a task that ended without running, so
// other tasks are not scanned.
func (s *Server) hasChainTaskNote(ctx context.Context, t agent.Task) (bool, error) {
	if t.RunStartedAt != nil || !t.Status.Terminal() {
		return false, nil
	}
	after := 0
	for {
		steps, err := s.agent.ListSteps(ctx, t.ID, after, maxStepsLimit)
		if err != nil {
			return false, err
		}
		for _, st := range steps {
			after = st.Seq
			if st.Kind != agent.StepStatus {
				continue
			}
			var p struct {
				Event string `json:"event"`
			}
			if json.Unmarshal(st.Payload, &p) == nil && p.Event == agent.EventChainTaskOpen {
				return true, nil
			}
		}
		if len(steps) < maxStepsLimit {
			return false, nil
		}
	}
}

// intParam reads an optional integer query parameter in [lo, hi].
func intParam(w http.ResponseWriter, r *http.Request, name string, lo, hi, def int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	n, ok := parseSmallInt(raw)
	if !ok || n < lo || n > hi {
		badRequest(w, r, fmt.Sprintf("%s must be an integer between %d and %d", name, lo, hi))
		return 0, false
	}
	return n, true
}

// parseSmallInt parses plain decimal digits that fit an int32.
func parseSmallInt(s string) (int, bool) {
	if len(s) > 10 || !digitsOnly(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n > math.MaxInt32 {
		return 0, false
	}
	return int(n), true
}

func afterParam(w http.ResponseWriter, r *http.Request, raw string) (int, bool) {
	if raw == "" {
		return 0, true
	}
	n, ok := parseSmallInt(raw)
	if !ok {
		badRequest(w, r, "after / Last-Event-ID must be a step sequence number (a non-negative integer below 2^31)")
		return 0, false
	}
	return n, true
}

func (s *Server) handleAgentSteps(w http.ResponseWriter, r *http.Request) {
	t, ok := s.ownedTask(w, r)
	if !ok {
		return
	}
	after, ok := afterParam(w, r, r.URL.Query().Get("after"))
	if !ok {
		return
	}
	limit, ok := intParam(w, r, "limit", 1, maxStepsLimit, stepsPage)
	if !ok {
		return
	}
	steps, err := s.agent.ListSteps(r.Context(), t.ID, after, limit)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	items := make([]stepView, 0, len(steps))
	next := after
	for _, st := range steps {
		items = append(items, newStepView(st))
		next = st.Seq
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
}

// ---- POST /v1/agent/tasks/{id}/cancel ----

func (s *Server) handleAgentCancel(w http.ResponseWriter, r *http.Request) {
	var none struct{}
	if !decodeBody(w, r, &none, true) {
		return
	}
	t, ok := s.ownedTask(w, r)
	if !ok {
		return
	}
	owner := ownerOf(r)
	if !t.Status.Terminal() {
		err := s.agent.Cancel(r.Context(), owner, t.ID)
		switch {
		case err == nil, errors.Is(err, agent.ErrBadTransition):
			// Finished (or cancelled by a concurrent request) in the meantime:
			// report where it ended up.
		case errors.Is(err, agent.ErrNotFound):
			notFoundTask(w, r)
			return
		case errors.Is(err, agent.ErrRunnerDisabled):
			problem(w, r, http.StatusServiceUnavailable, slugAgentUnavailable, "Service Unavailable", "the agent runner is not configured")
			return
		default:
			s.serviceError(w, r, err)
			return
		}
		cur, err := s.agent.TaskByID(r.Context(), owner, t.ID)
		if err != nil {
			s.serviceError(w, r, err)
			return
		}
		t = cur
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": string(t.Status)})
}

// ---- GET /v1/agent/merchants ----

func (s *Server) callerMerchants(ctx context.Context, owner common.Address) ([]agent.MerchantInfo, error) {
	vault, _, err := s.chain.VaultOf(ctx, owner)
	if err != nil {
		return nil, err
	}
	payees, err := s.store.ListPayees(ctx, vault)
	if err != nil {
		return nil, err
	}
	allowed := map[common.Address]bool{}
	for _, p := range payees {
		if p.Allowed {
			allowed[p.Payee] = true
		}
	}
	list := s.directoryList(ctx)
	rate := s.agent.DemoRate()
	for i := range list {
		list[i].Allowlisted = allowed[list[i].Address]
		list[i].RateMismatch = !sameRate(list[i].Rate, rate)
	}
	return list, nil
}

// directoryList returns the merchants of the last successful directory
// refresh (copies; callers may set fields). The live directory fans out to
// every merchant's /air/info, so it is read at most once per merchantCacheTTL.
func (s *Server) directoryList(ctx context.Context) []agent.MerchantInfo {
	s.refreshDirectory(ctx)
	s.mcMu.Lock()
	defer s.mcMu.Unlock()
	return append([]agent.MerchantInfo(nil), s.mcFresh...)
}

// merchantBaseURL resolves a merchant's URL by address. Entries survive a
// refresh in which that merchant's info call failed (the URL is configuration,
// not live state), so one merchant being down never breaks another's lookups
// and its own order endpoint can still be reached.
func (s *Server) merchantBaseURL(ctx context.Context, addr common.Address) string {
	s.refreshDirectory(ctx)
	s.mcMu.Lock()
	defer s.mcMu.Unlock()
	return s.mcByAddr[addr].BaseURL
}

func (s *Server) refreshDirectory(ctx context.Context) {
	s.mcMu.Lock()
	defer s.mcMu.Unlock()
	if !s.mcAt.IsZero() && s.now().Sub(s.mcAt) < merchantCacheTTL {
		return
	}
	list, _ := s.agent.Merchants(ctx)
	if ctx.Err() != nil {
		return // an interrupted refresh says nothing about the merchants
	}
	s.mcAt = s.now()
	s.mcFresh = list
	if s.mcByAddr == nil {
		s.mcByAddr = map[common.Address]agent.MerchantInfo{}
	}
	for _, m := range list {
		s.mcByAddr[m.Address] = m
	}
}

func sameRate(a, b string) bool {
	x, e1 := commerce.ToBaseUnits("1", a)
	y, e2 := commerce.ToBaseUnits("1", b)
	return e1 == nil && e2 == nil && x.Cmp(y) == 0
}

func (s *Server) handleAgentMerchants(w http.ResponseWriter, r *http.Request) {
	list, err := s.callerMerchants(r.Context(), ownerOf(r))
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	items := make([]merchantView, 0, len(list))
	for _, m := range list {
		items = append(items, newMerchantView(m))
	}
	writeJSON(w, http.StatusOK, map[string]any{"rate": s.agent.DemoRate(), "items": items})
}

// ---- GET /v1/agent/orders/{orderKey} ----

// orderFailureCodes is the merchant's stable failure vocabulary; anything else
// is reported as "other" (merchant text is never forwarded).
var orderFailureCodes = map[string]bool{
	"no_quote": true, "quote_mismatch": true, "too_late_to_book": true, "booking_failed": true, "offer_unavailable": true,
	"price_changed": true, "unknown_outcome_refunded": true, "deadline_missed": true, "unpaid_booking_cancelled": true,
	"unpaid_booking_cancel_pending": true, "unpaid_booking_needs_manual_cancel": true, "unknown_outcome_needs_manual_check": true,
	"escrow_refunded": true, "dispute_refunded": true, "escrow_unexpected": true, "refund_failed": true,
	"reconciling": true, "rate_limited": true, "rebooking": true, "checking_order": true, "chain_lagging": true,
}

type agentOrderView struct {
	Status           string `json:"status"`
	Failure          string `json:"failure,omitempty"`
	BookingReference string `json:"bookingReference,omitempty"`
	QuotedOfferID    string `json:"quotedOfferId,omitempty"`
	DuffelOfferID    string `json:"duffelOfferId,omitempty"`
	Rebooked         *bool  `json:"rebooked,omitempty"`
}

// cleanToken keeps printable ASCII without spaces, capped; "" when s has
// anything else (merchant data is untrusted).
func cleanToken(s string, maxLen int) string {
	if len(s) == 0 || len(s) > maxLen {
		return ""
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return ""
		}
	}
	return s
}

func (s *Server) handleAgentOrder(w http.ResponseWriter, r *http.Request) {
	key, err := parseHash("orderKey", chi.URLParam(r, "orderKey"))
	if err != nil {
		notFoundOrder(w, r)
		return
	}
	v, err := s.store.VaultByOwner(r.Context(), ownerOf(r))
	if errors.Is(err, store.ErrNotFound) {
		notFoundOrder(w, r)
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	orders, err := s.store.ListOrders(r.Context(), v.Address)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	var merchant *common.Address
	for i := range orders {
		if orders[i].OrderKey == key {
			merchant = &orders[i].Merchant
			break
		}
	}
	if merchant == nil {
		notFoundOrder(w, r)
		return
	}
	// Ownership is settled above; a recent answer for this order is reused.
	if v, ok := s.cachedOrder(key); ok {
		writeJSON(w, http.StatusOK, v)
		return
	}
	// The merchant address comes from the indexed order, its URL from the
	// directory: nothing here is taken from the request.
	base := s.merchantBaseURL(r.Context(), *merchant)
	if base == "" {
		s.merchantDown(w, r, "no merchant URL is configured for this order's merchant")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), orderProxyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/air/orders/"+key.Hex(), nil)
	if err != nil {
		s.merchantDown(w, r, "")
		return
	}
	req.Header.Set("Accept", "application/json")
	cl := *s.orderClient
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := cl.Do(req)
	if err != nil {
		s.log.WarnContext(r.Context(), "agent order proxy failed", "request_id", requestID(r.Context()), "err", err)
		s.merchantDown(w, r, "")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, orderProxyMaxBody+1))
	if resp.StatusCode == http.StatusNotFound {
		problem(w, r, http.StatusNotFound, "not-found", "Not Found", "the merchant has not registered this order yet")
		return
	}
	if err != nil || resp.StatusCode != http.StatusOK || len(body) > orderProxyMaxBody {
		s.log.WarnContext(r.Context(), "agent order proxy: bad merchant reply", "request_id", requestID(r.Context()), "status", resp.StatusCode)
		s.merchantDown(w, r, "")
		return
	}
	var up struct {
		Status           string `json:"status"`
		Failure          string `json:"failure"`
		BookingReference string `json:"bookingReference"`
		QuotedOfferID    string `json:"quotedOfferId"`
		DuffelOfferID    string `json:"duffelOfferId"`
		Rebooked         *bool  `json:"rebooked"`
	}
	if json.Unmarshal(body, &up) != nil || cleanToken(up.Status, 32) == "" {
		s.merchantDown(w, r, "")
		return
	}
	out := agentOrderView{
		Status: up.Status, BookingReference: cleanToken(up.BookingReference, 64),
		QuotedOfferID: cleanToken(up.QuotedOfferID, 128), DuffelOfferID: cleanToken(up.DuffelOfferID, 128), Rebooked: up.Rebooked,
	}
	if up.Failure != "" {
		out.Failure = "other"
		if orderFailureCodes[up.Failure] {
			out.Failure = up.Failure
		}
	}
	s.storeOrder(key, out)
	writeJSON(w, http.StatusOK, out)
}

type cachedOrder struct {
	view agentOrderView
	at   time.Time
}

func (s *Server) cachedOrder(key common.Hash) (agentOrderView, bool) {
	s.ordMu.Lock()
	defer s.ordMu.Unlock()
	c, ok := s.ordCache[key]
	if !ok || s.now().Sub(c.at) >= orderProxyCacheTTL {
		return agentOrderView{}, false
	}
	return c.view, true
}

// storeOrder caches a successful merchant answer (errors are never cached).
func (s *Server) storeOrder(key common.Hash, v agentOrderView) {
	s.ordMu.Lock()
	defer s.ordMu.Unlock()
	now := s.now()
	if s.ordCache == nil {
		s.ordCache = map[common.Hash]cachedOrder{}
	}
	if len(s.ordCache) >= maxCachedOrders {
		for k, c := range s.ordCache {
			if now.Sub(c.at) >= orderProxyCacheTTL {
				delete(s.ordCache, k)
			}
		}
		if len(s.ordCache) >= maxCachedOrders {
			s.ordCache = map[common.Hash]cachedOrder{}
		}
	}
	s.ordCache[key] = cachedOrder{view: v, at: now}
}

func (s *Server) merchantDown(w http.ResponseWriter, r *http.Request, detail string) {
	if detail == "" {
		detail = "the merchant could not be reached or returned an unusable reply; retry shortly"
	}
	problem(w, r, http.StatusBadGateway, slugMerchantDown, "Bad Gateway", detail)
}

// ---- GET /v1/agent/tasks/{id}/stream ----

func (s *Server) acquireStream(owner common.Address) bool {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	k := strings.ToLower(owner.Hex())
	if s.streams[k] >= maxStreamsPerOwner {
		return false
	}
	s.streams[k]++
	return true
}

func (s *Server) releaseStream(owner common.Address) {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	k := strings.ToLower(owner.Hex())
	if s.streams[k]--; s.streams[k] <= 0 {
		delete(s.streams, k)
	}
}

// handleAgentStream streams a task's steps as SSE by polling the store, which
// is the source of truth. The terminal status is read BEFORE draining the
// steps: the runner writes its last step before the terminal status, so a task
// seen terminal has all its steps visible and the final drain cannot miss one.
func (s *Server) handleAgentStream(w http.ResponseWriter, r *http.Request) {
	t, ok := s.ownedTask(w, r)
	if !ok {
		return
	}
	resume := r.Header.Get("Last-Event-ID")
	if resume == "" {
		resume = r.URL.Query().Get("after")
	}
	last, ok := afterParam(w, r, resume)
	if !ok {
		return
	}
	owner := ownerOf(r)
	if !s.acquireStream(owner) {
		tooManyRequests(w, r, slugAgentStreams, 5, fmt.Sprintf("at most %d open streams per owner", maxStreamsPerOwner))
		return
	}
	defer s.releaseStream(owner)

	ctx := r.Context()
	if exp, ok := ctx.Value(keyExpiry).(time.Time); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, exp.Sub(s.now()))
		defer cancel()
	}
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-store, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	write := func(format string, a ...any) error {
		_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := fmt.Fprintf(w, format, a...); err != nil {
			return err
		}
		return rc.Flush()
	}
	if write(": connected\n\n") != nil {
		return
	}
	poll := time.NewTicker(s.agentPoll)
	defer poll.Stop()
	beat := time.NewTicker(s.heartbeat)
	defer beat.Stop()
	started := time.Now()
	end := func(status agent.Status) {
		data, _ := json.Marshal(map[string]string{"status": string(status)})
		_ = write("event: end\ndata: %s\n\n", data)
	}
	// wait blocks for one poll interval, sending heartbeats; false = stop.
	wait := func() bool {
		for {
			select {
			case <-ctx.Done():
				return false
			case <-beat.C:
				if write(": keepalive\n\n") != nil {
					return false
				}
			case <-poll.C:
				return true
			}
		}
	}
	failed := false // one store error is retried after a poll interval; two in a row end the stream
	fail := func(err error) bool {
		if ctx.Err() != nil {
			return false
		}
		s.log.WarnContext(ctx, "agent stream store error", "request_id", requestID(ctx), "err", err, "retry", !failed)
		if failed {
			return false
		}
		failed = true
		return wait()
	}
	for {
		terminal := t.Status.Terminal()
		var err error
		if last, err = s.drainSteps(ctx, t.ID, last, write); err != nil {
			if fail(err) {
				continue
			}
			return
		}
		if terminal {
			end(t.Status)
			return
		}
		if t.Status == agent.StatusDraft && time.Since(started) >= s.draftStreamMax {
			// A draft may sit for hours; the client reconnects when it moves on.
			end(t.Status)
			return
		}
		if !wait() {
			return
		}
		cur, err := s.agent.TaskByID(ctx, owner, t.ID)
		if err != nil {
			if fail(err) {
				continue
			}
			return
		}
		failed = false // a full poll cycle succeeded
		t = cur
	}
}

// drainSteps writes every stored step after last, in order, and returns the new position.
func (s *Server) drainSteps(ctx context.Context, id uuid.UUID, last int, write writeFunc) (int, error) {
	for {
		steps, err := s.agent.ListSteps(ctx, id, last, stepsPage)
		if err != nil {
			return last, err
		}
		for _, st := range steps {
			if st.Seq <= last {
				continue // never repeat or reorder
			}
			data, err := json.Marshal(newStepView(st))
			if err != nil {
				return last, err
			}
			if err := write("id: %d\nevent: %s\ndata: %s\n\n", st.Seq, sseName(string(st.Kind)), data); err != nil {
				return last, err
			}
			last = st.Seq
		}
		if len(steps) < stepsPage {
			return last, nil
		}
	}
}

// sseName keeps an event name on one line.
func sseName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, s)
}
