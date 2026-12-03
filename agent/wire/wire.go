// Package wire builds the agent subsystem the way `errand serve` runs it: the
// agent Service (drafting, confirm, runs) and the adapter that serves it to
// package api. serve and the end-to-end tests share this one construction.
package wire

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/indexer"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// maxCap bounds the configured caps (config.Load already enforces it).
const maxCap = 100_000

// Deps are what Build needs from the rest of serve.
type Deps struct {
	Config  config.Config
	Log     *slog.Logger // default slog.Default()
	Chain   *chain.Client
	Store   *store.Store
	Relayer *relayer.Relayer
	Indexer *indexer.Indexer

	// Model replaces the Anthropic model built from the configuration (tests
	// inject a scripted model). nil: agent.NewAnthropicModel(cfg).
	Model agent.Model
	// Air replaces the HTTP merchant client (nil: agent.NewHTTPAirClient(nil)).
	Air agent.AirClient
	// Limits and Timing override the configured run caps and the runner's
	// waits field by field (zero fields keep the configured or default value).
	Limits agent.Limits
	Timing agent.Timing
	// DraftLimits override the configured draft caps (zero fields keep them).
	DraftLimits agent.DraftLimits
}

// Runtime is the built agent.
type Runtime struct {
	Service *agent.Service
	// API is what api.Deps.Agent takes.
	API   api.Agent
	Store *agent.Store
	// Model is the model the Service uses (Deps.Model or the configured one).
	Model agent.Model
}

// Build wires the agent. A set but malformed ERRAND_AGENT_KEY_SECRET is an
// operator error and fails (config loading already rejects it); callers decide
// beforehand (agentGate in cmd/errand) whether the agent runs at all.
func Build(_ context.Context, d Deps) (*Runtime, error) {
	cfg := d.Config
	if d.Chain == nil || d.Store == nil || d.Relayer == nil || d.Indexer == nil {
		return nil, errors.New("agent wire: Chain, Store, Relayer and Indexer are required")
	}
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	kv, err := agent.NewKeyVault(cfg.AgentKeySecret)
	if err != nil {
		return nil, fmt.Errorf("ERRAND_AGENT_KEY_SECRET: %w", err) // the error never carries the value
	}
	model := d.Model
	if model == nil {
		model = agent.NewAnthropicModel(cfg.AnthropicAPIKey, cfg.AgentModel, agent.WithLogger(log))
	}
	air := d.Air
	if air == nil {
		air = agent.NewHTTPAirClient(nil)
	}
	astore := agent.NewStore(d.Store)
	ops := vaultops.New(d.Chain, d.Relayer)
	dir := agent.NewHTTPDirectory(cfg.AirURLs)

	lim := agent.Limits{
		RunsPerDay:  int(min(cfg.AgentMaxRunsPerDay, maxCap)),
		RunsPerHour: int(min(cfg.AgentRunsPerHour, maxCap)),
	}
	lim = overrideLimits(lim, d.Limits)
	drafts := agent.DraftLimits{
		PerOwnerDay: int(min(cfg.AgentDraftsPerOwnerDay, maxCap)),
		GlobalDay:   int(min(cfg.AgentDraftsGlobalDay, maxCap)),
	}
	if d.DraftLimits.PerOwnerDay > 0 {
		drafts.PerOwnerDay = d.DraftLimits.PerOwnerDay
	}
	if d.DraftLimits.GlobalDay > 0 {
		drafts.GlobalDay = d.DraftLimits.GlobalDay
	}

	svc, err := agent.NewService(agent.Deps{
		Tasks: astore, Keys: kv, Model: model, Merchants: dir, Ops: ops, Chain: d.Chain, Payees: d.Store, Log: log,
		Rate: cfg.DemoRate, DraftLimits: drafts,
		Runner: &agent.RunnerDeps{
			Store: astore, Keys: kv, Air: air, Relay: ops, Relayer: d.Relayer,
			Vault: agent.NewChainVaultState(d.Chain), Events: d.Indexer, ChainID: cfg.ChainID,
			Limits: lim, Timing: d.Timing,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("agent: %w", err)
	}
	return &Runtime{Service: svc, API: Adapter{Service: svc, Store: astore, Dir: dir}, Store: astore, Model: model}, nil
}

// overrideLimits applies the non-zero fields of o over l.
func overrideLimits(l, o agent.Limits) agent.Limits {
	set := func(dst *int, v int) {
		if v > 0 {
			*dst = v
		}
	}
	set(&l.MaxTurns, o.MaxTurns)
	set(&l.MaxToolCalls, o.MaxToolCalls)
	set(&l.MaxInputTokens, o.MaxInputTokens)
	set(&l.MaxOutputTokens, o.MaxOutputTokens)
	set(&l.MaxSearches, o.MaxSearches)
	set(&l.MaxPayments, o.MaxPayments)
	set(&l.RunsPerHour, o.RunsPerHour)
	set(&l.RunsPerDay, o.RunsPerDay)
	if o.MaxActive > 0 {
		l.MaxActive = o.MaxActive
	}
	return l
}

// Adapter joins the Service (drafting, confirm, runs), the Store (reads) and
// the merchant directory into api.Agent.
type Adapter struct {
	*agent.Service
	Store *agent.Store
	Dir   agent.MerchantDirectory
}

var _ api.Agent = Adapter{}

// TaskByID is the owner-scoped task read.
func (a Adapter) TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (agent.Task, error) {
	return a.Store.TaskByID(ctx, owner, id)
}

// TasksByOwner lists the owner's tasks, newest first.
func (a Adapter) TasksByOwner(ctx context.Context, owner common.Address, limit int) ([]agent.Task, error) {
	return a.Store.TasksByOwner(ctx, owner, limit)
}

// ListSteps reads a task's steps (the API checks ownership first).
func (a Adapter) ListSteps(ctx context.Context, id uuid.UUID, after, limit int) ([]agent.Step, error) {
	return a.Store.ListSteps(ctx, id, after, limit)
}

// Merchants is the raw merchant directory.
func (a Adapter) Merchants(ctx context.Context) ([]agent.MerchantInfo, []string) {
	return a.Dir.List(ctx)
}

// DemoRate is the Service's configured rate: the same value drafting, confirm
// and the runner convert with.
func (a Adapter) DemoRate() string { return a.Rate() }
