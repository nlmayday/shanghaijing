package reward_test

import (
	"strconv"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const settleL = "reward:quest:500"

// Submit creates the entitlement, consumes it once and grants cultivation,
// spirit stone and items in the same transaction; the instance ends
// COMPLETED. Everything but spirit stone is character-bound, source QUEST
// (25 §1). The claimed event carries the entitlement and the ledger rows.
func TestSubmitGrantsInOneTransaction(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	r := v.submit(t, char, "s1", "q_pot")
	ok(t, r)
	p := pkg(t, "QR-L")
	if got := v.cultivation(t, char); got != p.Cultivation {
		t.Errorf("cultivation %d, want %d", got, p.Cultivation)
	}
	if got := v.stone(t, char); got != p.SpiritStone {
		t.Errorf("spirit stone %d, want %d", got, p.SpiritStone)
	}
	if got := v.pieces(t, char, potion, "BAG"); got != 3 {
		t.Errorf("%d potions in the bag, want 3", got)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1 AND source_class = 'QUEST'
		AND binding = 'CHARACTER' AND bound_owner_id = $1 AND root_event_id = $2`, char, settleL); n != 1 {
		t.Errorf("%d QUEST character-bound stacks under the settlement event", n)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE source_class <> 'QUEST' OR binding <> 'CHARACTER'`); n != 0 {
		t.Errorf("%d reward items not QUEST and character-bound", n)
	}
	if n := v.int(t, `SELECT count(*) FROM reward_entitlements WHERE character_id = $1 AND source_type = 'QUEST'
		AND source_id = '500' AND reward_key = 'rb_pot' AND state = 'CONSUMED' AND settlement_event_id = $2
		AND consumed_request_id = 's1'`, char, settleL); n != 1 {
		t.Errorf("%d consumed entitlements", n)
	}
	if s := v.str(t, `SELECT state FROM quest_instances WHERE quest_instance_id = 500`); s != "COMPLETED" {
		t.Errorf("instance %s", s)
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries WHERE source_class = 'QUEST' AND root_event_id = $1`,
		settleL); n != 1 {
		t.Errorf("%d QUEST wallet entries", n)
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries WHERE source_class = 'QUEST' AND root_event_id = $1
		AND business_id = '500'`, settleL); n != 1 {
		t.Errorf("%d QUEST cultivation entries", n)
	}
	if len(r.GetGrants()) < 3 {
		t.Errorf("grants %v", r.GetGrants())
	}
	evs := v.events.named(reward.EventClaimed)
	if len(evs) != 1 || evs[0].Character != char {
		t.Fatalf("claimed events %+v", evs)
	}
}

// A REWARDING failure retries with the same quest instance and the same
// settlement event (05_technology/02 §10): the failed commit leaves
// nothing, the retry grants once.
func TestSubmitRetryKeepsInstanceAndSettlement(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_l", "rb_l")
	v.fail = 1
	r := v.submit(t, char, "s1", "q_l")
	if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("injected failure answered SUCCESS")
	}
	if n := v.int(t, `SELECT count(*) FROM reward_entitlements`); n != 0 {
		t.Fatalf("%d entitlements after a failed commit", n)
	}
	ok(t, v.submit(t, char, "s1", "q_l"))
	if n := v.int(t, `SELECT count(*) FROM reward_entitlements WHERE source_id = '500' AND settlement_event_id = $1`,
		settleL); n != 1 {
		t.Errorf("%d entitlements of the settlement event", n)
	}
	if got := v.cultivation(t, char); got != pkg(t, "QR-L").Cultivation {
		t.Errorf("cultivation %d", got)
	}
	// An instance left in REWARDING (a crash between the steps of an
	// older writer) completes under the same settlement event.
	v.completable(t, other, 501, "q_l", "rb_l")
	v.exec(t, `UPDATE quest_instances SET state = 'REWARDING', version = version + 1 WHERE quest_instance_id = 501`)
	ok(t, v.submit(t, other, "s2", "q_l"))
	if n := v.int(t, `SELECT count(*) FROM reward_entitlements WHERE source_id = '501'
		AND settlement_event_id = 'reward:quest:501' AND state = 'CONSUMED'`); n != 1 {
		t.Errorf("REWARDING instance: %d consumed entitlements", n)
	}
}

