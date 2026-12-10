package gateway

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

const testOrigin = "https://play.example.test"

// WORLD-NET-V1 shape with a small frame limit for the tests.
var testNet = bind.WorldNet{HeartbeatInterval: 5000, DisconnectTimeout: 15000, MaxFrameBytes: 1024, MaxMessagesPerSec: 60,
	RequestTimeout: 10000}

// testCorrection is anti_cheat_rules.client_correction_m in millimetres.
const testCorrection = 1000

// fakeTickets maps ticket strings to claims or errors.
type fakeTickets struct {
	mu     sync.Mutex
	claims map[string]account.TicketClaims
	errs   map[string]error
}

func (f *fakeTickets) RedeemTicket(_ context.Context, t string) (account.TicketClaims, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err, ok := f.errs[t]; ok {
		return account.TicketClaims{}, err
	}
	c, ok := f.claims[t]
	if !ok {
		return c, &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_USED}
	}
	delete(f.claims, t)
	return c, nil
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type fixture struct {
	g          *Gateway
	addr       string
	logs       *syncBuf
	router     *fakeRouter
	sessions   *fakeSessions
	events     *fakeEmitter
	calls      *callLog
	leases     *fakeLeases
	characters *fakeCharacters
	tests      *fakeTestAccounts
	clk        *clock.Fake // frozen unless a test advances it: buckets refill only on Advance
}

func newFixture(t *testing.T) *fixture { return newTunedFixture(t, nil) }

// newTunedFixture lets a test adjust the configuration before New.
func newTunedFixture(t *testing.T, tune func(*Config)) *fixture {
	t.Helper()
	tickets := &fakeTickets{
		claims: map[string]account.TicketClaims{
			"good":  {AccountID: 7, CharacterID: 701, SessionVersion: 2},
			"good2": {AccountID: 7, CharacterID: 701, SessionVersion: 2},
			"good3": {AccountID: 7, CharacterID: 702, SessionVersion: 3},
			"other": {AccountID: 8, CharacterID: 801, SessionVersion: 1},
		},
		errs: map[string]error{
			"":        &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_MISSING},
			"expired": &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_EXPIRED},
			"used":    &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_USED},
			"junk":    &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_INVALID},
			"revoked": &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED},
		},
	}
	calls := &callLog{}
	f := &fixture{logs: &syncBuf{}, router: newFakeRouter(), sessions: &fakeSessions{log: calls}, events: &fakeEmitter{},
		clk: clock.NewFake(time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)), calls: calls,
		leases: &fakeLeases{log: calls, holders: map[int64]string{}}, characters: &fakeCharacters{log: calls},
		tests: &fakeTestAccounts{}}
	cfg := Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 8, WriteTimeout: 2 * time.Second,
		ServerBuild: "srv-1", ConfigHash: "cfg-1", CorrectionThreshold: testCorrection, AntiCheat: testAntiCheat,
		NodeID: "node-1"}
	if tune != nil {
		tune(&cfg)
	}
	g, err := New(cfg, Deps{Tickets: tickets, Router: f.router, Sessions: f.sessions, Leases: f.leases,
		Characters: f.characters, TestAccounts: f.tests, Telemetry: f.events, Clock: f.clk,
		Log: log.New(f.logs, slog.LevelDebug)})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	f.g, f.addr = g, strings.TrimPrefix(srv.URL, "http://")
	return f
}

func (f *fixture) connect(t *testing.T, ticket string) *wsClient {
	t.Helper()
	c, resp := dial(t, f.addr, testOrigin)
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("upgrade status %d", resp.StatusCode)
	}
	c.sendEnvelope(handshakeEnv(ticket, 2))
	return c
}

