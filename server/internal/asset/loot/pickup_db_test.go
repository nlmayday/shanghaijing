package loot_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func (v *env) pick(t *testing.T, r lootplan.PickupRequest) *pb.AssetCommandResult {
	t.Helper()
	res, err := v.svc.Pickup(context.Background(), r)
	if err != nil {
		t.Fatalf("pickup %+v: %v", r, err)
	}
	return res
}

func wantPick(t *testing.T, res *pb.AssetCommandResult, drop int64, want pb.AssetResult, code pb.ErrorCode) {
	t.Helper()
	if res.GetOperation() != pb.AssetOperation_ASSET_OPERATION_PICKUP || res.GetResult() != want || res.GetErrorCode() != code {
		t.Fatalf("pickup result %s %s %s, want %s %s", res.GetOperation(), res.GetResult(), res.GetErrorCode(), want, code)
	}
	ps := res.GetPickups()
	if len(ps) != 1 || ps[0].GetDropId() != strconv.FormatInt(drop, 10) || ps[0].GetResult() != want || ps[0].GetErrorCode() != code {
		t.Fatalf("pickups %v", ps)
	}
}

// inBag reports whether the result's container views list the item.
func inBag(res *pb.AssetCommandResult, item int64) bool {
	for _, c := range res.GetViews().GetContainers() {
		for _, s := range c.GetSlots() {
			if s.GetItemId() == strconv.FormatInt(item, 10) {
				return true
			}
		}
	}
	return false
}

// ITEM-001: the instance goes from the ground into the bag with its owner
// written; the drop is PICKED by that character and request; the first
// picker becomes the equipment's original owner (ISS-289).
func TestPickupMovesTheInstanceIntoTheBag(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3000, charA))
	res := v.pick(t, pickReq(charA, "p-1", equipDrop(3000)))
	wantPick(t, res, equipDrop(3000), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if !inBag(res, equipItem(3000)) {
		t.Error("bag view does not show the picked instance")
	}
	if g := res.GetGrants(); len(g) != 1 || g[0].GetRefId() != "eq_sword" || g[0].GetIconAssetId() != iconSword ||
		g[0].GetNameKey() != nameSword {
		t.Errorf("pickup grant line %v, want eq_sword with icon %s and name %s", g, iconSword, nameSword)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND location = 'BAG' AND container_id = $2
		AND owner_character_id = $3 AND location_ref_id IS NULL`, equipItem(3000), bagA, charA); n != 1 {
		t.Error("instance not in A's bag")
	}
	if n := v.int(t, `SELECT count(*) FROM ground_drops WHERE drop_id = $1 AND state = 'PICKED'
		AND picked_by_character_id = $2 AND picked_request_id = 'p-1' AND closed_at = $3`, equipDrop(3000), charA, t0); n != 1 {
		t.Error("drop not closed as PICKED")
	}
	if o := v.int(t, `SELECT original_owner_id FROM equipment_instances WHERE item_id = $1`, equipItem(3000)); o != charA {
		t.Errorf("original owner %d", o)
	}
	picked := v.events.named("loot.instance.picked")
	if len(picked) != 1 {
		t.Fatalf("picked events %d", len(picked))
	}
	if f, _ := field(picked[0], "destination"); f.Str != "BAG" {
		t.Errorf("destination %q", f.Str)
	}
	if errs := v.events.refusals(); len(errs) != 0 {
		t.Errorf("events refused: %v", errs)
	}
}

// A retry returns the stored success; anyone else is told the drop was
// taken (LOOT_ALREADY_PICKED) without learning who has it; the picker's
// own new request gets the same code with its bag (the owner summary).
func TestPickupRetryAndAlreadyPicked(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3001, 0))
	first := v.pick(t, pickReq(charA, "p-1", matDrop(3001)))
	wantPick(t, first, matDrop(3001), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if g := first.GetGrants(); len(g) != 1 || g[0].GetRefId() != "mat_a" || g[0].GetIconAssetId() != iconMatA ||
		g[0].GetNameKey() != nameMatA {
		t.Errorf("pickup grant line %v, want mat_a with icon %s and name %s", g, iconMatA, nameMatA)
	}
	again := v.pick(t, pickReq(charA, "p-1", matDrop(3001)))
	wantPick(t, again, matDrop(3001), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if again.GetCommittedAtUnixMs() != first.GetCommittedAtUnixMs() || again.GetRootEventId() != first.GetRootEventId() {
		t.Error("retry is not the stored result")
	}
	other := v.pick(t, pickReq(charB, "p-9", matDrop(3001)))
	wantPick(t, other, matDrop(3001), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED)
	if inBag(other, matItem(3001)) || len(other.GetViews().GetContainers()) != 0 {
		t.Error("another character learns where the instance went")
	}
	own := v.pick(t, pickReq(charA, "p-2", matDrop(3001)))
	wantPick(t, own, matDrop(3001), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED)
	if !inBag(own, matItem(3001)) {
		t.Error("the picker's own retry does not carry its bag")
	}
	if n := len(v.events.named("loot.instance.picked")); n != 1 {
		t.Errorf("picked events %d, want 1", n)
	}
	missing := v.pick(t, pickReq(charA, "p-3", 999_999))
	wantPick(t, missing, 999_999, pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND)
}

// Protection: before protected_until (at commit time) only the owner may
// pick; afterwards anyone may, though the row still says PROTECTED.
func TestPickupProtection(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3002, charA))
	r := v.pick(t, pickReq(charB, "p-1", equipDrop(3002)))
	wantPick(t, r, equipDrop(3002), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED)
	v.execClk.Advance(protect)
	r = v.pick(t, pickReq(charB, "p-2", equipDrop(3002)))
	wantPick(t, r, equipDrop(3002), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if o := v.int(t, `SELECT owner_character_id FROM items WHERE item_id = $1`, equipItem(3002)); o != charB {
		t.Errorf("owner %d", o)
	}
	v.execClk.Advance(ttl)
	r = v.pick(t, pickReq(charA, "p-3", matDrop(3002)))
	wantPick(t, r, matDrop(3002), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED)
}

// ITEM-001: two characters picking the same drop at once: exactly one
// succeeds, the other is told it was taken.
func TestPickupConcurrentOnlyOneWins(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	// At most bagCap rounds: each round puts one equipment instance in the
	// winner's bag, so a character that won every earlier round must still
	// have a free slot. With more rounds than slots, a full bag answered
	// BAG_FULL instead of LOOT_ALREADY_PICKED and the test failed although
	// exactly one character got the drop.
	for round := range bagCap {
		d := uint64(3100 + round)
		v.settle(t, plan(d, 0))
		var wg sync.WaitGroup
		res := make([]*pb.AssetCommandResult, 2)
		for i, c := range []int64{charA, charB} {
			wg.Go(func() { res[i] = v.pick(t, pickReq(c, "race-"+strconv.Itoa(round), equipDrop(d))) })
		}
		wg.Wait()
		wins, taken := 0, 0
		for _, r := range res {
			switch {
			case r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS:
				wins++
			case r.GetErrorCode() == pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED:
				taken++
			}
		}
		if wins != 1 || taken != 1 {
			t.Fatalf("round %d: %v / %v", round, res[0], res[1])
		}
		if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND location = 'BAG'`, equipItem(d)); n != 1 {
			t.Fatalf("round %d: instance not in exactly one bag", round)
		}
	}
}

