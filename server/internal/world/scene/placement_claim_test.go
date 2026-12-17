package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 同图放置（回城、复活、GM 移动、本图传送）与换图一样封住旧意图（开发机 2026-12-17 换图事故的同图版本）：
// 放置之后一个往返内，客户端还在用放置前的预测位置重发点地路径；服务端若照办，会把刚放到落点的角色
// 沿旧路点走回去。在客户端从落点附近上报之前，移动意图与停止一律丢弃；从落点上报的新意图照常走。

// claimTicks sends one tick per call with the given envelopes; pos is the
// player's authoritative position.
type claimTicks struct {
	tick func(envs ...*pb.Envelope)
	pos  func() geom.Pt
	seq  *uint32
}

func (c claimTicks) path(at, end geom.Pt) *pb.Envelope {
	*c.seq++
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: *c.seq,
		Mode:             &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: []*pb.Vec2{{XMm: int32(end.X), YMm: int32(end.Y)}}}},
		ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

func (c claimTicks) stop(at geom.Pt) *pb.Envelope {
	*c.seq++
	return &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: *c.seq,
		ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

func (c claimTicks) idle(n int) {
	for range n {
		c.tick()
	}
}

// checkPlacementSealed: after the player was placed at placed, a second of
// click-to-move resends reported from old toward oldEnd leaves it there;
// a fresh click reported from placed walks it 3 m.
func checkPlacementSealed(t *testing.T, c claimTicks, old, oldEnd, placed geom.Pt) {
	t.Helper()
	if c.pos() != placed {
		t.Fatalf("placed at %v, want %v", c.pos(), placed)
	}
	for range 5 {
		c.tick(c.path(old, oldEnd))
		c.idle(3)
	}
	c.tick(c.stop(old))
	c.idle(20)
	if got := c.pos(); got != placed {
		t.Fatalf("old intents (reported from %v toward %v) moved the placed player to %v, want %v", old, oldEnd, got, placed)
	}
	to := geom.Pt{X: placed.X, Y: placed.Y + 3_000}
	c.tick(c.path(placed, to))
	c.idle(40)
	if got := c.pos(); got != to {
		t.Fatalf("a fresh click from the placed point ended at %v, want %v", got, to)
	}
}

func withGuard(t *testing.T) func(*scene.Config) {
	return func(c *scene.Config) { c.Guard = guardRules(t) }
}

// 回城（读条完成，本图营地落点）。
func TestRecallSealsOldIntents(t *testing.T) {
	r := newRecallRig(t, withGuard(t))
	c := claimTicks{tick: r.tick, pos: func() geom.Pt { return r.pl.Move.Pos() }, seq: &r.seq}
	old := r.pl.Move.Pos()
	c.tick(c.stop(old)) // the guard starts tracking the client
	r.tick(recallStart("rc1"))
	for i := 0; i < 400 && r.pl.Move.Pos() == old; i++ {
		r.tick()
	}
	checkPlacementSealed(t, c, old, geom.Pt{X: old.X - 20_000, Y: old.Y}, nearSpot.Center)
}

// 复活（最近复活点）。
func TestRespawnSealsOldIntents(t *testing.T) {
	r := newDeathRigOn(t, respawnFlat{spots: []mapdata.Spot{farSpot, nearSpot}}, withGuard(t))
	setStat(r.pl, attr.StatMoveSpeed, 5000)
	c := claimTicks{tick: r.tick, pos: func() geom.Pt { return r.pl.Move.Pos() }, seq: &r.seq}
	old := r.pl.Move.Pos()
	c.tick(c.stop(old))
	r.killPlayer(t)
	r.tick(&pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{
		Choice: pb.RespawnChoice_RESPAWN_CHOICE_NEAREST_POINT}}})
	if !r.pl.Alive {
		t.Fatal("not respawned")
	}
	checkPlacementSealed(t, c, old, geom.Pt{X: old.X - 20_000, Y: old.Y}, nearSpot.Center)
}

// GM 在本图移动角色（TELEPORT 纠正）。
func TestGMTeleportSealsOldIntents(t *testing.T) {
	r := newRig(t, flat{})
	c := claimTicks{tick: func(envs ...*pb.Envelope) { r.tick(envs...) }, pos: func() geom.Pt { return r.pl.Move.Pos() }, seq: &r.seq}
	old := geom.Pt{X: start, Y: start}
	oldEnd := geom.Pt{X: start + 30_000, Y: start}
	c.tick(c.path(old, oldEnd)) // walking a click when the GM moves it
	c.idle(4)
	old = r.pl.Move.Pos()
	placed := geom.Pt{X: start - 40_000, Y: start + 10_000}
	if code := r.sc.Teleport(zone.Tick{Seq: r.n, At: r.at}, r.pl, placed); code != 0 {
		t.Fatal(code)
	}
	checkPlacementSealed(t, c, old, oldEnd, placed)
}

// 本图传送（程鹤路线目的地在本图，事务提交后放置）。
func TestTeleportHereSealsOldIntents(t *testing.T) {
	r := newTeleRigWith(t, withGuard(t))
	setStat(r.pl, attr.StatMoveSpeed, 5000)
	var seq uint32
	c := claimTicks{tick: r.tick, pos: func() geom.Pt { return r.pl.Move.Pos() }, seq: &seq}
	old := r.pl.Move.Pos()
	c.tick(c.stop(old))
	r.teleport("t1", "route_here")
	r.answer(pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	checkPlacementSealed(t, c, old, geom.Pt{X: old.X - 10_000, Y: old.Y}, padHere)
}

// 普通纠正（JUMP、DRIFT 等）不封意图：被拉回后从服务端位置发的意图照常执行，
// 期间也没有等待认领的标记。
func TestCorrectionsDoNotSeal(t *testing.T) {
	r := newRig(t, flat{})
	at := geom.Pt{X: start, Y: start}
	r.tick(r.stop(at))
	reps := r.tick(r.stop(geom.Pt{X: start + 60_000, Y: start})) // a jump
	if len(reps) != 1 || reps[0].Check.Reason == 0 {
		t.Fatalf("no correction for a jump: %+v", reps)
	}
	if r.pl.AwaitClaim {
		t.Fatal("a correction set AwaitClaim")
	}
	to := geom.Pt{X: start, Y: start + 3_000}
	r.tick(r.pathTo(to, r.pl.Move.Pos()))
	for range 40 {
		r.tick()
	}
	if r.pl.Move.Pos() != to {
		t.Fatalf("after a correction the next click ended at %v, want %v", r.pl.Move.Pos(), to)
	}
}
