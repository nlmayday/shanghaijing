package gateway

import (
	"fmt"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

func skillEnv(seq uint64) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: fmt.Sprintf("s-%d", seq), Payload: &pb.Envelope_SkillSubmit{
		SkillSubmit: &pb.SkillSubmit{CastSeq: uint32(seq), SkillId: "qmj_a1"}}}
}

func respawnEnv(seq uint64) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: fmt.Sprintf("r-%d", seq),
		Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{}}}
}

func heartbeatEnv(seq uint64, clientMs int64) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, Payload: &pb.Envelope_Heartbeat{Heartbeat: &pb.Heartbeat{ClientTimeUnixMs: clientMs}}}
}

// barrier sends a heartbeat and expects its ack as the very next envelope:
// every earlier frame has been processed and none of them was answered.
func barrier(t *testing.T, c *wsClient, seq uint64) *pb.Envelope {
	t.Helper()
	c.sendEnvelope(heartbeatEnv(seq, 1))
	env := c.readEnvelope()
	if env.GetHeartbeatAck() == nil {
		t.Fatalf("expected the heartbeat ack next, got %v", env)
	}
	return env
}

// Upstream seq must increase: a repeated or backwards seq is dropped and
// counted; downstream envelopes acknowledge the last accepted seq.
func TestSeqMustIncrease(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	for _, s := range []uint64{2, 2, 1, 3} {
		c.sendEnvelope(moveEnv(s))
	}
	ack := barrier(t, c, 4)
	var seqs []uint64
	for _, cmd := range f.router.commands() {
		seqs = append(seqs, cmd.Envelope.GetSeq())
	}
	if fmt.Sprint(seqs) != "[2 3]" {
		t.Errorf("delivered seqs %v, want [2 3]", seqs)
	}
	if n := f.g.Stats().SeqDropped.Load(); n != 2 {
		t.Errorf("SeqDropped %d, want 2", n)
	}
	if ack.GetAck() != 4 {
		t.Errorf("downstream ack %d, want 4", ack.GetAck())
	}
}

// A heartbeat is answered with the client time echoed and the server time;
// it is not a world command.
func TestHeartbeatAnswered(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	c.sendEnvelope(heartbeatEnv(2, 123456))
	ack := c.readEnvelope().GetHeartbeatAck()
	if ack.GetClientTimeUnixMs() != 123456 || ack.GetServerTimeUnixMs() != f.clk.Now().UnixMilli() {
		t.Errorf("heartbeat ack %v", ack)
	}
	if n := len(f.router.commands()); n != 0 {
		t.Errorf("%d heartbeats delivered to the world", n)
	}
}

// Three heartbeat intervals without any upstream (net.disconnect_timeout_ms)
// end the connection as heartbeat_lost, and the world is told to remove the
// character; regular heartbeats keep it alive.
func TestHeartbeatLossLeavesWorld(t *testing.T) {
	f := newTunedFixture(t, func(c *Config) {
		c.Net.HeartbeatInterval, c.Net.DisconnectTimeout, c.Net.RequestTimeout = 50, 150, 100
	})
	c, id := f.handshaken(t, "good")
	for i := range 8 {
		time.Sleep(40 * time.Millisecond)
		c.sendEnvelope(heartbeatEnv(uint64(2+i), 1))
		c.readEnvelope()
	}
	if n := f.g.Stats().Disconnects()[reasonHeartbeat]; n != 0 {
		t.Fatalf("disconnected while heartbeating (%d)", n)
	}
	waitFor(t, func() bool { return f.g.Stats().Disconnects()[reasonHeartbeat] == 1 })
	waitFor(t, func() bool { return len(f.sessions.leaveCalls()) == 1 })
	l := f.sessions.leaveCalls()[0]
	if l.Character != 701 || string(l.Conn) != id || l.Reason != port.LeaveDisconnect || l.Force {
		t.Errorf("leave %+v", l)
	}
}

