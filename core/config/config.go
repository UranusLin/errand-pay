// Package config loads Errand's runtime configuration from environment
// variables. Secrets are only ever read from the environment and are never
// echoed in error messages.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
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
}

const (
	maxIndexerBatch = 10000
	minMaxGas       = 100_000
	maxMaxGas       = 30_000_000
)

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
