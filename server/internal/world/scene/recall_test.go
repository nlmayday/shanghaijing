package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Test recall rules (fixture values, not configuration): the recall key
// channels 10 s, an interruption costs 30 s; the 归营符 channels 8 s.
func fixtureRecall() *travel.Rules {
	all := map[travel.Interrupt]bool{travel.OnMove: true, travel.OnCast: true, travel.OnHit: true, travel.OnEscape: true,
		travel.OnRecallAgain: true}
	r := travel.NewRules(
		travel.Rule{ID: "recall_hotkey", Kind: travel.Hotkey, Channel: 10_000, InterruptCooldown: 30_000, On: all,
			Blocked: []string{travel.BlockedInCombat}},
		travel.Rule{ID: "recall_talisman", Kind: travel.Talisman, Item: "item_return_talisman", Channel: 8_000,
			InterruptCooldown: 30_000, On: map[travel.Interrupt]bool{travel.OnMove: true, travel.OnCast: true, travel.OnHit: true,
				travel.OnEscape: true}, Blocked: []string{travel.BlockedInCombat}})
	return &r
}

// newRecallRig is a cast rig on a map whose camp respawn point is nearSpot
// (and a far one), with combat windows and the fixture recall rules.
func newRecallRig(t *testing.T, mut func(*scene.Config)) *castRig {
	t.Helper()
	cfg := scene.Config{MapID: "w01", Session: &session.Rules{PVE: 5000, PVP: 10_000}, Recall: fixtureRecall()}
	if mut != nil {
		mut(&cfg)
	}
	r := newCastRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot, farSpot}}, cast.Config{}, cfg)
	setStat(r.pl, attr.StatMoveSpeed, 5000)
	return r
}

func recallStart(id string) *pb.Envelope {
	return &pb.Envelope{RequestId: id, Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}}
}

func recallCancel(id string) *pb.Envelope {
	return &pb.Envelope{RequestId: id, Payload: &pb.Envelope_RecallCancel{RecallCancel: &pb.RecallCancel{}}}
}

// channelSeen is what the player's own frames said about channels.
type channelSeen struct {
	started     []*pb.ChannelStarted
	interrupted []*pb.ChannelInterrupted
	completed   []*pb.ChannelCompleted
	errs        map[string]pb.ErrorCode // by request ID
	teleported  bool
}

func seeChannels(list []*pb.Envelope) channelSeen {
	s := channelSeen{errs: map[string]pb.ErrorCode{}}
	for _, env := range list {
		if e := env.GetError(); e != nil {
			s.errs[env.GetRequestId()] = e.GetCode()
		}
		u := env.GetWorldTickUpdate()
		if u.GetCorrection().GetReason() == pb.CorrectionReason_CORRECTION_REASON_TELEPORT {
			s.teleported = true
		}
		for _, ev := range u.GetEvents() {
			if c := ev.GetChannelStarted(); c != nil {
				s.started = append(s.started, c)
			}
			if c := ev.GetChannelInterrupted(); c != nil {
				s.interrupted = append(s.interrupted, c)
			}
			if c := ev.GetChannelCompleted(); c != nil {
				s.completed = append(s.completed, c)
			}
		}
	}
	return s
}

// P2-A15：回城读条时长读配置；读完角色出现在本区域营地的落点（地图的营地复活点，nearSpot），
// 收到 ChannelCompleted 与 TELEPORT 纠正；没有成功冷却时可以立刻再回城。
func TestRecallChannelCompletesAtCamp(t *testing.T) {
	r := newRecallRig(t, nil)
	r.fr.take()
	r.tick(recallStart("rc1"))
	s := seeChannels(r.fr.takeFor("c9"))
	if len(s.started) != 1 {
		t.Fatalf("started %v errs %v", s.started, s.errs)
	}
	st := s.started[0]
	if st.Kind != pb.ChannelKind_CHANNEL_KIND_RECALL || st.EntityId != uint64(r.pl.ID) ||
		st.EndsAtUnixMs-st.StartedAtUnixMs != 10_000 || st.StartedAtUnixMs != int64(r.at()) || st.ChannelId == 0 {
		t.Fatalf("ChannelStarted %v", st)
	}
	if !r.pl.Channel.Active() {
		t.Fatal("no channel on the entity")
	}
	from := r.pl.Move.Pos()
	for r.at() < num.Millis(st.EndsAtUnixMs)-50 {
		r.tick()
	}
	if s := seeChannels(r.fr.takeFor("c9")); len(s.completed) != 0 || r.pl.Move.Pos() != from {
		t.Fatalf("completed early %v at %v", s.completed, r.pl.Move.Pos())
	}
	r.tick()
	s = seeChannels(r.fr.takeFor("c9"))
	if len(s.completed) != 1 || s.completed[0].ChannelId != st.ChannelId || s.completed[0].CooldownReadyAtUnixMs != 0 {
		t.Fatalf("completed %v", s.completed)
	}
	if r.pl.Move.Pos() != nearSpot.Center || !s.teleported || r.pl.Channel.Active() {
		t.Fatalf("at %v teleported %v channel %+v, want the camp %v", r.pl.Move.Pos(), s.teleported, r.pl.Channel, nearSpot.Center)
	}
	r.tick(recallStart("rc2"))
	if s := seeChannels(r.fr.takeFor("c9")); len(s.started) != 1 {
		t.Fatalf("second recall: %v", s.errs)
	}
}