// More than net.ws_max_msgs_per_s upstream frames in a second disconnect
// with RATE_ABUSE_DISCONNECTED.
func TestTotalRateDisconnectsSEC005(t *testing.T) {
	f := newFixture(t) // 60 per second, clock frozen
	c, _ := f.handshaken(t, "good")
	for s := uint64(2); s <= 62; s++ {
		c.sendEnvelope(respawnEnv(s))
	}
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED {
		t.Fatalf("notice %v", n)
	}
	c.expectClosed()
	if n := len(f.router.commands()); n != 60 {
		t.Errorf("%d commands delivered, want 60", n)
	}
	if n := f.g.Stats().Disconnects()[reasonRateTotal]; n != 1 {
		t.Errorf("rate_total disconnects %d", n)
	}
}

// Move intents beyond the MOVE bucket (burst 30, 20 per second) are dropped
// silently; the bucket refills with time. Each hit emits
// security.rate.limited.
func TestMoveOverLimitDroppedSEC005(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	s := uint64(2)
	for range 31 {
		c.sendEnvelope(moveEnv(s))
		s++
	}
	barrier(t, c, s)
	s++
	if n := len(f.router.commands()); n != 30 {
		t.Fatalf("%d moves delivered, want 30 (burst)", n)
	}
	f.clk.Advance(100 * time.Millisecond) // 20 per second → 2 tokens
	for range 3 {
		c.sendEnvelope(moveEnv(s))
		s++
	}
	barrier(t, c, s)
	if n := len(f.router.commands()); n != 32 {
		t.Errorf("%d moves delivered after refill, want 32", n)
	}
	evs := f.events.named("security.rate.limited")
	if len(evs) != 2 || f.g.Stats().RateLimited.Load() != 2 {
		t.Fatalf("%d rate.limited events, stats %d, want 2", len(evs), f.g.Stats().RateLimited.Load())
	}
	cls, _ := fieldOf(evs[0], "command_class")
	act, _ := fieldOf(evs[0], "action")
	lim, _ := fieldOf(evs[0], "limit")
	wc, _ := fieldOf(evs[1], "window_count")
	if cls.Str != "MOVE" || act.Str != "DROP" || lim.Int != 30 || wc.Int != 2 || evs[0].Character != 701 || evs[0].Account != 7 {
		t.Errorf("event %+v / %+v", evs[0], evs[1])
	}
}

// Skill submits beyond the CAST bucket (burst 15) are rejected with
// RATE_LIMITED carrying the request_id.
func TestCastOverLimitRejectedSEC005(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	for s := uint64(2); s <= 17; s++ {
		c.sendEnvelope(skillEnv(s))
	}
	e := c.readEnvelope()
	if e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_RATE_LIMITED || e.GetRequestId() != "s-17" {
		t.Fatalf("reply %v", e)
	}
	barrier(t, c, 18)
	if n := len(f.router.commands()); n != 15 {
		t.Errorf("%d casts delivered, want 15", n)
	}
	evs := f.events.named("security.rate.limited")
	if len(evs) != 1 {
		t.Fatalf("%d events", len(evs))
	}
	if act, _ := fieldOf(evs[0], "action"); act.Str != "REJECT" || evs[0].RequestID != "s-17" {
		t.Errorf("event %+v", evs[0])
	}
}

