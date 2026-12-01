package commerce

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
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

func checkRFC3339(field, v string) error {
	if _, err := time.Parse(time.RFC3339, v); err != nil {
		return fmt.Errorf("%s %q: must be RFC 3339", field, v)
	}
	return nil
}

func noControl(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, unicode.IsControl)
}
