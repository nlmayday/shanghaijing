package gateway

import (
	"errors"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// handshaken connects with a good ticket and returns the client and the
// server-side connection ID.
func (f *fixture) handshaken(t *testing.T, ticket string) (*wsClient, string) {
	t.Helper()
	c := f.connect(t, ticket)
	resp := c.readEnvelope().GetHandshakeResponse()
	if resp == nil {
		t.Fatal("no handshake response")
	}
	return c, resp.GetConnectionId()
}

func bigEnvelope(n int) *pb.Envelope {
	return &pb.Envelope{Payload: &pb.Envelope_DisconnectNotice{DisconnectNotice: &pb.DisconnectNotice{
		Code: pb.ErrorCode_ERROR_CODE_INTERNAL, Detail: strings.Repeat("x", n)}}}
}

// Pings are answered; text frames are protocol violations (notice first,
// then close 1002); metrics count connections, bytes and reasons.
func TestFramingAndStats(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	_ = c.writeFrame(true, opPing, []byte("hi"))
	op, p, err := c.readFrame()
	if err != nil || op != opPong || string(p) != "hi" {
		t.Errorf("pong %d %q %v", op, p, err)
	}
	_ = c.writeFrame(true, opText, []byte("{}"))
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("text frame: %v", n)
	}
	if code := c.expectClosed(); code != wantCloseProtocol {
		t.Errorf("close code %d", code)
	}
	waitFor(t, func() bool { return f.g.Stats().Connections.Load() == 0 })
	st := f.g.Stats()
	if st.BytesIn.Load() == 0 || st.BytesOut.Load() == 0 || st.Disconnects()[reasonProtocol] != 1 {
		t.Errorf("stats in %d out %d reasons %v", st.BytesIn.Load(), st.BytesOut.Load(), st.Disconnects())
	}
}

// An unmasked client frame violates RFC 6455 §5.1 and ends the connection.
func TestUnmaskedFrameRefused(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	if err := c.writeRaw(true, false, opBinary, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.g.Stats().Disconnects()[reasonProtocol] == 1 })
	waitFor(t, func() bool { return f.g.Stats().Connections.Load() == 0 })
}

// A frame header announcing a gigantic payload is refused from the header
// alone: the gateway never buffers past net.ws_max_frame_bytes.
func TestHugeDeclaredFrameRefused(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	// 127-length header claiming 1 TiB, followed by only a mask key.
	hdr := []byte{0x80 | opBinary, 0x80 | 127, 0, 0, 1, 0, 0, 0, 0, 0, 1, 2, 3, 4}
	if _, err := c.nc.Write(hdr); err != nil {
		t.Fatal(err)
	}
	_, _ = c.nc.Write(make([]byte, 2048))
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE {
		t.Errorf("notice %v", n)
	}
	if code := c.expectClosed(); code != wantCloseTooBig {
		t.Errorf("close code %d", code)
	}
}

// A close from the client is answered and counted as peer_closed.
func TestClientClose(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	_ = c.writeFrame(true, opClose, []byte{0x03, 0xe8}) // 1000
	op, _, err := c.readFrame()
	if err != nil || op != opClose {
		t.Errorf("close reply %d %v", op, err)
	}
	waitFor(t, func() bool { return f.g.Stats().Disconnects()[reasonPeerClosed] == 1 })
}

// Send delivers a downstream envelope to a bound connection; unknown
// connections are reported.
func TestSendDelivers(t *testing.T) {
	f := newFixture(t)
	c, id := f.handshaken(t, "good")
	if err := f.g.Send(port.ConnID(id), port.Outbound{Envelope: bigEnvelope(10)}); err != nil {
		t.Fatal(err)
	}
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetDetail() != strings.Repeat("x", 10) {
		t.Errorf("delivered %v", n)
	}
	if err := f.g.Send("nope", port.Outbound{Envelope: bigEnvelope(1)}); !errors.Is(err, ErrUnknownConn) {
		t.Errorf("unknown conn: %v", err)
	}
}

// The send queue holds exactly Config.SendQueue frames; one more marks the
// client as too slow and disconnects it.
func TestSendQueueLength(t *testing.T) {
	f := newTunedFixture(t, func(c *Config) { c.SendQueue = 5 })
	c := newConn(f.g, nil, "q")
	for range 5 {
		c.send(bigEnvelope(1))
	}
	if n := f.g.Stats().Disconnects()[reasonSlow]; n != 0 {
		t.Fatalf("closed before the queue was full (%d)", n)
	}
	c.send(bigEnvelope(1))
	if n := f.g.Stats().Disconnects()[reasonSlow]; n != 1 {
		t.Errorf("queue overflow not disconnected (%d)", n)
	}
}

// A client that stops reading is disconnected once its send queue fills.
func TestSlowClientDisconnected(t *testing.T) {
	f := newFixture(t) // queue 8, write timeout 2 s
	_, id := f.handshaken(t, "good")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && f.g.Stats().Disconnects()[reasonSlow] == 0 {
		if err := f.g.Send(port.ConnID(id), port.Outbound{Envelope: bigEnvelope(64 << 10)}); err != nil {
			break
		}
	}
	waitFor(t, func() bool { return f.g.Stats().Disconnects()[reasonSlow] == 1 })
}

// A write that cannot finish within Config.WriteTimeout ends the
// connection even while the queue still has room.
func TestWriteTimeoutDisconnects(t *testing.T) {
	f := newTunedFixture(t, func(c *Config) { c.SendQueue = 256; c.WriteTimeout = 300 * time.Millisecond })
	_, id := f.handshaken(t, "good")
	for range 32 {
		if err := f.g.Send(port.ConnID(id), port.Outbound{Envelope: bigEnvelope(1 << 20)}); err != nil {
			break
		}
	}
	waitFor(t, func() bool { return f.g.Stats().Disconnects()[reasonWriteTimeout] == 1 })
	if n := f.g.Stats().Disconnects()[reasonSlow]; n != 0 {
		t.Errorf("queue overflowed instead (%d)", n)
	}
}

// New refuses a request timeout that is missing or not below the disconnect
// timeout (DEC-2026-116) and a missing correction threshold (DEC-2026-120②).
func TestNewRequiresHandshakeTimeouts(t *testing.T) {
	base := Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 8, WriteTimeout: time.Second,
		CorrectionThreshold: testCorrection, AntiCheat: testAntiCheat, NodeID: "node-1"}
	cases := map[string]func(*Config){
		"no request timeout":        func(c *Config) { c.Net.RequestTimeout = 0 },
		"request equals disconnect": func(c *Config) { c.Net.RequestTimeout = c.Net.DisconnectTimeout },
		"request above disconnect":  func(c *Config) { c.Net.RequestTimeout = c.Net.DisconnectTimeout + 1 },
		"no correction threshold":   func(c *Config) { c.CorrectionThreshold = 0 },
		"no node id":                func(c *Config) { c.NodeID = "" },
		"node id with colon":        func(c *Config) { c.NodeID = "a:b" },
	}
	if _, err := New(base, quietDeps()); err != nil {
		t.Fatalf("valid configuration refused: %v", err)
	}
	for name, mutate := range cases {
		cfg := base
		mutate(&cfg)
		if _, err := New(cfg, quietDeps()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// New refuses a missing write timeout.
func TestNewRequiresWriteTimeout(t *testing.T) {
	_, err := New(Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 8, AntiCheat: testAntiCheat}, quietDeps())
	if err == nil {
		t.Error("accepted")
	}
}
