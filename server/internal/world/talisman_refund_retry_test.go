package world

import (
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// ISS-284（总指挥 2026-12-10，选①）：资产侧在原使用还没提交时回“可重试”（FAILED_RETRYABLE），世界
// 侧按 asset_tx.unknown_query_attempts_count、unknown_query_backoff_ms 有限次退避重发（在退还自己的
// goroutine 上，不占地图循环）；原使用失败时“无需退还”只记日志；重发用完仍无结论时发审计事件
// asset.refund.failed（failure=UNRESOLVED）进对账。

var refundRetryable = &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE,
	ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN}

// sceneRefund hands one DEATH refund of character 9's use tl1 to the world.
func (r *travelRig) sceneRefund() {
	r.s.refundTalisman(r.s.instances[marshMap], scene.TalismanRefund{Character: 9, UseRequestID: "tl1",
		Reason: pb.RefundReason_REFUND_REASON_DEATH})
	r.settle(2)
}

// 原使用晚到提交：前两次可重试，第三次成功；同一请求重发，间隔为 unknown_query_backoff_ms，不发审计。
func TestRetryableTalismanRefundIsResent(t *testing.T) {
	f := &fakeRefunds{answer: func(n int) (*pb.AssetCommandResult, error) {
		if n <= 2 {
			return refundRetryable, nil
		}
		return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, nil
	}}
	r, _, p := refundRig(t, f)
	r.sceneRefund()
	if got := f.list(); len(got) != 3 || got[1] != got[0] || got[2] != got[0] {
		t.Fatalf("refunds %+v, want the same refund sent 3 times", got)
	}
	if pauses := p.got(); len(pauses) != 2 || pauses[0] != r.rt.relocBackoff || pauses[1] != r.rt.relocBackoff {
		t.Fatalf("pauses %v, want 2 of %v", pauses, r.rt.relocBackoff)
	}
	if evs := r.ev.named("asset.refund.failed"); len(evs) != 0 {
		t.Fatalf("a resolved refund was audited: %+v", evs)
	}
}

// 原使用失败（符没扣）：资产侧回 REJECTED ASSET_NOT_FOUND，是确定答复：不重发、不审计，记“无需退还”。
func TestTalismanRefundOfFailedUseNeedsNone(t *testing.T) {
	f := &fakeRefunds{answer: func(int) (*pb.AssetCommandResult, error) {
		return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_REJECTED,
			ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND}, nil
	}}
	r, buf, _ := refundRig(t, f)
	r.sceneRefund()
	if got := f.list(); len(got) != 1 {
		t.Fatalf("refunds %+v, want one", got)
	}
	if evs := r.ev.named("asset.refund.failed"); len(evs) != 0 {
		t.Fatalf("a refund that needs none was audited: %+v", evs)
	}
	if !strings.Contains(buf.String(), "talisman refund not needed") {
		t.Fatalf("no log of the refund that is not needed: %s", buf.String())
	}
}

// 重发用完仍可重试：共发 1+attempts 次，然后发一条 asset.refund.failed（AUDIT，failure=UNRESOLVED，
// 带角色、原使用与原因），能过事件登记表的校验。
func TestUnresolvedTalismanRefundIsAudited(t *testing.T) {
	f := &fakeRefunds{answer: func(int) (*pb.AssetCommandResult, error) { return refundRetryable, nil }}
	r, buf, _ := refundRig(t, f)
	r.sceneRefund()
	if got := f.list(); len(got) != 1+r.rt.relocRetries {
		t.Fatalf("refunds sent %d, want %d", len(got), 1+r.rt.relocRetries)
	}
	evs := r.ev.named("asset.refund.failed")
	if len(evs) != 1 {
		t.Fatalf("audit events %+v, want one", evs)
	}
	ev := evs[0]
	if ev.Class != telemetry.ClassAudit || ev.Character != 9 || field(ev, "failure").Str != "UNRESOLVED" ||
		field(ev, "use_request_id").Str != "tl1" || field(ev, "reason").Str != "DEATH" || field(ev, "character_id").Int != 9 {
		t.Errorf("audit event %+v", ev)
	}
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Validate(&ev); err != nil {
		t.Errorf("audit event refused by the registry: %v", err)
	}
	if !strings.Contains(buf.String(), "talisman refund unresolved") {
		t.Fatalf("no log of the unresolved refund: %s", buf.String())
	}
}
