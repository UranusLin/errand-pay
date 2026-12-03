package aevumair

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

// Anvil's public dev key #2 (no real funds anywhere; see core/chain/chaintest).
const testMerchantKeyHex = "5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a"

func envMap(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func baseEnv() map[string]string {
	return map[string]string{
		"AIR_MERCHANT_PK":     "0x" + testMerchantKeyHex,
		"DUFFEL_TEST_TOKEN":   "duffel_test_abc123secret",
		"ERRAND_DATABASE_URL": "postgres://u:p@localhost:55432/errand",
	}
}

func TestConfig_defaults(t *testing.T) {
	c, err := LoadConfigFrom(envMap(baseEnv()))
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"name", c.Name, "Aevum Air"},
		{"addr", c.HTTPAddr, "127.0.0.1:8090"},       // loopback by default: quote/search are unauthenticated
		{"phone", c.Passenger.Phone, "+14155550123"}, // live-verified; +1 555… is rejected by Duffel
		{"db", c.DatabaseURL, "postgres://u:p@localhost:55432/errand"},
		{"chain", c.ChainID, uint64(44005)},
		{"rate", c.Rate, "0.01"},
		{"ttl", c.QuoteTTL, 10 * time.Minute},
		{"window", c.FulfilWindow, 30 * time.Minute},
		{"markdown", c.Markdown, "0"},
		{"confirmations", c.Confirmations, uint64(2)},
		{"giveUp", c.ReconcileGiveUp, time.Hour},
		{"txTimeout", c.TxTimeout, 90 * time.Second},
		{"reconcileDelay", c.ReconcileDelay, 150 * time.Second},
		{"owners", strings.Join(c.BookableOwners, ","), "ZZ"},
		{"rpc", c.RPCURL, "https://rpc-test.qday.info"},
		{"deployments", c.DeploymentsPath, "contracts/script/deployments/44005.json"},
		{"fake", c.FakeDuffel, false},
	}
	for _, ch := range checks {
		if ch.got != ch.want {
			t.Errorf("%s = %v, want %v", ch.name, ch.got, ch.want)
		}
	}
	if c.MerchantKey == nil || c.Merchant.Hex() != "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC" {
		t.Fatalf("merchant = %s", c.Merchant.Hex())
	}
	if c.Passenger.GivenName == "" || c.Passenger.FamilyName == "" || c.Passenger.BornOn == "" {
		t.Fatalf("passenger defaults missing: %+v", c.Passenger)
	}
}

func TestConfig_overridesAndCanonicalRate(t *testing.T) {
	e := baseEnv()
	e["AIR_NAME"] = "ShadyFly"
	e["AIR_HTTP_ADDR"] = ":8091"
	e["AIR_DATABASE_URL"] = "postgres://air"
	e["AIR_PRICE_MARKDOWN"] = "0.15"
	e["DEMO_USD_RATE"] = "0.0100"
	e["AIR_DEMO_PASSENGER_GIVEN_NAME"] = "Nova"
	c, err := LoadConfigFrom(envMap(e))
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "ShadyFly" || c.HTTPAddr != ":8091" || c.DatabaseURL != "postgres://air" || c.Markdown != "0.15" || c.Rate != "0.01" || c.Passenger.GivenName != "Nova" {
		t.Fatalf("overrides not applied: %v", c)
	}
}

