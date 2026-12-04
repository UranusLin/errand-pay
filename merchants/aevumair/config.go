package aevumair

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/commerce"
)

// Passenger is the fictional demo traveller used for every booking. Callers
// never supply passenger data.
type Passenger struct {
	Title, Gender, GivenName, FamilyName, BornOn, Email, Phone string
}

// Config is the merchant service configuration (AIR_* variables plus
// ERRAND_CHAIN_ID). MerchantKey and DuffelToken are secrets: String, GoString
// and LogValue never print them.
type Config struct {
	Name            string            // AIR_NAME
	MerchantKey     *ecdsa.PrivateKey // AIR_MERCHANT_PK (required)
	Merchant        common.Address    // derived from MerchantKey
	HTTPAddr        string            // AIR_HTTP_ADDR (default 127.0.0.1:8090: quote/search are unauthenticated, so loopback unless exposed on purpose)
	DatabaseURL     string            // AIR_DATABASE_URL, default ERRAND_DATABASE_URL
	RPCURL          string            // AIR_RPC_URL, default ERRAND_RPC_URL
	DeploymentsPath string            // AIR_DEPLOYMENTS, default ERRAND_DEPLOYMENTS
	ChainID         uint64            // ERRAND_CHAIN_ID
	DuffelToken     string            // DUFFEL_TEST_TOKEN (required unless FakeDuffel)
	FakeDuffel      bool              // AIR_FAKE_DUFFEL=1
	Rate            string            // DEMO_USD_RATE (canonical decimal)
	Markdown        string            // AIR_PRICE_MARKDOWN, 0 <= m < 1
	QuoteTTL        time.Duration     // AIR_QUOTE_TTL -> cart.expiry
	FulfilWindow    time.Duration     // AIR_FULFIL_WINDOW -> cart.fulfillBy
	Confirmations   uint64            // AIR_CONFIRMATIONS
	PollInterval    time.Duration     // AIR_POLL_INTERVAL
	ReconcileGiveUp time.Duration     // AIR_RECONCILE_GIVE_UP
	ReconcileDelay  time.Duration     // AIR_RECONCILE_DELAY: wait after an unknown create outcome before looking it up
	BookableOwners  []string          // AIR_BOOKABLE_OWNERS: owner IATA codes sold (default ZZ, Duffel Airways); set but empty = no filter
	TxTimeout       time.Duration     // AIR_TX_TIMEOUT (receipt wait)
	Passenger       Passenger         // AIR_DEMO_PASSENGER_*
	// Per-client HTTP limits. Clients are keyed by the socket peer address
	// only (never X-Forwarded-For).
	RatePerMin     uint64         // AIR_RATE_PER_MIN: requests per minute per client IP (default 60)
	RateBurst      uint64         // AIR_RATE_BURST: bucket size per client IP (default AIR_RATE_PER_MIN)
	TrustedClients []netip.Prefix // AIR_TRUSTED_CLIENTS: comma list of IPs/CIDRs exempt from the per-IP limit (default none; loopback is not implied)
}

const duffelTestPrefix = "duffel_test_"

// LoadConfig reads the configuration from the environment.
func LoadConfig() (Config, error) { return LoadConfigFrom(os.LookupEnv) }

