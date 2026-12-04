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

// Final wave G15: the startup log says whether the agent runs, once.
func TestAgentGate_disabledLogsOnce(t *testing.T) {
	log, buf := gateLog()
	on, missing := agentGate(config.Config{AgentEnabled: false}, log)
	if on || missing != nil {
		t.Fatalf("on=%v missing=%v", on, missing)
	}
	out := buf.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "level=INFO") || !strings.Contains(out, `msg="agent disabled"`) {
		t.Fatalf("want one INFO \"agent disabled\", got %q", out)
	}
}

func TestAgentGate_readyLogsModelAndMerchantCount(t *testing.T) {
	log, buf := gateLog()
	cfg := config.Config{
		AgentEnabled: true, AgentKeySecret: "TOPSECRETVALUE", AnthropicAPIKey: "sk-ant-SECRETKEY", AgentModel: "claude-sonnet-5-5",
		AirURLs: []string{"http://127.0.0.1:8090", "http://127.0.0.1:8091"},
	}
	on, missing := agentGate(cfg, log)
	if !on || missing != nil {
		t.Fatalf("on=%v missing=%v", on, missing)
	}
	out := buf.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "level=INFO") || !strings.Contains(out, `msg="agent enabled"`) ||
		!strings.Contains(out, "model=claude-sonnet-5-5") || !strings.Contains(out, "merchants=2") {
		t.Fatalf("want one INFO \"agent enabled\" with model and merchant count, got %q", out)
	}
	for _, leak := range []string{"TOPSECRET", "SECRETKEY", "127.0.0.1"} {
		if strings.Contains(out, leak) {
			t.Fatalf("startup log carries %q: %q", leak, out)
		}
	}
}
