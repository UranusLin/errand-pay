package main

import (
	"log/slog"
	"strings"

	"github.com/UranusLin/errand-pay/core/config"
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

// The agent itself is built by agent/wire.Build (shared with the end-to-end tests).
