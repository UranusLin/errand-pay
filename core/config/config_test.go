package config_test

import (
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
	}
	if got != want {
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