// P2-A15：受到有效敌对伤害、移动、施法任一发生即中断并给出原因；Esc（RecallCancel）与再按回城键
// 算取消；中断后进入 30 秒冷却（到期写在 ChannelInterrupted 与冷却表里），冷却中再回城被拒。
func TestRecallInterruptions(t *testing.T) {
	cases := []struct {
		name string
		do   func(r *castRig)
		want pb.ChannelInterruptReason
	}{
		{"move", func(r *castRig) { r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}}) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_MOVE},
		{"cast", func(r *castRig) { r.tick(r.submit("qmj_s1", r.dummy.ID)) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST},
		{"hit", func(r *castRig) {
			r.n++
			tk := zone.Tick{Seq: r.n, At: r.at()}
			r.sc.DamageForTest(tk, r.dummy, r.pl, 10)
			for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
				r.sc.Phase(tk, p)
			}
		}, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DAMAGE},
		{"escape", func(r *castRig) { r.tick(recallCancel("esc")) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL},
		{"again", func(r *castRig) { r.tick(recallStart("again")) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRecallRig(t, nil)
			r.tick(recallStart("rc1"))
			r.tick()
			r.fr.take()
			from := r.pl.Move.Pos()
			c.do(r)
			at := r.at()
			s := seeChannels(r.fr.takeFor("c9"))
			if len(s.interrupted) != 1 || s.interrupted[0].Reason != c.want ||
				s.interrupted[0].CooldownReadyAtUnixMs != int64(at+30_000) || s.interrupted[0].Kind != pb.ChannelKind_CHANNEL_KIND_RECALL {
				t.Fatalf("interrupted %v (errs %v)", s.interrupted, s.errs)
			}
			if r.pl.Channel.Active() {
				t.Fatal("channel still on")
			}
			cd, ok := r.pl.Combat.CooldownOf(entity.RecallCooldownPrefix + string(travel.Hotkey))
			if !ok || cd.ReadyAt != at+30_000 {
				t.Fatalf("recall cooldown %+v %v", cd, ok)
			}
			r.tick(recallStart("rc2"))
			if s := seeChannels(r.fr.takeFor("c9")); s.errs["rc2"] != pb.ErrorCode_ERROR_CODE_RECALL_ON_COOLDOWN || len(s.started) != 0 {
				t.Fatalf("recall on cooldown: %v %v", s.errs, s.started)
			}
			for r.at() < at+40_000 {
				r.tick()
			}
			if c.name != "move" && r.pl.Move.Pos() != from {
				t.Errorf("an interrupted recall moved the player to %v", r.pl.Move.Pos())
			}
		})
	}
}

// P2-A15：战斗状态下不能开始回城；死亡、交接中、没有回城规则时被拒；没有进行中的回城时取消回
// RECALL_NOT_CHANNELING。
func TestRecallRefused(t *testing.T) {
	r := newRecallRig(t, nil)
	r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()}
	r.tick(recallStart("combat"))
	r.pl.Combat.State = entity.CombatState{}
	r.tick(recallCancel("nothing"))
	r.pl.Handoff = true
	r.tick(recallStart("handoff"))
	r.pl.Handoff = false
	r.pl.Alive, r.pl.Life = false, entity.LifeRespawnable
	r.tick(recallStart("dead"))
	s := seeChannels(r.fr.takeFor("c9"))
	want := map[string]pb.ErrorCode{
		"combat":  pb.ErrorCode_ERROR_CODE_RECALL_IN_COMBAT,
		"nothing": pb.ErrorCode_ERROR_CODE_RECALL_NOT_CHANNELING,
		"handoff": pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED,
		"dead":    pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD,
	}
	for id, code := range want {
		if s.errs[id] != code {
			t.Errorf("%s: %v, want %v", id, s.errs[id], code)
		}
	}
	if len(s.started) != 0 {
		t.Fatalf("started %v", s.started)
	}
	plain := newRecallRig(t, func(c *scene.Config) { c.Recall = nil })
	plain.tick(recallStart("none"))
	if s := seeChannels(plain.fr.takeFor("c9")); s.errs["none"] != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED {
		t.Fatalf("no rules: %v", s.errs)
	}
}

// P2-A15：死亡打断读条（DEATH，无冷却）。
func TestRecallInterruptedByDeath(t *testing.T) {
	r := newRecallRig(t, nil)
	r.tick(recallStart("rc1"))
	r.fr.take()
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	r.sc.DamageForTest(tk, r.dummy, r.pl, r.pl.Combat.HP)
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
	s := seeChannels(r.fr.takeFor("c9"))
	if len(s.interrupted) != 1 || s.interrupted[0].Reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DAMAGE &&
		s.interrupted[0].Reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DEATH {
		t.Fatalf("interrupted %v", s.interrupted)
	}
	if r.pl.Channel.Active() {
		t.Fatal("dead player still channels")
	}
}

