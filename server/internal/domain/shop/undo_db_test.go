package shop_test

import (
	"strconv"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 误购撤销（24§8.1）：规定时间内、未使用、未拆分、未合并、未转移时原价撤销一次，限购额度恢复，
// 与原购买成对冲正（钱包冲正分录引用原分录，实例销毁）。
func TestUndoRefundsAndRestoresLimit(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_ref", 1, 2, 200)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	item := v.orderItems(t, "b1")[0]
	if sv := v.view(t, "svc_kl_shop"); len(sv.GetRecentPurchases()) != 1 || !sv.GetRecentPurchases()[0].GetUndoable() ||
		sv.GetRecentPurchases()[0].GetUndoUntilUnixMs() != t0.Add(5*time.Minute).UnixMilli() {
		t.Errorf("recent purchases %v", sv.GetRecentPurchases())
	}
	v.clk.Advance(4 * time.Minute)
	res := v.run(t, undo("u1", "b1"))
	wantResult(t, res, success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if got := v.balance(t); got != 1000 {
		t.Errorf("balance %d, want 1000", got)
	}
	if got := v.purchased(t, "o_kl_ref"); got != 0 {
		t.Errorf("purchased %d after undo, want 0", got)
	}
	if n := v.count(t, `SELECT count(*) FROM items WHERE item_id = $1 AND location = 'DESTROYED'`, item); n != 1 {
		t.Errorf("item not destroyed")
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries r JOIN wallet_entries o ON r.reverses_entry_id = o.entry_id
		WHERE o.business_type = 'SHOP_BUY' AND o.request_id = 'b1' AND r.direction = 'CREDIT' AND r.amount = 200
		AND r.source_class = 'SINK' AND r.sink_subclass = 'NPC_SHOP' AND r.request_id = 'u1'`); n != 1 {
		t.Errorf("paired reversal entries %d, want 1 (ISS-300①: SINK/NPC_SHOP reversing the b1 debit)", n)
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE source_class = 'STORE'`); n != 0 {
		t.Errorf("%d STORE wallet entries, want none (ISS-300①: the refund is no new output)", n)
	}
	if n := v.count(t, `SELECT count(*) FROM shop_orders WHERE request_id = 'b1' AND state = 'UNDONE' AND undo_request_id = 'u1'`); n != 1 {
		t.Errorf("order not undone")
	}
	if ids := res.GetViews().GetRemovedItemIds(); len(ids) != 1 || ids[0] != strconv.FormatInt(item, 10) {
		t.Errorf("removed ids %v", ids)
	}
	// 同一撤销请求重放返回原结果；另一个撤销请求被拒（只撤销一次）。
	wantResult(t, v.run(t, undo("u1", "b1")), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, undo("u2", "b1")), rejected, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE)
	if got := v.balance(t); got != 1000 {
		t.Errorf("balance %d after replays, want 1000", got)
	}
	// 额度恢复：可以再买满 5 份。
	wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_ref", 1, 5, 500)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
}

func TestUndoRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		after func(t *testing.T, v *env, item int64)
		code  pb.ErrorCode
	}{
		{"expired", func(t *testing.T, v *env, _ int64) { v.clk.Advance(5 * time.Minute) }, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_EXPIRED},
		{"split", func(t *testing.T, v *env, item int64) {
			wantResult(t, v.run(t, splitCmd("s", item, 1, 3)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		}, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE},
		{"split and merged back", func(t *testing.T, v *env, item int64) {
			wantResult(t, v.run(t, splitCmd("s", item, 1, 3)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
			piece := v.count(t, `SELECT item_id FROM items WHERE container_id = $1 AND slot = 3`, bag)
			wantResult(t, v.run(t, mergeCmd("m", piece, item)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		}, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE},
		{"used", func(t *testing.T, v *env, item int64) {
			wantResult(t, v.run(t, useCmd("use", item)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		}, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE},
		{"locked", func(t *testing.T, v *env, item int64) {
			wantResult(t, v.run(t, lockCmd("lock", item)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		}, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE},
		{"another purchase merged into it", func(t *testing.T, v *env, _ int64) {
			wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_hp2", 1, 1, 15)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		}, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE},
		{"unknown purchase", func(t *testing.T, v *env, _ int64) {}, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := newEnv(t, 1000)
			wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_hp2", 1, 2, 30)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
			c.after(t, v, v.orderItems(t, "b1")[0])
			target := "b1"
			if c.name == "unknown purchase" {
				target = "nope"
			}
			before := v.balance(t)
			counted := v.purchased(t, "o_kl_hp2")
			wantResult(t, v.run(t, undo("u1", target)), rejected, c.code)
			if got := v.balance(t); got != before {
				t.Errorf("balance %d, want %d", got, before)
			}
			if got := v.purchased(t, "o_kl_hp2"); got != counted {
				t.Errorf("purchased %d, want %d", got, counted)
			}
			if n := v.count(t, `SELECT count(*) FROM shop_orders WHERE state = 'UNDONE'`); n != 0 {
				t.Errorf("undone orders %d", n)
			}
		})
	}
}

// A purchase merged into an existing stack never supports the quick undo.
func TestUndoOfMergedPurchase(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	wantResult(t, v.run(t, buy("b1", "svc_kl_shop", "o_kl_hp2", 1, 2, 30)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, buy("b2", "svc_kl_shop", "o_kl_hp2", 1, 1, 15)), success, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	wantResult(t, v.run(t, undo("u2", "b2")), rejected, pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE)
	sv := v.view(t, "svc_kl_shop")
	for _, r := range sv.GetRecentPurchases() {
		if r.GetUndoable() || r.GetUndoBlockErrorCode() != pb.ErrorCode_ERROR_CODE_SHOP_UNDO_NOT_ELIGIBLE {
			t.Errorf("record %v still undoable", r)
		}
	}
}

func ids(xs ...int64) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = strconv.FormatInt(x, 10)
	}
	return out
}

func splitCmd(req string, item, amount int64, slot uint32) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_STACK_SPLIT, TargetIds: ids(item),
		Body: &pb.AssetCommand_StackSplit{StackSplit: &pb.StackSplit{StackId: strconv.FormatInt(item, 10), Amount: amount,
			ToContainer: pb.ContainerKind_CONTAINER_KIND_BAG, ToSlot: slot}}}
}

func mergeCmd(req string, from, into int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_STACK_MERGE, TargetIds: ids(from, into),
		Body: &pb.AssetCommand_StackMerge{StackMerge: &pb.StackMerge{FromStackId: strconv.FormatInt(from, 10),
			IntoStackId: strconv.FormatInt(into, 10)}}}
}

func useCmd(req string, item int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, TargetIds: ids(item),
		Body: &pb.AssetCommand_ItemUse{ItemUse: &pb.ItemUse{ItemId: strconv.FormatInt(item, 10), Amount: 1}}}
}

func lockCmd(req string, item int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_LOCK, TargetIds: ids(item),
		Body: &pb.AssetCommand_ItemLock{ItemLock: &pb.ItemLock{ItemId: strconv.FormatInt(item, 10)}}}
}
