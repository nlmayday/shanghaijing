package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Reconnect end to end on the dev stores: device A drops; its session is
// still valid, so the session token buys a new ticket; the reconnect
// handshake names the dropped connection and learns its last seq; the
// character, which left its map with a final save when the drop was
// detected, joins again from that save, and the snapshot's position,
// life, mana and cooldown expiry equal the state saved at the drop; the
// client's ResumeAck completes the reconnect. Once the session is revoked
// a reconnect is refused and asks for a new login.
func TestReconnectOnDevStores(t *testing.T) {
	ds := newDevStack(t)
	ctx := context.Background()
	acct := ds.seed(t)
	readyAt := time.Date(2026, 11, 30, 9, 1, 0, 0, time.UTC).UnixMilli()
	if _, err := ds.states.Save(ctx, port.CharacterState{Character: 701, Map: "w01", PosXMM: 5000, PosYMM: 1234, HP: 640, MP: 150,
		Cooldowns: []port.Cooldown{{Key: "qmj_a1", ExpiresUnixMs: readyAt}}, SnapshotUnixMs: readyAt - 30000}); err != nil {
		t.Fatal(err)
	}
	a := ds.login(t, "dev-a")
	p, err := ds.svc.Authenticate(ctx, a.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := ds.svc.SelectCharacter(ctx, p, 701)
	if err != nil {
		t.Fatal(err)
	}
	old, oldID := ds.handshaken(t, tk.Ticket)
	old.sendEnvelope(enterEnv(2))
	if old.readEnvelope().GetWorldSnapshot() == nil {
		t.Fatal("first enter")
	}
	_ = old.nc.Close() // the network drops
	waitFor(t, func() bool { _, held, _ := ds.rs.CharacterLease(ctx, 701); return !held })
	saved, _, err := ds.states.Load(ctx, 701)
	if err != nil || saved.PosXMM != 5001 {
		t.Fatalf("save at the drop %+v %v", saved, err)
	}

	tk, err = ds.svc.SelectCharacter(ctx, p, 701) // the session survived the drop
	if err != nil {
		t.Fatalf("new ticket: %v", err)
	}
	nc, resp := ds.resumed(t, tk.Ticket, oldID)
	if !resp.GetResumeSeqKnown() || resp.GetResumeLastSeq() != 2 {
		t.Errorf("resume seq %d known %v", resp.GetResumeLastSeq(), resp.GetResumeSeqKnown())
	}
	nc.sendEnvelope(enterEnv(2))
	self := nc.readEnvelope().GetWorldSnapshot().GetSelf()
	cds := self.GetCooldowns()
	if self.GetPosition().GetXMm() != saved.PosXMM || self.GetPosition().GetYMm() != saved.PosYMM || self.GetHp() != saved.HP ||
		self.GetMp() != saved.MP || len(cds) != 1 || cds[0].GetSkillId() != "qmj_a1" || cds[0].GetReadyAtUnixMs() != readyAt {
		t.Errorf("resumed self %v, want the saved state %+v", self, saved)
	}
	nc.sendEnvelope(&pb.Envelope{ProtocolVersion: 2, Seq: 3, Payload: &pb.Envelope_ResumeAck{ResumeAck: &pb.ResumeAck{}}})
	barrier(t, nc, 4)
	if st := ds.g.Stats(); st.Reconnects.Load() != 1 || st.ReconnectsCompleted.Load() != 1 {
		t.Errorf("reconnects %d completed %d", st.Reconnects.Load(), st.ReconnectsCompleted.Load())
	}

	pending, err := ds.svc.SelectCharacter(ctx, p, 701)
	if err != nil {
		t.Fatal(err)
	}
	if err := ds.svc.Revoke(ctx, acct); err != nil {
		t.Fatal(err)
	}
	if _, err := ds.svc.Authenticate(ctx, a.Session.Token); !sessionLost(err) {
		t.Errorf("token after revocation: %v", err)
	}
	c, _ := dial(t, ds.addr, testOrigin)
	c.sendEnvelope(resumeHandshakeEnv(pending.Ticket, oldID))
	if e := c.readEnvelope(); !sessionLost(&account.Error{Code: e.GetError().GetCode()}) {
		t.Errorf("reconnect with a revoked session: %v", e)
	}
	if n := len(ds.g.Stats().ReconnectFailures()); n != 1 {
		t.Errorf("reconnect failures %v", ds.g.Stats().ReconnectFailures())
	}
}

// sessionLost reports the codes that send the client back to login.
func sessionLost(err error) bool {
	c := account.CodeOf(err)
	return c == pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID || c == pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED
}
