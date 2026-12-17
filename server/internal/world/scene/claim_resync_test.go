package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 等待认领期间的重发（claim resync）：放置或换图后客户端一直不从落点上报（旧客户端、TELEPORT 纠正丢了、客户端 bug），
// 服务端原先会永远静默丢弃它的移动意图、也不纠正，两边从此不同步。丢弃够 Drops 条或距窗口开始满 After 毫秒（先到为准），
// 服务端用 TELEPORT 纠正把权威位置再发一次，每个窗口只发一次；等待不解除，客户端从落点上报才解除。

// Fixture thresholds (test values, not configuration).
var fixtureResync = scene.ClaimResync{Drops: 5, After: 1000}

func newResyncRig(t *testing.T) *castRig {
	t.Helper()
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Guard: guardRules(t), ClaimResync: fixtureResync})
	setStat(r.pl, attr.StatMoveSpeed, 5000)
	return r
}

func (r *castRig) claim() claimTicks {
	return claimTicks{tick: r.tick, pos: func() geom.Pt { return r.pl.Move.Pos() }, seq: &r.seq}
}

// teleports are the TELEPORT corrections sent to c9 since the last take.
func (r *castRig) teleports() []*pb.PositionCorrection {
	var out []*pb.PositionCorrection
	for _, u := range updates(r.fr.takeFor("c9")) {
		if c := u.GetCorrection(); c.GetReason() == pb.CorrectionReason_CORRECTION_REASON_TELEPORT {
			out = append(out, c)
		}
	}
	return out
}

func wantResent(t *testing.T, got []*pb.PositionCorrection, at geom.Pt, what string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("%s: %d TELEPORT corrections, want exactly one", what, len(got))
	}
	if p := got[0].GetPosition(); int64(p.GetXMm()) != at.X || int64(p.GetYMm()) != at.Y {
		t.Fatalf("%s: resent position %v, want the server position %v", what, p, at)
	}
}

// gmPlace teleports the rig's player to placed and swallows the placement's
// own TELEPORT correction.
func gmPlace(t *testing.T, r *castRig, placed geom.Pt) {
	t.Helper()
	if code := r.sc.Teleport(zone.Tick{Seq: r.n + 1, At: r.at() + 50}, r.pl, placed); code != 0 {
		t.Fatal(code)
	}
	r.tick()
	if got := r.teleports(); len(got) != 1 {
		t.Fatalf("placement sent %d TELEPORT corrections, want one", len(got))
	}
}

// Stale intents beyond the drop threshold get exactly one correction with
// the server position; more drops in the same window get none; a claim
// from the placed point afterwards releases the wait and moves.
func TestClaimResyncAfterDroppedIntents(t *testing.T) {
	r := newResyncRig(t)
	c := r.claim()
	old := r.pl.Move.Pos()
	c.tick(c.stop(old))
	placed := geom.Pt{X: start - 40_000, Y: start + 10_000}
	gmPlace(t, r, placed)
	stale := geom.Pt{X: old.X - 20_000, Y: old.Y}
	for i := range int(fixtureResync.Drops) - 1 {
		c.tick(c.path(old, stale))
		if got := r.teleports(); len(got) != 0 {
			t.Fatalf("drop %d: resent before the threshold: %v", i+1, got)
		}
	}
	c.tick(c.path(old, stale))
	wantResent(t, r.teleports(), placed, "at the drop threshold")
	if !r.pl.AwaitClaim {
		t.Fatal("the resend released the claim")
	}
	for i := range int(fixtureResync.Drops) - 1 {
		c.tick(c.path(old, stale))
		if got := r.teleports(); len(got) != 0 {
			t.Fatalf("drop %d after the resend: another correction %v in the same window", i+1, got)
		}
	}
	if r.pl.Move.Pos() != placed || !r.pl.AwaitClaim {
		t.Fatalf("stale intents moved the player to %v (claim %v)", r.pl.Move.Pos(), r.pl.AwaitClaim)
	}
	to := geom.Pt{X: placed.X, Y: placed.Y + 3_000}
	c.tick(c.path(placed, to))
	c.idle(40)
	if r.pl.AwaitClaim || r.pl.Move.Pos() != to {
		t.Fatalf("claim from the placed point: at %v claim %v, want %v released", r.pl.Move.Pos(), r.pl.AwaitClaim, to)
	}
}

