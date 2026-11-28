// Package log is the structured logging interface for the server, built on
// log/slog. Every logger redacts sensitive keys (passwords, tokens, real-name
// data) before they reach the output, and attaches attributes stored in the
// context (request ID, role ID, config version and hash).
package log

import (
	"context"
	"io"
	"log/slog"
)

// Standard field keys (AGENTS.md section 5).
const (
	KeyRequestID     = "request_id"
	KeyRoleID        = "role_id"
	KeyConfigVersion = "config_version"
	KeyConfigHash    = "config_hash"
)

// RequestID returns the request ID attribute.
func RequestID(v string) slog.Attr { return slog.String(KeyRequestID, v) }

// RoleID returns the role (character) ID attribute.
func RoleID(v int64) slog.Attr { return slog.Int64(KeyRoleID, v) }

// ConfigVersion returns the config version attribute.
func ConfigVersion(v string) slog.Attr { return slog.String(KeyConfigVersion, v) }

// ConfigHash returns the config snapshot hash attribute.
func ConfigHash(v string) slog.Attr { return slog.String(KeyConfigHash, v) }

// Logger is the logging interface passed to server components.
type Logger interface {
	Debug(ctx context.Context, msg string, attrs ...slog.Attr)
	Info(ctx context.Context, msg string, attrs ...slog.Attr)
	Warn(ctx context.Context, msg string, attrs ...slog.Attr)
	Error(ctx context.Context, msg string, attrs ...slog.Attr)
	// With returns a Logger that adds attrs to every record.
	With(attrs ...slog.Attr) Logger
}

// New returns a JSON Logger writing to w at the given minimum level.
func New(w io.Writer, level slog.Leveler) Logger {
	return FromHandler(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}

// FromHandler wraps any slog.Handler with redaction and context attributes.
func FromHandler(h slog.Handler) Logger {
	return slogLogger{l: slog.New(newHandler(h))}
}

// Discard returns a Logger that drops everything.
func Discard() Logger { return slogLogger{l: slog.New(slog.DiscardHandler)} }

type ctxKey struct{}

// ContextWith returns a context carrying attrs in addition to any already
// stored; loggers add them to records logged with that context.
func ContextWith(ctx context.Context, attrs ...slog.Attr) context.Context {
	prev := contextAttrs(ctx)
	merged := make([]slog.Attr, 0, len(prev)+len(attrs))
	merged = append(merged, prev...)
	merged = append(merged, attrs...)
	return context.WithValue(ctx, ctxKey{}, merged)
}

func contextAttrs(ctx context.Context) []slog.Attr {
	if ctx == nil {
		return nil
	}
	attrs, _ := ctx.Value(ctxKey{}).([]slog.Attr)
	return attrs
}

type slogLogger struct{ l *slog.Logger }

func (s slogLogger) Debug(ctx context.Context, msg string, attrs ...slog.Attr) {
	s.l.LogAttrs(ctx, slog.LevelDebug, msg, attrs...)
}

func (s slogLogger) Info(ctx context.Context, msg string, attrs ...slog.Attr) {
	s.l.LogAttrs(ctx, slog.LevelInfo, msg, attrs...)
}

func (s slogLogger) Warn(ctx context.Context, msg string, attrs ...slog.Attr) {
	s.l.LogAttrs(ctx, slog.LevelWarn, msg, attrs...)
}

func (s slogLogger) Error(ctx context.Context, msg string, attrs ...slog.Attr) {
	s.l.LogAttrs(ctx, slog.LevelError, msg, attrs...)
}

func (s slogLogger) With(attrs ...slog.Attr) Logger {
	args := make([]any, len(attrs))
	for i, a := range attrs {
		args[i] = a
	}
	return slogLogger{l: s.l.With(args...)}
}
