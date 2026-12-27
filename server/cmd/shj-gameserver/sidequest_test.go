package main

import (
	"context"
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D17 (ISS-343): a character plays Qingqiu side quests SQ103 and SQ104
// on the dev stores with the formal configuration, through the process's
// asset kernel and the world's quest port (interactions, kills), and the
// rewards land: cultivation and spirit stone with QUEST ledger entries, the
// rewards of later systems as AWAITING_SYSTEM entitlements.

// sideTotals is the character's QUEST cultivation and wallet entries.
func (r *chapterRig) sideTotals() (cult, stone int64) {
	r.t.Helper()
	ctx := context.Background()
	if err := r.f.Pool.QueryRow(ctx, `SELECT coalesce(sum(amount), 0) FROM cultivation_entries
		WHERE character_id = $1 AND source_class = 'QUEST'`, r.char).Scan(&cult); err != nil {
		r.t.Fatal(err)
	}
	if err := r.f.Pool.QueryRow(ctx, `SELECT coalesce(sum(e.amount), 0) FROM wallet_entries e
		JOIN wallets w ON w.wallet_id = e.wallet_id WHERE w.owner_character_id = $1 AND e.source_class = 'QUEST'
		AND e.direction = 'CREDIT'`, r.char).Scan(&stone); err != nil {
		r.t.Fatal(err)
	}
	return cult, stone
}

// awaiting counts the character's AWAITING_SYSTEM entitlements of bundle.
func (r *chapterRig) awaiting(bundle string) int {
	r.t.Helper()
	var n int
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM reward_entitlements
		WHERE character_id = $1 AND state = 'AWAITING_SYSTEM' AND reward_key LIKE $2`, r.char, bundle+"/%").Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// submitSide submits questID and wants the QUEST cultivation and spirit
// stone to grow by exactly the bundle's amounts.
func (r *chapterRig) submitSide(npc, questID string, cult, stone int64) {
	r.t.Helper()
	c0, s0 := r.sideTotals()
	r.completable(questID)
	r.ok("submit "+questID, r.submit(npc, questID))
	c1, s1 := r.sideTotals()
	if c1-c0 != cult || s1-s0 != stone {
		r.t.Fatalf("%s granted %d cultivation / %d spirit stone, want %d / %d", questID, c1-c0, s1-s0, cult, stone)
	}
}

// SQ103 is refused before MQ103 is done and offered by 程鹤 after it; the
// letters, then the stele, then the receipt choice complete it (P2-B21).
func TestP2D17SQ103OnDevStores(t *testing.T) {
	r := newChapterRig(t)
	if res := r.accept("npc_qh_05", "sq103"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq103 accepted before mq103")
	}
	r.toSQ103()
	for _, m := range []string{"int_qh_sq103_letter_1", "int_qh_sq103_letter_2", "int_qh_sq103_letter_3",
		"int_qh_sq103_stele"} {
		r.interact(m)
	}
	r.chooseFromMenu("npc_qh_05", "sq103", "dlg_sq103_m01", "sq103_read", "sq103_sealed")
	r.submitSide("npc_qh_05", "sq103", 20, 8)
	if n := r.awaiting("bundle_sq103"); n != 1 {
		r.t.Errorf("%d awaiting entitlements of bundle_sq103, want 1 (title progress)", n)
	}
}

// toSQ103 plays MQ101–MQ103 (SQ103 refused while MQ103 is in progress)
// and accepts SQ103.
func (r *chapterRig) toSQ103() {
	r.t.Helper()
	r.throughMQ103(func() {
		r.fact(port.QuestVisitLandmark, "lm_qh_duanwei", fmt.Sprintf("landmark:%d:lm_qh_duanwei", r.char))
	})
	r.ok("accept sq103", r.accept("npc_qh_05", "sq103"))
}

// throughMQ102 plays MQ101 and MQ102.
func (r *chapterRig) throughMQ102() {
	r.t.Helper()
	r.ok("accept mq101", r.accept("npc_qh_01", "mq101"))
	r.chooseFromMenu("npc_qh_01", "mq101", "dlg_mq101_c01", "mq101_reply", "mq101_nod")
	r.ok("submit mq101", r.submit("npc_qh_01", "mq101"))
	r.ok("accept mq102", r.accept("npc_qh_01", "mq102"))
	for _, m := range []string{"int_qh_mq102_1", "int_qh_mq102_2", "int_qh_mq102_3"} {
		r.interact(m)
	}
	r.ok("submit mq102", r.submit(submitNPC(r, "mq102"), "mq102"))
}

// throughMQ103 plays MQ101–MQ103 (SQ103 refused while MQ103 is in
// progress); visit walks into 断尾石 for MQ103's exploration objective.
func (r *chapterRig) throughMQ103(visit func()) {
	r.t.Helper()
	r.throughMQ102()
	r.node(2)
	r.ok("accept mq103", r.accept("npc_qh_04", "mq103"))
	if res := r.accept("npc_qh_05", "sq103"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq103 accepted while mq103 is in progress")
	}
	visit()
	for range 6 {
		r.kill("m102")
	}
	r.ok("submit mq103", r.submit("npc_qh_04", "mq103"))
}

// questLog is the character's log through the world's quest port.
func (r *chapterRig) questLog() port.QuestLog {
	r.t.Helper()
	l, err := r.qp.QuestLog(context.Background(), port.CharacterID(r.char))
	if err != nil {
		r.t.Fatal(err)
	}
	return l
}

// P2-B21: SQ103 out of order does nothing. Before the letters the stele is
// locked (the world does not watch it, so its point answers
// WORLD_INTERACT_CONDITION_UNMET) and the receipt is neither offered at 程鹤
// nor accepted; an early stele interaction is not counted later. Letters,
// then stele, then receipt complete it.
func TestP2B21SQ103OutOfOrderIsIneffective(t *testing.T) {
	r := newChapterRig(t)
	r.toSQ103()
	l := r.questLog()
	if l.Watching(port.QuestInteract, "int_qh_sq103_stele") || l.Watching(port.QuestChoice, "sq103_read") {
		r.t.Fatalf("locked stele or receipt watched: %+v", l.Watches)
	}
	if o := r.objectiveView("sq103", "obj_sq103_deliver"); !o.GetLocked() || len(o.GetPrerequisiteObjectiveIds()) != 3 {
		r.t.Fatalf("stele objective %v, want locked behind the three letters", o)
	}
	for _, o := range l.Offers {
		if o.Entry.GetQuestId() == "sq103" && o.Entry.GetState() == pb.QuestState_QUEST_STATE_ACTIVE {
			r.t.Fatalf("receipt offered before the stele: %v", o)
		}
	}
	if res := r.choose("npc_qh_05", "dlg_sq103_m01", "sq103_read"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("receipt accepted before the letters and the stele")
	}
	r.interact("int_qh_sq103_stele") // ineffective: nothing recorded under its root
	r.interact("int_qh_sq103_letter_2")
	r.interact("int_qh_sq103_letter_1")
	if o := r.objectiveView("sq103", "obj_sq103_deliver"); !o.GetLocked() || o.GetCurrent() != 0 {
		r.t.Fatalf("stele %v with a letter still missing", o)
	}
	r.interact("int_qh_sq103_letter_3")
	if o := r.objectiveView("sq103", "obj_sq103_deliver"); o.GetLocked() || o.GetCurrent() != 0 {
		r.t.Fatalf("stele %v after the letters, want open with nothing back-counted", o)
	}
	if !r.questLog().Watching(port.QuestInteract, "int_qh_sq103_stele") {
		r.t.Fatal("stele not watched after the letters")
	}
	if o := r.objectiveView("sq103", "obj_sq103_receipt"); !o.GetLocked() {
		r.t.Fatalf("receipt %v open before the stele", o)
	}
	r.interact("int_qh_sq103_stele")
	r.chooseFromMenu("npc_qh_05", "sq103", "dlg_sq103_m01", "sq103_read", "sq103_sealed")
	r.submitSide("npc_qh_05", "sq103", 20, 8)
}

// SQ104 needs 狐火林 discovered (P2-D18, ISS-364; no prerequisite before):
// refused before, 鹿青崖 gives it after walking into 狐火林; three foxfire
// points, four M102 and the trail complete it.
func TestP2D17SQ104OnDevStores(t *testing.T) {
	r := newChapterRig(t)
	if res := r.accept("npc_wl_02", "sq104"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq104 accepted before 狐火林 is discovered")
	}
	r.walkInto("lm_qh_huohuolin")
	r.ok("accept sq104", r.accept("npc_wl_02", "sq104"))
	for _, m := range []string{"int_qh_sq104_fox_1", "int_qh_sq104_fox_2", "int_qh_sq104_fox_3", "int_qh_sq104_trail"} {
		r.interact(m)
	}
	for range 3 {
		r.kill("m102")
	}
	if res := r.submit("npc_wl_02", "sq104"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq104 submitted after 3 of 4 kills")
	}
	r.kill("m102")
	r.submitSide("npc_wl_02", "sq104", 30, 12)
	if n := r.awaiting("bundle_sq104"); n != 2 {
		r.t.Errorf("%d awaiting entitlements of bundle_sq104, want 2 (reputation, codex)", n)
	}
}
