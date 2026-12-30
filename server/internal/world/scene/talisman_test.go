package scene_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/itemuse"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

type talismanRig struct {
	*castRig
	k *useKernel
}

// newTalismanRig is the recall rig with an asset gateway: player 9 holds
// a 归营符 stack "rt1" (fixture talisman rule: 8 s channel, 30 s interrupt
// cooldown).
func newTalismanRig(t *testing.T, mut func(*scene.Config)) *talismanRig {
	t.Helper()
	k := &useKernel{}
	g, err := assets.New(assets.Config{Kernel: k, Downlink: &assetDownlink{}})
	if err != nil {
		t.Fatal(err)
	}
	r := newRecallRig(t, func(c *scene.Config) {
		c.Assets = g
		if mut != nil {
			mut(c)
		}
	})
	g.Track(9, "c9")
	g.Refresh(9, nil)
	k.views[0](port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS},
		Stacks:        []*pb.StackView{{StackId: "rt1", TemplateId: "item_return_talisman", Amount: 5}}}})
	r.tick()
	r.fr.take()
	return &talismanRig{castRig: r, k: k}
}

// use sends ITEM_USE of the talisman stack under request req.
func (r *talismanRig) use(req string) {
	r.tick(&pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, TargetIds: []string{"rt1"},
		Body: &pb.AssetCommand_ItemUse{ItemUse: &pb.ItemUse{ItemId: "rt1"}}}}})
}

func (r *talismanRig) submitted() []port.AssetRequest {
	r.k.mu.Lock()
	defer r.k.mu.Unlock()
	return append([]port.AssetRequest(nil), r.k.subs...)
}

// commitLast answers the last submission SUCCESS.
func (r *talismanRig) commitLast() {
	req, done := r.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: req.Command.GetOperation(),
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: req.ReceivedUnixMs + 50}})
	r.tick()
}

// P2-A16：使用归营符先读条（种类 CAMP_TALISMAN，时长读规则，带物品 ID 与 request_id），读条期间不交
// 资产内核；读完才把使用命令交给内核，内核提交（消耗）后才回营地。
func TestTalismanConsumedWhenChannelCompletes(t *testing.T) {
	r := newTalismanRig(t, nil)
	r.use("tl1")
	s := seeChannels(r.fr.takeFor("c9"))
	if len(s.started) != 1 {
		t.Fatalf("started %v errs %v", s.started, s.errs)
	}
	st := s.started[0]
	if st.Kind != pb.ChannelKind_CHANNEL_KIND_CAMP_TALISMAN || st.ItemId != "rt1" || st.RequestId != "tl1" ||
		st.EndsAtUnixMs-st.StartedAtUnixMs != 8_000 {
		t.Fatalf("ChannelStarted %v", st)
	}
	if got := r.submitted(); len(got) != 0 {
		t.Fatalf("submitted during the channel: %+v", got)
	}
	from := r.pl.Move.Pos()
	for r.at() < num.Millis(st.EndsAtUnixMs) {
		r.tick()
	}
	s = seeChannels(r.fr.takeFor("c9"))
	got := r.submitted()
	if len(s.completed) != 1 || s.completed[0].Kind != pb.ChannelKind_CHANNEL_KIND_CAMP_TALISMAN || len(got) != 1 ||
		got[0].RequestID != "tl1" || got[0].Refused != 0 || got[0].Command.GetItemUse().GetItemId() != "rt1" {
		t.Fatalf("completed %v submitted %+v", s.completed, got)
	}
	if r.pl.Move.Pos() != from {
		t.Fatal("landed before the use committed")
	}
	r.commitLast()
	if r.pl.Move.Pos() != nearSpot.Center {
		t.Fatalf("after the commit at %v, want the camp %v", r.pl.Move.Pos(), nearSpot.Center)
	}
}