// An Origin outside the allow-list (or none) is refused before upgrading.
func TestOriginRejected(t *testing.T) {
	f := newFixture(t)
	for _, o := range []string{"https://evil.example.test", ""} {
		_, resp := dial(t, f.addr, o)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("origin %q: status %d", o, resp.StatusCode)
		}
	}
	if f.g.Stats().Disconnects()[reasonOrigin] != 2 {
		t.Errorf("stats %v", f.g.Stats().Disconnects())
	}
}

// Missing, expired, used and invalid tickets are refused, each with its own
// code, then the connection closes.
func TestTicketRefusals(t *testing.T) {
	f := newFixture(t)
	for ticket, code := range map[string]pb.ErrorCode{
		"":        pb.ErrorCode_ERROR_CODE_AUTH_TICKET_MISSING,
		"expired": pb.ErrorCode_ERROR_CODE_AUTH_TICKET_EXPIRED,
		"used":    pb.ErrorCode_ERROR_CODE_AUTH_TICKET_USED,
		"junk":    pb.ErrorCode_ERROR_CODE_AUTH_TICKET_INVALID,
	} {
		c := f.connect(t, ticket)
		env := c.readEnvelope()
		if env.GetError().GetCode() != code || env.GetRequestId() != "hs-1" {
			t.Errorf("ticket %q: %v", ticket, env)
		}
		c.expectClosed()
	}
}

// DEC-2026-129: a configured path point limit goes out in the handshake.
func TestHandshakeSendsPathMaxPoints(t *testing.T) {
	f := newTunedFixture(t, func(c *Config) { c.PathMaxPoints = 16 })
	c := f.connect(t, "good")
	if resp := c.readEnvelope().GetHandshakeResponse(); resp.GetPathMaxPoints() != 16 {
		t.Fatalf("handshake path_max_points %d, want 16", resp.GetPathMaxPoints())
	}
}

// P1-S07: the move budget parameters of anti_cheat_rules go out in the
// handshake so the client's prediction does not keep its own copy.
func TestHandshakeSendsMoveBudget(t *testing.T) {
	f := newTunedFixture(t, func(c *Config) {
		c.AntiCheat.MoveTolerance, c.AntiCheat.MoveBucketWindow = 11500, 2000
		c.AntiCheat.MoveBucketSlack, c.AntiCheat.LagThreshold = 1500, 1000
	})
	c := f.connect(t, "good")
	b := c.readEnvelope().GetHandshakeResponse().GetMoveBudget()
	if b.GetToleranceRatioFp() != 11500 || b.GetBucketWindowMs() != 2000 || b.GetBucketSlackMm() != 1500 || b.GetLagThresholdMs() != 1000 {
		t.Fatalf("handshake move_budget %v", b)
	}
}

// A good ticket binds the connection: the response carries the character,
// the heartbeat and frame parameters and the protocol window; every later
// frame is delivered with that identity only.
func TestHandshakeBindsCharacter(t *testing.T) {
	f := newFixture(t)
	c := f.connect(t, "good")
	resp := c.readEnvelope().GetHandshakeResponse()
	if resp == nil || resp.GetCharacterId() != "701" || resp.GetHeartbeatIntervalMs() != 5000 || resp.GetDisconnectTimeoutMs() != 15000 ||
		resp.GetMaxFrameBytes() != 1024 || resp.GetMinProtocolVersion() != 2 || resp.GetMaxProtocolVersion() != 2 ||
		resp.GetConfigHash() != "cfg-1" || resp.GetConnectionId() == "" {
		t.Fatalf("handshake response %v", resp)
	}
	// DEC-2026-116, DEC-2026-120②: request timeout and correction threshold come from configuration.
	if resp.GetRequestTimeoutMs() != 10000 || resp.GetCorrectionThresholdMm() != testCorrection {
		t.Fatalf("handshake request_timeout_ms %d correction_threshold_mm %d, want 10000 and %d",
			resp.GetRequestTimeoutMs(), resp.GetCorrectionThresholdMm(), testCorrection)
	}
	// DEC-2026-129: no anti_cheat_rules.path_max_points configured yet → 0 (no limit).
	if resp.GetPathMaxPoints() != 0 {
		t.Fatalf("handshake path_max_points %d without configuration, want 0", resp.GetPathMaxPoints())
	}
	c.sendEnvelope(moveEnv(2))
	select {
	case <-f.router.got:
	case <-time.After(3 * time.Second):
		t.Fatal("envelope not delivered")
	}
	cmd := f.router.commands()[0]
	if cmd.Character != 701 || cmd.SessionVersion != 2 || string(cmd.Conn) != resp.GetConnectionId() || cmd.Envelope.GetMoveIntent() == nil {
		t.Errorf("command %+v", cmd)
	}
	// A second handshake trying to bind another character is refused.
	c.sendEnvelope(handshakeEnv("other", 2))
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("rebind: %v", n)
	}
	c.expectClosed()
	if n := len(f.router.commands()); n != 1 {
		t.Errorf("%d envelopes delivered", n)
	}
}

