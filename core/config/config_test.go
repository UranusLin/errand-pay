package config_test

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/UranusLin/errand-pay/core/config"
)

const validSecret = "0123456789abcdef0123456789abcdef"

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"ERRAND_RPC_URL", "ERRAND_CHAIN_ID", "ERRAND_DEPLOYMENTS", "ERRAND_DATABASE_URL",
		"ERRAND_RELAYER_PK", "ERRAND_HTTP_ADDR", "ERRAND_PUBLIC_ORIGIN",
		"ERRAND_SESSION_SECRET", "ERRAND_POLL_INTERVAL", "ERRAND_CONFIRMATIONS", "ERRAND_TRUST_PROXY", "ERRAND_MAX_VAULTS_PER_DAY", "ERRAND_MAX_RELAYS_PER_DAY",
		"ERRAND_INDEXER_BATCH", "ERRAND_MAX_GAS",
		"ERRAND_AGENT_ENABLED", "ERRAND_AGENT_KEY_SECRET", "ERRAND_AGENT_MODEL",
		"ERRAND_AGENT_MAX_RUNS_PER_DAY", "ERRAND_AGENT_RUNS_PER_HOUR", "ERRAND_AGENT_DRAFTS_PER_OWNER_DAY", "ERRAND_AGENT_DRAFTS_GLOBAL_DAY", "ANTHROPIC_API_KEY", "ERRAND_AIR_URLS", "DEMO_USD_RATE",
	} {
		t.Setenv(k, "")
	}
}

func TestLoad_defaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://errand:errand@localhost:55432/errand")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)

	got, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := config.Config{
		RPCURL:          "https://rpc-test.qday.info",
		ChainID:         44005,
		DeploymentsPath: "contracts/script/deployments/44005.json",
		DatabaseURL:     "postgres://errand:errand@localhost:55432/errand",
		HTTPAddr:        ":8080",
		PublicOrigin:    "http://localhost:3000",
		SessionSecret:   validSecret,
		PollInterval:    2 * time.Second,
		Confirmations:   2,
		MaxVaultsPerDay: 200,
		MaxRelaysPerDay: 5000,
		IndexerBatch:    1000,
		MaxGas:          6_000_000,

		AgentEnabled:           true,
		AgentModel:             "claude-sonnet-5-5",
		AgentMaxRunsPerDay:     200,
		AgentRunsPerHour:       5,
		AgentDraftsPerOwnerDay: 30,
		AgentDraftsGlobalDay:   500,
		AirURLs:                []string{"http://127.0.0.1:8090"},
		DemoRate:               "0.01",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoad_reportsAllMissing(t *testing.T) {
	clearEnv(t)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	for _, name := range []string{"ERRAND_DATABASE_URL", "ERRAND_SESSION_SECRET"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestLoad_rejectsShortSecret(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", "too-short")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "ERRAND_SESSION_SECRET") {
		t.Errorf("error %q does not mention ERRAND_SESSION_SECRET", err)
	}
	if strings.Contains(err.Error(), "too-short") {
		t.Errorf("error leaks secret value: %q", err)
	}
}

func TestLoad_overridesAndInvalid(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)
	t.Setenv("ERRAND_CHAIN_ID", "44001")
	t.Setenv("ERRAND_POLL_INTERVAL", "500ms")
	t.Setenv("ERRAND_CONFIRMATIONS", "5")
	got, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ChainID != 44001 || got.PollInterval != 500*time.Millisecond || got.Confirmations != 5 {
		t.Fatalf("overrides not applied: %+v", got)
	}

	t.Setenv("ERRAND_CHAIN_ID", "abc")
	t.Setenv("ERRAND_POLL_INTERVAL", "soon")
	_, err = config.Load()
	if err == nil || !strings.Contains(err.Error(), "ERRAND_CHAIN_ID") || !strings.Contains(err.Error(), "ERRAND_POLL_INTERVAL") {
		t.Fatalf("expected both invalid vars reported, got %v", err)
	}
}

func TestLoad_trustProxy(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)
	t.Setenv("ERRAND_TRUST_PROXY", "true")
	got, err := config.Load()
	if err != nil || !got.TrustProxy {
		t.Fatalf("TrustProxy = %v, err %v", got.TrustProxy, err)
	}
	t.Setenv("ERRAND_TRUST_PROXY", "maybe")
	if _, err := config.Load(); err == nil {
		t.Fatal("invalid ERRAND_TRUST_PROXY must fail")
	}
}

