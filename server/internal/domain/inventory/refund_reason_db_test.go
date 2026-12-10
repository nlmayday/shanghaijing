package inventory_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// reasonRows counts the refund's ledger rows of useRequestID with the given reason.
func (v *env) reasonRows(t *testing.T, useRequestID, reason string) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM item_events WHERE request_id = $1 AND reason = $2`,
		inventory.RefundRequestID(useRequestID), reason)
}

// ISS-275① 补充：退还的账本行带原因（item_events.reason，短名 DEATH 等）。新建一份（CREATED）与并入
// 已有堆（MERGED_IN）两条路径都写；非退还的账本行没有原因。
func TestRefundLedgerCarriesReason(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 3, "CHARACTER", "TEST", false)
	// 1002 is unbound and naturally sourced, so its refund cannot merge into
	// 1001 and, being the last piece, takes the CREATED path.
	v.stack(t, 1002, bag, "BAG", 1, "item_return_talisman", 1)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.run(t, use("rt2", 1002, 1)), ok, none)
	wantResult(t, v.refundFor(t, char, "rt1", pb.RefundReason_REFUND_REASON_DEATH), ok, none)
	wantResult(t, v.refundFor(t, char, "rt2", pb.RefundReason_REFUND_REASON_CAMP_UNAVAILABLE), ok, none)
	if v.reasonRows(t, "rt1", "DEATH") != 1 || v.mergedIn(t, 1001, "rt1", 2, 3) != 1 {
		t.Error("want the MERGED_IN row of rt1 with reason DEATH")
	}
	q := `SELECT count(*) FROM item_events WHERE request_id = $1 AND event_type = 'CREATED' AND reason = 'CAMP_UNAVAILABLE'`
	if v.int(t, q, inventory.RefundRequestID("rt2")) != 1 {
		t.Error("want the CREATED row of rt2 with reason CAMP_UNAVAILABLE")
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE request_id IN ('rt1', 'rt2') AND reason IS NOT NULL`); n != 0 {
		t.Errorf("%d use rows carry a reason, want none", n)
	}
}

// 幂等以 request_id 为准：同一次使用换一个原因再退还，返回第一次的存储结果（不是 REQUEST_ID_REUSED），
// 不再给、不再记账，账本保留第一次的原因。
func TestRefundReplayWithOtherReason(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 3, "CHARACTER", "TEST", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	first := v.refundFor(t, char, "rt1", pb.RefundReason_REFUND_REASON_LEFT_MAP)
	wantResult(t, first, ok, none)
	again := v.refundFor(t, char, "rt1", pb.RefundReason_REFUND_REASON_DEATH)
	wantResult(t, again, ok, none)
	if !again.Replayed || again.Result.GetRootEventId() != first.Result.GetRootEventId() {
		t.Error("a refund with another reason was not the stored result")
	}
	if a := v.amount(t, 1001); a != 3 {
		t.Errorf("amount %d, want 3 (refunded once)", a)
	}
	if v.reasonRows(t, "rt1", "LEFT_MAP") != 1 || v.reasonRows(t, "rt1", "DEATH") != 0 {
		t.Error("the ledger lost the first reason or recorded the second")
	}
}

// 处理器自己也查原因：绕过组装函数、派生 request_id 正确但原因未指定或未知的退还命令参数非法，
// 不给、不记账。
func TestRefundHandlerRejectsUnspecifiedReason(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 3, "CHARACTER", "TEST", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	before := v.int(t, `SELECT count(*) FROM item_events`)
	for i, r := range []pb.RefundReason{pb.RefundReason_REFUND_REASON_UNSPECIFIED, pb.RefundReason(99)} {
		cmd, err := tx.NewServerCommand(tx.ScopeCharacter, char, acct, pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND,
			inventory.RefundRequestID("rt1"), &pb.ItemUseRefund{UseRequestId: "rt1", Reason: r}, t0)
		if err != nil {
			t.Fatal(err)
		}
		got := v.e.Execute(context.Background(), cmd)
		if i == 0 {
			wantResult(t, got, pb.AssetResult_ASSET_RESULT_FAILED_FINAL, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		} else if got.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
			t.Errorf("reason %v accepted", r)
		}
	}
	if n := v.int(t, `SELECT count(*) FROM item_events`); n != before {
		t.Errorf("refused refunds wrote %d ledger rows", n-before)
	}
}

