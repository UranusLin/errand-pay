// Package config loads Errand's runtime configuration from environment
// variables. Secrets are only ever read from the environment and are never
// echoed in error messages.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/UranusLin/errand-pay/core/commerce"
)

const minSessionSecretLen = 32

// Config is the process configuration.
type Config struct {
	RPCURL          string        // ERRAND_RPC_URL
	ChainID         uint64        // ERRAND_CHAIN_ID
	DeploymentsPath string        // ERRAND_DEPLOYMENTS
	DatabaseURL     string        // ERRAND_DATABASE_URL (required)
	RelayerKey      string        // ERRAND_RELAYER_PK (required for serve; hex, 0x optional)
	HTTPAddr        string        // ERRAND_HTTP_ADDR
	PublicOrigin    string        // ERRAND_PUBLIC_ORIGIN (SIWE domain/URI check)
	SessionSecret   string        // ERRAND_SESSION_SECRET (required, >= 32 bytes)
	PollInterval    time.Duration // ERRAND_POLL_INTERVAL
	Confirmations   uint64        // ERRAND_CONFIRMATIONS
	MaxVaultsPerDay uint64        // ERRAND_MAX_VAULTS_PER_DAY (sponsored vault deployments per 24 h, default 200)
	MaxRelaysPerDay uint64        // ERRAND_MAX_RELAYS_PER_DAY (all relayed transactions per 24 h, default 5000)
	TrustProxy      bool          // ERRAND_TRUST_PROXY (use X-Forwarded-For for client IPs; default false)
	IndexerBatch    uint64        // ERRAND_INDEXER_BATCH (max blocks per eth_getLogs, 1..10000, default 1000)
	MaxGas          uint64        // ERRAND_MAX_GAS (gas ceiling per sponsored transaction, 100000..30000000, default 6000000)

	// Agent settings. None of the secrets is required by Load: the API runs
	// without the agent (see AgentReady).
	AgentEnabled       bool   // ERRAND_AGENT_ENABLED (default true)
	AgentKeySecret     string // ERRAND_AGENT_KEY_SECRET (base64 of 32 bytes; encrypts session keys; never logged)
	AgentModel         string // ERRAND_AGENT_MODEL (default claude-sonnet-5-5)
	AgentMaxRunsPerDay uint64 // ERRAND_AGENT_MAX_RUNS_PER_DAY (1..100000, default 200)
	AgentRunsPerHour   uint64 // ERRAND_AGENT_RUNS_PER_HOUR (runs started per owner per hour, 1..100000, default 5)
	AnthropicAPIKey    string // ANTHROPIC_API_KEY (never logged)
	// Draft caps (rolling 24 h; every draft is a paid model call).
	AgentDraftsPerOwnerDay uint64   // ERRAND_AGENT_DRAFTS_PER_OWNER_DAY (1..100000, default 30)
	AgentDraftsGlobalDay   uint64   // ERRAND_AGENT_DRAFTS_GLOBAL_DAY (1..100000, default 500)
	AirURLs                []string // ERRAND_AIR_URLS (comma-separated merchant base URLs, at most 8)
	// DemoRate is the demo tUSD8-per-USD rate the agent converts budgets with
	// and the API reports (DEMO_USD_RATE, the variable the merchants read too;
	// positive decimal, at most 6 fractional digits, default 0.01).
	DemoRate string
}

const (
	maxIndexerBatch = 10000
	minMaxGas       = 100_000
	maxMaxGas       = 30_000_000

	maxAgentRunsPerDay = 100_000
	maxAirURLs         = 8
	agentKeyLen        = 32
)

// AgentReady reports whether everything the agent needs is configured. When it
// is not, it returns the names (never the values) of what is missing.
func (c Config) AgentReady() (bool, []string) {
	var missing []string
	if c.AgentKeySecret == "" {
		missing = append(missing, "ERRAND_AGENT_KEY_SECRET")
	}
	if c.AnthropicAPIKey == "" {
		missing = append(missing, "ANTHROPIC_API_KEY")
	}
	return len(missing) == 0, missing
}

