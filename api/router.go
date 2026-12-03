package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/UranusLin/errand-pay/agent"

	"github.com/ethereum/go-ethereum/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

var errBadOrigin = errors.New("ERRAND_PUBLIC_ORIGIN must be an http(s) origin such as https://app.example.com")

type jsonRaw = json.RawMessage

// VaultService is the slice of *vaultops.Service the API uses.
type VaultService interface {
	EnsureVault(ctx context.Context, owner common.Address) (common.Address, relayer.Result, error)
	PrepareOwnerOp(ctx context.Context, owner common.Address, data []byte) (json.RawMessage, *big.Int, uint64, error)
	RelayOwnerOp(ctx context.Context, req vaultops.OwnerOpRequest) (relayer.Result, error)
	RelaySessionOp(ctx context.Context, req vaultops.SessionOpRequest) (relayer.Result, error)
}

// Store is the slice of *store.Store the API uses.
type Store interface {
	CreateNonce(ctx context.Context, nonce string, expires time.Time) error
	ConsumeNonce(ctx context.Context, nonce string, now time.Time) (bool, error)
	IndexCursor(ctx context.Context) (int64, bool, error)
	VaultByOwner(ctx context.Context, owner common.Address) (store.Vault, error)
	ListEvents(ctx context.Context, vault common.Address, after store.EventPos, limit int) ([]store.Event, error)
	ListTasks(ctx context.Context, vault common.Address) ([]store.Task, error)
	ListApprovals(ctx context.Context, vault common.Address) ([]store.Approval, error)
	ListOrders(ctx context.Context, vault common.Address) ([]store.Order, error)
	ListPayees(ctx context.Context, vault common.Address) ([]store.Payee, error)
	GetRelayTx(ctx context.Context, id uuid.UUID) (store.RelayTx, error)
	// CountRelayTxs counts gas-spending relay rows created since `since` (kind "" = all).
	CountRelayTxs(ctx context.Context, since time.Time, kind string) (int, error)
}

// Chain is the small set of node reads the API needs.
type Chain interface {
	Head(ctx context.Context) (uint64, error)
	// VaultOf returns the deterministic vault address of owner.
	VaultOf(ctx context.Context, owner common.Address) (addr common.Address, deployed bool, err error)
	// VaultBalances returns the vault's token balance and remainingToday.
	VaultBalances(ctx context.Context, vault common.Address) (balance, remainingToday *big.Int, err error)
}

// EventSource is satisfied by *indexer.Indexer.
type EventSource interface {
	Subscribe() (<-chan store.Event, func())
}

// Deps wires the API.
type Deps struct {
	Config         config.Config // ChainID, PublicOrigin, SessionSecret, TrustProxy
	RelayerAddress common.Address
	Vaults         VaultService
	Store          Store
	Chain          Chain
	Events         EventSource
	Logger         *slog.Logger     // default slog.Default()
	Now            func() time.Time // default time.Now
	// HeartbeatInterval is the SSE comment interval (default 15s).
	HeartbeatInterval time.Duration
	// Agent serves /v1/agent/*. nil = disabled: those routes answer 503
	// agent-unavailable and everything else works unchanged.
	Agent Agent
	// AgentMissing names (never values) of the configuration the agent lacks;
	// used only in the 503 detail.
	AgentMissing []string
	// AgentPollInterval is how often an agent stream polls the store (default 1s).
	AgentPollInterval time.Duration
	// AgentDraftStreamMax ends an agent stream on a task that stays draft (default 10m).
	AgentDraftStreamMax time.Duration
	// DisputeWindow is the escrow's dispute window in seconds (deployments
	// file); 0 leaves disputeWindowEndsAt out of GET /v1/orders.
	DisputeWindow uint64
	// HTTPClient is used to reach merchants for the order proxy (default: a
	// plain client; redirects are never followed and calls time out in 5s).
	HTTPClient *http.Client
}

// Server holds the handler state.
type Server struct {
	cfg         config.Config
	origin      string
	host        string
	secure      bool
	secret      []byte
	relayerAddr common.Address
	vaults      VaultService
	store       Store
	chain       Chain
	events      EventSource
	log         *slog.Logger
	now         func() time.Time
	headCache   headCache // /healthz reuses the chain head for headCacheTTL
	heartbeat   time.Duration
	ipLim       *limiter
	taskLim     *limiter
	ownerLim    *limiter // owner POSTs that reach the relayer
	prepLim     *limiter // prepare
	maxVaults   uint64
	disputeWin  uint64
	maxRelays   uint64

	agent          Agent
	agentMissing   []string
	agentPoll      time.Duration
	orderClient    *http.Client
	agentLim       *limiter // owner confirm/cancel
	agentDraftLm   *limiter // owner POST /v1/agent/tasks (paid model call)
	mcMu           sync.Mutex
	mcAt           time.Time
	mcFresh        []agent.MerchantInfo
	mcByAddr       map[common.Address]agent.MerchantInfo
	draftStreamMax time.Duration
	agentReadLim   *limiter // merchants and orders
	ordMu          sync.Mutex
	ordCache       map[common.Hash]cachedOrder // order proxy answers, orderProxyCacheTTL
	streamMu       sync.Mutex
	streams        map[string]int // open agent streams per owner
}