// A full bag losing a race (总指挥 2026-12-15): A's bag is full and B's has
// room. A first gets BAG_FULL and the drop stays on the ground; B then takes
// it. Racing again on a fresh drop, B always wins and A gets BAG_FULL or
// LOOT_ALREADY_PICKED by commit order. Each instance enters exactly one bag
// with exactly one PICKUP ledger row.
func TestPickupFullBagLosesToFreeBag(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.fillBag(t, 0)
	v.settle(t, plan(3200, 0))
	wantPick(t, v.pick(t, pickReq(charA, "full-a", equipDrop(3200))), equipDrop(3200),
		pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.int(t, `SELECT count(*) FROM items i JOIN ground_drops g ON g.item_id = i.item_id
		WHERE i.item_id = $1 AND i.location = 'GROUND' AND g.state IN ('PUBLIC', 'PROTECTED')`, equipItem(3200)); n != 1 {
		t.Fatal("the drop left the ground on BAG_FULL")
	}
	wantPick(t, v.pick(t, pickReq(charB, "free-b", equipDrop(3200))), equipDrop(3200),
		pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.settle(t, plan(3201, 0))
	res := make([]*pb.AssetCommandResult, 2)
	var wg sync.WaitGroup
	for i, c := range []int64{charA, charB} {
		wg.Go(func() { res[i] = v.pick(t, pickReq(c, "race-full-"+strconv.Itoa(i), equipDrop(3201))) })
	}
	wg.Wait()
	if a := res[0].GetErrorCode(); a != pb.ErrorCode_ERROR_CODE_BAG_FULL && a != pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED {
		t.Fatalf("full bag got %v", res[0])
	}
	if res[1].GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("free bag got %v", res[1])
	}
	for _, d := range []uint64{3200, 3201} {
		if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND location = 'BAG' AND container_id = $2`,
			equipItem(d), bagB); n != 1 {
			t.Errorf("drop %d: instance not in B's bag", d)
		}
		if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = $1 AND business_type = 'PICKUP'`,
			equipItem(d)); n != 1 {
			t.Errorf("drop %d: %d PICKUP ledger rows, want 1", d, n)
		}
	}
}

