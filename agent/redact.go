package agent

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const (
	redacted     = "[redacted]"
	truncMarker  = "…[truncated]"
	maxStepBytes = 32 << 10
	// Secrets shorter than this are ignored by Redact: matching a handful of
	// bytes would mangle ordinary text. Session keys are 32 bytes.
	minSecretLen = 8
)

// sensitiveNames are lower-case substrings of object field names whose values
// never reach the database. Signatures are deliberately not listed.
var sensitiveNames = []string{
	"privatekey", "private_key", "secret", "mnemonic", "seed", "password",
	"apikey", "api_key", "authorization", "sessionkeyenc",
}

// Redact returns a copy of payload that is safe to persist. It works on the
// JSON form of the payload (maps, slices, structs): object fields whose name
// contains a sensitive word are removed, and any string containing the hex
// (any case, with or without 0x) or base64 form of one of the secrets is
// replaced by "[redacted]". A payload that cannot be serialised becomes a
// placeholder string rather than passing through.
//
// Only whole-secret encodings are detected; base64 of a secret embedded at an
// unaligned offset inside a larger encoded blob is not.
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

type matcher struct {
	lowerHex []string // lower-cased hex forms
	b64      []string // case-sensitive base64 forms
}

func newMatcher(secrets [][]byte) matcher {
	var m matcher
	for _, s := range secrets {
		if len(s) < minSecretLen {
			continue
		}
		m.lowerHex = append(m.lowerHex, hex.EncodeToString(s))
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
			m.b64 = append(m.b64, enc.EncodeToString(s))
		}
	}
	return m
}

func (m matcher) leaks(s string) bool {
	if len(m.lowerHex) > 0 {
		ls := strings.ToLower(s)
		for _, h := range m.lowerHex {
			if strings.Contains(ls, h) {
				return true
			}
		}
	}
	for _, b := range m.b64 {
		if strings.Contains(s, b) {
			return true
		}
	}
	return false
}

func sensitiveName(name string) bool {
	l := strings.ToLower(name)
	for _, w := range sensitiveNames {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

func redactValue(v any, m matcher) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if sensitiveName(k) {
				continue
			}
			out[k] = redactValue(val, m)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactValue(val, m)
		}
		return out
	case string:
		if m.leaks(x) {
			return redacted
		}
		return x
	default:
		return v
	}
}

// capPayload marshals v and, when the result exceeds maxStepBytes, truncates
// long strings (with a marker) at ever smaller limits until it fits.
func capPayload(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(b) <= maxStepBytes {
		return b, nil
	}
	for _, limit := range []int{4096, 1024, 256, 64, 16} {
		b, err = json.Marshal(truncateStrings(v, limit))
		if err != nil {
			return nil, err
		}
		if len(b) <= maxStepBytes {
			return b, nil
		}
	}
	return []byte(`{"truncated":true}`), nil
}

func truncateStrings(v any, limit int) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = truncateStrings(val, limit)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = truncateStrings(val, limit)
		}
		return out
	case string:
		if len(x) <= limit {
			return x
		}
		cut := limit
		for cut > 0 && !utf8.RuneStart(x[cut]) {
			cut--
		}
		return x[:cut] + truncMarker
	default:
		return v
	}
}
