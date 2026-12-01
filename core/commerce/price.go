package commerce

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Sentinel errors from ToBaseUnits, wrapped with the offending input.
var (
	ErrBadAmount = errors.New("bad USD amount")
	ErrBadRate   = errors.New("bad rate")
	ErrOverflow  = errors.New("amount exceeds uint128")
)

const (
	tokenDecimals = 6
	maxDecimalLen = 80
)

var (
	maxUint128 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	million    = big.NewInt(1_000_000)
)

// splitDecimal splits "123.45" into ("123", "45"). Only digits with an optional single
// ".digits" part are accepted: no sign, exponent, spaces, empty parts or thousands separators.
func splitDecimal(s string) (whole, frac string, ok bool) {
	if s == "" || len(s) > maxDecimalLen {
		return "", "", false
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || !allDigits(whole) || (hasDot && (frac == "" || !allDigits(frac))) {
		return "", "", false
	}
	return whole, frac, true
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// isDecimal reports whether s is a non-negative decimal with minDP..maxDP fractional digits.
func isDecimal(s string, minDP, maxDP int) bool {
	_, frac, ok := splitDecimal(s)
	return ok && len(frac) >= minDP && len(frac) <= maxDP
}

// scaled returns s * 10^dp as an exact integer; s must have at most dp fractional digits.
func scaled(s string, dp int) (*big.Int, bool) {
	whole, frac, ok := splitDecimal(s)
	if !ok || len(frac) > dp {
		return nil, false
	}
	v, ok := new(big.Int).SetString(whole+frac+strings.Repeat("0", dp-len(frac)), 10)
	return v, ok
}

// parseRate returns the rate as an integer number of millionths.
func parseRate(rate string) (*big.Int, error) {
	r, ok := scaled(rate, 6)
	if !ok || r.Sign() <= 0 {
		return nil, fmt.Errorf("%w: %q (want positive decimal, at most 6 fractional digits)", ErrBadRate, rate)
	}
	return r, nil
}

// ToBaseUnits converts a USD decimal string at a demo rate (tUSD8 per USD) into tUSD8 base
// units (6 decimals): usd * rate * 10^6, rounded half up. All arithmetic is exact integer
// arithmetic. usd may have at most 2 fractional digits, rate at most 6 and must be positive;
// the result must fit uint128.
func ToBaseUnits(usd, rate string) (*big.Int, error) {
	cents, ok := scaled(usd, 2)
	if !ok {
		return nil, fmt.Errorf("%w: %q (want non-negative decimal, at most 2 fractional digits)", ErrBadAmount, usd)
	}
	micro, err := parseRate(rate)
	if err != nil {
		return nil, err
	}
	// usd = cents/100, rate = micro/1e6  =>  usd*rate*1e6 = cents*micro/100.
	num := new(big.Int).Mul(cents, micro)
	// round half up: floor((2*num + 100) / 200)
	num.Lsh(num, 1).Add(num, big.NewInt(100))
	out := num.Quo(num, big.NewInt(200))
	if out.Cmp(maxUint128) > 0 {
		return nil, fmt.Errorf("%w: usd %q at rate %q", ErrOverflow, usd, rate)
	}
	return out, nil
}

// FormatDual renders "$268.00 → 2.68 tUSD8 (demo rate 1:100)". USD gets thousands
// separators; tUSD8 shows 2 to 6 fractional digits (trailing zeros beyond 2 trimmed); the
// rate shows as 1:N when 1/rate is an integer, else as the plain rate.
func FormatDual(usd string, base *big.Int, rate string) string {
	return fmt.Sprintf("$%s → %s tUSD8 (demo rate %s)", groupUSD(usd), formatBase(base), formatRate(rate))
}

func groupUSD(usd string) string {
	whole, frac, hasDot := strings.Cut(usd, ".")
	if !allDigits(whole) {
		return usd
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if hasDot {
		b.WriteString("." + frac)
	}
	return b.String()
}

func formatBase(base *big.Int) string {
	if base == nil || base.Sign() < 0 {
		return "?"
	}
	s := base.String()
	if len(s) <= tokenDecimals {
		s = strings.Repeat("0", tokenDecimals+1-len(s)) + s
	}
	whole, frac := s[:len(s)-tokenDecimals], s[len(s)-tokenDecimals:]
	frac = strings.TrimRight(frac, "0")
	for len(frac) < 2 {
		frac += "0"
	}
	return whole + "." + frac
}

func formatRate(rate string) string {
	if micro, err := parseRate(rate); err == nil {
		if new(big.Int).Rem(million, micro).Sign() == 0 {
			return "1:" + new(big.Int).Quo(million, micro).String()
		}
	}
	return rate
}
