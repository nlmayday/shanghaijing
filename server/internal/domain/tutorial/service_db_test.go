package tutorial_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 账号首个角色进入世界：强制教学五步按顺序激活，每步的完成条件由服务端判定；不相符的事实不推进。
func TestFirstCharacterRunsForcedTutorialInOrder(t *testing.T) {
	v := newEnv(t, 20)
	st := v.enter(t, char1, acct)
	s := st.Update.GetStep()
	if st.Update.GetFlowId() != "tut_forced" || s.GetStepId() != "tut_forced_move" || s.GetIndex() != 1 ||
		s.GetTotal() != 5 || s.GetMode() != pb.TutorialMode_TUTORIAL_MODE_FORCED || len(s.GetHudElements()) == 0 {
		t.Fatalf("first step %v", st.Update)
	}
	if st.Update.GetSkipOffer() != nil {
		t.Fatalf("skip offered to the account's first character: %v", st.Update.GetSkipOffer())
	}
	if st.Watch.Completion != tutorial.EnterRadius || st.Watch.RadiusMM != 3000 || st.Watch.MapID != "w01" {
		t.Fatalf("watch %+v", st.Watch)
	}
	if _, changed := v.record(t, char1, acct, tutorial.Fact{Kind: tutorial.LegalKill, Ref: "m101"}); changed {
		t.Fatal("a kill completed the move step")
	}
	for i, f := range forcedFacts {
		st, changed := v.record(t, char1, acct, f)
		if !changed {
			t.Fatalf("fact %d %+v did not advance", i, f)
		}
		if i < 4 && st.Update.GetStep().GetIndex() != uint32(i+2) {
			t.Fatalf("after fact %d at %v", i, st.Update.GetStep())
		}
		if i == 4 && (st.Update.GetFlowId() != "tut_forced" || st.Update.GetStep() != nil) {
			t.Fatalf("finished flow update %v", st.Update)
		}
	}
	if got := v.str(t, `SELECT state FROM tutorial_progress WHERE character_id = $1`, char1); got != "COMPLETED" {
		t.Fatalf("state %s", got)
	}
	if n, m := len(v.events.named("tutorial.step.started")), len(v.events.named("tutorial.step.completed")); n != 5 || m != 5 {
		t.Fatalf("started %d completed %d events, want 5 and 5", n, m)
	}
}