// New validates d and builds the HTTP handler.
func New(d Deps) (http.Handler, error) {
	origin, host, secure, err := parseOrigin(d.Config.PublicOrigin)
	if err != nil {
		return nil, err
	}
	if len(d.Config.SessionSecret) < 32 {
		return nil, errors.New("api: session secret must be at least 32 bytes")
	}
	if d.Vaults == nil || d.Store == nil || d.Chain == nil || d.Events == nil {
		return nil, errors.New("api: Vaults, Store, Chain and Events are required")
	}
	s := &Server{
		cfg: d.Config, origin: origin, host: host, secure: secure, secret: []byte(d.Config.SessionSecret),
		relayerAddr: d.RelayerAddress, vaults: d.Vaults, store: d.Store, chain: d.Chain, events: d.Events,
		log: d.Logger, now: d.Now, heartbeat: d.HeartbeatInterval, disputeWin: d.DisputeWindow,
	}
	s.agent, s.agentMissing, s.agentPoll, s.orderClient = d.Agent, d.AgentMissing, d.AgentPollInterval, d.HTTPClient
	s.streams = map[string]int{}
	if s.agentPoll <= 0 {
		s.agentPoll = defaultAgentPoll
	}
	if s.orderClient == nil {
		s.orderClient = &http.Client{}
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.heartbeat <= 0 {
		s.heartbeat = 15 * time.Second
	}
	s.ipLim = newLimiter(ipRequestsPerMinute, s.now)
	s.taskLim = newLimiter(sessionOpsPerMinute, s.now)
	s.ownerLim = newLimiter(ownerRelaysPerMinute, s.now)
	s.prepLim = newLimiter(ownerPreparesPerMinute, s.now)
	s.agentLim = newLimiter(agentRequestsPerMinute, s.now)
	s.agentReadLim = newLimiter(agentReadsPerMinute, s.now)
	s.agentDraftLm = newLimiter(agentDraftsPerMinute, s.now)
	s.draftStreamMax = d.AgentDraftStreamMax
	if s.draftStreamMax <= 0 {
		s.draftStreamMax = defaultDraftStreamMax
	}
	s.maxVaults, s.maxRelays = d.Config.MaxVaultsPerDay, d.Config.MaxRelaysPerDay
	if s.maxVaults == 0 {
		s.maxVaults = defaultMaxVaultsPerDay
	}
	if s.maxRelays == 0 {
		s.maxRelays = defaultMaxRelaysPerDay
	}
	return s.routes(), nil
}

func (s *Server) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(s.requestID, s.recoverPanics, s.logRequests, securityHeaders, s.cors, limitBody)
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		problem(w, r, http.StatusNotFound, "not-found", "Not Found", "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		problem(w, r, http.StatusMethodNotAllowed, "method-not-allowed", "Method Not Allowed", "method not allowed")
	})

	r.Get("/healthz", s.handleHealthz)
	r.Route("/v1", func(r chi.Router) {
		// Unauthenticated: per-IP budget.
		r.Group(func(r chi.Router) {
			r.Use(s.ipLimit)
			r.Get("/auth/nonce", s.handleNonce)
			r.With(s.sameOrigin).Post("/auth/verify", s.handleVerify)
			r.Post("/session/ops", s.handleSessionOp)
			r.Get("/session/txs/{id}", s.handleSessionTx)
		})
		// Owner (cookie session).
		r.Group(func(r chi.Router) {
			r.Use(s.requireOwner)
			r.Get("/vault", s.handleGetVault)
			r.Get("/txs/{id}", s.handleTx)
			r.Get("/tasks", s.handleTasks)
			r.Get("/tasks/{taskId}", s.handleTask)
			r.Get("/approvals", s.handleApprovals)
			r.Get("/orders", s.handleOrders)
			r.Get("/payees", s.handlePayees)
			r.Get("/events", s.handleEvents)
			r.Get("/stream", s.handleStream)
			r.Route("/agent", func(r chi.Router) {
				r.Use(s.agentAvailable)
				r.Get("/tasks", s.handleAgentTasks)
				r.Get("/tasks/{id}", s.handleAgentTask)
				r.Get("/tasks/{id}/steps", s.handleAgentSteps)
				r.Get("/tasks/{id}/stream", s.handleAgentStream)
				r.With(s.ownerLimit(s.agentReadLim)).Get("/merchants", s.handleAgentMerchants)
				r.With(s.ownerLimit(s.agentReadLim)).Get("/orders/{orderKey}", s.handleAgentOrder)
				r.With(s.sameOrigin, s.ipLimit, s.ownerLimit(s.agentDraftLm)).Post("/tasks", s.handleAgentDraft)
				r.Group(func(r chi.Router) {
					r.Use(s.sameOrigin, s.ipLimit, s.ownerLimit(s.agentLim))
					r.Post("/tasks/{id}/confirm", s.handleAgentConfirm)
					r.Post("/tasks/{id}/cancel", s.handleAgentCancel)
				})
			})
			r.Group(func(r chi.Router) {
				r.Use(s.sameOrigin)
				r.Post("/auth/logout", s.handleLogout)
				// Everything below is sponsored by the relayer: per-IP and
				// per-owner budgets apply before any service call.
				r.Group(func(r chi.Router) {
					r.Use(s.ipLimit)
					r.With(s.ownerLimit(s.prepLim)).Post("/vault/ops/prepare", s.handlePrepare)
					r.With(s.ownerLimit(s.ownerLim)).Post("/vault", s.handleCreateVault)
					r.With(s.ownerLimit(s.ownerLim)).Post("/vault/ops", s.handleRelay)
				})
			})
		})
	})
	return r
}