// ISS-278：退还并入已有堆时发 asset.instance.merged_in，source_type COMPENSATION、source_ref 是
// compensation:<原请求>、数量 1、并入后的版本；登记校验通过（recorder 没有拒收）。重放不再发。
func TestRefundMergeEmitsMergedIn(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.talisman(t, 1001, 0, 3, "CHARACTER", "TEST", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	v.refund(t, char, "rt1")
	evs, refused := v.events.named("asset.instance.merged_in")
	if len(evs) != 1 || len(refused) != 0 {
		t.Fatalf("merged_in events %+v, refusals %v", evs, refused)
	}
	ev := evs[0]
	want := map[string]string{"instance_id": "1001", "template": talisman, "source_type": "COMPENSATION",
		"source_ref": "compensation:rt1", "request_id": inventory.RefundRequestID("rt1")}
	for k, w := range want {
		if f, _ := field(ev, k); f.Str != w {
			t.Errorf("%s = %q, want %q", k, f.Str, w)
		}
	}
	qty, _ := field(ev, "quantity")
	ver, _ := field(ev, "state_version")
	if qty.Int != 1 || ver.Int != v.version(t, 1001) || !ev.TestMarked {
		t.Errorf("merged_in quantity %d version %d (want %d) test %v", qty.Int, ver.Int, v.version(t, 1001), ev.TestMarked)
	}
}

// ISS-278（总指挥 2026-12-09）：退还新建一份时，asset.instance.created 的 source_type 写 COMPENSATION
// （不算新增产出），实例的 source_class 保持原值 TEST，测试标记照旧。
func TestRefundCreateEventSourceIsCompensation(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.boundTestStack(t, 1001, 0, "item_return_talisman", 1)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	q := `SELECT count(*) FROM items WHERE root_event_id = 'compensation:rt1' AND source_class = 'TEST' AND test_marked`
	if v.int(t, q) != 1 {
		t.Error("the refunded instance lost its own source class or test mark")
	}
	var refunds int
	evs, refused := v.events.named("asset.instance.created")
	for _, ev := range evs {
		if ev.RequestID != inventory.RefundRequestID("rt1") {
			continue
		}
		refunds++
		if f, _ := field(ev, "source_type"); f.Str != "COMPENSATION" || !ev.TestMarked {
			t.Errorf("refund created source_type %q test %v, want COMPENSATION and test-marked", f.Str, ev.TestMarked)
		}
	}
	if refunds != 1 || len(refused) != 0 {
		t.Errorf("refund created events %d, refusals %v", refunds, refused)
	}
}

// 背包满的审计事件 asset.refund.failed 也带原因，供客服按原因补发。
func TestRefundFailedCarriesReason(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.stack(t, 1001, bag, "BAG", 0, "item_return_talisman", 1)
	for i := int64(1); i < 10; i++ {
		v.stack(t, 1001+i, bag, "BAG", int(i), "mat_ref_lq", 1)
	}
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	v.boundTestStack(t, 1100, 0, "item_return_talisman", 1)
	wantResult(t, v.refundFor(t, char, "rt1", pb.RefundReason_REFUND_REASON_DEATH), reject, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	evs, refused := v.events.named("asset.refund.failed")
	if len(evs) != 1 || len(refused) != 0 {
		t.Fatalf("refund failure events %+v, refusals %v", evs, refused)
	}
	if f, _ := field(evs[0], "reason"); f.Str != "DEATH" {
		t.Errorf("reason %q, want DEATH", f.Str)
	}
	// ISS-284：失败类别区分背包满（资产侧）与世界侧重试用尽（UNRESOLVED）。
	if f, _ := field(evs[0], "failure"); f.Str != "BAG_FULL" {
		t.Errorf("failure %q, want BAG_FULL", f.Str)
	}
}
