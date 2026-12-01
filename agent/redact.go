package agent

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	redacted     = "[redacted]"
	redactedKey  = "[redacted key]"
	truncMarker  = "…[truncated]"
	maxStepBytes = 32 << 10
	maxFailure   = 500 // runes
	// Secrets shorter than this are ignored by Redact: matching a handful of
	// bytes would mangle ordinary text. Session keys are 32 bytes.
	minSecretLen = 8
	// Hex-without-leading-zeros and decimal forms shorter than this are not
	// matched, to avoid false positives on short numbers.
	minDerivedLen = 16
)

// sensitiveNames are substrings of normalised field names (lower case, with
// '-', '_' and spaces removed) whose values never reach the database.
// Signatures and addresses are deliberately not listed.
var sensitiveNames = []string{
	"privatekey", "privkey", "secret", "mnemonic", "seedphrase", "password", "passphrase",
	"apikey", "xapikey", "authorization", "cookie", "sessionkey", "sessionkeyenc", "bearer",
}

func normName(name string) string {
	l := strings.ToLower(name)
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(l)
}

func sensitiveName(name string) bool {
	n := normName(name)
	if n == "seed" {
		return true
	}
	addrLike := strings.HasSuffix(n, "address") || strings.HasSuffix(n, "addr")
	for _, w := range sensitiveNames {
		if addrLike && strings.HasPrefix(w, "sessionkey") {
			continue
		}
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// Redact returns a copy of payload that is safe to persist. It works on the
// JSON form of the payload (maps, slices, structs) and applies, in order:
//
//   - objects shaped like an ECDSA key: a "Curve" field replaces the whole object
//     by "[redacted key]"; D, X and Y fields together drop D (no secrets needed);
//   - object fields whose normalised name contains a sensitive word are removed;
//   - for every supplied secret, any string (or object key) containing its raw
//     bytes, hex (any case, with or without 0x, with or without leading zeros),
//     base64 (std/URL, padded or not) or big-endian decimal form is replaced by
//     "[redacted]" (a leaking key drops its entry and leaves "[redacted]":
//     "[redacted]"); a JSON number containing the decimal form, and an array
//     containing the secret as consecutive byte values 0..255, are replaced too;
//   - NUL characters (rejected by jsonb) are removed from strings and keys.
//
// A payload that cannot be serialised becomes a placeholder string rather than
// passing through. Detection is best effort: it cannot see encodings it does
// not know (for example base64 of a secret at an unaligned offset inside a
// bigger blob).
func Redact(payload any, secrets ...[]byte) any {
	if payload == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "[unserializable payload]"
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "[unserializable payload]"
	}
	return redactValue(v, newMatcher(secrets))
}

// RedactString applies the string rules of Redact to free text (for example a
// failure message) and caps it at 500 runes.
func RedactString(s string, secrets ...[]byte) string {
	s = strings.ReplaceAll(s, "\x00", "")
	if newMatcher(secrets).leaks(s) {
		return redacted
	}
	if utf8.RuneCountInString(s) > maxFailure {
		r := []rune(s)
		return string(r[:maxFailure]) + truncMarker
	}
	return s
}

type matcher struct {
	raw      []string // literal bytes as text
	lowerHex []string // lower-cased hex forms (full and leading-zero-stripped)
	b64      []string // case-sensitive base64 forms
	dec      []string // decimal forms
	secrets  [][]byte
}

func newMatcher(secrets [][]byte) matcher {
	var m matcher
	for _, s := range secrets {
		if len(s) < minSecretLen {
			continue
		}
		m.secrets = append(m.secrets, s)
		m.raw = append(m.raw, string(s))
		h := hex.EncodeToString(s)
		m.lowerHex = append(m.lowerHex, h)
		if t := strings.TrimLeft(h, "0"); t != h && len(t) >= minDerivedLen {
			m.lowerHex = append(m.lowerHex, t)
		}
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
			m.b64 = append(m.b64, enc.EncodeToString(s))
		}
		if d := new(big.Int).SetBytes(s).String(); len(d) >= minDerivedLen {
			m.dec = append(m.dec, d)
		}
	}
	return m
}

