package inventory_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
)

// P2-D09 workshop equipment part (tests first): GM_EQUIP_ITEM is the GM's
// equip of a piece in a test character's bag. It runs the ITEM_EQUIP
// handler itself after the test-account check, so the move, the swap and
// the refusals are the formal ones, and every event of the command carries
// the test mark.

func newGMEquipEnv(t *testing.T, test bool) *env {
	t.Helper()
	b := bind.Bind(formalSnapshot(t))
	if err := b.Err(bind.Item); err != nil {
		t.Fatal(err)
	}
	var v *env
	v = newEnvWith(t, testStacks{}, func(reg *tx.Registry) error {
		if err := inventory.RegisterEquip(reg, inventory.Deps{}, b.Item.Params); err != nil {
			return err
		}
		return inventory.RegisterGMEquip(reg, inventory.Deps{Tests: lazyTests{&v}}, b.Item.Params)
	})
	v.exec(t, `UPDATE accounts SET is_test = $1 WHERE account_id = $2`, test, acct)
	return v
}

// lazyTests reads the test mark through the env built after the registry.
type lazyTests struct{ v **env }

func (l lazyTests) IsTestAccount(ctx context.Context, account int64) (bool, error) {
	return accountdb.New((*l.v).f.Pool).IsTestAccount(ctx, account)
}

func (v *env) gmEquip(t *testing.T, req string, item int64, slot string) tx.Reply {
	t.Helper()
	cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_GM_EQUIP_ITEM, req,
		&pb.GmEquipItem{InstanceId: strconv.FormatInt(item, 10), EquipSlot: slot, Operator: "planner-a"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	cmd.TargetIDs = []int64{item}
	return v.e.Execute(context.Background(), cmd)
}

// A test character's bag piece goes on as ITEM_EQUIP would put it; the
// moved and equipped events are test-marked (the piece itself is a natural
// one); the same request again answers the stored result and moves nothing.
func TestGMEquipTestAccount(t *testing.T) {
	v := newGMEquipEnv(t, true)
	v.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	before := v.loadoutVersion(t)
	rep := v.gmEquip(t, "g1", 900, "")
	wantResult(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if loc, _, _ := where(t, v, 900); loc != "EQUIPPED" || v.equipSlot(t, 900) != "weapon" {
		t.Fatalf("piece at %s %q", loc, v.equipSlot(t, 900))
	}
	if after := v.loadoutVersion(t); after <= before {
		t.Fatalf("loadout version %d -> %d", before, after)
	}
	evs, refused := v.events.named(inventory.EventEquipped)
	if len(evs) != 1 || len(refused) != 0 || !evs[0].TestMarked {
		t.Fatalf("equipped events %+v, refused %v", evs, refused)
	}
	moved, movedRefused := v.events.named("asset.instance.moved")
	if len(moved) == 0 || len(movedRefused) != 0 {
		t.Fatalf("moved events %d, refused %v", len(moved), movedRefused)
	}
	for _, ev := range moved {
		if !ev.TestMarked {
			t.Errorf("moved event not test-marked: %+v", ev)
		}
	}
	again := v.gmEquip(t, "g1", 900, "")
	wantResult(t, again, pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if !again.Replayed {
		t.Error("resend not answered from the stored result")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 900 AND event_type = 'MOVED'`); n != 1 {
		t.Fatalf("%d MOVED rows after a resend", n)
	}
}

// A formal account's character is refused GM_NOT_TEST_ACCOUNT and nothing
// moves.
func TestGMEquipFormalAccountRefused(t *testing.T) {
	v := newGMEquipEnv(t, false)
	v.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	wantResult(t, v.gmEquip(t, "g1", 900, ""), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT)
	if loc, _, slot := where(t, v, 900); loc != "BAG" || slot != 0 {
		t.Fatalf("piece moved to %s %d", loc, slot)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 900`); n != 0 {
		t.Fatalf("%d item events for a refused equip", n)
	}
	if evs, _ := v.events.named(inventory.EventEquipped); len(evs) != 0 {
		t.Fatalf("equipped events %+v", evs)
	}
}

// The formal handler's refusals: a stack is EQUIP_SLOT_MISMATCH; a piece in
// the warehouse, another character's piece and a missing item are
// ASSET_NOT_FOUND; a slot of another part is EQUIP_SLOT_MISMATCH.
func TestGMEquipRefusals(t *testing.T) {
	v := newGMEquipEnv(t, true)
	v.stack(t, 950, bag, "BAG", 1, "mat_a", 3)
	v.piece(t, 900, char, bag, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	v.piece(t, 901, other, bag2, 0, "", "eq_lq_wpn_qm", "weapon", 1)
	v.piece(t, 902, char, bag, 2, "", "eq_lq_wpn_qm", "weapon", 1)
	v.exec(t, `UPDATE items SET location = 'CHAR_WAREHOUSE', container_id = $1, container_kind = 'CHAR_WAREHOUSE'
		WHERE item_id = 902`, wh)
	for name, c := range map[string]struct {
		item int64
		slot string
		code pb.ErrorCode
	}{
		"stack":           {950, "", pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH},
		"warehouse":       {902, "", pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
		"other character": {901, "", pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
		"missing":         {999, "", pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
		"wrong slot":      {900, "ring_1", pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH},
	} {
		rep := v.gmEquip(t, "r-"+name, c.item, c.slot)
		if rep.Result.GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED || rep.Result.GetErrorCode() != c.code {
			t.Errorf("%s: %s %s, want %s", name, rep.Result.GetResult(), rep.Result.GetErrorCode(), c.code)
		}
	}
	if loc, _, _ := where(t, v, 900); loc != "BAG" {
		t.Fatalf("piece 900 at %s after refusals", loc)
	}
}
