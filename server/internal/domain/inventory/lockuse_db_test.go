package inventory_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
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
	checkLockEvents(t, v)
}

// 埋点（ISS-265）：asset.instance.locked / unlocked 各一条（重复锁定不发），BUSINESS，登记表校验通过；
// 字段 instance_id、location、quantity、request_id 与去重用的状态版本；unlocked 带解锁冷却的
// 绝对到期时刻（解锁时刻 + 30 秒）。
func checkLockEvents(t *testing.T, v *env) {
	t.Helper()
	locked, lockErrs := v.events.named("asset.instance.locked")
	unlocked, unlockErrs := v.events.named("asset.instance.unlocked")
	if len(locked) != 1 || len(unlocked) != 1 || len(lockErrs) != 0 || len(unlockErrs) != 0 {
		t.Fatalf("lock events %d/%d, refusals %v %v", len(locked), len(unlocked), lockErrs, unlockErrs)
	}
	l, u := locked[0], unlocked[0]
	for _, ev := range []telemetry.Event{l, u} {
		if f, _ := field(ev, "instance_id"); f.Str != "1001" {
			t.Errorf("%s instance_id %q", ev.Name, f.Str)
		}
		if f, _ := field(ev, "location"); f.Str != "BAG" {
			t.Errorf("%s location %q", ev.Name, f.Str)
		}
		if f, _ := field(ev, "quantity"); f.Int != 5 {
			t.Errorf("%s quantity %d", ev.Name, f.Int)
		}
		if ev.Class != telemetry.ClassBusiness || ev.Character != char {
			t.Errorf("%s class %d character %d", ev.Name, ev.Class, ev.Character)
		}
	}
	if f, _ := field(l, "request_id"); f.Str != "l1" {
		t.Errorf("locked request_id %q", f.Str)
	}
	if f, _ := field(u, "request_id"); f.Str != "u1" {
		t.Errorf("unlocked request_id %q", f.Str)
	}
	lv, _ := field(l, "state_version")
	uv, _ := field(u, "state_version")
	if lv.Int != 1 || uv.Int != 2 {
		t.Errorf("state versions %d %d, want 1 and 2", lv.Int, uv.Int)
	}
	if f, _ := field(u, "unlock_cooldown_until"); f.Int != t0.Add(unlockCooldown).UnixMilli() {
		t.Errorf("unlock_cooldown_until %d, want %d", f.Int, t0.Add(unlockCooldown).UnixMilli())
	}
	if _, has := field(l, "unlock_cooldown_until"); has {
		t.Error("locked event carries unlock_cooldown_until")
	}
}

// 堆叠也能锁定（15§6.2 锁定覆盖背包物品，item_location.lock_state 按实例 ID，堆叠与装备同一 ID
// 空间）：结果视图的 StackView.locked 为真；拆出的新堆叠保持锁定；锁定状态不同的两堆不能合并
// （否则锁定的数量合进未锁定的堆后就能丢弃），回 BAG_STACK_MISMATCH。
func TestStackLockCarries(t *testing.T) {
	v := newEnv(t)
	v.stack(t, 1001, bag, "BAG", 0, "mat_a", 5)
	v.stack(t, 1002, bag, "BAG", 1, "mat_a", 5)
	rep := v.run(t, lockCmd("l1", 1001, true))
	wantResult(t, rep, ok, none)
	locked := map[string]bool{}
	for _, s := range rep.Result.GetViews().GetStacks() {
		locked[s.GetStackId()] = s.GetLocked()
	}
	if !locked["1001"] || locked["1002"] {
		t.Errorf("view locks %v, want 1001 locked and 1002 not", locked)
	}
	wantResult(t, v.run(t, split("s1", 1001, 2, 5)), ok, none)
	if v.int(t, `SELECT count(*) FROM items WHERE container_id = $1 AND slot = 5 AND locked`, bag) != 1 {
		t.Error("the stack split off a locked stack is not locked")
	}
	wantResult(t, v.run(t, merge("m1", 1001, 1002)), reject, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH)
	wantResult(t, v.run(t, merge("m2", 1002, 1001)), reject, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1001`) != 3 || v.int(t, `SELECT amount FROM items WHERE item_id = 1002`) != 5 {
		t.Error("a refused merge changed amounts")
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
	// 任务物与 droppable=false 的模板都回 BAG_ITEM_NOT_DISCARDABLE（15§5，ISS-264）。
	wantResult(t, v.run(t, discard("d5", 1003, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_DISCARDABLE)
	v.stack(t, 1004, bag, "BAG", 2, "keep", 1)
	wantResult(t, v.run(t, discard("d7", 1004, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_DISCARDABLE)
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, source_class, root_event_id, location,
		container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES (1006, 'STACK', 'mat_c', 1, 'UNBOUND', 'NATURAL', 'drop:d1:1', 'BAG', $1, 'BAG', 0, $2, $3, $3)`, bag2, other, t0)
	wantResult(t, v.run(t, discard("d6", 1006, 1)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	if v.int(t, `SELECT sum(amount) FROM items WHERE item_id IN (1002, 1003, 1004, 1006)`) != 5 {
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
	// 暂未开放使用的模板（读条类与带冷却组的药品，等 P2-A16）：拒绝，不扣物品、不写账本。
	v.stack(t, 1004, bag, "BAG", 2, "pill_closed", 3)
	wantResult(t, v.run(t, use("u5", 1004, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1004`) != 3 ||
		v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 1004`) != 0 {
		t.Error("a closed consumable was consumed or ledgered")
	}
}

// 正式配置的归营符（P2-A16 开放）：ITEM_USE 照常扣 1 个、写一条 CONSUMED 账本，内核不管读条
// （世界只在读条完成时提交）；重复提交同一 request_id 不再扣；求援烟标仍拒绝、不扣不记。
func TestReturnTalismanUse(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.stack(t, 1001, bag, "BAG", 0, "item_return_talisman", 3)
	v.stack(t, 1002, bag, "BAG", 1, "item_help_flare", 2)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	if n := v.int(t, `SELECT amount FROM items WHERE item_id = 1001`); n != 2 {
		t.Errorf("talisman amount %d, want 2", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 1001 AND event_type = 'CONSUMED'
		AND request_id = 'rt1'`); n != 1 {
		t.Errorf("talisman CONSUMED ledger rows %d, want 1", n)
	}
	wantResult(t, v.run(t, use("hf1", 1002, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	if v.int(t, `SELECT amount FROM items WHERE item_id = 1002`) != 2 ||
		v.int(t, `SELECT count(*) FROM item_events WHERE item_id = 1002`) != 0 {
		t.Error("the help flare was consumed or ledgered")
	}
}
