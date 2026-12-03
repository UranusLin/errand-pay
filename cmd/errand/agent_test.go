package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/UranusLin/errand-pay/core/config"
)

func gateLog() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func TestAgentGate_enabledWithoutSecretsWarnsOnceWithNamesOnly(t *testing.T) {
	log, buf := gateLog()
	// The key secret is set (to a value that must never be logged); the
	// Anthropic key is missing.
	cfg := config.Config{AgentEnabled: true, AgentKeySecret: "TOPSECRETVALUE0123456789abcdef0123456789ab="}
	on, missing := agentGate(cfg, log)
	if on || len(missing) != 1 || missing[0] != "ANTHROPIC_API_KEY" {
		t.Fatalf("on=%v missing=%v", on, missing)
	}
	out := buf.String()
	if strings.Count(out, "level=WARN") != 1 || !strings.Contains(out, "ANTHROPIC_API_KEY") {
		t.Fatalf("want exactly one WARN naming ANTHROPIC_API_KEY, got %q", out)
	}
	if strings.Contains(out, "TOPSECRET") || strings.Contains(out, "ERRAND_AGENT_KEY_SECRET") {
		t.Fatalf("log leaks a value or names a variable that is set: %q", out)
	}

	log, buf = gateLog()
	on, missing = agentGate(config.Config{AgentEnabled: true}, log)
	if on || len(missing) != 2 || !strings.Contains(buf.String(), "ANTHROPIC_API_KEY") || !strings.Contains(buf.String(), "ERRAND_AGENT_KEY_SECRET") {
		t.Fatalf("on=%v missing=%v log=%q", on, missing, buf.String())
	}
}

func TestAgentGate_disabledIsQuiet(t *testing.T) {
	log, buf := gateLog()
	on, missing := agentGate(config.Config{AgentEnabled: false}, log)
	if on || missing != nil {
		t.Fatalf("on=%v missing=%v", on, missing)
	}
	if strings.Contains(buf.String(), "level=WARN") || strings.Contains(buf.String(), "level=INFO") || strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("a disabled agent may only log at DEBUG: %q", buf.String())
	}
}

func TestAgentGate_readyStartsQuietly(t *testing.T) {
	log, buf := gateLog()
	on, missing := agentGate(config.Config{AgentEnabled: true, AgentKeySecret: "x", AnthropicAPIKey: "y"}, log)
	if !on || missing != nil || buf.Len() != 0 {
		t.Fatalf("on=%v missing=%v log=%q", on, missing, buf.String())
	}
}
