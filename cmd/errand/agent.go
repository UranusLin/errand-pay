package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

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

// agentGate decides whether the agent runs. Disabled: quietly no. Enabled but
// missing configuration: one WARN naming the missing variables (names only,
// never values) and no agent; the rest of the API is unaffected.
func agentGate(cfg config.Config, log *slog.Logger) (bool, []string) {
	if !cfg.AgentEnabled {
		log.Debug("agent disabled (ERRAND_AGENT_ENABLED=false)")
		return false, nil
	}
	ok, missing := cfg.AgentReady()
	if !ok {
		log.Warn("agent not started: set the missing variables to enable it", "missing", strings.Join(missing, ", "))
		return false, missing
	}
	return true, nil
}

// agentRuntime is the running agent: the service plus the API adapter.
type agentRuntime struct {
	svc *agent.Service
	api api.Agent
}

// agentAdapter joins the Service (drafting, confirm, runs), the Store (reads)
// and the merchant directory into api.Agent.
type agentAdapter struct {
	*agent.Service
	store *agent.Store
	dir   agent.MerchantDirectory
}

func (a agentAdapter) TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (agent.Task, error) {
	return a.store.TaskByID(ctx, owner, id)
}

func (a agentAdapter) TasksByOwner(ctx context.Context, owner common.Address, limit int) ([]agent.Task, error) {
	return a.store.TasksByOwner(ctx, owner, limit)
}

func (a agentAdapter) ListSteps(ctx context.Context, id uuid.UUID, after, limit int) ([]agent.Step, error) {
	return a.store.ListSteps(ctx, id, after, limit)
}

func (a agentAdapter) Merchants(ctx context.Context) ([]agent.MerchantInfo, []string) {
	return a.dir.List(ctx)
}

func (a agentAdapter) DemoRate() string { return agent.DefaultRate }

// buildAgent wires the agent. Only called after agentGate said yes. A set but
// malformed ERRAND_AGENT_KEY_SECRET is an operator error and fails fast (config
// loading already rejects it); only a missing secret degrades to "no agent".
func buildAgent(cfg config.Config, log *slog.Logger, c *chain.Client, st *store.Store, rl *relayer.Relayer, ix *indexer.Indexer) (*agentRuntime, error) {
	kv, err := agent.NewKeyVault(cfg.AgentKeySecret)
	if err != nil {
		return nil, fmt.Errorf("ERRAND_AGENT_KEY_SECRET: %w", err) // the error never carries the value
	}
	astore := agent.NewStore(st)
	ops := vaultops.New(c, rl)
	dir := agent.NewHTTPDirectory(cfg.AirURLs)
	svc, err := agent.NewService(agent.Deps{
		Tasks: astore, Keys: kv, Model: agent.NewAnthropicModel(cfg.AnthropicAPIKey, cfg.AgentModel, agent.WithLogger(log)),
		Merchants: dir, Ops: ops, Chain: c, Payees: st, Log: log,
		Runner: &agent.RunnerDeps{
			Store: astore, Keys: kv, Air: agent.NewHTTPAirClient(nil), Relay: ops, Relayer: rl,
			Vault: agent.NewChainVaultState(c), Events: ix, ChainID: cfg.ChainID,
			Limits: agent.Limits{
				RunsPerDay:  int(min(cfg.AgentMaxRunsPerDay, 100_000)),
				RunsPerHour: int(min(cfg.AgentRunsPerHour, 100_000)),
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("agent: %w", err)
	}
	svc.SetDraftLimits(agent.DraftLimits{PerOwnerDay: int(min(cfg.AgentDraftsPerOwnerDay, 100_000)), GlobalDay: int(min(cfg.AgentDraftsGlobalDay, 100_000))})
	return &agentRuntime{svc: svc, api: agentAdapter{Service: svc, store: astore, dir: dir}}, nil
}