// BAG_FULL: no slot and no stack takes it; the instance stays on the
// ground and the drop stays live. A stack of the same kind with room takes
// a material even when the bag is full (ISS-293: instance.Merge, the ground
// stack is consumed, no merged_in).
func TestPickupBagFull(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3003, charA))
	v.settle(t, plan(3004, charA))
	v.fillBag(t, 0)
	r := v.pick(t, pickReq(charA, "p-1", equipDrop(3003)))
	wantPick(t, r, equipDrop(3003), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.int(t, `SELECT count(*) FROM items i JOIN ground_drops g ON g.item_id = i.item_id
		WHERE i.item_id = $1 AND i.location = 'GROUND' AND g.state = 'PROTECTED'`, equipItem(3003)); n != 1 {
		t.Fatal("instance left the ground on BAG_FULL")
	}
	// Free one slot, pick the first material there, refill: the second
	// material merges into that stack.
	v.exec0(t, `DELETE FROM items WHERE item_id = 9003`)
	wantPick(t, v.pick(t, pickReq(charA, "p-2", matDrop(3003))), matDrop(3003), pb.AssetResult_ASSET_RESULT_SUCCESS,
		pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	r = v.pick(t, pickReq(charA, "p-3", matDrop(3004)))
	wantPick(t, r, matDrop(3004), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if a := v.int(t, `SELECT amount FROM items WHERE item_id = $1 AND location = 'BAG'`, matItem(3003)); a != 6 {
		t.Errorf("merged stack %d, want 6", a)
	}
	if l := v.str(t, `SELECT location FROM items WHERE item_id = $1`, matItem(3004)); l != "CONSUMED" {
		t.Errorf("ground stack %s after merge", l)
	}
	if n := len(v.events.named("asset.instance.merged_in")); n != 0 {
		t.Errorf("merged_in events %d, want 0 (ISS-293)", n)
	}
	if s := v.str(t, `SELECT state FROM ground_drops WHERE drop_id = $1`, matDrop(3004)); s != "PICKED" {
		t.Errorf("merged drop state %s", s)
	}
}

// A pickup whose commit fails leaves the instance on the ground and the
// drop live; the resend succeeds.
func TestPickupFailedCommitLeavesNothing(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3005, charA))
	v.failCmd = true
	r := v.pick(t, pickReq(charA, "p-1", equipDrop(3005)))
	if r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("failed commit answered SUCCESS")
	}
	if n := v.int(t, `SELECT count(*) FROM items i JOIN ground_drops g ON g.item_id = i.item_id
		WHERE i.item_id = $1 AND i.location = 'GROUND' AND g.state = 'PROTECTED'`, equipItem(3005)); n != 1 {
		t.Fatal("failed pickup changed the drop")
	}
	if n := v.int(t, `SELECT count(*) FROM equipment_instances WHERE item_id = $1 AND original_owner_id IS NULL`,
		equipItem(3005)); n != 1 {
		t.Fatal("failed pickup wrote the original owner")
	}
	v.failCmd = false
	wantPick(t, v.pick(t, pickReq(charA, "p-1", equipDrop(3005))), equipDrop(3005), pb.AssetResult_ASSET_RESULT_SUCCESS,
		pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
}

// P2-B13: the pickup hook (collect objectives) sees each committed pickup
// inside the transaction with the template and the amount picked; its
// events go out with the commit; a failing hook rolls the pickup back; a
// failed commit emits nothing of it.
func TestPickupHookSeesTheCommittedPickup(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(3006, charA))
	base := len(v.events.named(hookEvent)) // the kill hook's
	v.failCmd = true
	v.pick(t, pickReq(charA, "p-0", matDrop(3006)))
	v.failCmd = false
	if n := len(v.events.named(hookEvent)) - base; n != 0 {
		t.Fatalf("%d hook events for a failed commit", n)
	}
	v.pickHook.fail = errors.New("hook down")
	if r := v.pick(t, pickReq(charA, "p-1", matDrop(3006))); r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal("pickup committed through a failing hook")
	}
	v.pickHook.fail = nil
	wantPick(t, v.pick(t, pickReq(charA, "p-2", matDrop(3006))), matDrop(3006), pb.AssetResult_ASSET_RESULT_SUCCESS,
		pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	// Calls: p-0 (its commit failed afterwards) and p-2; the failing p-1 is not recorded.
	calls := v.pickHook.seen()
	last := calls[len(calls)-1]
	if len(calls) != 2 || last.Character != charA || last.TemplateID != "mat_a" || last.Amount != 3 ||
		last.RootEventID == "" || last.RequestID != "p-2" {
		t.Fatalf("hook calls %+v", calls)
	}
	if n := len(v.events.named(hookEvent)) - base; n != 1 {
		t.Fatalf("%d hook events, want 1", n)
	}
}

// A character without an account is a definite refusal, nothing submitted.
func TestPickupUnknownCharacter(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	_, err := v.svc.Pickup(context.Background(), pickReq(77, "p-1", 1))
	var r *loot.Refusal
	if !errors.As(err, &r) || r.Code != pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND {
		t.Fatalf("err %v", err)
	}
}