// NewServer builds an http.Server with the hardening timeouts. WriteTimeout is
// generous for plain responses; the SSE handler extends its own deadline per
// write via http.ResponseController. baseCtx is the parent of every request
// context so shutdown ends open streams.
func NewServer(baseCtx context.Context, addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
		BaseContext:    func(_ net.Listener) context.Context { return baseCtx },
	}
}

// ---- middleware ----

// recoverPanics turns a panic in a handler or dependency into a logged 500
// problem. http.ErrAbortHandler is re-panicked so net/http aborts quietly.
func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler { //nolint:errorlint // sentinel compared by identity, as net/http does
				panic(rec)
			}
			s.log.ErrorContext(r.Context(), "panic in handler", "request_id", requestID(r.Context()),
				"method", r.Method, "path", r.URL.Path, "panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
			problem(w, r, http.StatusInternalServerError, "internal", "Internal Server Error",
				"internal error; quote request id "+requestID(r.Context())+" to the operator")
		}()
		next.ServeHTTP(w, r)
	})
}

// ownerLimit charges the session's owner against l.
func (s *Server) ownerLimit(l *limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ok, wait := l.allow(strings.ToLower(ownerOf(r).Hex())); !ok {
				tooManyRequests(w, r, slugLimitedOwner, retrySeconds(wait), "too many requests for this owner; slow down")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// dailyCap enforces the global caps on sponsored transactions from the
// database (count of non-failed relay rows in the last 24 h). It writes a 429
// and returns false when kind (or, for kind "", any relay) is at its cap. The
// check precedes the service call and is soft: concurrent requests may
// overshoot by the number in flight.
func (s *Server) dailyCap(w http.ResponseWriter, r *http.Request, kind string, limit uint64, slug string) bool {
	n, err := s.store.CountRelayTxs(r.Context(), s.now().Add(-24*time.Hour), kind)
	if err != nil {
		s.internal(w, r, err)
		return false
	}
	if uint64(max(n, 0)) >= limit {
		w.Header().Set("Retry-After", "3600")
		problem(w, r, http.StatusTooManyRequests, slug, "Too Many Requests",
			"the daily limit for sponsored transactions has been reached; try again later")
		return false
	}
	return true
}

func withOwner(ctx context.Context, o common.Address) context.Context {
	return context.WithValue(ctx, keyOwner, o)
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyRequestID, id)))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and deadlines.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logRequests logs method, path and status only: never headers, cookies, query
// strings or bodies.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		s.log.InfoContext(r.Context(), "http", "request_id", requestID(r.Context()), "method", r.Method,
			"path", r.URL.Path, "status", sw.status, "dur_ms", time.Since(start).Milliseconds())
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// cors allows only the public origin, with credentials.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")
		if o := r.Header.Get("Origin"); o != "" && o == s.origin {
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, Last-Event-ID")
				h.Set("Access-Control-Max-Age", "600")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---- small helpers ----

func isNotFound(err error) bool { return errors.Is(err, store.ErrNotFound) }

func hex0x(b []byte) string { return "0x" + hex.EncodeToString(b) }

func u64s(n uint64) string { return strconv.FormatUint(n, 10) }

var opList = strings.Join(vaultops.OwnerOpNames, ", ")

func marshalEvent(e store.Event) ([]byte, error) {
	b, err := json.Marshal(newEventView(e))
	if err != nil {
		return nil, fmt.Errorf("marshal event: %w", err)
	}
	return b, nil
}
