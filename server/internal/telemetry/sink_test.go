package telemetry

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

var testNow = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func testConfig(t *testing.T, dir string) SinkConfig {
	t.Helper()
	return SinkConfig{
		Dir: dir, Registry: mustRegistry(t), Clock: clock.NewFake(testNow), IDs: id.NewSequence(100),
		Log: log.Discard(), Environment: "dev", ServerID: "s1", RegionID: "cn", Build: "b-1",
		ConfigHash: func() string { return "cfg-hash" }, AnonKey: []byte("0123456789abcdef"),
		TelemetryQueue: 8, CriticalQueue: 64,
	}
}

func startSink(t *testing.T, cfg SinkConfig, open func(string) (io.WriteCloser, error)) *Sink {
	t.Helper()
	s, err := newSink(cfg, open)
	if err != nil {
		t.Fatalf("newSink: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// readLines returns every line under dir keyed by the path relative to dir.
func readLines(t *testing.T, dir string) map[string][]map[string]any {
	t.Helper()
	out := map[string][]map[string]any{}
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rel, _ := filepath.Rel(dir, p)
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var m map[string]any
			if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
				t.Fatalf("%s: bad line %q: %v", rel, sc.Text(), err)
			}
			out[rel] = append(out[rel], m)
		}
		return nil
	})
	return out
}

func loadedEvent(at time.Time) Event {
	return Event{Name: "ui.screen.loaded", OccurredUnixMs: at.UnixMilli(), Account: 2, SessionID: "sess-1",
		Platform: "WEB_PC", DeviceTier: "MID", InputType: "TOUCH",
		Fields: []Field{String("screen_id", "SCR-LOGIN"), Int("load_ms", 120), String("state", "ready"), String("cache", "none")}}
}

func TestP1D10EnvelopeCompleted(t *testing.T) {
	dir := t.TempDir()
	s := startSink(t, testConfig(t, dir), nil)
	ev := producerShapes()[0]
	ev.OccurredUnixMs = testNow.Add(-time.Second).UnixMilli()
	ev.RequestID = "req-1"
	if err := s.EmitSync(context.Background(), ev); err != nil {
		t.Fatalf("EmitSync: %v", err)
	}
	lines := readLines(t, dir)["2026-11-30/security.movement.rejected.jsonl"]
	if len(lines) != 1 {
		t.Fatalf("lines = %v", readLines(t, dir))
	}
	l := lines[0]
	want := map[string]any{
		"event_id": "100", "event_name": "security.movement.rejected", "schema_version": 1.0, "event_type": "AUDIT",
		"environment": "dev", "server_id": "s1", "region_id": "cn", "build_version": "b-1", "config_hash": "cfg-hash",
		"occurred_at_utc": "2026-11-30T09:59:59.000Z", "ingested_at_utc": "2026-11-30T10:00:00.000Z",
		"server_tick": 3.0, "stable_character_id": "7", "request_id": "req-1", "root_event_id": "100",
	}
	for k, v := range want {
		if l[k] != v {
			t.Errorf("%s = %#v, want %#v", k, l[k], v)
		}
	}
	f, _ := l["fields"].(map[string]any)
	if f["reason"] != "SPEED" || f["dt_ms"] != 50.0 || f["map_id"] != "w01" {
		t.Errorf("fields = %v", f)
	}
}

