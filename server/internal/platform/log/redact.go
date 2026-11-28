package log

import (
	"context"
	"log/slog"
	"strings"
)

// Redacted replaces the value of any sensitive attribute.
const Redacted = "[REDACTED]"

// sensitiveFragments: a key containing any of these (case-insensitive) is
// redacted. Covers passwords, tokens and real-name data (AGENTS.md section 5).
var sensitiveFragments = []string{
	"password", "passwd", "token", "secret", "authorization", "cookie",
	"credential", "api_key", "apikey", "private_key",
	"real_name", "realname", "id_card", "idcard", "id_number",
}

func isSensitive(key string) bool {
	k := strings.ToLower(key)
	for _, f := range sensitiveFragments {
		if strings.Contains(k, f) {
			return true
		}
	}
	return false
}

// redact returns a copy of a with sensitive values replaced, recursing into groups.
func redact(a slog.Attr) slog.Attr {
	if isSensitive(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	v := a.Value.Resolve()
	if v.Kind() != slog.KindGroup {
		return slog.Attr{Key: a.Key, Value: v}
	}
	group := v.Group()
	out := make([]slog.Attr, len(group))
	for i, g := range group {
		out[i] = redact(g)
	}
	return slog.Attr{Key: a.Key, Value: slog.GroupValue(out...)}
}

func redactAll(attrs []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = redact(a)
	}
	return out
}

// handler adds context attributes and redacts every attribute before
// delegating to inner.
type handler struct{ inner slog.Handler }

func newHandler(inner slog.Handler) slog.Handler { return handler{inner: inner} }

func (h handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	out.AddAttrs(redactAll(contextAttrs(ctx))...)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redact(a))
		return true
	})
	return h.inner.Handle(ctx, out)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{inner: h.inner.WithAttrs(redactAll(attrs))}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{inner: h.inner.WithGroup(name)}
}