func (m matcher) leaks(s string) bool {
	for _, r := range m.raw {
		if strings.Contains(s, r) {
			return true
		}
	}
	for _, d := range m.dec {
		if strings.Contains(s, d) {
			return true
		}
	}
	for _, b := range m.b64 {
		if strings.Contains(s, b) {
			return true
		}
	}
	if len(m.lowerHex) > 0 {
		ls := strings.ToLower(s)
		for _, h := range m.lowerHex {
			if strings.Contains(ls, h) {
				return true
			}
		}
	}
	return false
}

// leaksArray reports whether a contains some secret as consecutive byte values.
func (m matcher) leaksArray(a []any) bool {
	if len(m.secrets) == 0 {
		return false
	}
	buf := make([]byte, 0, len(a))
	for _, e := range a {
		n, ok := e.(json.Number)
		if !ok {
			return false
		}
		i, err := strconv.Atoi(n.String())
		if err != nil || i < 0 || i > 255 {
			return false
		}
		buf = append(buf, byte(i))
	}
	for _, s := range m.secrets {
		if bytes.Contains(buf, s) {
			return true
		}
	}
	return false
}

func redactValue(v any, m matcher) any {
	switch x := v.(type) {
	case map[string]any:
		return redactObject(x, m)
	case []any:
		if m.leaksArray(x) {
			return redacted
		}
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactValue(val, m)
		}
		return out
	case string:
		x = strings.ReplaceAll(x, "\x00", "")
		if m.leaks(x) {
			return redacted
		}
		return x
	case json.Number:
		if m.leaks(x.String()) {
			return redacted
		}
		return v
	default:
		return v
	}
}

func redactObject(x map[string]any, m matcher) any {
	var hasD, hasX, hasY bool
	for k := range x {
		switch strings.ToLower(k) {
		case "curve":
			return redactedKey
		case "d":
			hasD = true
		case "x":
			hasX = true
		case "y":
			hasY = true
		}
	}
	dropD := hasD && hasX && hasY
	out := make(map[string]any, len(x))
	leakedKey := false
	for k, val := range x {
		k = strings.ReplaceAll(k, "\x00", "")
		if sensitiveName(k) || (dropD && strings.EqualFold(k, "d")) {
			continue
		}
		if m.leaks(k) {
			leakedKey = true
			continue
		}
		out[k] = redactValue(val, m)
	}
	if leakedKey {
		out[redacted] = redacted
	}
	return out
}

// capPayload marshals v and, when the result exceeds maxStepBytes, truncates
// long strings and arrays (with markers) at ever smaller limits until it fits.
func capPayload(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(b) <= maxStepBytes {
		return b, nil
	}
	for _, l := range [][2]int{{4096, 200}, {1024, 50}, {256, 20}, {64, 8}, {16, 3}} {
		b, err = json.Marshal(truncate(v, l[0], l[1]))
		if err != nil {
			return nil, err
		}
		if len(b) <= maxStepBytes {
			return b, nil
		}
	}
	return []byte(`{"truncated":true}`), nil
}

func truncate(v any, strLimit, arrLimit int) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = truncate(val, strLimit, arrLimit)
		}
		return out
	case []any:
		n := min(len(x), arrLimit)
		out := make([]any, 0, n+1)
		for _, val := range x[:n] {
			out = append(out, truncate(val, strLimit, arrLimit))
		}
		if len(x) > n {
			out = append(out, fmt.Sprintf("…[%d more]", len(x)-n))
		}
		return out
	case string:
		if len(x) <= strLimit {
			return x
		}
		cut := strLimit
		for cut > 0 && !utf8.RuneStart(x[cut]) {
			cut--
		}
		return x[:cut] + truncMarker
	default:
		return v
	}
}
