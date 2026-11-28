package log

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("bad JSON line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func one(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	lines := decodeLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %q", len(lines), buf.String())
	}
	return lines[0]
}

func TestStandardFields(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelInfo)
	l.Info(context.Background(), "loaded",
		RequestID("req-1"), RoleID(9001), ConfigVersion("v12"), ConfigHash("abc123"))
	m := one(t, &buf)
	want := map[string]any{
		"msg": "loaded", "level": "INFO",
		KeyRequestID: "req-1", KeyRoleID: float64(9001),
		KeyConfigVersion: "v12", KeyConfigHash: "abc123",
	}
	for k, v := range want {
		if m[k] != v {
			t.Fatalf("field %s=%v, want %v (line %v)", k, m[k], v, m)
		}
	}
}

func TestLevelsAndFiltering(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelDebug)
	ctx := context.Background()
	l.Debug(ctx, "d")
	l.Info(ctx, "i")
	l.Warn(ctx, "w")
	l.Error(ctx, "e")
	lines := decodeLines(t, &buf)
	wantLevels := []string{"DEBUG", "INFO", "WARN", "ERROR"}
	if len(lines) != len(wantLevels) {
		t.Fatalf("got %d lines, want %d", len(lines), len(wantLevels))
	}
	for i, w := range wantLevels {
		if lines[i]["level"] != w {
			t.Fatalf("line %d level=%v, want %s", i, lines[i]["level"], w)
		}
	}

	buf.Reset()
	quiet := New(&buf, slog.LevelWarn)
	quiet.Debug(ctx, "d")
	quiet.Info(ctx, "i")
	if buf.Len() != 0 {
		t.Fatalf("records below level were written: %q", buf.String())
	}
}

func TestWithAndContextAttrs(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelInfo).With(ConfigHash("h1"))
	ctx := ContextWith(context.Background(), RequestID("req-7"))
	ctx = ContextWith(ctx, RoleID(5))
	l.Info(ctx, "hello", slog.String("zone", "qingqiu"))
	m := one(t, &buf)
	for k, v := range map[string]any{KeyConfigHash: "h1", KeyRequestID: "req-7", KeyRoleID: float64(5), "zone": "qingqiu"} {
		if m[k] != v {
			t.Fatalf("field %s=%v, want %v (line %v)", k, m[k], v, m)
		}
	}
}

func TestContextWithDoesNotMutateParent(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelInfo)
	parent := ContextWith(context.Background(), RequestID("p"))
	_ = ContextWith(parent, RoleID(1))
	l.Info(parent, "x")
	m := one(t, &buf)
	if _, ok := m[KeyRoleID]; ok {
		t.Fatalf("child context attrs leaked into parent: %v", m)
	}
}

type secretValuer struct{}

func (secretValuer) LogValue() slog.Value { return slog.StringValue("hunter2") }

func TestRedactsSensitiveKeys(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelInfo).With(slog.String("Password", "hunter2"))
	l.Info(context.Background(), "login",
		slog.String("access_token", "tok"),
		slog.Any("api_secret", secretValuer{}),
		slog.Group("auth", slog.String("refresh_token", "r"), slog.String("method", "pw")),
		slog.String("real_name", "someone"),
		slog.String("account", "player1"))
	out := buf.String()
	for _, leaked := range []string{"hunter2", "\"tok\"", "\"r\"", "someone"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("sensitive value %s leaked: %s", leaked, out)
		}
	}
	m := one(t, &buf)
	if m["Password"] != Redacted || m["access_token"] != Redacted || m["real_name"] != Redacted {
		t.Fatalf("expected redacted markers: %v", m)
	}
	auth, _ := m["auth"].(map[string]any)
	if auth["refresh_token"] != Redacted || auth["method"] != "pw" {
		t.Fatalf("group redaction wrong: %v", auth)
	}
	if m["account"] != "player1" {
		t.Fatalf("non-sensitive field altered: %v", m["account"])
	}
}

func TestRedactsContextAttrs(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelInfo)
	ctx := ContextWith(context.Background(), slog.String("session_token", "abc"))
	l.Info(ctx, "x")
	if strings.Contains(buf.String(), "abc") {
		t.Fatalf("context token leaked: %s", buf.String())
	}
}

func TestFromHandlerAppliesRedaction(t *testing.T) {
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, nil)
	l := FromHandler(h).With(slog.Group("g", slog.String("password", "p@ss")))
	l.Warn(context.Background(), "w", slog.String("id_card", "110101"))
	out := buf.String()
	if strings.Contains(out, "p@ss") || strings.Contains(out, "110101") {
		t.Fatalf("text handler leaked: %s", out)
	}
	if !strings.Contains(out, "level=WARN") {
		t.Fatalf("record not written: %s", out)
	}
}

func TestHandlerWithGroup(t *testing.T) {
	var buf bytes.Buffer
	h := newHandler(slog.NewJSONHandler(&buf, nil)).WithGroup("svc")
	slog.New(h).Info("x", slog.String("token", "t"), slog.String("k", "v"))
	m := one(t, &buf)
	svc, _ := m["svc"].(map[string]any)
	if svc["token"] != Redacted || svc["k"] != "v" {
		t.Fatalf("grouped attrs wrong: %v", m)
	}
}

func TestDiscard(t *testing.T) {
	l := Discard().With(RequestID("x"))
	ctx := context.Background()
	l.Debug(ctx, "d")
	l.Info(ctx, "i")
	l.Warn(ctx, "w")
	l.Error(ctx, "e")
}
