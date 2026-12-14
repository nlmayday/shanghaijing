package inventory_test

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
)

// P2-B07: ITEM_EQUIP and ITEM_UNEQUIP on a temporary schema with the formal
// item configuration (class weapons, slots). The test characters are qmj,
// node 1 (no character_progress row).

func newEquipEnv(t *testing.T) *env {
	t.Helper()
	b := bind.Bind(formalSnapshot(t))
	if err := b.Err(bind.Item); err != nil {
		t.Fatal(err)
	}
	return newEnvWith(t, testStacks{}, func(reg *tx.Registry) error {
		return inventory.RegisterEquip(reg, inventory.Deps{}, b.Item.Params)
	})
}

// piece inserts an unbound natural equipment instance of a template into a
// bag slot (or equip slot when equipSlot is set) of owner.
func (v *env) piece(t *testing.T, itemID, owner, container int64, slot int, equipSlot, template, slotID string, level int) {
	t.Helper()
	loc, kind, s, es := "BAG", "BAG", any(slot), any(nil)
	if equipSlot != "" {
		loc, kind, s, es = "EQUIPPED", "EQUIPPED", nil, equipSlot
	}
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, equip_slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'EQUIPMENT', $2, 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', $3, $4, $5, $6, $7, $8, $9, $9)`,
		itemID, template, loc, container, kind, s, es, owner, t0)
	v.exec(t, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id, aptitude_band_id,
		aptitude_micro, affixes, base_share, enhance_level, rule_version, seed_branch)
		VALUES ($1, $2, $3, $4, 'ling', 'normal', 1000000, '[]', 7000, 0, 'r1', 'b1')`,
		itemID, level, (level+4)/5, slotID)
}

func equipCmd(req string, item int64, slot string) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, TargetIds: ids(item),
		Body: &pb.AssetCommand_ItemEquip{ItemEquip: &pb.ItemEquip{InstanceId: strconv.FormatInt(item, 10), EquipSlot: slot}}}
}

func unequipCmd(req string, item int64, slot string, to *uint32) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_UNEQUIP, TargetIds: ids(item),
		Body: &pb.AssetCommand_ItemUnequip{ItemUnequip: &pb.ItemUnequip{EquipSlot: slot, ToSlot: to}}}
}

func (v *env) equipSlot(t *testing.T, item int64) string {
	t.Helper()
	var s *string
	if err := v.f.Pool.QueryRow(context.Background(), `SELECT equip_slot FROM items WHERE item_id = $1`, item).Scan(&s); err != nil {
		t.Fatal(err)
	}
	if s == nil {
		return ""
	}
	return *s
}

func (v *env) loadoutVersion(t *testing.T) int64 {
	t.Helper()
	ver, _, err := itemdb.New(v.f.Pool).Loadout(context.Background(), char)
	if err != nil {
		t.Fatal(err)
	}
	return ver
}

// Equipping a bag piece without naming the slot puts it in its part's slot;
// the binding stays as it was, the result carries the bag and the equipped
// container, asset.instance.equipped passes the registry, and the equipped
// container's version (the world's snapshot version) rises.
func TestEquipFromBag(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	before := v.loadoutVersion(t)
	rep := v.run(t, equipCmd("e1", 900, ""))
	wantResult(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if loc, _, _ := where(t, v, 900); loc != "EQUIPPED" || v.equipSlot(t, 900) != "weapon" {
		t.Fatalf("piece at %s %q", loc, v.equipSlot(t, 900))
	}
	if b := v.int(t, `SELECT count(*) FROM items WHERE item_id = 900 AND binding = 'UNBOUND'`); b != 1 {
		t.Fatal("equipping bound an unbound piece")
	}
	kinds := map[pb.ContainerKind]bool{}
	for _, c := range rep.Result.GetViews().GetContainers() {
		kinds[c.GetKind()] = true
	}
	if !kinds[pb.ContainerKind_CONTAINER_KIND_BAG] || !kinds[pb.ContainerKind_CONTAINER_KIND_EQUIPPED] {
		t.Fatalf("views %v", kinds)
	}
	evs, refused := v.events.named(inventory.EventEquipped)
	if len(evs) != 1 || len(refused) != 0 {
		t.Fatalf("equipped events %d, refused %v", len(evs), refused)
	}
	for _, k := range []string{"instance_id", "slot", "replaced_id", "stat_delta_hash"} {
		if _, ok := field(evs[0], k); !ok {
			t.Errorf("equipped event has no %s", k)
		}
	}
	if after := v.loadoutVersion(t); after <= before {
		t.Fatalf("loadout version %d -> %d", before, after)
	}
	// The same request again answers the stored result and runs nothing.
	again := v.run(t, equipCmd("e1", 900, ""))
	wantResult(t, again, pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 900 AND event_type = 'MOVED'`); n != 1 {
		t.Fatalf("%d MOVED rows after a resend", n)
	}
}

