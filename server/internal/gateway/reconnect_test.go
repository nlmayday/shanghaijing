package gateway

import (
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func resumeHandshakeEnv(ticket, previous string) *pb.Envelope {
	env := handshakeEnv(ticket, 2)
	env.GetHandshakeRequest().ResumeConnectionId = previous
	return env
}

// resumed connects with a ticket naming the previous connection and
// returns the client and the handshake response.
func (f *fixture) resumed(t *testing.T, ticket, previous string) (*wsClient, *pb.HandshakeResponse) {
	t.Helper()
	c, _ := dial(t, f.addr, testOrigin)
	c.sendEnvelope(resumeHandshakeEnv(ticket, previous))
	resp := readUntil(t, c, func(e *pb.Envelope) bool { return e.GetHandshakeResponse() != nil || e.GetError() != nil })
	if resp.GetHandshakeResponse() == nil {
		t.Fatalf("handshake refused: %v", resp)
	}
	return c, resp.GetHandshakeResponse()
}

// openConns counts the gateway's open connections of an account.
func (f *fixture) openConns(account int64) int {
	n := 0
	f.g.conns.Range(func(_, v any) bool {
		if v.(*conn).identity().AccountID == account {
			n++
		}
		return true
	})
	return n
}

// A new connection of the same session entering while the old one is not
// yet judged dead closes the old one first (DisconnectNotice
// CHARACTER_LEASE_HELD), waits for its leave and lease release, then
// enters: never two connections for one character.
func TestReconnectReplacesLiveConnection(t *testing.T) {
	f := newFixture(t)
	old, _ := f.handshaken(t, "good")
	old.sendEnvelope(enterEnv(2))
	old.readEnvelope()
	nc, _ := f.handshaken(t, "good2") // same account, character and session
	f.calls.reset()
	nc.sendEnvelope(enterEnv(2))
	n := readUntil(t, old, func(e *pb.Envelope) bool { return e.GetDisconnectNotice() != nil || e.GetSessionTakenOver() != nil })
	if n.GetDisconnectNotice().GetCode() != pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD {
		t.Errorf("old connection got %v", n)
	}
	old.expectClosed()
	if nc.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("new connection did not enter")
	}
	if got := strings.Join(f.calls.list(), ","); got != "leave,release,acquire,profile,join,login" {
		t.Errorf("calls %q: the old character must leave before the new one joins", got)
	}
	if lc := f.sessions.leaveCalls(); len(lc) != 1 || string(lc[0].Conn) == "" {
		t.Errorf("leaves %+v", lc)
	}
	if k := f.openConns(7); k != 1 {
		t.Errorf("%d open connections for the account", k)
	}
}

// A reconnect handshake naming the previous connection learns the last
// upstream seq that connection handled; a command it delivered is not
// executed again when resent with the same request_id, a new one is.
// Naming a connection of another account learns nothing.
func TestReconnectReportsLastSeqAndDropsDuplicates(t *testing.T) {
	f := newFixture(t)
	old, oldID := f.handshaken(t, "good")
	old.sendEnvelope(enterEnv(2))
	old.readEnvelope()
	old.sendEnvelope(skillEnv(5))
	barrier(t, old, 6)
	_ = old.nc.Close() // dropped before any reply
	waitFor(t, func() bool { return len(f.sessions.leaveCalls()) == 1 })

	_, other := f.resumed(t, "other", oldID)
	if other.GetResumeSeqKnown() || other.GetResumeLastSeq() != 0 {
		t.Errorf("other account learned %v", other)
	}
	nc, resp := f.resumed(t, "good2", oldID)
	if !resp.GetResumeSeqKnown() || resp.GetResumeLastSeq() != 6 {
		t.Fatalf("resume seq %d known %v, want 6", resp.GetResumeLastSeq(), resp.GetResumeSeqKnown())
	}
	nc.sendEnvelope(enterEnv(2))
	nc.readEnvelope()
	dup := skillEnv(3)
	dup.RequestId = "s-5"
	nc.sendEnvelope(dup)
	nc.sendEnvelope(skillEnv(4))
	barrier(t, nc, 7)
	var ids []string
	for _, cmd := range f.router.commands() {
		ids = append(ids, cmd.Envelope.GetRequestId())
	}
	if strings.Join(ids, ",") != "s-5,s-4" {
		t.Errorf("delivered %v, want s-5 once and then s-4", ids)
	}
	if f.g.Stats().ResumeDuplicates.Load() != 1 {
		t.Errorf("ResumeDuplicates %d", f.g.Stats().ResumeDuplicates.Load())
	}
}