// P2-A16：装了位置事务出口时，归营符的消耗提交后再交位置类事务（与回城键同一出口，原因 RECALL）。
func TestTalismanLandsThroughThePositionTransaction(t *testing.T) {
	var reqs []scene.RecallRequest
	r := newTalismanRig(t, func(c *scene.Config) { c.RecallTo = func(q scene.RecallRequest) { reqs = append(reqs, q) } })
	r.use("tl1")
	for range 170 {
		r.tick()
	}
	if len(reqs) != 0 {
		t.Fatalf("position transaction before the consumption committed: %+v", reqs)
	}
	r.commitLast()
	if len(reqs) != 1 || reqs[0].Character != 9 || reqs[0].Landing != nearSpot.Center || reqs[0].Channel == 0 || !r.pl.Handoff {
		t.Fatalf("recall requests %+v handoff %v", reqs, r.pl.Handoff)
	}
}

// P2-A16：读条被移动、受击、硬控、Esc 打断：不消耗（交给内核的是拒绝，同一 request_id 重发得到同一
// 答复），拒绝码是通用的 CHANNEL_INTERRUPTED（ISS-275②）。ISS-274②（补充）：只有伤害与硬控打断进入
// 归营符的打断冷却，冷却中再用被拒（RECALL_ON_COOLDOWN）；自己走动、Esc 不扣符、不进冷却，可以立刻
// 再用；死亡打断同样不消耗。
func TestTalismanInterruptedConsumesNothing(t *testing.T) {
	cases := []struct {
		name string
		do   func(t *testing.T, r *talismanRig)
		cool bool
		dead bool
	}{
		{"move", func(_ *testing.T, r *talismanRig) {
			r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}})
		}, false, false},
		{"hit", func(_ *testing.T, r *talismanRig) { r.hit(10) }, true, false},
		{"stun", func(t *testing.T, r *talismanRig) { recallStatus(t, r.castRig, "stun") }, true, false},
		{"escape", func(_ *testing.T, r *talismanRig) { r.tick(recallCancel("esc")) }, false, false},
		{"death", func(_ *testing.T, r *talismanRig) { r.hit(r.pl.Combat.HP) }, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTalismanRig(t, nil)
			r.use("tl1")
			r.tick()
			r.fr.take()
			c.do(t, r)
			at := r.at()
			s := seeChannels(r.fr.takeFor("c9"))
			got := r.submitted()
			if len(s.interrupted) != 1 || s.interrupted[0].Kind != pb.ChannelKind_CHANNEL_KIND_CAMP_TALISMAN || r.pl.Channel.Active() {
				t.Fatalf("interrupted %v", s.interrupted)
			}
			if len(got) != 1 || got[0].RequestID != "tl1" || got[0].Refused != pb.ErrorCode_ERROR_CODE_CHANNEL_INTERRUPTED {
				t.Fatalf("kernel got %+v, want the use refused with CHANNEL_INTERRUPTED", got)
			}
			if c.dead { // the lethal hit may interrupt first (DAMAGE): only the consumption is checked
				return
			}
			if !c.cool {
				if cd, ok := r.pl.Combat.CooldownOf(entity.RecallCooldownPrefix + string(travel.Talisman)); ok && cd.ReadyAt > at {
					t.Fatalf("own cancel started the talisman cooldown %+v", cd)
				}
				r.fr.take()
				r.use("tl2")
				if s := seeChannels(r.fr.takeFor("c9")); len(s.started) != 1 || len(r.submitted()) != 1 {
					t.Fatalf("use again after own cancel: started %v submitted %+v", s.started, r.submitted())
				}
				return
			}
			cd, ok := r.pl.Combat.CooldownOf(entity.RecallCooldownPrefix + string(travel.Talisman))
			if !ok || cd.ReadyAt != at+30_000 {
				t.Fatalf("talisman cooldown %+v %v", cd, ok)
			}
			r.use("tl2")
			if got := r.submitted(); len(got) != 2 || got[1].Refused != pb.ErrorCode_ERROR_CODE_RECALL_ON_COOLDOWN {
				t.Fatalf("use on cooldown: %+v", got)
			}
		})
	}
}

// hit deals amount to the player from the dummy and runs a tick.
func (r *talismanRig) hit(amount int64) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	r.sc.DamageForTest(tk, r.dummy, r.pl, amount)
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

