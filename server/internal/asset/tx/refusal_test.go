package tx

import (
	"context"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// ISS-277②：处理器拒绝时登记的拒绝事件，在拒绝结果存好之后由执行器发出（补齐请求、角色、账号与
// 时间），同时写一行带事件字段的告警日志；成功提交时不发，重放时不再发。
func TestRefusalEventsAfterTheRefusal(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.EmitOnRefusal(telemetry.Event{Name: "asset.refund.failed", Class: telemetry.ClassAudit,
			Fields: []telemetry.Field{telemetry.String("template_id", "tpl_x")}})
		return Reject(pb.ErrorCode_ERROR_CODE_BAG_FULL), nil
	}
	f.e.Execute(ctx, moveCmd(charA, "r1"))
	evs := f.rec.events()
	if len(evs) != 1 {
		t.Fatalf("events %+v, want one refusal event", evs)
	}
	ev := evs[0]
	if ev.Name != "asset.refund.failed" || ev.RequestID != "r1" || ev.Character != charA || ev.Account != acctA ||
		ev.OccurredUnixMs != t0.UnixMilli() {
		t.Errorf("refusal event %+v", ev)
	}
	if log := f.log.String(); !strings.Contains(log, "asset.refund.failed") || !strings.Contains(log, "template_id=tpl_x") ||
		!strings.Contains(log, "level=WARN") {
		t.Errorf("no warning line with the event fields: %s", log)
	}
	if again := f.e.Execute(ctx, moveCmd(charA, "r1")); !again.Replayed {
		t.Fatal("not replayed")
	}
	if n := len(f.rec.events()); n != 1 {
		t.Errorf("a replay emitted the refusal again: %d events", n)
	}
	f.run = func(_ context.Context, w *Work) (Outcome, error) {
		w.EmitOnRefusal(telemetry.Event{Name: "asset.refund.failed", Class: telemetry.ClassAudit})
		return Success(nil), nil
	}
	f.e.Execute(ctx, moveCmd(charA, "r2"))
	if n := len(f.rec.events()); n != 1 {
		t.Errorf("a committed command emitted its refusal event: %d events", n)
	}
}