// Two concurrent submits and 100 repeats grant once.
func TestSubmitConcurrentAndRepeatedGrantOnce(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_l", "rb_l")
	var wg sync.WaitGroup
	res := make([]*pb.AssetCommandResult, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = v.submit(t, char, "c"+strconv.Itoa(i), "q_l")
		}()
	}
	wg.Wait()
	succ := 0
	for _, r := range res {
		if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
			succ++
		} else if r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_QUEST_NOT_COMPLETABLE {
			t.Errorf("loser %s %s", r.GetResult(), r.GetErrorCode())
		}
	}
	if succ != 1 {
		t.Fatalf("%d submits succeeded", succ)
	}
	for range 100 {
		for i, first := range res {
			want(t, v.submit(t, char, "c"+strconv.Itoa(i), "q_l"), first.GetResult(), first.GetErrorCode())
		}
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries`); n != 1 {
		t.Errorf("%d cultivation entries", n)
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries`); n != 1 {
		t.Errorf("%d wallet entries", n)
	}
	if n := v.int(t, `SELECT count(*) FROM reward_entitlements`); n != 1 {
		t.Errorf("%d entitlements", n)
	}
}

// The four main packages grant the formula's cultivation and spirit stone
// (rules/econ, checked against 25 §2 there).
func TestSubmitPackagesFollowFormula(t *testing.T) {
	v := newEnv(t, capBag)
	var cult, stone int64
	for i, q := range []struct{ quest, bundle, pkg string }{{"q_l", "rb_l", "QR-L"}, {"q_s", "rb_s", "QR-S"},
		{"q_e", "rb_e", "QR-E"}, {"q_f", "rb_f", "QR-F"}} {
		v.completable(t, char, int64(500+i), q.quest, q.bundle)
		ok(t, v.submit(t, char, "p"+strconv.Itoa(i), q.quest))
		p := pkg(t, q.pkg)
		cult, stone = cult+p.Cultivation, stone+p.SpiritStone
		if got := v.cultivation(t, char); got != cult {
			t.Errorf("%s: cultivation %d, want %d", q.pkg, got, cult)
		}
		if got := v.stone(t, char); got != stone {
			t.Errorf("%s: spirit stone %d, want %d", q.pkg, got, stone)
		}
	}
}

// Chapter material credit accumulates: 0.75 + 0.75 + 1.00 + 1.25 pieces
// arrive as 0, 1, 1, 1 refining materials of the chapter's realm, the
// remainder carried (25 §1).
func TestSubmitChapterMaterialCarries(t *testing.T) {
	v := newEnv(t, capBag)
	for i, q := range []struct {
		quest, bundle string
		want          int64
	}{{"q_l", "rb_l", 0}, {"q_l2", "rb_l", 1}, {"q_s", "rb_s", 2}, {"q_f", "rb_f", 3}} {
		v.completable(t, char, int64(500+i), q.quest, q.bundle)
		ok(t, v.submit(t, char, "m"+strconv.Itoa(i), q.quest))
		if got := v.pieces(t, char, mat, "BAG"); got != q.want {
			t.Errorf("after %s: %d materials, want %d", q.quest, got, q.want)
		}
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1 AND (binding <> 'CHARACTER'
		OR source_class <> 'QUEST')`, mat); n != 0 {
		t.Errorf("%d materials not bound QUEST", n)
	}
	if n := v.int(t, `SELECT sum(material_credit_milli) FROM reward_entitlements WHERE material_chapter = 'lianqi'`); n != 3750 {
		t.Errorf("chapter credit %d", n)
	}
}

// QR-E tutorial gear: 灵品, aptitude 1.00, one fixed affix, bound, with the
// progression entitlement; the weapon follows the class. The codex reward
// only records an AWAITING_SYSTEM entitlement.
func TestSubmitTutorialGearAndAwaiting(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_e", "rb_e")
	v.completable(t, other, 501, "q_e", "rb_e")
	ok(t, v.submit(t, char, "e1", "q_e"))
	ok(t, v.submit(t, other, "e2", "q_e"))
	for c, tpl := range map[int64]string{char: "eq_lq_wpn_qm", other: "eq_lq_wpn_zy"} {
		if n := v.int(t, `SELECT count(*) FROM items i JOIN equipment_instances e ON e.item_id = i.item_id
			WHERE i.owner_character_id = $1 AND i.template_id = $2 AND i.location = 'BAG' AND i.binding = 'CHARACTER'
			AND i.source_class = 'QUEST' AND e.quality_id = 'ling' AND e.aptitude_micro = 1000000
			AND jsonb_array_length(e.affixes) = 1 AND e.progression_entitlement`, c, tpl); n != 1 {
			t.Errorf("character %d: %d tutorial %s", c, n, tpl)
		}
		if n := v.int(t, `SELECT count(*) FROM reward_entitlements WHERE character_id = $1
			AND state = 'AWAITING_SYSTEM' AND payload->>'kind' = 'CODEX' AND payload->>'ref' = 'codex_mq101'`, c); n != 1 {
			t.Errorf("character %d: %d awaiting codex entitlements", c, n)
		}
	}
}

// The submit NPC is required when the quest names one.
func TestSubmitNeedsTheSubmitNPC(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_npc", "rb_l")
	v.npc = "npc_other"
	want(t, v.submit(t, char, "n1", "q_npc"), pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.ErrorCode_ERROR_CODE_QUEST_NOT_COMPLETABLE)
	v.npc = "npc_lu"
	ok(t, v.submit(t, char, "n2", "q_npc"))
	want(t, v.submit(t, char, "n3", "q_npc"), pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.ErrorCode_ERROR_CODE_QUEST_NOT_COMPLETABLE)
}

// A reward stack merges into a QUEST-bound stack of the same template
// through MergeIn (ISS-278: merged_in with source type QUEST).
func TestSubmitMergesIntoQuestStack(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "a", "q_pot"))
	v.completable(t, char, 501, "q_l2", "rb_pot")
	ok(t, v.submit(t, char, "b", "q_l2"))
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1 AND amount = 6`, potion); n != 1 {
		t.Errorf("%d merged stacks of 6", n)
	}
	evs := v.events.named("asset.instance.merged_in")
	if len(evs) != 1 {
		t.Fatalf("%d merged_in events", len(evs))
	}
	for _, f := range evs[0].Fields {
		if f.Key == "source_type" && f.Str != "QUEST" {
			t.Errorf("merged_in source_type %s", f.Str)
		}
	}
}