// LoadConfigFrom reads the configuration through lookup (os.LookupEnv). Every problem is
// reported in one joined error; no error ever contains a secret value.
func LoadConfigFrom(lookup func(string) (string, bool)) (Config, error) {
	getenv := func(k string) string { v, _ := lookup(k); return v }
	var errs []error
	str := func(name, def string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return def
	}
	dur := func(name string, def time.Duration) time.Duration {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive duration such as 10m", name))
			return def
		}
		return d
	}
	uintv := func(name string, def uint64) uint64 {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			return def
		}
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s must be a non-negative integer", name))
			return def
		}
		return n
	}

	c := Config{
		Name:            str("AIR_NAME", "Aevum Air"),
		HTTPAddr:        str("AIR_HTTP_ADDR", "127.0.0.1:8090"),
		DatabaseURL:     str("AIR_DATABASE_URL", str("ERRAND_DATABASE_URL", "")),
		RPCURL:          str("AIR_RPC_URL", str("ERRAND_RPC_URL", "https://rpc-test.qday.info")),
		DeploymentsPath: str("AIR_DEPLOYMENTS", str("ERRAND_DEPLOYMENTS", "contracts/script/deployments/44005.json")),
		ChainID:         uintv("ERRAND_CHAIN_ID", 44005),
		DuffelToken:     strings.TrimSpace(getenv("DUFFEL_TEST_TOKEN")),
		QuoteTTL:        dur("AIR_QUOTE_TTL", 10*time.Minute),
		FulfilWindow:    dur("AIR_FULFIL_WINDOW", 30*time.Minute),
		Confirmations:   uintv("AIR_CONFIRMATIONS", 2),
		PollInterval:    dur("AIR_POLL_INTERVAL", 2*time.Second),
		ReconcileGiveUp: dur("AIR_RECONCILE_GIVE_UP", time.Hour),
		ReconcileDelay:  dur("AIR_RECONCILE_DELAY", 150*time.Second),
		TxTimeout:       dur("AIR_TX_TIMEOUT", 90*time.Second),
		Passenger: Passenger{
			Title:      str("AIR_DEMO_PASSENGER_TITLE", "ms"),
			Gender:     str("AIR_DEMO_PASSENGER_GENDER", "f"),
			GivenName:  str("AIR_DEMO_PASSENGER_GIVEN_NAME", "Ada"),
			FamilyName: str("AIR_DEMO_PASSENGER_FAMILY_NAME", "Aevum"),
			BornOn:     str("AIR_DEMO_PASSENGER_BORN_ON", "1990-01-01"),
			Email:      str("AIR_DEMO_PASSENGER_EMAIL", "ada.aevum@example.com"),
			Phone:      str("AIR_DEMO_PASSENGER_PHONE", "+14155550123"),
		},
	}

	// Only Duffel Airways (ZZ) books in test mode; real airlines fail with
	// airline_internal. Unset -> ZZ; set to "" -> no filter (future live mode).
	owners, set := lookup("AIR_BOOKABLE_OWNERS")
	if !set {
		owners = "ZZ"
	}
	for _, o := range strings.Split(owners, ",") {
		o = strings.ToUpper(strings.TrimSpace(o))
		if o == "" {
			continue
		}
		if !ownerRE.MatchString(o) {
			errs = append(errs, errors.New("AIR_BOOKABLE_OWNERS must be a comma list of 2-character IATA airline codes"))
			break
		}
		c.BookableOwners = append(c.BookableOwners, o)
	}

	c.RatePerMin = uintv("AIR_RATE_PER_MIN", 60)
	if c.RatePerMin == 0 || c.RatePerMin > 1_000_000 {
		errs = append(errs, errors.New("AIR_RATE_PER_MIN must be an integer from 1 to 1000000"))
	}
	c.RateBurst = uintv("AIR_RATE_BURST", c.RatePerMin)
	if c.RateBurst == 0 || c.RateBurst > 1_000_000 {
		errs = append(errs, errors.New("AIR_RATE_BURST must be an integer from 1 to 1000000"))
	}
	if tc, err := parseTrustedClients(getenv("AIR_TRUSTED_CLIENTS")); err != nil {
		errs = append(errs, err)
	} else {
		c.TrustedClients = tc
	}

	switch v := strings.TrimSpace(getenv("AIR_FAKE_DUFFEL")); v {
	case "", "0", "false":
	case "1", "true":
		c.FakeDuffel = true
	default:
		errs = append(errs, errors.New("AIR_FAKE_DUFFEL must be 1 or 0"))
	}

	raw := strings.TrimSpace(getenv("AIR_MERCHANT_PK"))
	if raw == "" {
		errs = append(errs, errors.New("AIR_MERCHANT_PK is required"))
	} else if k, err := crypto.HexToECDSA(strings.TrimPrefix(strings.TrimPrefix(raw, "0x"), "0X")); err != nil {
		// The parser error can echo characters of the key: never include it.
		errs = append(errs, errors.New("AIR_MERCHANT_PK is not a valid private key (expected 64 hex characters)"))
	} else {
		c.MerchantKey = k
		c.Merchant = crypto.PubkeyToAddress(k.PublicKey)
	}

	if !c.FakeDuffel {
		switch {
		case c.DuffelToken == "":
			errs = append(errs, errors.New("DUFFEL_TEST_TOKEN is required (or set AIR_FAKE_DUFFEL=1)"))
		case !strings.HasPrefix(c.DuffelToken, duffelTestPrefix):
			errs = append(errs, errors.New("DUFFEL_TEST_TOKEN must be a test-mode token (prefix duffel_test_); live tokens are refused"))
		}
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("AIR_DATABASE_URL (or ERRAND_DATABASE_URL) is required"))
	}

	rate, err := canonicalRate(str("DEMO_USD_RATE", "0.01"))
	if err != nil {
		errs = append(errs, fmt.Errorf("DEMO_USD_RATE: %w", err))
	}
	c.Rate = rate
	md := str("AIR_PRICE_MARKDOWN", "0")
	if _, err := parseMarkdown(md); err != nil {
		errs = append(errs, fmt.Errorf("AIR_PRICE_MARKDOWN: %w", err))
	}
	c.Markdown = md
	// Creates stop at fulfillBy - (delay + tx timeout + 2m) so an ambiguous
	// create can still be looked up, adopted and marked fulfilled in time; a
	// cart may be paid up to the quote TTL after quoting.
	if need := 2 * c.createMargin(); c.FulfilWindow-c.QuoteTTL < need {
		errs = append(errs, fmt.Errorf("AIR_FULFIL_WINDOW - AIR_QUOTE_TTL must be at least 2 x (AIR_RECONCILE_DELAY + AIR_TX_TIMEOUT + 2m) = %s", need))
	}
	if c.ReconcileDelay >= c.ReconcileGiveUp {
		errs = append(errs, errors.New("AIR_RECONCILE_DELAY must be shorter than AIR_RECONCILE_GIVE_UP"))
	}
	if c.FulfilWindow <= c.QuoteTTL {
		errs = append(errs, errors.New("AIR_FULFIL_WINDOW must be longer than AIR_QUOTE_TTL"))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return c, nil
}

