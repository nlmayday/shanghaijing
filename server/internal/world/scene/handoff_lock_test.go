package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-273④ fixtures: a teleport to w02 committed puts the player into a
// cross-map handoff (the scene side of it).

// handingOff commits route_far and returns the handoff request.
func (r *teleRig) handingOff() scene.ExitRequest {
	r.t.Helper()
	r.teleport("t1", "route_far")
	r.answer(pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if len(r.exits) != 1 || !r.pl.Handoff {
		r.t.Fatalf("no handoff: %+v", r.exits)
	}
	r.fr.take()
	return r.exits[0]
}

func (r *teleRig) tk() zone.Tick { return zone.Tick{Seq: r.n, At: r.at()} }

// errorsOf are the error codes among frames.
func errorsOf(list []*pb.Envelope) []pb.ErrorCode {
	var out []pb.ErrorCode
	for _, env := range list {
		if e := env.GetError(); e != nil {
			out = append(out, e.GetCode())
		}
	}
	return out
}

func onlyCode(t *testing.T, what string, got []pb.ErrorCode, want pb.ErrorCode) {
	t.Helper()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("%s: errors %v, want one %v", what, got, want)
	}
}

// ISS-273④：交接请求带交接编号、发起时的位置和已提交位置的请求号（传送：资产命令的 request_id）。
func TestHandoffRequestCarriesIDPositionAndRequestID(t *testing.T) {
	r := newTeleRig(t)
	from := r.pl.Move.Pos()
	x := r.handingOff()
	if x.ID == 0 || x.ID != r.pl.HandoffID || x.From != from || x.RequestID != "t1" || x.Undo {
		t.Fatalf("handoff %+v (entity handoff id %d), want id, from %v, request t1", x, r.pl.HandoffID, from)
	}
}

// ISS-273④：交接进行中锁住移动与主动施法（含开自动攻击），回 WORLD_BUSY；交接开始时停下正在进行的移动。
func TestHandoffLocksMovementAndCasting(t *testing.T) {
	r := newTeleRig(t)
	r.teleport("t1", "route_far")
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}})
	if !r.pl.Move.Moving() {
		t.Fatal("the walk did not start")
	}
	r.answer(pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if !r.pl.Handoff || r.pl.Move.Moving() {
		t.Fatalf("handoff %v, still moving %v", r.pl.Handoff, r.pl.Move.Moving())
	}
	r.fr.take()
	at := r.pl.Move.Pos()
	r.tick(&pb.Envelope{RequestId: "m2", Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(2, 90_000)}})
	onlyCode(t, "move", errorsOf(r.fr.take()), pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	if r.pl.Move.Moving() || r.pl.Move.Pos() != at {
		t.Fatalf("moved while handing off: %v → %v", at, r.pl.Move.Pos())
	}
	r.tick(&pb.Envelope{RequestId: "s1", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{CastSeq: 1,
		SkillId: "qmj_a1", Facing: &pb.Direction{AngleMdeg: 0}}}})
	onlyCode(t, "cast", errorsOf(r.fr.take()), pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	r.tick(&pb.Envelope{RequestId: "a1", Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{On: true, TargetEntityId: 99}}})
	onlyCode(t, "auto attack", errorsOf(r.fr.take()), pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	if r.pl.Auto.On {
		t.Fatal("auto attack turned on while handing off")
	}
}

// ISS-273④：等待期间受到伤害则取消交接：玩家收到 WORLD_IN_COMBAT；交接标记留到世界结束它（EndHandoff
// 带同一编号），在此之前仍锁住移动；旧编号的 EndHandoff 不清当前交接。
func TestDamageCancelsTheHandoff(t *testing.T) {
	r := newTeleRig(t)
	x := r.handingOff()
	foe := r.addFoe()
	r.sc.DamageForTest(r.tk(), foe, r.pl, 10)
	if !r.pl.HandoffCancelled || !r.pl.Handoff {
		t.Fatalf("cancelled %v, handoff %v; want cancelled and still marked", r.pl.HandoffCancelled, r.pl.Handoff)
	}
	onlyCode(t, "cancel", errorsOf(r.fr.take()), pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT)
	r.sc.EndHandoff(r.tk(), 9, x.ID+1, 0)
	if !r.pl.Handoff {
		t.Fatal("an EndHandoff with another handoff's ID ended this one")
	}
	r.sc.EndHandoff(r.tk(), 9, x.ID, 0)
	if r.pl.Handoff || r.pl.HandoffCancelled || r.pl.HandoffID != 0 {
		t.Fatalf("after EndHandoff: handoff %v cancelled %v id %d", r.pl.Handoff, r.pl.HandoffCancelled, r.pl.HandoffID)
	}
	if got := errorsOf(r.fr.take()); len(got) != 0 {
		t.Fatalf("EndHandoff with no code told %v", got)
	}
}

// ISS-273④：等待期间进入战斗（被怪物仇恨）也取消交接。
func TestEnteringCombatCancelsTheHandoff(t *testing.T) {
	r := newTeleRig(t)
	r.handingOff()
	foe := r.addFoe()
	r.sc.Engaged(foe, r.pl)
	if !r.pl.HandoffCancelled {
		t.Fatal("entering combat did not cancel the handoff")
	}
	onlyCode(t, "cancel", errorsOf(r.fr.take()), pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT)
}