func TestLoad_dailyCaps(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)
	t.Setenv("ERRAND_MAX_VAULTS_PER_DAY", "7")
	t.Setenv("ERRAND_MAX_RELAYS_PER_DAY", "99")
	got, err := config.Load()
	if err != nil || got.MaxVaultsPerDay != 7 || got.MaxRelaysPerDay != 99 {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, bad := range []string{"0", "-1", "x"} {
		t.Setenv("ERRAND_MAX_VAULTS_PER_DAY", bad)
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "ERRAND_MAX_VAULTS_PER_DAY") {
			t.Fatalf("%q accepted: %v", bad, err)
		}
	}
}

func TestLoad_indexerBatch(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)
	for _, ok := range []struct {
		v    string
		want uint64
	}{{"1", 1}, {"500", 500}, {"10000", 10000}} {
		t.Setenv("ERRAND_INDEXER_BATCH", ok.v)
		got, err := config.Load()
		if err != nil || got.IndexerBatch != ok.want {
			t.Fatalf("%s: %d, %v", ok.v, got.IndexerBatch, err)
		}
	}
	for _, bad := range []string{"0", "10001", "-1", "lots"} {
		t.Setenv("ERRAND_INDEXER_BATCH", bad)
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "ERRAND_INDEXER_BATCH") {
			t.Fatalf("%s: err = %v", bad, err)
		}
	}
}

func TestLoad_maxGas(t *testing.T) {
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)
	for _, ok := range []struct {
		v    string
		want uint64
	}{{"100000", 100_000}, {"8000000", 8_000_000}, {"30000000", 30_000_000}} {
		t.Setenv("ERRAND_MAX_GAS", ok.v)
		got, err := config.Load()
		if err != nil || got.MaxGas != ok.want {
			t.Fatalf("%s: %d, %v", ok.v, got.MaxGas, err)
		}
	}
	for _, bad := range []string{"0", "99999", "30000001", "-1", "6M"} {
		t.Setenv("ERRAND_MAX_GAS", bad)
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "ERRAND_MAX_GAS") {
			t.Fatalf("%s: err = %v", bad, err)
		}
	}
}

func baseEnv(t *testing.T) {
	t.Helper()
	clearEnv(t)
	t.Setenv("ERRAND_DATABASE_URL", "postgres://x")
	t.Setenv("ERRAND_SESSION_SECRET", validSecret)
}

func TestLoad_agentNotRequired(t *testing.T) {
	baseEnv(t)
	c, err := config.Load()
	if err != nil {
		t.Fatalf("Load without agent secrets: %v", err)
	}
	ready, missing := c.AgentReady()
	if ready || len(missing) != 2 || missing[0] != "ERRAND_AGENT_KEY_SECRET" || missing[1] != "ANTHROPIC_API_KEY" {
		t.Fatalf("AgentReady = %v %v", ready, missing)
	}
}

func TestLoad_agentReady(t *testing.T) {
	baseEnv(t)
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	t.Setenv("ERRAND_AGENT_KEY_SECRET", key)
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-test")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if ready, missing := c.AgentReady(); !ready || len(missing) != 0 {
		t.Fatalf("AgentReady = %v %v", ready, missing)
	}
}