// P2-A15：重连后查到的是确定结果：读完后离图导出的位置是营地、没有读条；被打断后离图导出的是原地与
// 回城冷却（绝对到期），进行中的读条随离图中断，不存档（DEC-2026-108）。SelfState 带读条与回城冷却。
func TestRecallResultAfterReconnect(t *testing.T) {
	done := newRecallRig(t, nil)
	done.tick(recallStart("rc1"))
	snap := done.sc.Snapshot(done.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	if ch := snap.GetSelf().GetChannel(); ch == nil || ch.Kind != pb.ChannelKind_CHANNEL_KIND_RECALL {
		t.Fatalf("SelfState.channel %v", ch)
	}
	for range 201 {
		done.tick()
	}
	st, ok := done.sc.Leave(zone.Tick{Seq: done.n + 1, At: done.at() + 50}, 9, "c9", false)
	if !ok || st.PosXMM != int32(nearSpot.Center.X) || st.PosYMM != int32(nearSpot.Center.Y) {
		t.Fatalf("completed recall left at (%d, %d), want the camp", st.PosXMM, st.PosYMM)
	}

	cut := newRecallRig(t, nil)
	from := cut.pl.Move.Pos()
	cut.tick(recallStart("rc1"))
	cut.tick(recallCancel("esc"))
	at := cut.at()
	cut.tick()
	snap = cut.sc.Snapshot(cut.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	if self := snap.GetSelf(); self.GetChannel() != nil || self.GetRecallReadyAtUnixMs() != int64(at+30_000) {
		t.Fatalf("SelfState channel %v recall ready %d", self.GetChannel(), self.GetRecallReadyAtUnixMs())
	}
	st, ok = cut.sc.Leave(zone.Tick{Seq: cut.n + 1, At: cut.at() + 50}, 9, "c9", false)
	if !ok || st.PosXMM != int32(from.X) || st.PosYMM != int32(from.Y) {
		t.Fatalf("interrupted recall left at (%d, %d)", st.PosXMM, st.PosYMM)
	}
	found := false
	for _, cd := range st.Cooldowns {
		found = found || cd.Key == entity.RecallCooldownPrefix+string(travel.Hotkey) && cd.ExpiresUnixMs == int64(at+30_000)
	}
	if !found {
		t.Fatalf("recall cooldown not exported: %v", st.Cooldowns)
	}

	gone := newRecallRig(t, nil)
	gone.tick(recallStart("rc1"))
	gone.sc.Leave(zone.Tick{Seq: gone.n + 1, At: gone.at() + 50}, 9, "c9", false)
	if gone.pl.Channel.Active() {
		t.Fatal("leaving kept the channel")
	}
}

// P2-A15：装了位置事务出口（RecallTo）时，读完先交位置类事务（原因 RECALL，落点营地），事务提交后
// 才落地；事务失败角色不动并收到错误码。等待期间按交接中处理。
func TestRecallLandsAfterPositionCommit(t *testing.T) {
	var reqs []scene.RecallRequest
	r := newRecallRig(t, func(c *scene.Config) { c.RecallTo = func(q scene.RecallRequest) { reqs = append(reqs, q) } })
	from := r.pl.Move.Pos()
	r.tick(recallStart("rc1"))
	for range 201 {
		r.tick()
	}
	if len(reqs) != 1 || reqs[0].Character != 9 || reqs[0].Landing != nearSpot.Center || reqs[0].Channel == 0 {
		t.Fatalf("recall requests %+v", reqs)
	}
	if r.pl.Move.Pos() != from || !r.pl.Handoff {
		t.Fatalf("landed before the commit: at %v handoff %v", r.pl.Move.Pos(), r.pl.Handoff)
	}
	r.n++
	r.sc.RecallCommitted(zone.Tick{Seq: r.n, At: r.at()}, reqs[0], 0)
	r.tick()
	if r.pl.Move.Pos() != nearSpot.Center || r.pl.Handoff {
		t.Fatalf("after commit: at %v handoff %v", r.pl.Move.Pos(), r.pl.Handoff)
	}

	r.tick(recallStart("rc2"))
	for range 201 {
		r.tick()
	}
	r.fr.take()
	at := r.pl.Move.Pos()
	r.n++
	r.sc.RecallCommitted(zone.Tick{Seq: r.n, At: r.at()}, reqs[1], pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	r.tick()
	s := seeChannels(r.fr.takeFor("c9"))
	if r.pl.Move.Pos() != at || r.pl.Handoff || s.errs[""] != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("failed commit: at %v handoff %v errs %v", r.pl.Move.Pos(), r.pl.Handoff, s.errs)
	}
}

// P2-A15：本图没有营地复活点时不能回城。
func TestRecallNeedsACamp(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Recall: fixtureRecall()})
	r.tick(recallStart("rc"))
	if s := seeChannels(r.fr.takeFor("c9")); s.errs["rc"] != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED {
		t.Fatalf("no camp: %v", s.errs)
	}
}