func TestP1D10AccountAnonymised(t *testing.T) {
	dir := t.TempDir()
	s := startSink(t, testConfig(t, dir), nil)
	ev := producerShapes()[5] // account.session.authenticated, Account 2
	if err := s.EmitSync(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "2026-11-30", "account.session.authenticated.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var l map[string]any
	if err := json.Unmarshal(raw, &l); err != nil {
		t.Fatal(err)
	}
	anon, _ := l["account_anon_id"].(string)
	if len(anon) < 16 || anon == "2" {
		t.Errorf("account_anon_id = %q, want a keyed hash", anon)
	}
	if _, ok := l["account_id"]; ok {
		t.Error("raw account_id written")
	}
}

func TestP1D10EnvelopeRequiredRefusedAndCounted(t *testing.T) {
	dir := t.TempDir()
	s := startSink(t, testConfig(t, dir), nil)
	noTime := producerShapes()[0]
	noTime.OccurredUnixMs = 0
	noName := producerShapes()[0]
	noName.Name = ""
	for _, ev := range []Event{noTime, noName} {
		if got := ReasonOf(s.Emit(ev)); got != ReasonEnvelope {
			t.Errorf("reason %q, want envelope", got)
		}
	}
	unreg := producerShapes()[0]
	unreg.Name = "world.portal.opened"
	if got := ReasonOf(s.Emit(unreg)); got != ReasonUnregistered {
		t.Errorf("reason %q, want unregistered", got)
	}
	noTick := producerShapes()[0]
	noTick.ServerTick = 0
	if got := ReasonOf(s.Emit(noTick)); got != ReasonTick {
		t.Errorf("reason %q, want tick", got)
	}
	st := s.Stats()
	if st.Rejected[ReasonEnvelope] != 2 || st.Rejected[ReasonUnregistered] != 1 || st.Rejected[ReasonTick] != 1 {
		t.Errorf("rejected = %v", st.Rejected)
	}
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(readLines(t, dir)); n != 0 {
		t.Errorf("%d files written for refused events", n)
	}
}

func TestP1D10NewSinkRequiresEnvelopeConfig(t *testing.T) {
	for name, mut := range map[string]func(*SinkConfig){
		"no environment": func(c *SinkConfig) { c.Environment = "" },
		"no server":      func(c *SinkConfig) { c.ServerID = "" },
		"no region":      func(c *SinkConfig) { c.RegionID = "" },
		"no build":       func(c *SinkConfig) { c.Build = "" },
		"no hash":        func(c *SinkConfig) { c.ConfigHash = nil },
		"short key":      func(c *SinkConfig) { c.AnonKey = []byte("k") },
		"no dir":         func(c *SinkConfig) { c.Dir = "" },
		"no registry":    func(c *SinkConfig) { c.Registry = nil },
		"no queue":       func(c *SinkConfig) { c.CriticalQueue = 0 },
	} {
		cfg := testConfig(t, t.TempDir())
		mut(&cfg)
		if s, err := NewSink(cfg); err == nil {
			_ = s.Close()
			t.Errorf("%s: sink started", name)
		}
	}
}

// TestP1D10FilesPerDateAndEvent: one file per UTC date and event name,
// one event per line, appended.
func TestP1D10FilesPerDateAndEvent(t *testing.T) {
	dir := t.TempDir()
	s := startSink(t, testConfig(t, dir), nil)
	day2 := testNow.Add(24 * time.Hour)
	evs := []Event{loadedEvent(testNow), loadedEvent(testNow.Add(time.Minute)), loadedEvent(day2), producerShapes()[0]}
	evs[3].OccurredUnixMs = day2.UnixMilli()
	for _, ev := range evs {
		if err := s.Emit(ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	got := readLines(t, dir)
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"2026-11-30/ui.screen.loaded.jsonl", "2026-12-01/security.movement.rejected.jsonl", "2026-12-01/ui.screen.loaded.jsonl"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("files = %v, want %v", keys, want)
	}
	if n := len(got[want[0]]); n != 2 {
		t.Errorf("%s has %d lines, want 2", want[0], n)
	}
	// A second sink appends to the same files.
	s2 := startSink(t, testConfig(t, dir), nil)
	if err := s2.EmitSync(context.Background(), loadedEvent(testNow)); err != nil {
		t.Fatal(err)
	}
	if n := len(readLines(t, dir)[want[0]]); n != 3 {
		t.Errorf("after reopen %d lines, want 3", n)
	}
	if st := s.Stats(); st.Written != 4 || st.Accepted != 4 {
		t.Errorf("stats = %+v", st)
	}
}

// gate is a file opener whose writes block until released.
type gate struct {
	release chan struct{}
	dir     string
}

type gatedFile struct {
	g *gate
	f *os.File
}

func (w gatedFile) Write(p []byte) (int, error) { <-w.g.release; return w.f.Write(p) }
func (w gatedFile) Close() error                { return w.f.Close() }

func (g *gate) open(p string) (io.WriteCloser, error) {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return gatedFile{g: g, f: f}, nil
}

// TestP1D10QueueFullDropsTelemetryOnly: with the writer stuck, Emit never
// blocks; TELEMETRY events beyond the queue are dropped and counted, while
// AUDIT events all reach the file once the writer resumes.
func TestP1D10QueueFullDropsTelemetryOnly(t *testing.T) {
	dir := t.TempDir()
	g := &gate{release: make(chan struct{}), dir: dir}
	cfg := testConfig(t, dir)
	s := startSink(t, cfg, g.open)
	const nTel, nAudit = 200, 40
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < nTel; i++ {
			_ = s.Emit(loadedEvent(testNow))
		}
		for i := 0; i < nAudit; i++ {
			if err := s.Emit(producerShapes()[0]); err != nil {
				t.Errorf("audit event %d refused: %v", i, err)
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Emit blocked while the writer is stuck")
	}
	dropped := s.Stats().Dropped
	if dropped == 0 || dropped > nTel-uint64(cfg.TelemetryQueue) {
		t.Errorf("dropped %d of %d telemetry events (queue %d)", dropped, nTel, cfg.TelemetryQueue)
	}
	close(g.release)
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := readLines(t, dir)
	if n := len(got["2026-11-30/security.movement.rejected.jsonl"]); n != nAudit {
		t.Errorf("audit lines = %d, want %d", n, nAudit)
	}
	if n := uint64(len(got["2026-11-30/ui.screen.loaded.jsonl"])); n+dropped != nTel {
		t.Errorf("telemetry lines %d + dropped %d != %d", n, dropped, nTel)
	}
}

// TestP1D10CriticalQueueSaturatedIsAnError: business and audit events are
// never silently dropped; past their queue Emit refuses and counts.
func TestP1D10CriticalQueueSaturatedIsAnError(t *testing.T) {
	dir := t.TempDir()
	g := &gate{release: make(chan struct{}), dir: dir}
	cfg := testConfig(t, dir)
	cfg.CriticalQueue = 4
	s := startSink(t, cfg, g.open)
	var refused int
	for i := 0; i < 20; i++ {
		if err := s.Emit(producerShapes()[0]); err != nil {
			if ReasonOf(err) != ReasonSaturated {
				t.Fatalf("reason %q", ReasonOf(err))
			}
			refused++
		}
	}
	close(g.release)
	if refused == 0 || s.Stats().Rejected[ReasonSaturated] != uint64(refused) || s.Stats().Dropped != 0 {
		t.Errorf("refused %d, stats %+v", refused, s.Stats())
	}
}

// TestP1D10RegisteredClassDecides: a DOMAIN event sent with
// ClassTelemetry is written as DOMAIN and goes through the critical queue.
func TestP1D10RegisteredClassDecides(t *testing.T) {
	dir := t.TempDir()
	s := startSink(t, testConfig(t, dir), nil)
	if err := s.EmitSync(context.Background(), producerShapes()[9]); err != nil {
		t.Fatal(err)
	}
	l := readLines(t, dir)["2026-11-30/combat.skill.cast_submitted.jsonl"]
	if len(l) != 1 || l[0]["event_type"] != "DOMAIN" {
		t.Errorf("lines %v", l)
	}
}

func TestP1D10EmitAfterCloseRefused(t *testing.T) {
	s := startSink(t, testConfig(t, t.TempDir()), nil)
	_ = s.Close()
	if got := ReasonOf(s.Emit(producerShapes()[0])); got != ReasonClosed {
		t.Errorf("reason %q, want closed", got)
	}
}
