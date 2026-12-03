package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/commerce"
)

// MerchantInfo is a merchant the owner can pick for a task.
type MerchantInfo struct {
	Name        string         `json:"name"`
	Address     common.Address `json:"address"`
	BaseURL     string         `json:"baseUrl"`
	Rate        string         `json:"rate"`
	Allowlisted bool           `json:"allowlisted"`
	// RateMismatch is set by the service when Rate differs from the demo rate
	// used for the budget conversion.
	RateMismatch bool `json:"rateMismatch,omitempty"`
}

// MerchantDirectory lists the merchants currently offered. Failures of single
// merchants are reported as human-readable warnings, not errors.
type MerchantDirectory interface {
	List(ctx context.Context) (merchants []MerchantInfo, warnings []string)
}

const (
	airInfoTimeout   = 5 * time.Second
	airInfoMaxBody   = 16 << 10
	maxMerchantName  = 64
	merchantNameNote = "merchant name"
)

// HTTPDirectory reads GET {base}/air/info of each configured merchant URL.
// What a merchant returns is untrusted input and validated.
type HTTPDirectory struct {
	URLs   []string
	Client *http.Client // optional; redirects are never followed
	// Sleep waits out a merchant's Retry-After (default: a timer). Tests inject it.
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewHTTPDirectory builds the real directory.
func NewHTTPDirectory(urls []string) *HTTPDirectory { return &HTTPDirectory{URLs: urls} }

func (d *HTTPDirectory) client() *http.Client {
	c := d.Client
	if c == nil {
		c = &http.Client{}
	}
	cc := *c
	cc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cc
}

// List queries all merchants in parallel; the result keeps configuration order.
func (d *HTTPDirectory) List(ctx context.Context) ([]MerchantInfo, []string) {
	type res struct {
		info MerchantInfo
		warn string
	}
	out := make([]res, len(d.URLs))
	var wg sync.WaitGroup
	cl := d.client()
	for i, u := range d.URLs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			info, err := fetchAirInfoRetry(ctx, cl, u, d.sleep())
			if err != nil {
				out[i].warn = fmt.Sprintf("merchant %s skipped: %v", hostOf(u), err)
				return
			}
			out[i].info = info
		}()
	}
	wg.Wait()
	var infos []MerchantInfo
	var warns []string
	seen := map[common.Address]bool{}
	for _, r := range out {
		switch {
		case r.warn != "":
			warns = append(warns, r.warn)
		case seen[r.info.Address]:
			warns = append(warns, fmt.Sprintf("merchant %s skipped: duplicate address", hostOf(r.info.BaseURL)))
		default:
			seen[r.info.Address] = true
			infos = append(infos, r.info)
		}
	}
	return infos, warns
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "(invalid url)"
	}
	return u.Host
}

func (d *HTTPDirectory) sleep() func(context.Context, time.Duration) error {
	if d.Sleep != nil {
		return d.Sleep
	}
	return sleepCtx
}

// maxInfoRetryAfter is the longest Retry-After of a 429 from /air/info that
// is waited out (once).
const maxInfoRetryAfter = 5 * time.Second

// errBusy is a 429 from /air/info; retryAfter is its Retry-After (0 if none
// or unusable).
type errBusy struct{ retryAfter time.Duration }

func (e *errBusy) Error() string { return "status 429" }

// fetchAirInfoRetry is fetchAirInfo that honours one 429 whose Retry-After is
// at most 5 s (each attempt has its own timeout).
func fetchAirInfoRetry(ctx context.Context, cl *http.Client, base string, sleep func(context.Context, time.Duration) error) (MerchantInfo, error) {
	info, err := fetchAirInfo(ctx, cl, base)
	var busy *errBusy
	if !errors.As(err, &busy) || busy.retryAfter <= 0 || busy.retryAfter > maxInfoRetryAfter {
		return info, err
	}
	if err := sleep(ctx, busy.retryAfter); err != nil {
		return MerchantInfo{}, errors.New("unreachable")
	}
	return fetchAirInfo(ctx, cl, base)
}

func fetchAirInfo(ctx context.Context, cl *http.Client, base string) (MerchantInfo, error) {
	base = strings.TrimRight(base, "/")
	ctx, cancel := context.WithTimeout(ctx, airInfoTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/air/info", nil)
	if err != nil {
		return MerchantInfo{}, errors.New("bad url")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		return MerchantInfo{}, errors.New("unreachable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		var ra time.Duration
		if n, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && n > 0 && n < 3600 {
			ra = time.Duration(n) * time.Second
		}
		return MerchantInfo{}, &errBusy{retryAfter: ra}
	}
	if resp.StatusCode != http.StatusOK {
		return MerchantInfo{}, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, airInfoMaxBody+1))
	if err != nil {
		return MerchantInfo{}, errors.New("unreadable response")
	}
	if len(body) > airInfoMaxBody {
		return MerchantInfo{}, errors.New("response too large")
	}
	var raw struct {
		Name     string `json:"name"`
		Merchant string `json:"merchant"`
		Rate     string `json:"rate"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return MerchantInfo{}, errors.New("malformed response")
	}
	if err := checkMerchantName(raw.Name); err != nil {
		return MerchantInfo{}, err
	}
	if !common.IsHexAddress(raw.Merchant) || common.HexToAddress(raw.Merchant) == (common.Address{}) {
		return MerchantInfo{}, errors.New("invalid merchant address")
	}
	if !canonicalRate(raw.Rate) {
		return MerchantInfo{}, errors.New("invalid rate")
	}
	return MerchantInfo{Name: raw.Name, Address: common.HexToAddress(raw.Merchant), BaseURL: base, Rate: raw.Rate}, nil
}

var rateRE = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]{1,6})?$`)

// canonicalRate accepts a positive decimal with at most 6 fractional digits and no leading zeros.
func canonicalRate(s string) bool {
	if !rateRE.MatchString(s) {
		return false
	}
	_, err := commerce.ToBaseUnits("1", s) // rejects zero and uint128 overflow
	return err == nil
}

// checkMerchantName applies the commerce text rules (UTF-8, no control or
// format characters, no outer whitespace) plus a 64 rune limit.
func checkMerchantName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > maxMerchantName {
		return fmt.Errorf("invalid %s length", merchantNameNote)
	}
	probe := commerce.Constraints{Kind: commerce.KindFlight, Origin: "AAA", Destination: "BBB", Date: "2099-01-01", Cabin: "economy", Adults: 1, Note: name}
	if err := probe.Validate(); err != nil {
		return fmt.Errorf("invalid %s", merchantNameNote)
	}
	return nil
}