// P2-A16：与回城键相同的开始条件：战斗中、另一读条进行中被拒（经内核存为拒绝）；同一 request_id
// 在读条中重发不另起读条、不交内核；消耗还在提交中时回城键被拒。
func TestTalismanRefused(t *testing.T) {
	r := newTalismanRig(t, nil)
	r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()}
	r.use("combat")
	r.pl.Combat.State = entity.CombatState{}
	r.tick(recallStart("rc"))
	r.use("busy")
	got := r.submitted()
	if len(got) != 2 || got[0].Refused != pb.ErrorCode_ERROR_CODE_RECALL_IN_COMBAT ||
		got[1].Refused != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED {
		t.Fatalf("refusals %+v", got)
	}

	q := newTalismanRig(t, nil)
	q.use("tl1")
	q.use("tl1")
	if s := seeChannels(q.fr.takeFor("c9")); len(s.started) != 1 || len(q.submitted()) != 0 {
		t.Fatalf("resend: started %v submitted %+v", s.started, q.submitted())
	}
	for range 170 {
		q.tick()
	}
	q.fr.take()
	q.tick(recallStart("rc"))
	if s := seeChannels(q.fr.takeFor("c9")); s.errs["rc"] != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED || len(s.started) != 0 {
		t.Fatalf("recall while the talisman commits: %v %v", s.errs, s.started)
	}
}

// ISS-275①：归营符交位置事务时带上已提交的那条使用的 request_id（位置失败时世界据此退还 1 张）；
// 回城键的位置事务不带。
func TestTalismanRecallCarriesTheUse(t *testing.T) {
	var reqs []scene.RecallRequest
	r := newTalismanRig(t, func(c *scene.Config) { c.RecallTo = func(q scene.RecallRequest) { reqs = append(reqs, q) } })
	r.use("tl1")
	for range 170 {
		r.tick()
	}
	r.commitLast()
	if len(reqs) != 1 || reqs[0].UseRequestID != "tl1" {
		t.Fatalf("talisman recall requests %+v, want the use tl1", reqs)
	}

	var keys []scene.RecallRequest
	q := newRecallRig(t, func(c *scene.Config) { c.RecallTo = func(q scene.RecallRequest) { keys = append(keys, q) } })
	q.tick(recallStart("rc1"))
	for range 201 {
		q.tick()
	}
	if len(keys) != 1 || keys[0].UseRequestID != "" {
		t.Fatalf("recall key requests %+v, want no use", keys)
	}
}

// ISS-275①：退还结束回到地图循环：重新拉背包视图（成功时退回的符出现在背包里）；退还因背包满被拒时
// 告诉玩家 BAG_FULL（审计事件由内核写，只在没接暂存时还会出现）；其他结果不另发错误帧。
// 总指挥 2026-12-30：背包满时退还转入待领取，内核回 SUCCESS，视图带 PENDING_CLAIMS：不发 BAG_FULL，
// 重新拉背包与待领取两种视图，并把这次退还的结果（AssetCommandResult，带发放行与视图）推给玩家。
func TestTalismanRefundedRefreshesTheBag(t *testing.T) {
	success := &pb.AssetCommandResult{RequestId: "refund:x", Result: pb.AssetResult_ASSET_RESULT_SUCCESS}
	stashed := &pb.AssetCommandResult{RequestId: "refund:x", Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS,
		Grants: []*pb.RewardGrant{{RefId: "item_return_talisman", Amount: 1, NameKey: "loc.item.item_return_talisman.name"}},
		Views: &pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS,
			pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS}, PendingClaims: &pb.PendingClaimView{Capacity: 20}}}
	bagOnly := []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS}
	both := []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS, pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS}
	cases := []struct {
		name      string
		code      pb.ErrorCode
		res       *pb.AssetCommandResult
		wantErr   bool
		wantKinds []pb.AssetViewKind
		wantPush  bool
	}{
		{"success", 0, success, false, bagOnly, false},
		{"stashed", 0, stashed, false, both, true},
		{"bag full", pb.ErrorCode_ERROR_CODE_BAG_FULL, nil, true, bagOnly, false},
		{"busy", pb.ErrorCode_ERROR_CODE_WORLD_BUSY, nil, false, bagOnly, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTalismanRig(t, nil)
			r.fr.take()
			views := len(r.k.views)
			r.n++
			r.sc.TalismanRefunded(zone.Tick{Seq: r.n, At: r.at()}, 9, c.code, c.res)
			r.tick()
			if len(r.k.views) != views+1 {
				t.Fatalf("views loaded %d, want one more than %d", len(r.k.views), views)
			}
			if got := r.k.kinds[len(r.k.kinds)-1]; !slices.Equal(got, c.wantKinds) {
				t.Errorf("view kinds %v, want %v", got, c.wantKinds)
			}
			sent := r.fr.takeFor("c9")
			s := seeChannels(sent)
			code, told := s.errs[""]
			if told != c.wantErr || told && code != pb.ErrorCode_ERROR_CODE_BAG_FULL {
				t.Fatalf("errors %v", s.errs)
			}
			var pushed []*pb.AssetCommandResult
			for _, env := range sent {
				if res := env.GetAssetCommandResult(); res != nil {
					pushed = append(pushed, res)
				}
			}
			if (len(pushed) == 1) != c.wantPush || len(pushed) > 1 {
				t.Fatalf("pushed results %v, want push %v", pushed, c.wantPush)
			}
			if c.wantPush && (pushed[0].GetRequestId() != "refund:x" || len(pushed[0].GetGrants()) != 1 ||
				pushed[0].GetViews().GetPendingClaims() == nil) {
				t.Errorf("pushed %v, want the stashed refund's result", pushed[0])
			}
		})
	}
}