// A cap cuts the quest cultivation (P2-B09c: the last node of a realm
// before its breakthrough): the cultivation line carries what reached the
// character and is marked capped, so the map loop pushes a capped
// CultivationChanged as the kill path does. A grant cut to nothing keeps
// the line with amount 0 (follow-up to 831cc506).
func TestSubmitCappedCultivationLine(t *testing.T) {
	p := pkg(t, "QR-L")
	const lastNode, required = 4, 3500 // realm/realm_nodes node_04, the lianqi boundary
	for _, c := range []struct {
		name string
		room int64 // cultivation left before the cap
	}{{"whole", 0}, {"part", p.Cultivation / 2}} {
		t.Run(c.name, func(t *testing.T) {
			v := newEnv(t, capBag)
			v.exec(t, `INSERT INTO character_progress (character_id, realm_node, cultivation, updated_at)
				VALUES ($1, $2, $3, $4)`, char, lastNode, required-c.room, t0)
			v.completable(t, char, 500, "q_l", "rb_l")
			r := v.submit(t, char, "s1", "q_l")
			ok(t, r)
			var lines []*pb.RewardGrant
			for _, g := range r.GetGrants() {
				if g.GetNameKey() == port.CultivationGrantKey {
					lines = append(lines, g)
				}
			}
			if len(lines) != 1 || lines[0].GetAmount() != c.room || !lines[0].GetCapped() {
				t.Fatalf("cultivation lines %v, want one of %d marked capped", lines, c.room)
			}
		})
	}
}

// An uncapped submit's cultivation line is not marked.
func TestSubmitUncappedCultivationLine(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_l", "rb_l")
	r := v.submit(t, char, "s1", "q_l")
	ok(t, r)
	for _, g := range r.GetGrants() {
		if g.GetNameKey() == port.CultivationGrantKey && (g.GetCapped() || g.GetAmount() != pkg(t, "QR-L").Cultivation) {
			t.Fatalf("cultivation line %v", g)
		}
	}
}

// P2-C12b: the spirit stone of a quest reward reaches the client as one
// wallet_entries row: the ledger row's ID, reason QUEST_REWARD, the quest
// name key frozen at accept; a resend replays it unchanged.
func TestSubmitWalletEntryLine(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	r := v.submit(t, char, "s1", "q_pot")
	ok(t, r)
	es := r.GetViews().GetWalletEntries()
	if len(es) != 1 {
		t.Fatalf("wallet_entries %v, want the one spirit stone row", es)
	}
	e := es[0]
	id := v.int(t, `SELECT entry_id FROM wallet_entries WHERE source_class = 'QUEST' AND root_event_id = $1`, settleL)
	if e.GetEntryId() != id || e.GetReason() != pb.WalletEntryReason_WALLET_ENTRY_REASON_QUEST_REWARD ||
		e.GetDirection() != pb.WalletDirection_WALLET_DIRECTION_GAIN || e.GetAmount() != pkg(t, "QR-L").SpiritStone ||
		e.GetBalanceAfter() != v.stone(t, char) || e.GetSourceClass() != pb.SourceClass_SOURCE_CLASS_QUEST ||
		e.GetSourceNameKey() != "loc.q" || e.GetCounterpartyRef() != "" || e.GetRequestId() != "s1" {
		t.Fatalf("wallet entry %v (ledger row %d)", e, id)
	}
	again := v.submit(t, char, "s1", "q_pot")
	if es := again.GetViews().GetWalletEntries(); len(es) != 1 || es[0].GetEntryId() != id {
		t.Errorf("replayed wallet_entries %v", es)
	}
}