// An upstream frame larger than net.ws_max_frame_bytes disconnects.
func TestOversizedFrameDisconnects(t *testing.T) {
	f := newFixture(t)
	c := f.connect(t, "good")
	c.readEnvelope()
	if err := c.writeFrame(true, opBinary, make([]byte, 1025)); err != nil {
		t.Fatal(err)
	}
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE {
		t.Errorf("notice %v", n)
	}
	if code := c.expectClosed(); code != wantCloseTooBig {
		t.Errorf("close code %d", code)
	}
	// Fragments that add up past the limit count as one message.
	c2 := f.connect(t, "good2")
	c2.readEnvelope()
	_ = c2.writeFrame(false, opBinary, make([]byte, 600))
	_ = c2.writeFrame(true, opContinuation, make([]byte, 600))
	if n := c2.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE {
		t.Errorf("fragmented notice %v", n)
	}
}

// A payload that is not a Protobuf envelope disconnects and leaves one
// security log line.
func TestInvalidEnvelopeDisconnectsAndLogs(t *testing.T) {
	f := newFixture(t)
	c := f.connect(t, "good")
	c.readEnvelope()
	if err := c.writeFrame(true, opBinary, []byte{0xff, 0xff, 0xff, 0x0f}); err != nil {
		t.Fatal(err)
	}
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("notice %v", n)
	}
	c.expectClosed()
	if got := strings.Count(f.logs.String(), "security: invalid envelope"); got != 1 {
		t.Errorf("%d security log lines", got)
	}
	// Before the handshake as well.
	c2, _ := dial(t, f.addr, testOrigin)
	_ = c2.writeFrame(true, opBinary, []byte("not protobuf at all"))
	if n := c2.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("pre-handshake notice %v", n)
	}
}

// A protocol version outside the window gets VERSION_INCOMPATIBLE right
// after the handshake and the connection closes; the ticket is not spent.
func TestVersionIncompatible(t *testing.T) {
	f := newFixture(t)
	for _, v := range []uint32{1, 3} {
		c, _ := dial(t, f.addr, testOrigin)
		c.sendEnvelope(handshakeEnv("good", v))
		if e := c.readEnvelope().GetError(); e.GetCode() != pb.ErrorCode_ERROR_CODE_VERSION_INCOMPATIBLE {
			t.Errorf("version %d: %v", v, e)
		}
		c.expectClosed()
	}
	c := f.connect(t, "good")
	if c.readEnvelope().GetHandshakeResponse() == nil {
		t.Error("ticket was spent by the refused handshakes")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// BenchmarkEnvelopeDecode decodes a typical upstream move envelope.
func BenchmarkEnvelopeDecode(b *testing.B) {
	raw, err := proto.Marshal(moveEnv(42))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		env := &pb.Envelope{}
		if err := proto.Unmarshal(raw, env); err != nil {
			b.Fatal(err)
		}
	}
}