func TestLoad_agentInvalid(t *testing.T) {
	cases := []struct{ name, val, want string }{
		{"ERRAND_AGENT_KEY_SECRET", "not-base64!!", "ERRAND_AGENT_KEY_SECRET"},
		{"ERRAND_AGENT_KEY_SECRET", base64.StdEncoding.EncodeToString(make([]byte, 16)), "ERRAND_AGENT_KEY_SECRET"},
		{"ERRAND_AGENT_ENABLED", "maybe", "ERRAND_AGENT_ENABLED"},
		{"ERRAND_AGENT_MAX_RUNS_PER_DAY", "0", "ERRAND_AGENT_MAX_RUNS_PER_DAY"},
		{"ERRAND_AGENT_MAX_RUNS_PER_DAY", "100001", "ERRAND_AGENT_MAX_RUNS_PER_DAY"},
		{"ERRAND_AGENT_MAX_RUNS_PER_DAY", "x", "ERRAND_AGENT_MAX_RUNS_PER_DAY"},
		{"ERRAND_AGENT_RUNS_PER_HOUR", "0", "ERRAND_AGENT_RUNS_PER_HOUR"},
		{"ERRAND_AGENT_RUNS_PER_HOUR", "100001", "ERRAND_AGENT_RUNS_PER_HOUR"},
		{"ERRAND_AGENT_RUNS_PER_HOUR", "x", "ERRAND_AGENT_RUNS_PER_HOUR"},
		{"ERRAND_AGENT_DRAFTS_PER_OWNER_DAY", "0", "ERRAND_AGENT_DRAFTS_PER_OWNER_DAY"},
		{"ERRAND_AGENT_DRAFTS_PER_OWNER_DAY", "100001", "ERRAND_AGENT_DRAFTS_PER_OWNER_DAY"},
		{"ERRAND_AGENT_DRAFTS_GLOBAL_DAY", "0", "ERRAND_AGENT_DRAFTS_GLOBAL_DAY"},
		{"ERRAND_AGENT_DRAFTS_GLOBAL_DAY", "x", "ERRAND_AGENT_DRAFTS_GLOBAL_DAY"},
		{"DEMO_USD_RATE", "0", "DEMO_USD_RATE"},
		{"DEMO_USD_RATE", "-1", "DEMO_USD_RATE"},
		{"DEMO_USD_RATE", "0.0000001", "DEMO_USD_RATE"},
		{"DEMO_USD_RATE", "abc", "DEMO_USD_RATE"},
		{"ERRAND_AIR_URLS", "ftp://a", "ERRAND_AIR_URLS"},
		{"ERRAND_AIR_URLS", "http://user:pw@a", "ERRAND_AIR_URLS"},
		{"ERRAND_AIR_URLS", "http://a/?k=v", "ERRAND_AIR_URLS"},
		{"ERRAND_AIR_URLS", "http://a/#frag", "ERRAND_AIR_URLS"},
		{"ERRAND_AIR_URLS", "http://a/?", "ERRAND_AIR_URLS"},
		{"ERRAND_AIR_URLS", "http://a,notaurl", "ERRAND_AIR_URLS"},
		{"ERRAND_AIR_URLS", "http://1,http://2,http://3,http://4,http://5,http://6,http://7,http://8,http://9", "ERRAND_AIR_URLS"},
	}
	for _, tc := range cases {
		baseEnv(t)
		t.Setenv(tc.name, tc.val)
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s=%q: err = %v", tc.name, tc.val, err)
			continue
		}
		if strings.Contains(err.Error(), tc.val) && (tc.name == "ERRAND_AGENT_KEY_SECRET" || strings.Contains(tc.val, "pw")) {
			t.Errorf("error echoes secret: %v", err)
		}
	}
}

func TestLoad_agentOverrides(t *testing.T) {
	baseEnv(t)
	t.Setenv("ERRAND_AGENT_ENABLED", "false")
	t.Setenv("ERRAND_AGENT_MODEL", "m")
	t.Setenv("ERRAND_AGENT_MAX_RUNS_PER_DAY", "5")
	t.Setenv("ERRAND_AGENT_RUNS_PER_HOUR", "3")
	t.Setenv("ERRAND_AGENT_DRAFTS_PER_OWNER_DAY", "7")
	t.Setenv("ERRAND_AGENT_DRAFTS_GLOBAL_DAY", "9")
	t.Setenv("ERRAND_AIR_URLS", "http://a:1, https://b.example ")
	t.Setenv("DEMO_USD_RATE", "0.02")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AgentEnabled || c.AgentModel != "m" || c.AgentMaxRunsPerDay != 5 || c.AgentRunsPerHour != 3 || c.AgentDraftsPerOwnerDay != 7 || c.AgentDraftsGlobalDay != 9 || c.DemoRate != "0.02" ||
		!reflect.DeepEqual(c.AirURLs, []string{"http://a:1", "https://b.example"}) {
		t.Fatalf("%+v", c)
	}
}