// An asset command or pickup resent after a reconnect with the same
// request_id is delivered again: the asset kernel answers it with the
// stored result (05_technology/02 §1.1, §2 重复提交返回原结果), so dropping
// it here would leave the client without any answer.
func TestReconnectDeliversResentAssetCommands(t *testing.T) {
	f := newFixture(t)
	old, oldID := f.handshaken(t, "good")
	old.sendEnvelope(enterEnv(2))
	old.readEnvelope()
	old.sendEnvelope(assetEnv(5, "a-5"))
	old.sendEnvelope(pickupEnv(6, "p-6"))
	barrier(t, old, 7)
	_ = old.nc.Close()
	waitFor(t, func() bool { return len(f.sessions.leaveCalls()) == 1 })

	nc, _ := f.resumed(t, "good2", oldID)
	nc.sendEnvelope(enterEnv(2))
	nc.readEnvelope()
	before := len(f.router.commands())
	nc.sendEnvelope(assetEnv(3, "a-5"))
	nc.sendEnvelope(pickupEnv(4, "p-6"))
	barrier(t, nc, 5)
	var ids []string
	for _, cmd := range f.router.commands()[before:] {
		ids = append(ids, cmd.Envelope.GetRequestId())
	}
	if strings.Join(ids, ",") != "a-5,p-6" {
		t.Errorf("delivered %v after the reconnect, want a-5 and p-6 again", ids)
	}
	if f.g.Stats().ResumeDuplicates.Load() != 0 {
		t.Errorf("ResumeDuplicates %d, want 0 for asset commands", f.g.Stats().ResumeDuplicates.Load())
	}
}

// A resume (reconnect) is not a new login: the last login stays as the
// first entry set it (ISSUES: 最近登录时间只在新进入时更新).
func TestResumeDoesNotRecordLastLogin(t *testing.T) {
	f := newFixture(t)
	old, oldID := f.handshaken(t, "good")
	old.sendEnvelope(enterEnv(2))
	old.readEnvelope()
	waitFor(t, func() bool { return len(f.characters.loginCalls()) >= 1 })
	if n := len(f.characters.loginCalls()); n != 1 {
		t.Fatalf("%d login stamps after the first entry, want 1", n)
	}
	_ = old.nc.Close()
	nc, _ := f.resumed(t, "good2", oldID)
	nc.sendEnvelope(enterEnv(2))
	if nc.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("resume did not enter")
	}
	if n := len(f.characters.loginCalls()); n != 1 {
		t.Errorf("%d login stamps after a resume, want still 1", n)
	}
}

// The client's ResumeAck completes the reconnect: counted with its
// duration, logged, not delivered to the world.
func TestResumeAckCompletesReconnect(t *testing.T) {
	f := newFixture(t)
	old, oldID := f.handshaken(t, "good")
	_ = old.nc.Close()
	nc, _ := f.resumed(t, "good2", oldID)
	nc.sendEnvelope(enterEnv(2))
	nc.readEnvelope()
	f.clk.Advance(1500 * time.Millisecond)
	nc.sendEnvelope(&pb.Envelope{ProtocolVersion: 2, Seq: 3, Payload: &pb.Envelope_ResumeAck{ResumeAck: &pb.ResumeAck{SnapshotTick: 9}}})
	barrier(t, nc, 4)
	st := f.g.Stats()
	if st.Reconnects.Load() != 1 || st.ReconnectsCompleted.Load() != 1 || st.ReconnectMsTotal.Load() != 1500 {
		t.Errorf("reconnects %d completed %d ms %d", st.Reconnects.Load(), st.ReconnectsCompleted.Load(), st.ReconnectMsTotal.Load())
	}
	if n := len(f.router.commands()); n != 0 {
		t.Errorf("%d commands reached the world", n)
	}
	if !strings.Contains(f.logs.String(), "reconnect completed") {
		t.Error("no reconnect log")
	}
}

// A reconnect refused at the handshake (session revoked or expired) is
// counted by its code and asks for a new login.
func TestReconnectRefusedCounted(t *testing.T) {
	f := newFixture(t)
	c, _ := dial(t, f.addr, testOrigin)
	c.sendEnvelope(resumeHandshakeEnv("revoked", "c1"))
	if e := c.readEnvelope(); e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED {
		t.Errorf("reply %v", e)
	}
	if got := f.g.Stats().ReconnectFailures()[pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED.String()]; got != 1 {
		t.Errorf("failures %v", f.g.Stats().ReconnectFailures())
	}
}