// Hits of all classes add up in the violation window: reaching its count
// emits security.cheat.signal(signal_types=RATE) and disconnects, nothing
// else (SEC-005).
func TestRateViolationWindowSignalsAndDisconnectsSEC005(t *testing.T) {
	f := newTunedFixture(t, func(c *Config) {
		c.AntiCheat.RateViolation.RejectCount = 5
	})
	c, _ := f.handshaken(t, "good")
	s := uint64(2)
	for range 33 { // 3 MOVE hits
		c.sendEnvelope(moveEnv(s))
		s++
	}
	for range 17 { // 2 CAST hits
		c.sendEnvelope(skillEnv(s))
		s++
	}
	var notice *pb.DisconnectNotice
	for notice == nil {
		e := c.readEnvelope()
		if e.GetError() != nil && e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_RATE_LIMITED {
			t.Fatalf("unexpected reply %v", e)
		}
		notice = e.GetDisconnectNotice()
	}
	if notice.GetCode() != pb.ErrorCode_ERROR_CODE_RATE_ABUSE_DISCONNECTED {
		t.Fatalf("notice %v", notice)
	}
	c.expectClosed()
	sig := f.events.named("security.cheat.signal")
	if len(sig) != 1 {
		t.Fatalf("%d cheat signals", len(sig))
	}
	st, _ := fieldOf(sig[0], "signal_types")
	act, _ := fieldOf(sig[0], "action")
	mv, _ := fieldOf(sig[0], "model_version")
	if st.Str != "RATE" || act.Str != "DISCONNECT" || mv.Int != 1 || sig[0].Character != 701 {
		t.Errorf("signal %+v", sig[0])
	}
	if n := len(f.events.named("security.rate.limited")); n != 5 {
		t.Errorf("%d rate.limited events, want 5", n)
	}
	if n := f.g.Stats().Disconnects()[reasonRateAbuse]; n != 1 {
		t.Errorf("rate_abuse disconnects %d", n)
	}
	waitFor(t, func() bool { return len(f.sessions.leaveCalls()) == 1 })
	if l := f.sessions.leaveCalls()[0]; l.Reason != port.LeaveDisconnect {
		t.Errorf("leave %+v", l)
	}
}

// Commands go to the router under the connection's character; a character
// in no map, or a busy loop, is answered with the world's code (moves are
// dropped without a reply).
func TestDeliverRefusalsAnswered(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	for i, code := range []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, pb.ErrorCode_ERROR_CODE_WORLD_BUSY} {
		f.router.setErr(port.Errorf(code, "test"))
		s := uint64(2 + 3*i)
		c.sendEnvelope(moveEnv(s))
		c.sendEnvelope(skillEnv(s + 1))
		e := c.readEnvelope()
		if e.GetError().GetCode() != code || e.GetRequestId() != fmt.Sprintf("s-%d", s+1) {
			t.Errorf("reply %v, want %v", e, code)
		}
		barrier(t, c, s+2)
	}
	if n := f.g.Stats().Undeliverable.Load(); n != 4 {
		t.Errorf("Undeliverable %d, want 4", n)
	}
}

// P2-S07e: the interaction request is a world command: forwarded to the
// map loop as is (the loop answers the receipt); the receipt sent upstream
// is a protocol violation.
func TestInteractRequestForwarded(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	c.sendEnvelope(&pb.Envelope{ProtocolVersion: 2, Seq: 2, RequestId: "int-1", Payload: &pb.Envelope_InteractRequest{
		InteractRequest: &pb.InteractRequest{MarkerId: "int_qh_mq102_1"}}})
	barrier(t, c, 3)
	cmds := f.router.commands()
	if len(cmds) != 1 || cmds[0].Envelope.GetInteractRequest().GetMarkerId() != "int_qh_mq102_1" ||
		cmds[0].Envelope.GetRequestId() != "int-1" {
		t.Fatalf("delivered %v", cmds)
	}
	c.sendEnvelope(&pb.Envelope{Seq: 4, Payload: &pb.Envelope_InteractReceipt{InteractReceipt: &pb.InteractReceipt{}}})
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("receipt upstream: notice %v", n)
	}
}

// A downstream-only payload sent upstream is a protocol violation.
func TestDownstreamPayloadUpstreamRefused(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	c.sendEnvelope(&pb.Envelope{Seq: 2, Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: &pb.WorldSnapshot{}}})
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetCode() != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Errorf("notice %v", n)
	}
	c.expectClosed()
	if n := len(f.router.commands()); n != 0 {
		t.Errorf("%d delivered", n)
	}
}

// port.Downlink.Disconnect sends the notice and closes the connection.
func TestDownlinkDisconnect(t *testing.T) {
	f := newFixture(t)
	c, id := f.handshaken(t, "good")
	f.g.Disconnect(port.ConnID(id), pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION, "movement window")
	if n := c.readEnvelope().GetDisconnectNotice(); n.GetDetail() != "movement window" {
		t.Errorf("notice %v", n)
	}
	c.expectClosed()
	f.g.Disconnect("nope", pb.ErrorCode_ERROR_CODE_INTERNAL, "") // ignored
}