// Replacing swaps in place (总指挥 2026-12-14, contract change of P2-B07):
// the worn piece goes back to the bag slot the new piece left, in the same
// transaction, so a free slot elsewhere is not used and a full bag does not
// refuse the swap.
func TestEquipReplaces(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, equip, 0, "weapon", "eq_lq_wpn_qm", "weapon", 1)
	v.piece(t, 901, char, bag, 3, "", "eq_lq_wpn_qm", "weapon", 5)
	wantResult(t, v.run(t, equipCmd("e1", 901, "weapon")), pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if v.equipSlot(t, 901) != "weapon" || v.slot(t, 900) != 3 {
		t.Fatalf("new %q, old slot %d (want the new piece's slot 3)", v.equipSlot(t, 901), v.slot(t, 900))
	}
	evs, _ := v.events.named(inventory.EventEquipped)
	if f, _ := field(evs[len(evs)-1], "replaced_id"); f.Str != "900" {
		t.Fatalf("replaced_id %q", f.Str)
	}
}

// The swap with a full bag (P2-B11b F): it succeeds, the old piece lands in
// the new piece's former slot; each piece has one MOVED ledger row (bag ↔
// equipped), the instance versions rise, the result shows both containers
// with the old piece in that slot and the new one worn; a resend answers
// the stored result.
func TestEquipSwapsWithAFullBag(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, equip, 0, "weapon", "eq_lq_wpn_qm", "weapon", 1)
	v.piece(t, 901, char, bag, 4, "", "eq_lq_wpn_qm", "weapon", 5)
	for s := range 10 {
		if s != 4 {
			v.stack(t, int64(950+s), bag, "BAG", s, "mat_a", 1)
		}
	}
	verOf := func(id int64) int64 {
		return v.int(t, `SELECT version FROM items WHERE item_id = `+strconv.FormatInt(id, 10))
	}
	old0, new0, loadout0 := verOf(900), verOf(901), v.loadoutVersion(t)
	rep := v.run(t, equipCmd("e1", 901, ""))
	wantResult(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if loc, _, _ := where(t, v, 900); loc != "BAG" || v.slot(t, 900) != 4 || v.equipSlot(t, 901) != "weapon" {
		t.Fatalf("old at %s slot %d, new %q", loc, v.slot(t, 900), v.equipSlot(t, 901))
	}
	if verOf(900) <= old0 || verOf(901) <= new0 || v.loadoutVersion(t) <= loadout0 {
		t.Errorf("versions old %d→%d new %d→%d loadout %d→%d", old0, verOf(900), new0, verOf(901), loadout0, v.loadoutVersion(t))
	}
	for id, want := range map[int64]string{900: "EQUIPPED>BAG", 901: "BAG>EQUIPPED"} {
		got := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = `+strconv.FormatInt(id, 10)+
			` AND event_type = 'MOVED' AND request_id = 'e1'`)
		path := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = `+strconv.FormatInt(id, 10)+
			` AND event_type = 'MOVED' AND from_location || '>' || to_location = '`+want+`'`)
		if got != 1 || path != 1 {
			t.Errorf("item %d: %d MOVED rows, %d %s", id, got, path, want)
		}
	}
	var bagHasOld, wornNew bool
	for _, c := range rep.Result.GetViews().GetContainers() {
		for _, s := range c.GetSlots() {
			switch {
			case c.GetKind() == pb.ContainerKind_CONTAINER_KIND_BAG && s.GetItemId() == "900" && s.GetSlot() == 4:
				bagHasOld = true
			case c.GetKind() == pb.ContainerKind_CONTAINER_KIND_EQUIPPED && s.GetItemId() == "901":
				wornNew = true
			}
		}
	}
	if !bagHasOld || !wornNew {
		t.Errorf("views %v", rep.Result.GetViews().GetContainers())
	}
	again := v.run(t, equipCmd("e1", 901, ""))
	wantResult(t, again, pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 900 AND event_type = 'MOVED'`); n != 1 {
		t.Errorf("%d MOVED rows after a resend", n)
	}
}

// Wear checks: class weapon of another class, a piece above the wearer's
// node, a slot of another part, a stack, someone else's piece, a piece in
// the warehouse. Every refusal leaves the piece where it was.
func TestEquipChecks(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_zy", "weapon", 1)
	v.piece(t, 901, char, bag, 1, "", "eq_lq_robe", "robe", 6)
	v.piece(t, 902, char, bag, 2, "", "eq_lq_wpn_qm", "weapon", 1)
	v.stack(t, 903, bag, "BAG", 3, "mat_a", 1)
	v.piece(t, 904, other, bag2, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (905, 'EQUIPMENT', 'eq_lq_ring', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'CHAR_WAREHOUSE', $1, 'CHAR_WAREHOUSE', 0, $2, $3, $3)`,
		wh, char, t0)
	v.exec(t, `INSERT INTO equipment_instances (item_id, item_level, node, slot_id, quality_id, aptitude_band_id,
		aptitude_micro, affixes, base_share, enhance_level, rule_version, seed_branch)
		VALUES (905, 1, 1, 'ring', 'ling', 'normal', 1000000, '[]', 7000, 0, 'r1', 'b1')`)
	for _, c := range []struct {
		name string
		cmd  *pb.AssetCommand
		code pb.ErrorCode
	}{
		{"other class", equipCmd("c1", 900, ""), pb.ErrorCode_ERROR_CODE_EQUIP_REQUIREMENT_UNMET},
		{"node above", equipCmd("c2", 901, ""), pb.ErrorCode_ERROR_CODE_EQUIP_REQUIREMENT_UNMET},
		{"wrong slot", equipCmd("c3", 902, "ring"), pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH},
		{"unknown slot", equipCmd("c4", 902, "belt"), pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH},
		{"stack", equipCmd("c5", 903, ""), pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH},
		{"foreign", equipCmd("c6", 904, ""), pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
		{"in warehouse", equipCmd("c7", 905, ""), pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
	} {
		rep := v.run(t, c.cmd)
		if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED || rep.Result.GetErrorCode() != c.code {
			t.Errorf("%s: %s %s, want %s", c.name, rep.Result.GetResult(), rep.Result.GetErrorCode(), c.code)
		}
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE location = 'EQUIPPED'`); n != 0 {
		t.Fatalf("%d pieces worn after refusals", n)
	}
	// A body item not listed in target_ids is malformed.
	bad := equipCmd("c8", 902, "")
	bad.TargetIds = ids(901)
	wantResult(t, v.run(t, bad), pb.AssetResult_ASSET_RESULT_FAILED_FINAL, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	// A stale expected version is refused with the current view.
	stale := equipCmd("c9", 902, "")
	stale.ExpectedVersions = []*pb.ExpectedVersion{{TargetId: "902", Version: 7}}
	wantResult(t, v.run(t, stale), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
}

// Unequipping puts the piece in the first free bag slot, or the named one;
// a full bag, a taken slot, an empty equip slot and a target that is not
// the worn piece are refused.
func TestUnequip(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, equip, 0, "weapon", "eq_lq_wpn_qm", "weapon", 1)
	v.piece(t, 901, char, equip, 0, "robe", "eq_lq_robe", "robe", 1)
	v.stack(t, 950, bag, "BAG", 0, "mat_a", 1)
	wantResult(t, v.run(t, unequipCmd("u0", 901, "weapon", nil)), pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
		pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	wantResult(t, v.run(t, unequipCmd("u1", 900, "weapon", nil)), pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if loc, _, s := where(t, v, 900); loc != "BAG" || s != 1 {
		t.Fatalf("unequipped to %s %d", loc, s)
	}
	wantResult(t, v.run(t, unequipCmd("u2", 900, "weapon", nil)), pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	taken := uint32(0)
	wantResult(t, v.run(t, unequipCmd("u3", 901, "robe", &taken)), pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	to := uint32(7)
	wantResult(t, v.run(t, unequipCmd("u4", 901, "robe", &to)), pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if v.slot(t, 901) != 7 {
		t.Fatalf("robe in slot %d", v.slot(t, 901))
	}

	full := newEquipEnv(t)
	full.piece(t, 900, char, equip, 0, "weapon", "eq_lq_wpn_qm", "weapon", 1)
	for s := 0; s < 10; s++ {
		full.stack(t, int64(950+s), bag, "BAG", s, "mat_a", 1)
	}
	wantResult(t, full.run(t, unequipCmd("u1", 900, "weapon", nil)), pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if full.equipSlot(t, 900) != "weapon" {
		t.Fatal("a refused unequip moved the piece")
	}
}

// Two equips of the same piece race: one succeeds, the other finds it no
// longer in the bag; a failed commit leaves nothing behind.
func TestEquipRaceAndFailedCommit(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	var wg sync.WaitGroup
	reps := make([]tx.Reply, 2)
	for i := range reps {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reps[i] = v.run(t, equipCmd("r"+strconv.Itoa(i), 900, ""))
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, r := range reps {
		if r.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
			ok++
		} else if r.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND {
			t.Fatalf("loser %s %s", r.Result.GetResult(), r.Result.GetErrorCode())
		}
	}
	if ok != 1 {
		t.Fatalf("%d equips succeeded", ok)
	}

	f := newEquipEnv(t)
	f.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	before := f.loadoutVersion(t)
	f.failAt = true
	rep := f.run(t, equipCmd("f1", 900, ""))
	f.failAt = false
	if rep.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("a failed commit answered SUCCESS")
	}
	if loc, _, s := where(t, f, 900); loc != "BAG" || s != 0 || f.loadoutVersion(t) != before {
		t.Fatalf("after a failed commit: %s %d, version %d -> %d", loc, s, before, f.loadoutVersion(t))
	}
	if n := f.int(t, `SELECT count(*) FROM item_events WHERE item_id = 900 AND event_type = 'MOVED'`); n != 0 {
		t.Fatalf("%d ledger rows after a failed commit", n)
	}
}

// The loadout read gives the worn pieces with their generation input.
func TestLoadoutRead(t *testing.T) {
	v := newEquipEnv(t)
	v.piece(t, 900, char, equip, 0, "weapon", "eq_lq_wpn_qm", "weapon", 1)
	v.piece(t, 901, char, bag, 0, "", "eq_lq_robe", "robe", 3)
	_, worn, err := itemdb.New(v.f.Pool).Loadout(context.Background(), char)
	if err != nil || len(worn) != 1 || worn[0].Item.Place.EquipSlot != "weapon" || worn[0].Equipment.ItemLevel != 1 {
		t.Fatalf("loadout %+v, %v", worn, err)
	}
	class, node, err := itemdb.New(v.f.Pool).Wearer(context.Background(), char)
	if err != nil || class != "qmj" || node != 1 {
		t.Fatalf("wearer %q %d %v", class, node, err)
	}
}
