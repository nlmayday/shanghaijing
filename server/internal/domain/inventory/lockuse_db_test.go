package inventory_test

import (
	"strconv"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func lockCmd(req string, item int64, lock bool) *pb.AssetCommand {
	s := strconv.FormatInt(item, 10)
	if lock {
		return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_LOCK, TargetIds: []string{s},
			Body: &pb.AssetCommand_ItemLock{ItemLock: &pb.ItemLock{ItemId: s}}}
	}
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_UNLOCK, TargetIds: []string{s},
		Body: &pb.AssetCommand_ItemUnlock{ItemUnlock: &pb.ItemUnlock{ItemId: s}}}
}

func discard(req string, item, amount int64, extra ...int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_DISCARD,
		TargetIds: ids(append([]int64{item}, extra...)...),
		Body:      &pb.AssetCommand_ItemDiscard{ItemDiscard: &pb.ItemDiscard{ItemId: strconv.FormatInt(item, 10), Amount: amount}}}
}

func use(req string, item, amount int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, TargetIds: ids(item),
		Body: &pb.AssetCommand_ItemUse{ItemUse: &pb.ItemUse{ItemId: strconv.FormatInt(item, 10), Amount: amount}}}
}

const unlockCooldown = 30 * time.Second

// P2-B05 锁定与解锁（15§6.2）：锁定物不能丢弃；解锁后 30 秒内不能丢弃（ASSET_UNLOCK_COOLDOWN），
// 过了冷却可以；锁定、解锁各写一条账本；重复锁定成功且不再写账本。
func TestLockUnlockAndCooldown(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	wantResult(t, v.run(t, lockCmd("l1", 1001, true)), ok, none)
	if v.int(t, `SELECT count(*) FROM items WHERE item_id = 1001 AND locked`) != 1 {
		t.Fatal("lock not stored")
	}
	wantResult(t, v.run(t, lockCmd("l2", 1001, true)), ok, none)
	wantResult(t, v.run(t, discard("d1", 1001, 0)), reject, pb.ErrorCode_ERROR_CODE_ASSET_ITEM_LOCKED)
	wantResult(t, v.run(t, lockCmd("u1", 1001, false)), ok, none)
	wantResult(t, v.run(t, discard("d2", 1001, 1)), reject, pb.ErrorCode_ERROR_CODE_ASSET_UNLOCK_COOLDOWN)
	v.clk.Advance(unlockCooldown - time.Millisecond)
	wantResult(t, v.run(t, discard("d3", 1001, 1)), reject, pb.ErrorCode_ERROR_CODE_ASSET_UNLOCK_COOLDOWN)
	v.clk.Advance(time.Millisecond)
	wantResult(t, v.run(t, discard("d4", 1001, 1)), ok, none)
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 1001 AND event_type IN ('LOCKED', 'UNLOCKED')`); n != 2 {
		t.Errorf("lock ledger rows %d, want 2", n)
	}
}

// 丢弃：只能逐件提交（多个目标参数非法）；堆叠按数量丢弃，余量留在原格，数量 0 丢整件；
// 任务物不能丢弃；别人的物品找不到；每次丢弃写 DESTROYED 账本。
func TestItemDiscard(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 1, "mat_b", 2)
	v.stack(t, 1003, quest, "QUEST_BAG", 0, "quest_x", 1)
	wantResult(t, v.run(t, discard("d1", 1001, 2)), ok, none)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 3 || v.slot(t, 1001) != 0 {
		t.Error("partial discard: want 3 left in slot 0")
	}
	wantResult(t, v.run(t, discard("d2", 1001, 0)), ok, none)
	if v.int(t, `SELECT count(*) FROM items WHERE item_id = 1001 AND location = 'DESTROYED'`) != 1 {
		t.Error("discarding amount 0 did not destroy the whole stack")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 1001 AND event_type = 'DESTROYED'`); n != 2 {
		t.Errorf("discard ledger rows %d, want 2", n)
	}
	wantResult(t, v.run(t, discard("d3", 1002, 1, 1003)), pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
		pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	wantResult(t, v.run(t, discard("d4", 1002, 3)), reject, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID)
	wantResult(t, v.run(t, discard("d5", 1003, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (1006, 'STACK', 'mat_c', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $1, 'BAG', 0, $2, $3, $3)`, bag2, other, t0)
	wantResult(t, v.run(t, discard("d6", 1006, 1)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	if v.int(t, `SELECT sum(amount) FROM items WHERE item_id IN (1002, 1003, 1006)`) != 4 {
		t.Error("refused discards changed items")
	}
}

// 使用消耗品：数量减 1（0 按 1），减到 0 时堆叠变为 CONSUMED；每次写 CONSUMED 账本；
// 不是消耗品、不在背包里的都不能使用。效果由 A 线在提交成功后施加，本命令只消耗。
func TestItemUse(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "pill", 2)
	v.stack(t, 1002, bag, "BAG", 1, "mat_a", 5)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (1003, 'STACK', 'pill', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'CHAR_WAREHOUSE', $1, 'CHAR_WAREHOUSE', 0, $2, $3, $3)`,
		wh, char, t0)
	wantResult(t, v.run(t, use("u1", 1001, 0)), ok, none)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 1 {
		t.Error("use did not take one")
	}
	wantResult(t, v.run(t, use("u2", 1001, 1)), ok, none)
	if v.int(t, `SELECT count(*) FROM items WHERE item_id = 1001 AND location = 'CONSUMED' AND slot IS NULL`) != 1 {
		t.Error("last use did not consume the stack")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 1001 AND event_type = 'CONSUMED'`); n != 2 {
		t.Errorf("use ledger rows %d, want 2", n)
	}
	wantResult(t, v.run(t, use("u3", 1002, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	wantResult(t, v.run(t, use("u4", 1003, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	if v.int(t, `SELECT sum(amount) FROM items WHERE item_id IN (1002, 1003)`) != 6 {
		t.Error("refused uses changed items")
	}
}