func TestConfig_reportsAllProblemsAtOnce(t *testing.T) {
	e := map[string]string{
		"AIR_PRICE_MARKDOWN": "1.5",
		"DEMO_USD_RATE":      "abc",
		"AIR_QUOTE_TTL":      "soon",
		"ERRAND_CHAIN_ID":    "x",
	}
	_, err := LoadConfigFrom(envMap(e))
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{"AIR_MERCHANT_PK", "DUFFEL_TEST_TOKEN", "AIR_DATABASE_URL", "AIR_PRICE_MARKDOWN", "DEMO_USD_RATE", "AIR_QUOTE_TTL", "ERRAND_CHAIN_ID"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}

// TestService_refusesLiveDuffelToken: a token without the duffel_test_ prefix is
// refused (and never echoed) unless AIR_FAKE_DUFFEL=1.
func TestService_refusesLiveDuffelToken(t *testing.T) {
	e := baseEnv()
	e["DUFFEL_TEST_TOKEN"] = "duffel_live_TOPSECRETVALUE"
	_, err := LoadConfigFrom(envMap(e))
	if err == nil {
		t.Fatal("live token accepted")
	}
	if strings.Contains(err.Error(), "TOPSECRETVALUE") {
		t.Fatalf("error echoes the token: %v", err)
	}
	if !strings.Contains(err.Error(), "duffel_test_") {
		t.Fatalf("error should explain the prefix rule: %v", err)
	}

	e["AIR_FAKE_DUFFEL"] = "1"
	c, err := LoadConfigFrom(envMap(e))
	if err != nil {
		t.Fatalf("fake mode should not need a token: %v", err)
	}
	if !c.FakeDuffel {
		t.Fatal("FakeDuffel not set")
	}
	delete(e, "DUFFEL_TEST_TOKEN")
	if _, err := LoadConfigFrom(envMap(e)); err != nil {
		t.Fatalf("fake mode without token: %v", err)
	}
}

func TestConfig_badKeyNotEchoed(t *testing.T) {
	e := baseEnv()
	e["AIR_MERCHANT_PK"] = "0xZZ" + testMerchantKeyHex[4:]
	_, err := LoadConfigFrom(envMap(e))
	if err == nil {
		t.Fatal("bad key accepted")
	}
	if strings.Contains(err.Error(), testMerchantKeyHex[4:20]) {
		t.Fatalf("error echoes key material: %v", err)
	}
}

func TestConfig_stringRedactsSecrets(t *testing.T) {
	c, err := LoadConfigFrom(envMap(baseEnv()))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), c.String()} {
		if strings.Contains(s, "abc123secret") || strings.Contains(strings.ToLower(s), testMerchantKeyHex[:16]) || strings.Contains(s, new(big.Int).SetBytes(crypto.FromECDSA(c.MerchantKey)).String()) {
			t.Fatalf("config formatting leaks a secret: %s", s)
		}
	}
}

func TestConfig_bookableOwners(t *testing.T) {
	e := baseEnv()
	e["AIR_BOOKABLE_OWNERS"] = ""
	c, err := LoadConfigFrom(envMap(e))
	if err != nil || len(c.BookableOwners) != 0 || !c.bookable("BR") {
		t.Fatalf("empty = no filter: %v %v", c.BookableOwners, err)
	}
	e["AIR_BOOKABLE_OWNERS"] = " zz, br "
	if c, err = LoadConfigFrom(envMap(e)); err != nil || strings.Join(c.BookableOwners, ",") != "ZZ,BR" || c.bookable("JL") || !c.bookable("BR") {
		t.Fatalf("list: %v %v", c.BookableOwners, err)
	}
	e["AIR_BOOKABLE_OWNERS"] = "ZZZ"
	if _, err := LoadConfigFrom(envMap(e)); err == nil || !strings.Contains(err.Error(), "AIR_BOOKABLE_OWNERS") {
		t.Fatalf("bad code accepted: %v", err)
	}
}

// M1: the fulfilment window must leave room for a late payment plus an
// ambiguous create's reconciliation and the markFulfilled transaction.
func TestConfig_fulfilWindowMustCoverReconciliation(t *testing.T) {
	e := baseEnv()
	e["AIR_FULFIL_WINDOW"] = "20m" // 20m - 10m TTL < 2 x (150s + 90s + 2m) = 12m
	_, err := LoadConfigFrom(envMap(e))
	if err == nil {
		t.Fatal("accepted")
	}
	for _, v := range []string{"AIR_FULFIL_WINDOW", "AIR_QUOTE_TTL", "AIR_RECONCILE_DELAY", "AIR_TX_TIMEOUT"} {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("error does not name %s: %v", v, err)
		}
	}
	e["AIR_FULFIL_WINDOW"] = "22m"
	if _, err := LoadConfigFrom(envMap(e)); err != nil {
		t.Fatalf("22m rejected: %v", err)
	}
}