// useRules is the formal item rules (potion and talisman cooldown groups).
func useRules(t *testing.T) itemuse.Rules {
	t.Helper()
	combatKit(t)
	rules, err := itemuse.Bind(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

const consumableGroup = scene.CooldownGroupPrefix + "CONSUMABLE"

// P2-A16 (ISS-275③): a talisman used while the template's CONSUMABLE
// cooldown group runs (a potion was just drunk) is refused with
// BAG_ITEM_ON_COOLDOWN through the kernel: no channel, nothing consumed.
// Once the group is ready the channel starts as usual.
func TestTalismanChecksConsumableGroupCooldown(t *testing.T) {
	r := newTalismanRig(t, func(c *scene.Config) { c.Items = useRules(t) })
	ready := r.at() + 20_000
	r.pl.Combat.SetCooldown(entity.Cooldown{Skill: consumableGroup, ReadyAt: ready, Total: 30_000})
	r.use("cd1")
	got := r.submitted()
	if len(got) != 1 || got[0].RequestID != "cd1" || got[0].Refused != pb.ErrorCode_ERROR_CODE_BAG_ITEM_ON_COOLDOWN {
		t.Fatalf("kernel got %+v, want the use refused with BAG_ITEM_ON_COOLDOWN", got)
	}
	if s := seeChannels(r.fr.takeFor("c9")); len(s.started) != 0 || r.pl.Channel.Active() {
		t.Fatalf("channel started on cooldown: %v", s.started)
	}
	for r.at() < ready {
		r.tick()
	}
	r.fr.take()
	r.use("cd2")
	if s := seeChannels(r.fr.takeFor("c9")); len(s.started) != 1 || len(r.submitted()) != 1 {
		t.Fatalf("after the cooldown: started %v submitted %+v", s.started, r.submitted())
	}
}

// P2-A16 (ISS-275③): the committed consumption starts the group cooldown
// (length from the template's cooldown_ms_ref, absolute expiry); an
// interrupted channel starts none.
func TestTalismanStartsConsumableGroupCooldownOnCommit(t *testing.T) {
	r := newTalismanRig(t, func(c *scene.Config) { c.Items = useRules(t) })
	r.use("tl1")
	for range 170 {
		r.tick()
	}
	if _, ok := r.pl.Combat.CooldownOf(consumableGroup); ok {
		t.Fatal("group cooldown started before the use committed")
	}
	r.commitLast()
	cd, ok := r.pl.Combat.CooldownOf(consumableGroup)
	if !ok || cd.Total != 30_000 || cd.ReadyAt <= r.at() || cd.ReadyAt > r.at()+30_000 {
		t.Fatalf("group cooldown %+v %v at %d", cd, ok, r.at())
	}

	q := newTalismanRig(t, func(c *scene.Config) { c.Items = useRules(t) })
	q.use("tl1")
	q.tick()
	q.tick(recallCancel("esc"))
	if _, ok := q.pl.Combat.CooldownOf(consumableGroup); ok {
		t.Fatal("interrupted channel started the group cooldown")
	}
}
