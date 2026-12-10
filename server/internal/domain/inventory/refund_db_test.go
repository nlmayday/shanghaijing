package inventory_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// refund runs the server-built ITEM_USE_REFUND of the character's use.
func (v *env) refund(t *testing.T, actor int64, useRequestID string) tx.Reply {
	t.Helper()
	return v.refundFor(t, actor, useRequestID, pb.RefundReason_REFUND_REASON_RELOCATE_FAILED)
}

// refundFor submits the refund of useRequestID with a reason.
func (v *env) refundFor(t *testing.T, actor int64, useRequestID string, reason pb.RefundReason) tx.Reply {
	t.Helper()
	cmd, err := inventory.NewUseRefundCommand(actor, acct, useRequestID, reason, t0)
	if err != nil {
		t.Fatal(err)
	}
	return v.e.Execute(context.Background(), cmd)
}

// boundTestStack inserts a character-bound, test-marked (source TEST) stack.
func (v *env) boundTestStack(t *testing.T, itemID int64, slot int, template string, amount int64) {
	t.Helper()
	v.exec(t, `INSERT INTO items (item_id, kind, template_id, amount, binding, bound_owner_id, source_class,
		source_event_id, root_event_id, location, container_id, container_kind, slot, owner_character_id, created_at, updated_at)
		VALUES ($1, 'STACK', $2, $3, 'CHARACTER', $4, 'TEST', 'test:g1', 'test:g1', 'BAG', $5, 'BAG', $6, $4, $7, $7)`,
		itemID, template, amount, char, bag, slot, t0)
}

// ISS-275① 归营符消耗后位置事务失败：退还 1 张。新实例沿用原那一份的绑定与来源（测试标记随之
// 保留），根事件 compensation:<原 request_id>，账本一条 CREATED（派生的 request_id、业务类型
// ITEM_USE_REFUND）；重复退还返回原结果，不再多给、不再记账。ISS-277 起退还先并堆：这里用掉的是
// 那一堆的最后一张，旁边那堆不绑定、非测试来源，并不进，所以走新建。
func TestReturnTalismanRefund(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.boundTestStack(t, 1001, 0, "item_return_talisman", 1)
	v.stack(t, 1002, bag, "BAG", 1, "item_return_talisman", 2)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	first := v.refund(t, char, "rt1")
	wantResult(t, first, ok, none)
	again := v.refund(t, char, "rt1")
	wantResult(t, again, ok, none)
	if !again.Replayed || again.Result.GetRootEventId() != first.Result.GetRootEventId() {
		t.Error("a repeated refund was not the stored result")
	}
	if n := v.int(t, `SELECT sum(amount) FROM items WHERE template_id = 'item_return_talisman' AND location = 'BAG'`); n != 3 {
		t.Errorf("talismans in the bag %d, want 3", n)
	}
	q := `SELECT count(*) FROM items WHERE item_id <> 1001 AND template_id = 'item_return_talisman' AND amount = 1
		AND location = 'BAG' AND binding = 'CHARACTER' AND bound_owner_id = $1 AND source_class = 'TEST' AND test_marked
		AND source_event_id = 'test:g1' AND root_event_id = 'compensation:rt1'`
	if v.int(t, q, char) != 1 {
		t.Error("refunded instance lost its binding, source or test mark, or has another root event")
	}
	q = `SELECT count(*) FROM item_events e JOIN items i USING (item_id) WHERE i.root_event_id = 'compensation:rt1'
		AND e.event_type = 'CREATED' AND e.request_id = $1 AND e.root_event_id = 'compensation:rt1'
		AND e.business_type = 'ITEM_USE_REFUND' AND e.amount_after = 1`
	if v.int(t, q, inventory.RefundRequestID("rt1")) != 1 {
		t.Error("want one CREATED ledger row of the refund")
	}
}

// 用掉最后一张（堆叠变 CONSUMED）后退还：腾出的格放回 1 张。
func TestReturnTalismanRefundLastOne(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.boundTestStack(t, 1001, 0, "item_return_talisman", 1)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = 'item_return_talisman' AND location = 'BAG'
		AND amount = 1`); n != 1 {
		t.Errorf("live talismans %d, want 1", n)
	}
}

// 拒绝：使用被拒（求援烟标）、请求不是 ITEM_USE 回 ASSET_NOT_FOUND；没有这次使用、别的角色的
// 使用回可重试（ISS-284）；药品这类非读条位置转移的消耗回 BAG_ITEM_NOT_USABLE；都不给物品、不记账。
// 退还命令的 request_id 不是派生值时参数非法。
func TestUseRefundRefusals(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.stack(t, 1001, bag, "BAG", 0, "item_help_flare", 2)
	v.stack(t, 1002, bag, "BAG", 1, "item_hp_potion_t1", 2)
	v.stack(t, 1003, bag, "BAG", 2, "item_return_talisman", 2)
	wantResult(t, v.run(t, use("hf1", 1001, 1)), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	wantResult(t, v.run(t, use("hp1", 1002, 1)), ok, none)
	wantResult(t, v.run(t, discard("d1", 1003, 1)), ok, none)
	wantResult(t, v.run(t, use("rt1", 1003, 1)), ok, none)
	before := v.int(t, `SELECT count(*) FROM item_events`)
	for _, req := range []string{"hf1", "d1"} {
		wantResult(t, v.refund(t, char, req), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	}
	// ISS-284 a)：没有这次使用、别的角色的使用，在本角色名下都查不到原使用的结果，可能还没提交：
	// 回可重试，不存结果（原先是 ASSET_NOT_FOUND）。
	wantResult(t, v.refund(t, char, "nope"), pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE,
		pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN)
	wantResult(t, v.refund(t, other, "rt1"), pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE,
		pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN)
	wantResult(t, v.refund(t, char, "hp1"), reject, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	forged, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND,
		"refund-rt1", &pb.ItemUseRefund{UseRequestId: "rt1"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, v.e.Execute(context.Background(), forged), pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
		pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	if n := v.int(t, `SELECT count(*) FROM item_events`); n != before {
		t.Errorf("refused refunds wrote %d ledger rows", n-before)
	}
}

// 背包并不进也没有空格时退还被拒（BAG_FULL），不给物品、不改别的堆叠。ISS-277 起退还先并堆，
// 所以这里用掉的是原堆的最后一张，腾出的格随后被一堆绑定、测试来源（属性不同，并不进）的符占上。
func TestUseRefundBagFull(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.stack(t, 1001, bag, "BAG", 0, "item_return_talisman", 1)
	for i := int64(1); i < 10; i++ {
		v.stack(t, 1001+i, bag, "BAG", int(i), "mat_ref_lq", 1)
	}
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	v.boundTestStack(t, 1100, 0, "item_return_talisman", 1)
	wantResult(t, v.refund(t, char, "rt1"), reject, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	if n := v.int(t, `SELECT sum(amount) FROM items WHERE template_id = 'item_return_talisman' AND location = 'BAG'`); n != 1 {
		t.Errorf("talismans %d after a refused refund, want 1", n)
	}
}