// ISS-273④：回城读条完成后等位置事务的那段等待（交接编号为 0）不因受伤取消。
func TestRecallWaitIsNotCancelledByDamage(t *testing.T) {
	r := newTeleRig(t)
	r.pl.Handoff = true // a recall waiting for its position transaction
	foe := r.addFoe()
	r.sc.DamageForTest(r.tk(), foe, r.pl, 10)
	if r.pl.HandoffCancelled || !r.pl.Handoff {
		t.Fatalf("recall wait: cancelled %v handoff %v", r.pl.HandoffCancelled, r.pl.Handoff)
	}
}

// ISS-273④：离图前在地图循环里重做出口预检：HandoffCheck 对仍在交接中的角色按出口的阻挡状态给出错误码；
// 角色已死、交接已取消或编号不符时报告不在交接中。
func TestHandoffCheckRedoesThePrecheck(t *testing.T) {
	r := newTeleRig(t)
	x := r.handingOff()
	blocked := false
	x.Exit.Blocks = []scene.ExitBlock{{State: "TEST_STATE", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED,
		Holds: func(*scene.Scene, *entity.Entity) bool { return blocked }}}
	if live, code := r.sc.HandoffCheck(x); !live || code != 0 {
		t.Fatalf("clear: live %v code %v", live, code)
	}
	blocked = true
	if live, code := r.sc.HandoffCheck(x); !live || code != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("blocked: live %v code %v", live, code)
	}
	stale := x
	stale.ID++
	if live, _ := r.sc.HandoffCheck(stale); live {
		t.Fatal("another handoff's ID reported live")
	}
	r.sc.Engaged(r.addFoe(), r.pl)
	if live, _ := r.sc.HandoffCheck(x); live {
		t.Fatal("a cancelled handoff reported live")
	}
}

// ISS-274⑤：传送事务提交后、回调前角色已死：不移动，交出一笔只回滚位置的请求（Undo，请求号是传送的
// request_id），本图与跨图路线都是。
func TestTeleportCommittedWhileDeadAsksForTheRollback(t *testing.T) {
	for _, route := range []string{"route_here", "route_far"} {
		r := newTeleRig(t)
		from := r.pl.Move.Pos()
		r.teleport("t1", route)
		r.pl.Alive, r.pl.Life = false, entity.LifeRespawnable
		r.answer(pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
		if len(r.exits) != 1 {
			t.Fatalf("%s: requests %+v", route, r.exits)
		}
		x := r.exits[0]
		if !x.Undo || !x.Committed || x.RequestID != "t1" || x.From != from || x.ID == 0 ||
			x.Reason != pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT {
			t.Fatalf("%s: request %+v", route, x)
		}
		if r.pl.Move.Pos() != from {
			t.Fatalf("%s: the dead player moved", route)
		}
	}
}

// addFoe adds a monster next to the player.
func (r *teleRig) addFoe() *entity.Entity {
	r.t.Helper()
	p := r.pl.Move.Pos()
	e, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Alive: true,
		Move: move.NewMover(geom.Pt{X: p.X + 1000, Y: p.Y}, 0, r.at())})
	if err != nil {
		r.t.Fatal(err)
	}
	return e
}

// ISS-273①：出口阻挡状态注册表：默认登记“战斗中”；未登记的状态名解析失败；重复登记、空名、缺判定函数
// 或缺错误码都拒绝；登记后可解析。
func TestExitBlockRegistry(t *testing.T) {
	reg := scene.DefaultExitBlocks()
	got, err := reg.Resolve([]string{scene.BlockedInCombat})
	if err != nil || len(got) != 1 || got[0].State != scene.BlockedInCombat || got[0].Code != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		t.Fatalf("IN_COMBAT: %+v %v", got, err)
	}
	if _, err := reg.Resolve([]string{"GRAY_NAME"}); err == nil {
		t.Fatal("an unregistered state resolved")
	}
	holds := func(*scene.Scene, *entity.Entity) bool { return false }
	for _, bad := range []scene.ExitBlock{
		{State: scene.BlockedInCombat, Code: pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT, Holds: holds},
		{State: "", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, Holds: holds},
		{State: "GRAY_NAME", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED},
		{State: "GRAY_NAME", Holds: holds},
	} {
		if err := reg.Register(bad); err == nil {
			t.Errorf("registered %+v", bad)
		}
	}
	if err := reg.Register(scene.ExitBlock{State: "GRAY_NAME", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, Holds: holds}); err != nil {
		t.Fatal(err)
	}
	if got, err := reg.Resolve([]string{"GRAY_NAME", scene.BlockedInCombat}); err != nil || len(got) != 2 {
		t.Fatalf("after registering: %+v %v", got, err)
	}
	if _, err := scene.DefaultExitBlocks().Resolve([]string{"GRAY_NAME"}); err == nil {
		t.Fatal("registering on one registry changed another")
	}
}

// ISS-273①：“战斗中”经注册表拦截：在战斗中时判定成立。
func TestInCombatBlockHolds(t *testing.T) {
	r := newTeleRig(t)
	b, err := scene.DefaultExitBlocks().Resolve([]string{scene.BlockedInCombat})
	if err != nil {
		t.Fatal(err)
	}
	if b[0].Holds(r.sc, r.pl) {
		t.Fatal("holds out of combat")
	}
	r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()}
	if !b[0].Holds(r.sc, r.pl) {
		t.Fatal("does not hold in combat")
	}
}
