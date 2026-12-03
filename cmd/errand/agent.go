package main

import (
	"log/slog"
	"strings"

	"github.com/UranusLin/errand-pay/core/config"
)

// agentGate decides whether the agent runs and logs the decision once:
// INFO "agent enabled" with the model and the number of configured merchant
// URLs (no secrets, no URLs), INFO "agent disabled", or, when enabled but
// missing configuration, one WARN naming the missing variables (names only,
// never values); the rest of the API is unaffected.
func agentGate(cfg config.Config, log *slog.Logger) (bool, []string) {
	if !cfg.AgentEnabled {
		log.Info("agent disabled", "reason", "ERRAND_AGENT_ENABLED is not true")
		return false, nil
	}
	ok, missing := cfg.AgentReady()
	if !ok {
		log.Warn("agent disabled: set the missing variables to enable it", "missing", strings.Join(missing, ", "))
		return false, missing
	}
	log.Info("agent enabled", "model", cfg.AgentModel, "merchants", len(cfg.AirURLs))
	return true, nil
}

// The agent itself is built by agent/wire.Build (shared with the end-to-end tests).
