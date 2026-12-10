package tx

import (
	"context"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// ISS-284 a)：处理器可以回“可重试”（Retry）：业务事务回滚，结果不落库（同一 request_id 之后照常
// 执行），拒绝事件不发，答复是 FAILED_RETRYABLE 带处理器给的错误码。
func TestHandlerRetryIsNotStored(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.Tx.(*memTx).stage("moved", 1)
		w.EmitOnRefusal(telemetry.Event{Name: "asset.refund.failed", Class: telemetry.ClassAudit})
		return Retry(pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN), nil
	}
	r := f.e.Execute(ctx, moveCmd(charA, "r-1")).Result
	if r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE ||
		r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN {
		t.Fatalf("handler retry answered %v", r)
	}
	if _, ok := f.s.row(charKey("r-1")); ok || f.s.value("moved") != 0 {
		t.Fatalf("a retry stored a result (%v) or kept a change (%d)", ok, f.s.value("moved"))
	}
	if evs := f.rec.events(); len(evs) != 0 {
		t.Fatalf("a retry emitted %+v", evs)
	}
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.Tx.(*memTx).stage("moved", 1)
		return Success(nil), nil
	}
	if r := f.e.Execute(ctx, moveCmd(charA, "r-1")); r.Replayed || r.Result.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("same request after a retry: %v (replayed %v)", r.Result, r.Replayed)
	}
	if f.s.value("moved") != 1 {
		t.Errorf("moved %d, want 1", f.s.value("moved"))
	}
}

// ISS-284 a)：处理器经 Work.ResultOf 读另一请求已存的结果（只读已提交的）：没有时 found 为假。
func TestWorkResultOfReadsAnotherRequest(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.e.Execute(ctx, moveCmd(charA, "use-1"))
	var got Record
	var found bool
	var missing bool
	f.run = func(ctx context.Context, w *Work) (Outcome, error) {
		var err error
		if got, found, err = w.ResultOf(ctx, charKey("use-1")); err != nil {
			return Outcome{}, err
		}
		_, ok, err := w.ResultOf(ctx, charKey("never"))
		missing = !ok
		return Success(nil), err
	}
	if r := f.e.Execute(ctx, moveCmd(charA, "r-2")).Result; r.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatal(r)
	}
	if !found || got.Status != StatusSuccess || got.RequestID != "use-1" || !missing {
		t.Errorf("ResultOf: found %v record %+v, missing %v", found, got, missing)
	}
}