// 第三步开始时交付门派武器：任务生成物（来源分类 QUEST），不经过掉落概率（没有掉落审计），角色绑定。
func TestTutorialWeaponIsQuestGeneratedWithoutDropRoll(t *testing.T) {
	v := newEnv(t, 20)
	v.enter(t, char1, acct)
	v.record(t, char1, acct, forcedFacts[0])
	if v.weapons(t, char1, "BAG") != 0 {
		t.Fatal("weapon before the kill step completed")
	}
	v.record(t, char1, acct, forcedFacts[1])
	if v.weapons(t, char1, "BAG") != 1 {
		t.Fatal("no weapon in the bag after the kill step")
	}
	if got := v.str(t, `SELECT source_class || '/' || binding FROM items WHERE owner_character_id = $1`, char1); got !=
		"QUEST/CHARACTER" {
		t.Fatalf("weapon source/binding %s", got)
	}
	if n := v.int(t, `SELECT count(*) FROM kill_loot_audit`); n != 0 {
		t.Fatalf("%d loot draws for a tutorial weapon", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE business_type = 'TUTORIAL_REWARD'`); n != 1 {
		t.Fatalf("%d tutorial ledger rows", n)
	}
	v.enter(t, char1, acct) // a reconnect retries the delivery: still one weapon
	if v.weapons(t, char1, "BAG") != 1 {
		t.Fatal("delivery repeated")
	}
}

// 第三步背包满时武器直接进奖励暂存；MQ101 提交时不再重复发放教学中已交付的门派武器（暂存里的也算）。
func TestFullBagWeaponToStashAndMQ101DoesNotRegrant(t *testing.T) {
	v := newEnv(t, 4)
	v.fillBag(t, char1, 4)
	v.enter(t, char1, acct)
	v.record(t, char1, acct, forcedFacts[0])
	v.record(t, char1, acct, forcedFacts[1])
	if v.weapons(t, char1, "PENDING_CLAIM") != 1 || v.weapons(t, char1, "BAG") != 0 {
		t.Fatal("weapon not in the reward stash")
	}
	ok(t, v.submitMQ101(t, char1, acct))
	if n := v.int(t, `SELECT count(*) FROM equipment_instances e JOIN items i ON i.item_id = e.item_id
		WHERE i.owner_character_id = $1 AND e.slot_id = 'weapon'`, char1); n != 1 {
		t.Fatalf("%d weapons after MQ101, want the tutorial's one", n)
	}
}

// 教学中断线：重连后回到当前步骤（安全检查点），不重复激活、不重复发放。
func TestReconnectResumesCurrentStep(t *testing.T) {
	v := newEnv(t, 20)
	v.enter(t, char1, acct)
	v.record(t, char1, acct, forcedFacts[0])
	v.record(t, char1, acct, forcedFacts[1])
	before := len(v.events.named("tutorial.step.started"))
	st := v.enter(t, char1, acct)
	if st.Update.GetStep().GetStepId() != "tut_forced_equip" {
		t.Fatalf("reconnect at %v", st.Update.GetStep())
	}
	if len(v.events.named("tutorial.step.started")) != before || v.weapons(t, char1, "BAG") != 1 {
		t.Fatal("reconnect restarted the step or granted again")
	}
}

// 账号已有角色完成过教学：新角色可一键跳过，只发与教学等同的绑定基础装备，不发额外资源（CORE-009）。
func TestSkipAllOnlyAfterAnotherCharacterCompleted(t *testing.T) {
	v := newEnv(t, 20)
	if st := v.enter(t, char2, acct); st.Update.GetSkipOffer() != nil {
		t.Fatal("skip offered before any character completed")
	}
	if r := v.skipAll(t, char2, acct, "skip-early"); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_QUEST_TUTORIAL_SKIP_NOT_ALLOWED {
		t.Fatalf("early skip %s %s", r.GetResult(), r.GetErrorCode())
	}
	v.completeForced(t, char1, acct)
	st := v.enter(t, char2, acct)
	offer := st.Update.GetSkipOffer().GetGrants()
	if len(offer) != 1 || !offer[0].GetBound() || offer[0].GetAmount() != 1 {
		t.Fatalf("skip offer %v", offer)
	}
	r := v.skipAll(t, char2, acct, "skip-1")
	ok(t, r)
	if len(r.GetGrants()) != 1 || r.GetGrants()[0].GetRefId() != offer[0].GetRefId() || v.weapons(t, char2, "BAG") != 1 {
		t.Fatalf("skip grants %v", r.GetGrants())
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries`) + v.int(t, `SELECT count(*) FROM cultivation_entries`); n != 0 {
		t.Fatalf("%d currency or cultivation entries from a skip", n)
	}
	if got := v.str(t, `SELECT state FROM tutorial_progress WHERE character_id = $1`, char2); got != "SKIPPED" {
		t.Fatalf("state %s", got)
	}
	if r := v.skipAll(t, char2, acct, "skip-2"); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS || v.weapons(t, char2, "BAG") != 1 {
		t.Fatalf("second skip %s", r.GetResult())
	}
	if st := v.enter(t, char3, acct2); st.Update.GetSkipOffer() != nil {
		t.Fatal("another account's completion offered a skip")
	}
	if len(v.events.named("tutorial.step.skipped")) != 1 {
		t.Fatal("no tutorial.step.skipped")
	}
}

// 重看教学不重复发放任何奖励（CORE-009）；同一请求号重复提交回原回执。
func TestReplayGrantsNothing(t *testing.T) {
	v := newEnv(t, 20)
	v.completeForced(t, char1, acct)
	r := v.command(t, char1, acct, "replay-1", pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY, "tut_forced")
	if !r.GetAccepted() {
		t.Fatalf("replay refused %v", r)
	}
	if r2 := v.command(t, char1, acct, "replay-1", pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY, "tut_forced"); !r2.GetAccepted() {
		t.Fatalf("same request answered %v", r2)
	}
	if st := v.enter(t, char1, acct); st.Update.GetStep().GetIndex() != 1 || st.Update.GetSkipOffer() != nil {
		t.Fatalf("replay at %v", st.Update)
	}
	for _, f := range forcedFacts {
		v.record(t, char1, acct, f)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1`, char1); n != 1 {
		t.Fatalf("%d items after a replay, want the first run's weapon only", n)
	}
	if got := v.str(t, `SELECT state FROM tutorial_progress WHERE character_id = $1`, char1); got != "COMPLETED" {
		t.Fatalf("state after replay %s", got)
	}
}

// 节点解锁后的可跳过教学三项：每项可跳过、可重看；强制教学不能单项跳过；未知流程 INVALID_ARGUMENT。
func TestOptionalTutorialsSkipAndReplay(t *testing.T) {
	v := newEnv(t, 20)
	v.completeForced(t, char1, acct)
	if st := v.enter(t, char1, acct); st.Update != nil && st.Update.GetStep() != nil {
		t.Fatalf("optional tutorial before its node: %v", st.Update)
	}
	v.exec(t, `INSERT INTO character_progress (character_id, realm_node, updated_at) VALUES ($1, 3, $2)`, char1, t0)
	st := v.enter(t, char1, acct)
	// ISS-223 (总指挥 2026-12-28): the elite warning waits for a heavy windup.
	if st.Update.GetFlowId() != "tut_compare" || st.Update.GetStep().GetMode() != pb.TutorialMode_TUTORIAL_MODE_OPTIONAL {
		t.Fatalf("first optional %v", st.Update)
	}
	skip := pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_SKIP_ITEM
	if r := v.command(t, char1, acct, "s-forced", skip, "tut_forced"); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_QUEST_TUTORIAL_SKIP_NOT_ALLOWED {
		t.Fatalf("forced item skip %v", r)
	}
	if r := v.command(t, char1, acct, "s-none", skip, "tut_none"); r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("unknown flow %v", r)
	}
	for i, flow := range []string{"tut_elite_warning", "tut_compare", "tut_lock"} {
		if r := v.command(t, char1, acct, "s-"+flow, skip, flow); !r.GetAccepted() {
			t.Fatalf("skip %d %s: %v", i, flow, r)
		}
	}
	if _, changed := v.record(t, char1, acct, tutorial.Fact{Kind: tutorial.PanelAction, Ref: "ITEM_LOCK"}); changed {
		t.Fatal("a skipped tutorial advanced")
	}
	help, err := v.svc.Help(t.Context(), char1, acct)
	if err != nil {
		t.Fatal(err)
	}
	if len(help.GetEntries()) != 4 {
		t.Fatalf("help %v", help)
	}
	for _, e := range help.GetEntries()[1:] {
		if e.GetState() != pb.TutorialFlowState_TUTORIAL_FLOW_STATE_SKIPPED || !e.GetCanReplay() || e.GetFinishedAtUnixMs() == 0 {
			t.Fatalf("help entry %v", e)
		}
	}
	replay := pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY
	if r := v.command(t, char1, acct, "r-lock", replay, "tut_lock"); !r.GetAccepted() {
		t.Fatalf("replay %v", r)
	}
	if st, changed := v.record(t, char1, acct, tutorial.Fact{Kind: tutorial.PanelAction, Ref: "ITEM_LOCK"}); !changed ||
		st.Update.GetStep() != nil {
		t.Fatalf("replayed lock tutorial not finished: %v", st.Update)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1`, char1); n != 1 {
		t.Fatalf("%d items, want only the tutorial weapon", n)
	}
}
