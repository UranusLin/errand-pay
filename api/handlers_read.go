package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/go-chi/chi/v5"

	"github.com/UranusLin/errand-pay/core/store"
)

func items[T any](xs []T) map[string]any {
	if xs == nil {
		xs = []T{}
	}
	return map[string]any{"items": xs}
}

// listVault resolves the caller's vault for list endpoints. An owner with no
// indexed vault gets an empty list (ok=false, response already written).
func (s *Server) listVault(w http.ResponseWriter, r *http.Request) (common.Address, bool) {
	v, err := s.store.VaultByOwner(r.Context(), ownerOf(r))
	if err == nil {
		return v.Address, true
	}
	if isNotFound(err) {
		writeJSON(w, http.StatusOK, items[struct{}](nil))
		return common.Address{}, false
	}
	s.internal(w, r, err)
	return common.Address{}, false
}

// headCacheTTL: /healthz is unauthenticated and not rate limited, so it reads
// the chain head at most once a second.
const headCacheTTL = time.Second

type headCache struct {
	mu   sync.Mutex
	at   time.Time
	head uint64
}

func (s *Server) cachedHead(ctx context.Context) (uint64, error) {
	c := &s.headCache
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.now()
	if !c.at.IsZero() && now.Sub(c.at) < headCacheTTL && !now.Before(c.at) {
		return c.head, nil
	}
	head, err := s.chain.Head(ctx)
	if err != nil {
		return 0, err
	}
	c.at, c.head = now, head
	return head, nil
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	head, err := s.cachedHead(r.Context())
	if err != nil {
		s.log.ErrorContext(r.Context(), "healthz head", "request_id", requestID(r.Context()), "err", err)
		problem(w, r, http.StatusServiceUnavailable, "unavailable", "Service Unavailable", "chain RPC is unreachable")
		return
	}
	cur, ok, err := s.store.IndexCursor(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	var indexed *int64
	if ok {
		indexed = &cur
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"chainId": s.cfg.ChainID, "head": head, "indexed": indexed, "relayer": s.relayerAddr.Hex(),
	})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	vault, ok := s.listVault(w, r)
	if !ok {
		return
	}
	ts, err := s.store.ListTasks(r.Context(), vault)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]taskView, 0, len(ts))
	for _, t := range ts {
		out = append(out, newTaskView(t))
	}
	writeJSON(w, http.StatusOK, items(out))
}

func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	v, ok := s.ownerVault(w, r)
	if !ok {
		return
	}
	id, err := parseHash("taskId", chi.URLParam(r, "taskId"))
	if err != nil {
		problem(w, r, http.StatusNotFound, "not-found", "Not Found", "no such task")
		return
	}
	ts, err := s.store.ListTasks(r.Context(), v.Address)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for _, t := range ts {
		if t.TaskID == id {
			writeJSON(w, http.StatusOK, newTaskView(t))
			return
		}
	}
	problem(w, r, http.StatusNotFound, "not-found", "Not Found", "no such task")
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	want := r.URL.Query().Get("status")
	if want != "" {
		valid := false
		for _, n := range approvalStatus[1:] {
			valid = valid || n == want
		}
		if !valid {
			badRequest(w, r, "status must be one of pending, approved, rejected, expired")
			return
		}
	}
	vault, ok := s.listVault(w, r)
	if !ok {
		return
	}
	as, err := s.store.ListApprovals(r.Context(), vault)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]approvalView, 0, len(as))
	for _, a := range as {
		name := approvalStatusName(a.Status)
		if want != "" && name != want {
			continue
		}
		av := approvalView{
			ID: a.ID, TaskID: a.TaskID.Hex(), OrderID: a.OrderID.Hex(), Merchant: a.Merchant.Hex(),
			Amount: dec(a.Amount), Status: name,
		}
		if a.CreatedAt > 0 {
			created, expires := a.CreatedAt, a.CreatedAt+approvalTTLSeconds
			av.CreatedAt, av.ExpiresAt = &created, &expires
		}
		out = append(out, av)
	}
	writeJSON(w, http.StatusOK, items(out))
}

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request) {
	vault, ok := s.listVault(w, r)
	if !ok {
		return
	}
	os, err := s.store.ListOrders(r.Context(), vault)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]orderView, 0, len(os))
	for _, o := range os {
		ov := orderView{
			OrderKey: o.OrderKey.Hex(), OrderID: o.OrderID.Hex(), TaskID: o.TaskID.Hex(), Merchant: o.Merchant.Hex(),
			Amount: dec(o.Amount), FulfillBy: o.FulfillBy, Status: o.Status,
		}
		if o.ProofHash != nil {
			ov.ProofHash = hashPtr(*o.ProofHash)
		}
		if o.FulfilledAt > 0 {
			f := o.FulfilledAt
			ov.FulfilledAt = &f
			if s.disputeWin > 0 {
				end := f + s.disputeWin
				ov.DisputeWindowEndsAt = &end
			}
		}
		out = append(out, ov)
	}
	writeJSON(w, http.StatusOK, items(out))
}

func (s *Server) handlePayees(w http.ResponseWriter, r *http.Request) {
	vault, ok := s.listVault(w, r)
	if !ok {
		return
	}
	ps, err := s.store.ListPayees(r.Context(), vault)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]payeeView, 0, len(ps))
	for _, p := range ps {
		out = append(out, payeeView{Payee: p.Payee.Hex(), Allowed: p.Allowed})
	}
	writeJSON(w, http.StatusOK, items(out))
}

const (
	defaultEventLimit = 100
	maxEventLimit     = 500
)

// parseEventID parses "block:logIndex".
func parseEventID(s string) (store.EventPos, bool) {
	b, l, ok := strings.Cut(s, ":")
	if !ok {
		return store.EventPos{}, false
	}
	block, err1 := strconv.ParseUint(b, 10, 63)
	idx, err2 := strconv.ParseUint(l, 10, 31) // events.log_index is a signed int32
	if err1 != nil || err2 != nil {
		return store.EventPos{}, false
	}
	return store.EventPos{Block: block, LogIndex: uint(idx)}, true
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	var after store.EventPos
	if a := r.URL.Query().Get("after"); a != "" {
		p, ok := parseEventID(a)
		if !ok {
			badRequest(w, r, "after must look like <block>:<logIndex>")
			return
		}
		after = p
	}
	limit := defaultEventLimit
	if l := r.URL.Query().Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > maxEventLimit {
			badRequest(w, r, fmt.Sprintf("limit must be between 1 and %d", maxEventLimit))
			return
		}
		limit = n
	}
	vault, ok := s.listVault(w, r)
	if !ok {
		return
	}
	evs, err := s.store.ListEvents(r.Context(), vault, after, limit)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]eventView, 0, len(evs))
	for _, e := range evs {
		out = append(out, newEventView(e))
	}
	resp := items(out)
	if len(evs) > 0 {
		resp["next"] = eventID(evs[len(evs)-1].Pos())
	}
	writeJSON(w, http.StatusOK, resp)
}
