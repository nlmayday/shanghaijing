package inventory_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ISS-284（总指挥 2026-12-10，选①）：退还先于原使用到达资产侧。

const retryable = pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE

// requestRows counts the stored results under a request ID of char.
func (v *env) requestRows(t *testing.T, requestID string) int64 {
	t.Helper()
	return v.int(t, `SELECT count(*) FROM asset_requests WHERE character_id = $1 AND request_id = $2`, char, requestID)
}

// a) 原使用还没提交：退还回 FAILED_RETRYABLE（ASSET_REQUEST_UNKNOWN），不写幂等结果、不给物品、不记
// 账；原使用随后提交（晚到），同一派生 request_id 的退还照常成功，符回到背包。
func TestRefundBeforeUseCommitIsRetryable(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.stack(t, 1001, bag, "BAG", 0, "item_return_talisman", 2)
	ledger := v.int(t, `SELECT count(*) FROM item_events`)
	for i := 0; i < 2; i++ {
		wantResult(t, v.refund(t, char, "rt1"), retryable, pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN)
	}
	if n := v.requestRows(t, inventory.RefundRequestID("rt1")); n != 0 {
		t.Fatalf("a retryable refund stored %d results", n)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events`); n != ledger {
		t.Fatalf("a retryable refund wrote %d ledger rows", n-ledger)
	}
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	wantResult(t, v.refund(t, char, "rt1"), ok, none)
	if n := v.int(t, `SELECT sum(amount) FROM items WHERE template_id = 'item_return_talisman' AND location = 'BAG'`); n != 2 {
		t.Errorf("talismans %d after the late refund, want 2", n)
	}
}

// c) 原使用最终失败（符没扣）：退还按“无需退还”结束，REJECTED ASSET_NOT_FOUND，结果存下（重发拿到
// 同一结果），不给物品。
func TestRefundOfFailedUseNeedsNoRefund(t *testing.T) {
	v := newEnvWith(t, inventory.BindTemplates(formalSnapshot(t)))
	v.stack(t, 1001, bag, "BAG", 0, "item_return_talisman", 1)
	wantResult(t, v.run(t, use("rt1", 9999, 1)), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	wantResult(t, v.refund(t, char, "rt1"), reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	again := v.refund(t, char, "rt1")
	wantResult(t, again, reject, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	if !again.Replayed {
		t.Error("the no-refund result was not stored")
	}
	if n := v.int(t, `SELECT sum(amount) FROM items WHERE template_id = 'item_return_talisman' AND location = 'BAG'`); n != 1 {
		t.Errorf("talismans %d, want 1", n)
	}
}