var ownerRE = regexp.MustCompile(`^[A-Z0-9]{2}$`)

// parseTrustedClients parses AIR_TRUSTED_CLIENTS: a comma list of IP
// addresses (a single host) and CIDR prefixes.
func parseTrustedClients(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			p, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("AIR_TRUSTED_CLIENTS: %q is not an IP address or CIDR prefix", part)
			}
			// An IPv4-mapped prefix (::ffff:a.b.c.d/n, n >= 96) is the IPv4
			// prefix: peers are compared unmapped.
			if p.Addr().Is4In6() && p.Bits() >= 96 {
				p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("AIR_TRUSTED_CLIENTS: %q is not an IP address or CIDR prefix", part)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// bookable reports whether an offer owner is sold (empty list: everything).
func (c Config) bookable(ownerIATA string) bool {
	if len(c.BookableOwners) == 0 {
		return true
	}
	for _, o := range c.BookableOwners {
		if o == ownerIATA {
			return true
		}
	}
	return false
}

// canonicalRate validates a demo rate and returns it without trailing
// fractional zeros (the FlightItem rule), e.g. "0.0100" -> "0.01".
func canonicalRate(s string) (string, error) {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if _, err := commerce.ToBaseUnits("1.00", s); err != nil || !rateRE.MatchString(s) || s == "0" {
		return "", errors.New("must be a positive decimal with at most 6 fractional digits")
	}
	return s, nil
}

// createMargin: no Duffel create starts once chain time is within this of
// fulfillBy (an unknown outcome needs the reconcile delay, a lookup and a
// markFulfilled transaction to still land).
func (c Config) createMargin() time.Duration { return c.ReconcileDelay + c.TxTimeout + 2*time.Minute }

// giveUpMargin: reconciling an unknown outcome stops once chain time is
// within this of fulfillBy (an adopted order could no longer be fulfilled).
func (c Config) giveUpMargin() time.Duration { return c.TxTimeout + 2*time.Minute }

// String is a redacted summary (never the key or the token).
func (c Config) String() string {
	return fmt.Sprintf("aevumair.Config{Name:%q Merchant:%s HTTPAddr:%q ChainID:%d FakeDuffel:%t Rate:%s Markdown:%s QuoteTTL:%s FulfilWindow:%s Confirmations:%d}",
		c.Name, c.Merchant.Hex(), c.HTTPAddr, c.ChainID, c.FakeDuffel, c.Rate, c.Markdown, c.QuoteTTL, c.FulfilWindow, c.Confirmations)
}

// GoString keeps %#v redacted too.
func (c Config) GoString() string { return c.String() }

// LogValue keeps secrets out of structured logs.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("name", c.Name), slog.String("merchant", c.Merchant.Hex()), slog.String("http", c.HTTPAddr),
		slog.Uint64("chainId", c.ChainID), slog.Bool("fakeDuffel", c.FakeDuffel), slog.String("rate", c.Rate),
		slog.String("markdown", c.Markdown), slog.Duration("quoteTTL", c.QuoteTTL), slog.Duration("fulfilWindow", c.FulfilWindow),
		slog.Uint64("confirmations", c.Confirmations),
	)
}
