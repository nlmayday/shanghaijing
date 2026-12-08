package inventory_test

import (
	"strconv"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func merge(req string, from, into int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_STACK_MERGE,
		TargetIds: ids(from, into), Body: &pb.AssetCommand_StackMerge{StackMerge: &pb.StackMerge{
			FromStackId: strconv.FormatInt(from, 10), IntoStackId: strconv.FormatInt(into, 10)}}}
}

// P2-B05 合并：同模板、同绑定、同来源类别才合并；超出单格上限的部分留在源堆叠（asset_commands.proto
// StackMerge）；整个并入时源堆叠变为 CONSUMED；总量守恒，两行各一条 MERGED 账本；重放不再合并；
// 不同模板、目标已满、别人的堆叠各自被拒且不变。
func TestStackMerge(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 1, "mat_a", 996)
	v.stack(t, 1003, bag, "BAG", 2, "mat_b", 3)
	v.stack(t, 1004, bag, "BAG", 3, "mat_b", 2)
	v.stack(t, 1005, bag, "BAG", 4, "mat_c", 1)

	rep := v.run(t, merge("g1", 1001, 1002))
	wantResult(t, rep, ok, none)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1002`) != 999 || v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 2 ||
		v.slot(t, 1001) != 0 {
		t.Error("partial merge: want 999 in the target and 2 left in the source slot")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE event_type = 'MERGED' AND request_id = 'g1'`); n != 2 {
		t.Errorf("merge ledger rows %d, want 2", n)
	}
	if again := v.run(t, merge("g1", 1001, 1002)); !again.Replayed {
		t.Error("merge replay executed again")
	}

	wantResult(t, v.run(t, merge("g2", 1003, 1004)), ok, none)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1004`) != 5 ||
		v.int(t, `SELECT count(*) FROM items WHERE item_id = 1003 AND location = 'CONSUMED' AND slot IS NULL`) != 1 {
		t.Error("full merge: want 5 in the target and the source consumed")
	}
	if v.int(t, `SELECT sum(amount) FROM items WHERE template_id = 'mat_a'`) != 1001 {
		t.Error("merge did not conserve the total")
	}

	wantResult(t, v.run(t, merge("g3", 1005, 1004)), reject, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH)
	wantResult(t, v.run(t, merge("g4", 1001, 1002)), reject, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID) // target full
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (1006, 'STACK', 'mat_c', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $1, 'BAG', 0, $2, $3, $3)`, bag2, other, t0)
	wantResult(t, v.run(t, merge("g5", 1006, 1005)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1005`) != 1 || v.int(t, `SELECT amount FROM items WHERE item_id = 1006`) != 1 {
		t.Error("refused merges changed stacks")
	}
}
