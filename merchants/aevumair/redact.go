package aevumair

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
)

// secrets returns the values that must never be logged or printed: the
// Duffel token, the merchant key (hex) and the database password.
func (c Config) secrets() []string {
	var out []string
	if c.DuffelToken != "" {
		out = append(out, c.DuffelToken)
	}
	if c.MerchantKey != nil {
		out = append(out, hex.EncodeToString(crypto.FromECDSA(c.MerchantKey)))
	}
	// A very short password ("p", or a dev default) would blank ordinary
	// words all over the log; only passwords of 8+ characters are scrubbed.
	if pw := dbPassword(c.DatabaseURL); len(pw) >= minRedactLen {
		out = append(out, pw)
	}
	return out
}

// dbPassword extracts the password of a postgres URL or key=value DSN.
func dbPassword(dsn string) string {
	if u, err := url.Parse(dsn); err == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok {
			return pw
		}
	}
	if m := dsnPasswordRE.FindStringSubmatch(dsn); m != nil {
		return strings.Trim(m[1], "'")
	}
	return ""
}

const minRedactLen = 8

var dsnPasswordRE = regexp.MustCompile(`(?:^|\s)password=('[^']*'|\S+)`)

// secretMatcher is a case-insensitive matcher over the ORIGINAL bytes
// (regexp (?i) with quoted literals), so no lower-casing changes offsets.
func secretMatcher(secrets []string) *regexp.Regexp {
	var parts []string
	for _, s := range secrets {
		if s != "" {
			parts = append(parts, regexp.QuoteMeta(s))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)(?:` + strings.Join(parts, "|") + `)`)
}

// Redact replaces every secret in s (for text printed outside the logger).
func (c Config) Redact(s string) string {
	if re := secretMatcher(c.secrets()); re != nil {
		return re.ReplaceAllLiteralString(s, "[REDACTED]")
	}
	return s
}

// RedactLogger wraps l so the secrets never reach the log, even inside
// upstream error text that echoes them.
func (c Config) RedactLogger(l *slog.Logger) *slog.Logger {
	re := secretMatcher(c.secrets())
	if re == nil {
		return l
	}
	return slog.New(&redactHandler{h: l.Handler(), re: re})
}

type redactHandler struct {
	h  slog.Handler
	re *regexp.Regexp
}

func (r *redactHandler) scrub(s string) string { return r.re.ReplaceAllLiteralString(s, "[REDACTED]") }

func (r *redactHandler) attr(a slog.Attr) slog.Attr {
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, r.scrub(v.String()))
	case slog.KindGroup:
		as := v.Group()
		out := make([]any, len(as))
		for i, g := range as {
			out[i] = r.attr(g)
		}
		return slog.Group(a.Key, out...)
	case slog.KindAny:
		return slog.String(a.Key, r.scrub(fmt.Sprint(v.Any())))
	}
	return slog.Attr{Key: a.Key, Value: v}
}

func (r *redactHandler) Enabled(ctx context.Context, l slog.Level) bool { return r.h.Enabled(ctx, l) }

func (r *redactHandler) Handle(ctx context.Context, rec slog.Record) error {
	out := slog.NewRecord(rec.Time, rec.Level, r.scrub(rec.Message), rec.PC)
	rec.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(r.attr(a))
		return true
	})
	return r.h.Handle(ctx, out)
}

func (r *redactHandler) WithAttrs(as []slog.Attr) slog.Handler {
	out := make([]slog.Attr, len(as))
	for i, a := range as {
		out[i] = r.attr(a)
	}
	return &redactHandler{h: r.h.WithAttrs(out), re: r.re}
}

func (r *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{h: r.h.WithGroup(name), re: r.re}
}
