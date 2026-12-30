package loot_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func (v *env) marked(t *testing.T, item int64) bool {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND test_marked`, item) == 1
}

// ISS-407② (总指挥 2026-12-31): a kill owned by a test account drops
// test-marked instances, and a regular character picking one up gets it
// still marked.
func TestTestAccountKillDropsAreMarked(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.exec0(t, `UPDATE accounts SET is_test = true WHERE account_id = $1`, acctA)
	v.settle(t, plan(4000, charA))
	if !v.marked(t, equipItem(4000)) || !v.marked(t, matItem(4000)) {
		t.Fatal("drops of a test account's kill are not test-marked")
	}
	v.execClk.Advance(protect)
	r := v.pick(t, pickReq(charB, "p-1", equipDrop(4000)))
	wantPick(t, r, equipDrop(4000), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if !v.marked(t, equipItem(4000)) {
		t.Error("a regular character's pickup cleared the test mark")
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE item_id = $1 AND owner_character_id = $2`, equipItem(4000), charB); n != 1 {
		t.Error("pickup did not reach B")
	}
}

// ISS-407①: a test account picking up a regular kill's drop gets it
// marked; a regular kill picked up by a regular character stays unmarked.
func TestPickupByTestAccountMarks(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.exec0(t, `UPDATE accounts SET is_test = true WHERE account_id = $1`, acctA)
	v.settle(t, plan(4001, charB))
	if v.marked(t, equipItem(4001)) || v.marked(t, matItem(4001)) {
		t.Fatal("a regular account's kill dropped marked instances")
	}
	r := v.pick(t, pickReq(charB, "p-b", matDrop(4001)))
	wantPick(t, r, matDrop(4001), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if v.marked(t, matItem(4001)) {
		t.Error("regular pickup of a regular drop is marked")
	}
	v.execClk.Advance(protect)
	r = v.pick(t, pickReq(charA, "p-a", equipDrop(4001)))
	wantPick(t, r, equipDrop(4001), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if !v.marked(t, equipItem(4001)) {
		t.Error("a test account's pickup is not marked")
	}
}

// A test account's stack pickup into its own marked stack merges, and the
// picked pieces' row is marked as well.
func TestTestAccountStackPickupMerges(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.exec0(t, `UPDATE accounts SET is_test = true WHERE account_id = $1`, acctA)
	v.settle(t, plan(4002, charA))
	v.pick(t, pickReq(charA, "p-1", matDrop(4002)))
	v.settle(t, plan(4003, charB))
	v.execClk.Advance(protect)
	r := v.pick(t, pickReq(charA, "p-2", matDrop(4003)))
	wantPick(t, r, matDrop(4003), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.int(t, `SELECT amount FROM items WHERE item_id = $1`, matItem(4002)); n != 6 {
		t.Errorf("test account's stack amount %d, want 6 (merged)", n)
	}
	if !v.marked(t, matItem(4003)) {
		t.Error("the merged ground stack's row is not marked")
	}
}
