package aevumair

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
)

// RedactLogger wraps l so the Duffel token and the merchant key never reach
// the log, even inside upstream error text that echoes them.
func (c Config) RedactLogger(l *slog.Logger) *slog.Logger {
	var secrets []string
	if c.DuffelToken != "" {
		secrets = append(secrets, c.DuffelToken)
	}
	if c.MerchantKey != nil {
		secrets = append(secrets, hex.EncodeToString(crypto.FromECDSA(c.MerchantKey)))
	}
	if len(secrets) == 0 {
		return l
	}
	return slog.New(&redactHandler{h: l.Handler(), secrets: secrets})
}

type redactHandler struct {
	h       slog.Handler
	secrets []string
}

func (r *redactHandler) scrub(s string) string {
	for _, sec := range r.secrets {
		if strings.Contains(strings.ToLower(s), strings.ToLower(sec)) {
			s = replaceFold(s, sec)
		}
	}
	return s
}

func replaceFold(s, sec string) string {
	ls, lsec := strings.ToLower(s), strings.ToLower(sec)
	var b strings.Builder
	for {
		i := strings.Index(ls, lsec)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString("[REDACTED]")
		s, ls = s[i+len(sec):], ls[i+len(sec):]
	}
}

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
	return &redactHandler{h: r.h.WithAttrs(out), secrets: r.secrets}
}

func (r *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{h: r.h.WithGroup(name), secrets: r.secrets}
}
