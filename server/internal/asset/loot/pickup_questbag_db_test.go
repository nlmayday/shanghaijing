package loot_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// questPlan is plan(d, owner) whose material drop is the quest item quest_x.
func questPlan(d uint64, owner int64) lootplan.Plan {
	p := plan(d, owner)
	p.Drops = slices.Clone(p.Drops)
	p.Drops[1].Item.TemplateID = "quest_x"
	return withHash(p)
}

// questFiller puts a stack of another template into quest bag slot s.
func (v *env) questFiller(t *testing.T, s int) {
	t.Helper()
	v.exec0(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'STACK', 'quest_filler', 1, 'UNBOUND', 'NATURAL', 'drop:1', 'BAG', $2, 'QUEST_BAG', $3, $4, $5, $5)`,
		int64(9500+s), questA, s, charA, t0)
}

func (v *env) usedSlots(t *testing.T, container int64) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM items WHERE container_id = $1 AND location = 'BAG'`, container)
}

// P2-B05 / 15 §5: a picked quest item lands in the character's quest
// container and takes no ordinary bag slot, even when the bag is full
// (no BAG_FULL); a non-quest item never lands in the quest container.
func TestPickupQuestItemGoesToQuestBagNotBag(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, questPlan(3100, charA))
	v.fillBag(t, 0) // the ordinary bag is full
	if used := v.usedSlots(t, bagA); used != bagCap {
		t.Fatalf("bag used %d, want %d", used, bagCap)
	}
	res := v.pick(t, pickReq(charA, "q-1", matDrop(3100)))
	wantPick(t, res, matDrop(3100), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if !inBag(res, matItem(3100)) {
		t.Error("result view does not show the picked quest item")
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND location = 'BAG' AND container_id = $2
		AND container_kind = 'QUEST_BAG' AND owner_character_id = $3`, matItem(3100), questA, charA); n != 1 {
		t.Fatal("quest item is not in the quest container")
	}
	if used := v.usedSlots(t, bagA); used != bagCap {
		t.Errorf("ordinary bag used %d, want unchanged %d", used, bagCap)
	}
	if n := v.int(t, `SELECT capacity FROM containers WHERE container_id = $1`, bagA); n != bagCap {
		t.Errorf("ordinary bag capacity %d changed", n)
	}
	picked := v.events.named("loot.instance.picked")
	if len(picked) != 1 {
		t.Fatalf("picked events %d", len(picked))
	}
	if f, _ := field(picked[0], "destination"); f.Str != "QUEST_BAG" {
		t.Errorf("destination %q", f.Str)
	}

	// The non-quest equipment of the same kill stays out of the quest
	// container: with a free bag slot it goes to the bag.
	v.exec0(t, `DELETE FROM items WHERE item_id = 9000`)
	wantPick(t, v.pick(t, pickReq(charA, "q-2", equipDrop(3100))), equipDrop(3100),
		pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND container_id = $2 AND container_kind = 'BAG'`,
		equipItem(3100), bagA); n != 1 {
		t.Error("equipment not in the ordinary bag")
	}
	if used := v.usedSlots(t, questA); used != 1 {
		t.Errorf("quest container holds %d, want only the quest item", used)
	}
}

// A full quest container (its own capacity) refuses a quest item with
// BAG_FULL even though the ordinary bag has room, and the item stays on
// the ground without taking an ordinary slot.
func TestPickupQuestBagHasItsOwnCapacity(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, questPlan(3101, charA))
	v.questFiller(t, 0)
	v.questFiller(t, 1) // questA capacity is 2: full
	if used := v.usedSlots(t, bagA); used != 0 {
		t.Fatalf("bag used %d, want an empty bag", used)
	}
	r := v.pick(t, pickReq(charA, "q-1", matDrop(3101)))
	wantPick(t, r, matDrop(3101), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.int(t, `SELECT count(*) FROM items i JOIN ground_drops g ON g.item_id = i.item_id
		WHERE i.item_id = $1 AND i.location = 'GROUND' AND g.state = 'PROTECTED'`, matItem(3101)); n != 1 {
		t.Fatal("quest item left the ground on BAG_FULL")
	}
	if used := v.usedSlots(t, bagA); used != 0 {
		t.Errorf("the refused quest item took %d ordinary bag slots", used)
	}
}