// Load reads the configuration from the environment. Every missing or invalid
// variable is reported in a single joined error.
func Load() (Config, error) {
	var errs []error
	c := Config{
		RPCURL:          str("ERRAND_RPC_URL", "https://rpc-test.qday.info"),
		DeploymentsPath: str("ERRAND_DEPLOYMENTS", "contracts/script/deployments/44005.json"),
		DatabaseURL:     os.Getenv("ERRAND_DATABASE_URL"),
		RelayerKey:      os.Getenv("ERRAND_RELAYER_PK"),
		HTTPAddr:        str("ERRAND_HTTP_ADDR", ":8080"),
		PublicOrigin:    str("ERRAND_PUBLIC_ORIGIN", "http://localhost:3000"),
		SessionSecret:   os.Getenv("ERRAND_SESSION_SECRET"),
	}

	var err error
	if c.ChainID, err = uintVar("ERRAND_CHAIN_ID", 44005); err != nil {
		errs = append(errs, err)
	}
	if c.Confirmations, err = uintVar("ERRAND_CONFIRMATIONS", 2); err != nil {
		errs = append(errs, err)
	}
	if c.MaxVaultsPerDay, err = positiveVar("ERRAND_MAX_VAULTS_PER_DAY", 200); err != nil {
		errs = append(errs, err)
	}
	if c.MaxRelaysPerDay, err = positiveVar("ERRAND_MAX_RELAYS_PER_DAY", 5000); err != nil {
		errs = append(errs, err)
	}
	if c.IndexerBatch, err = uintVar("ERRAND_INDEXER_BATCH", 1000); err != nil || c.IndexerBatch == 0 || c.IndexerBatch > maxIndexerBatch {
		errs = append(errs, fmt.Errorf("ERRAND_INDEXER_BATCH must be an integer from 1 to %d", maxIndexerBatch))
	}
	if c.MaxGas, err = uintVar("ERRAND_MAX_GAS", 6_000_000); err != nil || c.MaxGas < minMaxGas || c.MaxGas > maxMaxGas {
		errs = append(errs, fmt.Errorf("ERRAND_MAX_GAS must be an integer from %d to %d", minMaxGas, maxMaxGas))
	}
	if c.PollInterval, err = durationVar("ERRAND_POLL_INTERVAL", 2*time.Second); err != nil {
		errs = append(errs, err)
	}

	if c.TrustProxy, err = boolVar("ERRAND_TRUST_PROXY"); err != nil {
		errs = append(errs, err)
	}

	if c.AgentEnabled, err = boolVarDefault("ERRAND_AGENT_ENABLED", true); err != nil {
		errs = append(errs, err)
	}
	c.AgentKeySecret = os.Getenv("ERRAND_AGENT_KEY_SECRET")
	if c.AgentKeySecret != "" {
		if b, derr := base64.StdEncoding.DecodeString(c.AgentKeySecret); derr != nil || len(b) != agentKeyLen {
			errs = append(errs, fmt.Errorf("ERRAND_AGENT_KEY_SECRET must be standard base64 of exactly %d bytes", agentKeyLen))
		}
	}
	c.AgentModel = str("ERRAND_AGENT_MODEL", "claude-sonnet-5-5")
	c.AnthropicAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	if c.AgentMaxRunsPerDay, err = uintVar("ERRAND_AGENT_MAX_RUNS_PER_DAY", 200); err != nil || c.AgentMaxRunsPerDay == 0 || c.AgentMaxRunsPerDay > maxAgentRunsPerDay {
		errs = append(errs, fmt.Errorf("ERRAND_AGENT_MAX_RUNS_PER_DAY must be an integer from 1 to %d", maxAgentRunsPerDay))
	}
	if c.AgentRunsPerHour, err = uintVar("ERRAND_AGENT_RUNS_PER_HOUR", 5); err != nil || c.AgentRunsPerHour == 0 || c.AgentRunsPerHour > maxAgentRunsPerDay {
		errs = append(errs, fmt.Errorf("ERRAND_AGENT_RUNS_PER_HOUR must be an integer from 1 to %d", maxAgentRunsPerDay))
	}
	if c.AgentDraftsPerOwnerDay, err = uintVar("ERRAND_AGENT_DRAFTS_PER_OWNER_DAY", 30); err != nil || c.AgentDraftsPerOwnerDay == 0 || c.AgentDraftsPerOwnerDay > maxAgentRunsPerDay {
		errs = append(errs, fmt.Errorf("ERRAND_AGENT_DRAFTS_PER_OWNER_DAY must be an integer from 1 to %d", maxAgentRunsPerDay))
	}
	if c.AgentDraftsGlobalDay, err = uintVar("ERRAND_AGENT_DRAFTS_GLOBAL_DAY", 500); err != nil || c.AgentDraftsGlobalDay == 0 || c.AgentDraftsGlobalDay > maxAgentRunsPerDay {
		errs = append(errs, fmt.Errorf("ERRAND_AGENT_DRAFTS_GLOBAL_DAY must be an integer from 1 to %d", maxAgentRunsPerDay))
	}
	c.DemoRate = strings.TrimSpace(str("DEMO_USD_RATE", "0.01"))
	if _, err := commerce.ToBaseUnits("1", c.DemoRate); err != nil {
		errs = append(errs, errors.New("DEMO_USD_RATE must be a positive decimal with at most 6 fractional digits, such as 0.01"))
	}
	if c.AirURLs, err = urlList("ERRAND_AIR_URLS", "http://127.0.0.1:8090", maxAirURLs); err != nil {
		errs = append(errs, err)
	}

	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("ERRAND_DATABASE_URL is required"))
	}
	switch {
	case c.SessionSecret == "":
		errs = append(errs, errors.New("ERRAND_SESSION_SECRET is required"))
	case len(c.SessionSecret) < minSessionSecretLen:
		errs = append(errs, fmt.Errorf("ERRAND_SESSION_SECRET must be at least %d bytes", minSessionSecretLen))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return c, nil
}

func str(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func uintVar(name string, def uint64) (uint64, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a non-negative integer", name)
	}
	return n, nil
}

func durationVar(name string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 2s", name)
	}
	return d, nil
}

func boolVar(name string) (bool, error) {
	v := os.Getenv(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", name)
	}
	return b, nil
}

func positiveVar(name string, def uint64) (uint64, error) {
	n, err := uintVar(name, def)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func boolVarDefault(name string, def bool) (bool, error) {
	if os.Getenv(name) == "" {
		return def, nil
	}
	return boolVar(name)
}

// urlList parses a comma-separated list of http/https URLs.
func urlList(name, def string, limit int) ([]string, error) {
	raw := str(name, def)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		u, err := url.Parse(part)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(part, "#") {
			return nil, fmt.Errorf("%s must be a comma-separated list of http(s) URLs without credentials, query or fragment", name)
		}
		out = append(out, part)
	}
	if len(out) == 0 || len(out) > limit {
		return nil, fmt.Errorf("%s must list between 1 and %d URLs", name, limit)
	}
	return out, nil
}
