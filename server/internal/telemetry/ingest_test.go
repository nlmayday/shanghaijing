package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeVerifier map[string]ClientSession

func (f fakeVerifier) VerifyClientSession(_ context.Context, token string) (ClientSession, error) {
	if s, ok := f[token]; ok {
		return s, nil
	}
	return ClientSession{}, errors.New("no such session")
}

var goodToken = "sess-" + strings.Repeat("g", 16)

func ingestFixture(t *testing.T) (*Sink, http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	s := startSink(t, testConfig(t, dir), nil)
	h, err := NewIngestHandler(s, fakeVerifier{goodToken: {AccountID: 2, CharacterID: 7, SessionID: "sess-1"}},
		IngestConfig{MaxBatch: 3, MaxBodyBytes: 16 << 10})
	if err != nil {
		t.Fatal(err)
	}
	return s, h, dir
}

func clientEvent(name, fields string) string {
	return fmt.Sprintf(`{"name":%q,"schema_version":1,"occurred_at_ms":%d,"platform":"WEB_PC","device_tier":"MID","input_type":"TOUCH","fields":%s}`,
		name, testNow.UnixMilli(), fields)
}

const loadedFields = `{"screen_id":"SCR-LOGIN","load_ms":120,"state":"ready","cache":"none"}`

func post(h http.Handler, token string, events ...string) *httptest.ResponseRecorder {
	body := `{"events":[` + strings.Join(events, ",") + `]}`
	req := httptest.NewRequest(http.MethodPost, IngestPath, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type ingestReply struct {
	Accepted int `json:"accepted"`
	Dropped  int `json:"dropped"`
}

func decodeReply(t *testing.T, rec *httptest.ResponseRecorder) ingestReply {
	t.Helper()
	var r ingestReply
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("reply %q: %v", rec.Body.String(), err)
	}
	return r
}

func TestP1D10IngestRequiresSession(t *testing.T) {
	_, h, dir := ingestFixture(t)
	for _, tok := range []string{"", "tok-forged"} {
		if rec := post(h, tok, clientEvent("ui.screen.loaded", loadedFields)); rec.Code != http.StatusUnauthorized {
			t.Errorf("token %q: status %d, want 401", tok, rec.Code)
		}
	}
	if n := len(readLines(t, dir)); n != 0 {
		t.Errorf("%d files written without a session", n)
	}
}

func TestP1D10IngestWritesWithSession(t *testing.T) {
	_, h, dir := ingestFixture(t)
	rec := post(h, goodToken, clientEvent("ui.screen.loaded", loadedFields),
		clientEvent("client.network.changed", `{"from":"ok","to":"weak","rtt_ms":null,"loss":null,"reconnect":0}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if r := decodeReply(t, rec); r.Accepted != 2 || r.Dropped != 0 {
		t.Fatalf("reply %+v", r)
	}
	// The reply comes after the write: the lines are already there.
	lines := readLines(t, dir)["2026-11-30/ui.screen.loaded.jsonl"]
	if len(lines) != 1 {
		t.Fatalf("lines %v", readLines(t, dir))
	}
	l := lines[0]
	for k, v := range map[string]any{"session_id": "sess-1", "platform": "WEB_PC", "device_tier": "MID",
		"input_type": "TOUCH", "stable_character_id": "7", "event_type": "TELEMETRY"} {
		if l[k] != v {
			t.Errorf("%s = %#v, want %#v", k, l[k], v)
		}
	}
	if strings.Contains(fmt.Sprint(l), goodToken) {
		t.Error("session token written")
	}
}

func TestP1D10IngestBatchLimit(t *testing.T) {
	s, h, _ := ingestFixture(t)
	ev := clientEvent("ui.screen.loaded", loadedFields)
	if rec := post(h, goodToken, ev, ev, ev, ev); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("4 events over a batch of 3: status %d, want 413", rec.Code)
	}
	big := clientEvent("ui.screen.loaded", `{"screen_id":"`+strings.Repeat("x", 20<<10)+`","load_ms":1,"state":"ready","cache":"none"}`)
	if rec := post(h, goodToken, big); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: status %d, want 413", rec.Code)
	}
	if st := s.Stats(); st.Accepted != 0 {
		t.Errorf("accepted %d", st.Accepted)
	}
}

func TestP1D10IngestDropsForbiddenAndServerEvents(t *testing.T) {
	s, h, dir := ingestFixture(t)
	rec := post(h, goodToken,
		clientEvent("ui.screen.loaded", `{"screen_id":"SCR-LOGIN","load_ms":1,"state":"ready","cache":"none","password":"x"}`),
		clientEvent("ui.error.presented", `{"error_code":1,"recoverable":true,"retry_shown":false,"chat_text":"hi"}`),
		clientEvent("security.cheat.signal", `{"signal_types":"RATE","model_version":1,"action":"OBSERVE"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if r := decodeReply(t, rec); r.Accepted != 0 || r.Dropped != 3 {
		t.Errorf("reply %+v", r)
	}
	st := s.Stats()
	if st.Rejected[ReasonForbidden] != 2 || st.Rejected[ReasonProducer] != 1 {
		t.Errorf("rejected %v", st.Rejected)
	}
	if n := len(readLines(t, dir)); n != 0 {
		t.Errorf("%d files written", n)
	}
	// Bad client envelope values are dropped too.
	bad := strings.Replace(clientEvent("ui.screen.loaded", loadedFields), "WEB_PC", "SMART_TV", 1)
	if r := decodeReply(t, post(h, goodToken, bad)); r.Dropped != 1 {
		t.Errorf("bad platform: reply %+v", r)
	}
	frac := clientEvent("ui.screen.loaded", `{"screen_id":"SCR-LOGIN","load_ms":1.5,"state":"ready","cache":"none"}`)
	if r := decodeReply(t, post(h, goodToken, frac)); r.Dropped != 1 {
		t.Errorf("fractional int: reply %+v", r)
	}
}

func TestP1D10IngestMethodAndBody(t *testing.T) {
	_, h, _ := ingestFixture(t)
	req := httptest.NewRequest(http.MethodGet, IngestPath, nil)
	req.Header.Set("Authorization", "Bearer "+goodToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: status %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, IngestPath, strings.NewReader("{not json"))
	req.Header.Set("Authorization", "Bearer "+goodToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON: status %d", rec.Code)
	}
}