// The time bound fires before the drop count: one drop, a second of
// nothing, one more drop resends once; the next window starts then.
func TestClaimResyncAfterTime(t *testing.T) {
	r := newResyncRig(t)
	c := r.claim()
	old := r.pl.Move.Pos()
	c.tick(c.stop(old))
	placed := geom.Pt{X: start - 40_000, Y: start + 10_000}
	gmPlace(t, r, placed)
	c.tick(c.stop(old))
	c.idle(int(fixtureResync.After / 50))
	if got := r.teleports(); len(got) != 0 {
		t.Fatalf("resent without a drop: %v", got)
	}
	c.tick(c.stop(old))
	wantResent(t, r.teleports(), placed, "after the time bound")
	c.tick(c.stop(old))
	if got := r.teleports(); len(got) != 0 {
		t.Fatalf("second drop right after the resend got %v", got)
	}
	if !r.pl.AwaitClaim || r.pl.Move.Pos() != placed {
		t.Fatalf("at %v claim %v", r.pl.Move.Pos(), r.pl.AwaitClaim)
	}
}

// A MAP_CHANGE arrival whose client never claims gets a TELEPORT
// correction with the arrival point after the drop threshold.
func TestClaimResyncAfterMapChange(t *testing.T) {
	r := newResyncRig(t)
	st, ok := r.sc.Leave(zone.Tick{Seq: r.n, At: r.at()}, 9, "c9", true)
	if !ok {
		t.Fatal("leave refused")
	}
	arrival := geom.Pt{X: start + 30_000, Y: start}
	st.PosXMM, st.PosYMM = int32(arrival.X), int32(arrival.Y)
	j, err := r.sc.Join(zone.Tick{Seq: r.n + 1, At: r.at() + 50}, scene.Arrival{Character: 9, Conn: "c9", Saved: &st,
		Reason: pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE})
	if err != nil {
		t.Fatal(err)
	}
	r.pl = j.Entity
	setStat(r.pl, attr.StatMoveSpeed, 5000)
	r.tick()
	r.fr.take()
	c := r.claim()
	oldMap := geom.Pt{X: start - 50_000, Y: start}
	for range fixtureResync.Drops {
		c.tick(c.path(oldMap, geom.Pt{X: oldMap.X - 10_000, Y: oldMap.Y}))
	}
	wantResent(t, r.teleports(), arrival, "map change")
	if !r.pl.AwaitClaim || r.pl.Move.Pos() != arrival {
		t.Fatalf("at %v claim %v", r.pl.Move.Pos(), r.pl.AwaitClaim)
	}
	to := geom.Pt{X: arrival.X, Y: arrival.Y + 3_000}
	c.tick(c.path(arrival, to))
	c.idle(40)
	if r.pl.AwaitClaim || r.pl.Move.Pos() != to {
		t.Fatalf("claim from the arrival: at %v claim %v", r.pl.Move.Pos(), r.pl.AwaitClaim)
	}
}

// Without a pending claim, drift reports get the same corrections with
// the resend configured as without it, and none of them is a TELEPORT.
func TestClaimResyncLeavesDriftAlone(t *testing.T) {
	run := func(cfg scene.ClaimResync) []pb.CorrectionReason {
		r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Guard: guardRules(t), ClaimResync: cfg})
		setStat(r.pl, attr.StatMoveSpeed, 5000)
		c := r.claim()
		at := r.pl.Move.Pos()
		c.tick(c.stop(at))
		r.fr.take()
		var out []pb.CorrectionReason
		for i := range 3 * int(fixtureResync.Drops) {
			c.tick(c.stop(geom.Pt{X: at.X, Y: at.Y + int64(2_000+100*(i%2))}))
			for _, u := range updates(r.fr.takeFor("c9")) {
				if u.GetCorrection() != nil {
					out = append(out, u.GetCorrection().GetReason())
				}
			}
		}
		if r.pl.AwaitClaim {
			t.Fatal("drift set AwaitClaim")
		}
		return out
	}
	with, without := run(fixtureResync), run(scene.ClaimResync{})
	if len(with) == 0 || with[0] != pb.CorrectionReason_CORRECTION_REASON_DRIFT {
		t.Fatalf("no DRIFT correction for the first drift report: %v", with)
	}
	if len(with) != len(without) {
		t.Fatalf("corrections with the resend %v, without %v", with, without)
	}
	for i := range with {
		if with[i] != without[i] || with[i] == pb.CorrectionReason_CORRECTION_REASON_TELEPORT {
			t.Fatalf("corrections with the resend %v, without %v", with, without)
		}
	}
}

// A dropped intent below the thresholds allocates nothing.
func TestClaimDropDoesNotAllocate(t *testing.T) {
	r := newResyncRig(t)
	placed := geom.Pt{X: start - 40_000, Y: start + 10_000}
	gmPlace(t, r, placed)
	env := &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: 99,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}},
		ReportedPosition: &pb.Vec2{XMm: start, YMm: start}}}}
	cmd := &port.Command{Character: 9, Conn: "c9", Envelope: env}
	tk := zone.Tick{Seq: r.n + 1, At: r.at() + 50}
	r.sc.Command(tk, cmd)
	allocs := testing.AllocsPerRun(2, func() { r.sc.Command(tk, cmd) })
	if allocs != 0 {
		t.Fatalf("a dropped intent allocated %v times", allocs)
	}
}
