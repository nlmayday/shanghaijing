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
// letters, the stele and the receipt choice complete it.
func TestP2D17SQ103OnDevStores(t *testing.T) {
	r := newChapterRig(t)
	if res := r.accept("npc_qh_05", "sq103"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq103 accepted before mq103")
	}
	r.ok("accept mq101", r.accept("npc_qh_01", "mq101"))
	r.chooseFromMenu("npc_qh_01", "mq101", "dlg_mq101_c01", "mq101_reply", "mq101_nod")
	r.ok("submit mq101", r.submit("npc_qh_01", "mq101"))
	r.ok("accept mq102", r.accept("npc_qh_01", "mq102"))
	for _, m := range []string{"int_qh_mq102_1", "int_qh_mq102_2", "int_qh_mq102_3"} {
		r.interact(m)
	}
	r.ok("submit mq102", r.submit(submitNPC(r, "mq102"), "mq102"))
	r.node(2)
	r.ok("accept mq103", r.accept("npc_qh_04", "mq103"))
	if res := r.accept("npc_qh_05", "sq103"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq103 accepted while mq103 is in progress")
	}
	r.fact(port.QuestVisitLandmark, "lm_qh_duanwei", fmt.Sprintf("landmark:%d:lm_qh_duanwei", r.char))
	for range 6 {
		r.kill("m102")
	}
	r.ok("submit mq103", r.submit("npc_qh_04", "mq103"))

	r.ok("accept sq103", r.accept("npc_qh_05", "sq103"))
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

// SQ104 has no prerequisite until P2-B20 (temporary): a new character takes
// it from 鹿青崖; three foxfire points, four M102 and the trail complete it.
func TestP2D17SQ104OnDevStores(t *testing.T) {
	r := newChapterRig(t)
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
