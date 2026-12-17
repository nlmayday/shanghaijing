package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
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
			Blocked: []string{scene.BlockedInCombat}},
		travel.Rule{ID: "recall_talisman", Kind: travel.Talisman, Item: "item_return_talisman", Channel: 8_000,
			InterruptCooldown: 30_000, On: map[travel.Interrupt]bool{travel.OnMove: true, travel.OnCast: true, travel.OnHit: true,
				travel.OnEscape: true}, Blocked: []string{scene.BlockedInCombat}})
	return &r
}

// fixtureRecallBlocks resolves the fixture rules' blocked states against
// reg (as assembly does).
func fixtureRecallBlocks(t *testing.T, reg *scene.ExitBlocks) map[travel.Kind][]scene.ExitBlock {
	t.Helper()
	out, err := scene.ResolveRecallBlocks(reg, *fixtureRecall())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// newRecallRig is a cast rig on a map whose camp respawn point is nearSpot
// (and a far one), with combat windows and the fixture recall rules.
func newRecallRig(t *testing.T, mut func(*scene.Config)) *castRig {
	t.Helper()
	return newRecallRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot, farSpot}}, mut)
}

// newRecallRigOn is newRecallRig on terr.
func newRecallRigOn(t *testing.T, terr move.Terrain, mut func(*scene.Config)) *castRig {
	t.Helper()
	cfg := scene.Config{MapID: "w01", Session: &session.Rules{PVE: 5000, PVP: 10_000}, Recall: fixtureRecall(),
		RecallBlocks: fixtureRecallBlocks(t, scene.DefaultExitBlocks())}
	if mut != nil {
		mut(&cfg)
	}
	r := newCastRigOn(t, terr, cast.Config{}, cfg)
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

// recallHit deals amount to the player from the dummy and runs a tick.
func recallHit(r *castRig, amount int64) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	r.sc.DamageForTest(tk, r.dummy, r.pl, amount)
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

// recallStatus lands status (formal status dictionary) on the player from
// the dummy for 2 s and runs a tick.
func recallStatus(t *testing.T, r *castRig, status string) {
	t.Helper()
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	if err := r.sc.LandStatusForTest(tk, r.dummy, r.pl, status, 2000); err != nil {
		t.Fatal(err)
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

// P2-A15：受到有效敌对伤害、移动、施法任一发生即中断并给出原因；Esc（RecallCancel）与再按回城键
// 算取消。ISS-274②（含补充）：只有伤害打断（含护盾吸收）与硬控打断（ISS-274④，状态字典
// interrupts_channel 为真的状态，如眩晕）进入 30 秒冷却（到期写在 ChannelInterrupted 与冷却表里），
// 冷却中再回城被拒；玩家自己走动、施法、Esc、再按回城键都算自己取消，不进冷却，可以立刻再回城。
func TestRecallInterruptions(t *testing.T) {
	cases := []struct {
		name string
		do   func(t *testing.T, r *castRig)
		want pb.ChannelInterruptReason
		cool bool
	}{
		{"move", func(_ *testing.T, r *castRig) {
			r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}})
		},
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_MOVE, false},
		{"cast", func(_ *testing.T, r *castRig) { r.tick(r.submit("qmj_s1", r.dummy.ID)) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST, false},
		{"hit", func(_ *testing.T, r *castRig) { recallHit(r, 10) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DAMAGE, true},
		{"stun", func(t *testing.T, r *castRig) { recallStatus(t, r, "stun") },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CONTROL, true},
		{"escape", func(_ *testing.T, r *castRig) { r.tick(recallCancel("esc")) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL, false},
		{"again", func(_ *testing.T, r *castRig) { r.tick(recallStart("again")) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRecallRig(t, nil)
			r.tick(recallStart("rc1"))
			r.tick()
			r.fr.take()
			from := r.pl.Move.Pos()
			c.do(t, r)
			at := r.at()
			s := seeChannels(r.fr.takeFor("c9"))
			want := int64(0)
			if c.cool {
				want = int64(at + 30_000)
			}
			if len(s.interrupted) != 1 || s.interrupted[0].Reason != c.want ||
				s.interrupted[0].CooldownReadyAtUnixMs != want || s.interrupted[0].Kind != pb.ChannelKind_CHANNEL_KIND_RECALL {
				t.Fatalf("interrupted %v (errs %v), want cooldown %d", s.interrupted, s.errs, want)
			}
			if r.pl.Channel.Active() {
				t.Fatal("channel still on")
			}
			cd, ok := r.pl.Combat.CooldownOf(entity.RecallCooldownPrefix + string(travel.Hotkey))
			if !c.cool {
				if ok && cd.ReadyAt > at {
					t.Fatalf("own cancel started the recall cooldown %+v", cd)
				}
				return
			}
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
			if r.pl.Move.Pos() != from {
				t.Errorf("an interrupted recall moved the player to %v", r.pl.Move.Pos())
			}
		})
	}
}

// ISS-274②：自己取消后可以立刻再回城（不进冷却）。
func TestRecallOwnCancelRestartsAtOnce(t *testing.T) {
	r := newRecallRig(t, nil)
	r.tick(recallStart("rc1"))
	r.tick(recallCancel("esc"))
	r.fr.take()
	r.tick(recallStart("rc2"))
	if s := seeChannels(r.fr.takeFor("c9")); len(s.started) != 1 || s.errs["rc2"] != 0 {
		t.Fatalf("restart after Esc: started %v errs %v", s.started, s.errs)
	}
}

// ISS-274④：软控（定身、减速）不打断回城读条；状态字典里 interrupts_channel 为真的硬控才打断。
func TestRecallSoftControlDoesNotInterrupt(t *testing.T) {
	for _, status := range []string{"root", "slow"} {
		t.Run(status, func(t *testing.T) {
			r := newRecallRig(t, nil)
			r.tick(recallStart("rc1"))
			r.fr.take()
			recallStatus(t, r, status)
			if s := seeChannels(r.fr.takeFor("c9")); len(s.interrupted) != 0 || !r.pl.Channel.Active() {
				t.Fatalf("%s interrupted the recall: %v", status, s.interrupted)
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
	recallHit(cut, 10) // ISS-274②: damage, not the player's own cancel, starts the cooldown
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

// 工程收尾（ISS-273① 注册表推及回城）：回城的 blocked_states 与区域出口共用一套出口阻挡注册表，
// 引擎按解析好的列表判定、不按状态名比较；登记的状态成立时回城与归营符被拒，回城拒绝码取登记的
// RecallCode（战斗中是 RECALL_IN_COMBAT），没给 RecallCode 的取出口用的 Code；未登记的状态名解析失败。
func TestRecallBlockedThroughTheRegistry(t *testing.T) {
	gray := false
	reg := scene.DefaultExitBlocks()
	if err := reg.Register(scene.ExitBlock{State: "GRAY_NAME", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED,
		Holds: func(*scene.Scene, *entity.Entity) bool { return gray }}); err != nil {
		t.Fatal(err)
	}
	rules := travel.NewRules(travel.Rule{ID: "recall_hotkey", Kind: travel.Hotkey, Channel: 10_000, InterruptCooldown: 30_000,
		Blocked: []string{"GRAY_NAME", scene.BlockedInCombat}})
	blocks, err := scene.ResolveRecallBlocks(reg, rules)
	if err != nil {
		t.Fatal(err)
	}
	r := newRecallRig(t, func(c *scene.Config) { c.Recall, c.RecallBlocks = &rules, blocks })
	gray = true
	r.tick(recallStart("gray"))
	gray = false
	r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()}
	r.tick(recallStart("combat"))
	s := seeChannels(r.fr.takeFor("c9"))
	if s.errs["gray"] != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED || s.errs["combat"] != pb.ErrorCode_ERROR_CODE_RECALL_IN_COMBAT ||
		len(s.started) != 0 {
		t.Fatalf("blocked recall: %v started %v", s.errs, s.started)
	}
	if _, err := scene.ResolveRecallBlocks(scene.DefaultExitBlocks(), rules); err == nil {
		t.Fatal("an unregistered recall blocked state resolved")
	}
}

// ISS-274①：配置了营地落点（Config.Camp）时落在那里，不取最近复活点；城内（Config.Town，没有营地）
// 回城与归营符都回 RECALL_ALREADY_IN_TOWN，即使图上有复活点。
func TestRecallCampAndTown(t *testing.T) {
	camp := geom.Pt{X: start + 7000, Y: start - 3000}
	r := newRecallRig(t, func(c *scene.Config) { c.Camp = &camp })
	r.tick(recallStart("rc1"))
	for range 201 {
		r.tick()
	}
	if r.pl.Move.Pos() != camp {
		t.Fatalf("landed at %v, want the configured camp %v", r.pl.Move.Pos(), camp)
	}

	town := newRecallRig(t, func(c *scene.Config) { c.Town = true })
	town.tick(recallStart("rc"))
	if s := seeChannels(town.fr.takeFor("c9")); s.errs["rc"] != pb.ErrorCode_ERROR_CODE_RECALL_ALREADY_IN_TOWN || len(s.started) != 0 {
		t.Fatalf("town recall: %v %v", s.errs, s.started)
	}
	tal := newTalismanRig(t, func(c *scene.Config) { c.Town = true })
	tal.use("tl1")
	if got := tal.submitted(); len(got) != 1 || got[0].Refused != pb.ErrorCode_ERROR_CODE_RECALL_ALREADY_IN_TOWN {
		t.Fatalf("town talisman: %+v", got)
	}

	// ISS-279①：IN_CITY 只认显式配置，配了也一律拒绝回城，营地落点不改变这一点。
	walled := newRecallRig(t, func(c *scene.Config) { c.Town, c.Camp = true, &camp })
	walled.tick(recallStart("rc"))
	if s := seeChannels(walled.fr.takeFor("c9")); s.errs["rc"] != pb.ErrorCode_ERROR_CODE_RECALL_ALREADY_IN_TOWN || len(s.started) != 0 {
		t.Fatalf("an IN_CITY map with a camp: %v %v", s.errs, s.started)
	}
}

// ISS-279①：recall_mode FORBIDDEN（洞天、赛场等）回城与归营符都被拒，复用 RECALL_NOT_ALLOWED，配了营地也一样。
func TestRecallForbidden(t *testing.T) {
	camp := geom.Pt{X: start + 7000, Y: start - 3000}
	r := newRecallRig(t, func(c *scene.Config) { c.RecallForbidden, c.Camp = true, &camp })
	r.tick(recallStart("rc"))
	if s := seeChannels(r.fr.takeFor("c9")); s.errs["rc"] != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED || len(s.started) != 0 {
		t.Fatalf("forbidden recall: %v %v", s.errs, s.started)
	}
	tal := newTalismanRig(t, func(c *scene.Config) { c.RecallForbidden = true })
	tal.use("tl1")
	if got := tal.submitted(); len(got) != 1 || got[0].Refused != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED {
		t.Fatalf("forbidden talisman: %+v", got)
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
