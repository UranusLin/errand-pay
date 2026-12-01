package commerce

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"time"
	"unicode"
	"unicode/utf8"
)

// canonicalJSON encodes v per the package's canonical JSON rule.
func canonicalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("commerce: canonical json: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

var iataRE = regexp.MustCompile(`^[A-Z]{3}$`)

func checkIATA(field, v string) error {
	if !iataRE.MatchString(v) {
		return fmt.Errorf("%s %q: must be 3 upper-case letters A-Z", field, v)
	}
	return nil
}

func checkDate(field, v string) error {
	if len(v) != len("2006-01-02") {
		return fmt.Errorf("%s %q: must be YYYY-MM-DD", field, v)
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil || t.Format("2006-01-02") != v {
		return fmt.Errorf("%s %q: must be a real calendar date YYYY-MM-DD", field, v)
	}
	return nil
}

var cabins = map[string]bool{"economy": true, "premium_economy": true, "business": true, "first": true}

func checkCabin(v string) error {
	if !cabins[v] {
		return fmt.Errorf("cabin %q: must be economy, premium_economy, business or first", v)
	}
	return nil
}

func checkRange(field string, v, lo, hi int) error {
	if v < lo || v > hi {
		return fmt.Errorf("%s %d: must be %d..%d", field, v, lo, hi)
	}
	return nil
}

// checkText is the one predicate every free-text string that enters a hash must pass:
// valid UTF-8; no Cc control characters; no U+2028/U+2029 (Go escapes them, JS does not); no
// Cf format characters (zero-width and bidi marks let displayed text differ from what was
// approved); no leading or trailing whitespace. Empty is allowed here; callers add length rules.
func checkText(field, s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%s: invalid UTF-8", field)
	}
	for _, r := range s {
		switch {
		case unicode.IsControl(r):
			return fmt.Errorf("%s: contains control character U+%04X", field, r)
		case r == '\u2028' || r == '\u2029':
			return fmt.Errorf("%s: contains line/paragraph separator U+%04X", field, r)
		case unicode.Is(unicode.Cf, r):
			return fmt.Errorf("%s: contains format character U+%04X", field, r)
		}
	}
	if s != "" {
		first, _ := utf8.DecodeRuneInString(s)
		last, _ := utf8.DecodeLastRuneInString(s)
		if unicode.IsSpace(first) || unicode.IsSpace(last) {
			return fmt.Errorf("%s: leading or trailing whitespace", field)
		}
	}
	return nil
}

var rfc3339StrictRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})$`)

// checkRFC3339 requires RFC 3339 with no fractional seconds and an explicit offset or Z.
func checkRFC3339(field, v string) error {
	if !rfc3339StrictRE.MatchString(v) {
		return fmt.Errorf("%s %q: must be RFC 3339 without fractional seconds, with Z or a numeric offset", field, v)
	}
	if _, err := time.Parse(time.RFC3339, v); err != nil {
		return fmt.Errorf("%s %q: must be RFC 3339", field, v)
	}
	return nil
}
