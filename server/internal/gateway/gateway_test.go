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
var testNet = bind.WorldNet{HeartbeatInterval: 5000, DisconnectTimeout: 15000, MaxFrameBytes: 1024, MaxMessagesPerSec: 60}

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

type received struct {
	mu   sync.Mutex
	envs []ConnInfo
	got  chan struct{}
}

type fixture struct {
	g    *Gateway
	addr string
	logs *syncBuf
	recv *received
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	tickets := &fakeTickets{
		claims: map[string]account.TicketClaims{
			"good":  {AccountID: 7, CharacterID: 701, SessionVersion: 2},
			"good2": {AccountID: 7, CharacterID: 701, SessionVersion: 2},
			"other": {AccountID: 8, CharacterID: 801, SessionVersion: 1},
		},
		errs: map[string]error{
			"":        &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_MISSING},
			"expired": &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_EXPIRED},
			"used":    &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_USED},
			"junk":    &account.Error{Code: pb.ErrorCode_ERROR_CODE_AUTH_TICKET_INVALID},
		},
	}
	f := &fixture{logs: &syncBuf{}, recv: &received{got: make(chan struct{}, 16)}}
	g, err := New(Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 8, ServerBuild: "srv-1", ConfigHash: "cfg-1",
		OnEnvelope: func(ci ConnInfo, env *pb.Envelope) {
			f.recv.mu.Lock()
			f.recv.envs = append(f.recv.envs, ci)
			f.recv.mu.Unlock()
			f.recv.got <- struct{}{}
		}}, tickets, clock.System{}, log.New(f.logs, slog.LevelDebug))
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
	c.sendEnvelope(moveEnv(2))
	select {
	case <-f.recv.got:
	case <-time.After(3 * time.Second):
		t.Fatal("envelope not delivered")
	}
	f.recv.mu.Lock()
	ci := f.recv.envs[0]
	f.recv.mu.Unlock()
	if ci.CharacterID != 701 || ci.AccountID != 7 || ci.SessionVersion != 2 || ci.ClientBuild != "test-build" {
		t.Errorf("conn info %+v", ci)
	}
	// A second handshake trying to bind another character is refused.
	c.sendEnvelope(handshakeEnv("other", 2))
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("rebind: %v", n)
	}
	c.expectClosed()
	f.recv.mu.Lock()
	defer f.recv.mu.Unlock()
	if len(f.recv.envs) != 1 {
		t.Errorf("%d envelopes delivered", len(f.recv.envs))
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
	if code := c.expectClosed(); code != closeTooBig {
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

// Pings are answered; text frames and unmasked frames are protocol
// violations; metrics count connections, bytes and reasons.
func TestFramingAndStats(t *testing.T) {
	f := newFixture(t)
	c := f.connect(t, "good")
	c.readEnvelope()
	_ = c.writeFrame(true, opPing, []byte("hi"))
	op, p, err := c.readFrame()
	if err != nil || op != opPong || string(p) != "hi" {
		t.Errorf("pong %d %q %v", op, p, err)
	}
	_ = c.writeFrame(true, opText, []byte("{}"))
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("text frame: %v", n)
	}
	c.expectClosed()
	waitFor(t, func() bool { return f.g.Stats().Connections.Load() == 0 })
	st := f.g.Stats()
	if st.BytesIn.Load() == 0 || st.BytesOut.Load() == 0 || st.Disconnects()[reasonProtocol] != 1 {
		t.Errorf("stats in %d out %d reasons %v", st.BytesIn.Load(), st.BytesOut.Load(), st.Disconnects())
	}
}

// A client that stops reading is disconnected once its send queue fills.
func TestSlowClientDisconnected(t *testing.T) {
	f := newFixture(t)
	c := f.connect(t, "good")
	c.readEnvelope()
	// Flood pings without reading the pongs: the queue (8) and the socket
	// buffers fill and the connection is dropped as too slow.
	big := bytes.Repeat([]byte("p"), 125)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && f.g.Stats().Disconnects()[reasonSlow] == 0 {
		if err := c.writeFrame(true, opPing, big); err != nil {
			break
		}
	}
	waitFor(t, func() bool { return f.g.Stats().Disconnects()[reasonSlow] == 1 })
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
