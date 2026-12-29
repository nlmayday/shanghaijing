package world

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// 归营符退还的世界侧（ISS-275①）：归营符的使用已提交、随后位置事务被拒（或重发用完仍未知、人没动）时，
// 世界在循环外经 B 线退还 1 张（退还的 request_id 由内核从原使用派生，退还本身幂等）；结果未知时用同一
// 请求按 asset_tx.unknown_query_attempts_count、unknown_query_backoff_ms 重发；结果投递回地图循环
// （重新拉背包视图，BAG_FULL 告诉玩家）。

type refundCall struct {
	c      port.CharacterID
	use    string
	reason pb.RefundReason
}

// fakeRefunds records the refunds; answer gives the n-th call's answer
// (nil: SUCCESS).
type fakeRefunds struct {
	mu     sync.Mutex
	calls  []refundCall
	answer func(n int) (*pb.AssetCommandResult, error)
}

func (f *fakeRefunds) RefundTalisman(_ context.Context, c port.CharacterID, use string,
	reason pb.RefundReason) (*pb.AssetCommandResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, refundCall{c: c, use: use, reason: reason})
	if f.answer != nil {
		return f.answer(len(f.calls))
	}
	return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, nil
}

func (f *fakeRefunds) list() []refundCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]refundCall(nil), f.calls...)
}

// lockedBuf is a log sink safe for the loops' goroutines.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// refundRig is the travel rig with refunds (nil: none wired) and a log
// sink; character 9 stands in test_marsh.
func refundRig(t *testing.T, f *fakeRefunds) (*travelRig, *lockedBuf, *pauses) {
	t.Helper()
	buf := &lockedBuf{}
	r := travelHarnessDeps(t, nil, func(d *Deps) {
		d.Log = log.New(buf, slog.LevelDebug)
		if f != nil {
			d.Refunds = f
		}
	})
	p := &pauses{}
	r.s.pause = p.wait
	r.toMarsh()
	return r, buf, p
}

// talismanRecall commits a talisman landing of character 9 in test_marsh
// (use: the committed use, "" for the recall key) the way the map's
// recall exit does, on this goroutine.
func (r *travelRig) talismanRecall(use string) {
	in := r.s.instances[marshMap]
	r.s.recallCommit(in, scene.RecallRequest{Character: 9, Channel: 7, Landing: marshRespawn, UseRequestID: use})
	r.settle(3)
}

var refusedPosition = port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "refused")

// ISS-275①：位置事务被拒：退还且只调一次，参数是角色与原使用的 request_id；结果回到循环后重新拉
// 背包视图。
func TestRefusedTalismanPositionRefundsOnce(t *testing.T) {
	f := &fakeRefunds{}
	r, _, _ := refundRig(t, f)
	r.reloc.mu.Lock()
	r.reloc.fail = refusedPosition
	r.reloc.mu.Unlock()
	r.kernel.mu.Lock()
	views := len(r.kernel.views)
	r.kernel.mu.Unlock()
	r.talismanRecall("tl1")
	if got := f.list(); len(got) != 1 ||
		got[0] != (refundCall{c: 9, use: "tl1", reason: pb.RefundReason_REFUND_REASON_RELOCATE_FAILED}) {
		t.Fatalf("refunds %+v, want one for tl1 (RELOCATE_FAILED)", got)
	}
	r.kernel.mu.Lock()
	defer r.kernel.mu.Unlock()
	if len(r.kernel.views) <= views {
		t.Fatal("no bag view reloaded after the refund")
	}
}

// ISS-275①：位置事务提交：不退还。回城键（没有使用）位置被拒：也不退还。
func TestTalismanRefundOnlyForAFailedTalisman(t *testing.T) {
	f := &fakeRefunds{}
	r, _, _ := refundRig(t, f)
	r.talismanRecall("tl1")
	if got := f.list(); len(got) != 0 {
		t.Fatalf("refunded after a committed position: %+v", got)
	}
	r.reloc.mu.Lock()
	r.reloc.fail = refusedPosition
	r.reloc.mu.Unlock()
	r.talismanRecall("")
	if got := f.list(); len(got) != 0 {
		t.Fatalf("refunded a recall key: %+v", got)
	}
}

// ISS-275①：退还结果未知（错误不是 *port.Error，或结果为 UNKNOWN）时用同一请求重发，间隔读
// unknown_query_backoff_ms，直到得到确定答复。
func TestUnknownTalismanRefundIsResent(t *testing.T) {
	f := &fakeRefunds{answer: func(n int) (*pb.AssetCommandResult, error) {
		switch n {
		case 1:
			return nil, context.DeadlineExceeded
		case 2:
			return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_UNKNOWN}, nil
		}
		return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}, nil
	}}
	r, _, p := refundRig(t, f)
	r.reloc.mu.Lock()
	r.reloc.fail = refusedPosition
	r.reloc.mu.Unlock()
	r.talismanRecall("tl1")
	got := f.list()
	if len(got) != 3 || got[1] != got[0] || got[2] != got[0] {
		t.Fatalf("refunds %+v, want the same refund sent 3 times", got)
	}
	for _, d := range p.got() {
		if d != r.rt.relocBackoff {
			t.Fatalf("pauses %v, want %v each", p.got(), r.rt.relocBackoff)
		}
	}
	if len(p.got()) != 2 {
		t.Fatalf("pauses %v, want 2", p.got())
	}
}

// ISS-275①、ISS-277②：退还回 BAG_FULL 是确定答复：不重发，告诉玩家 BAG_FULL（审计事件由内核写，世界
// 只记日志）。
func TestTalismanRefundBagFullTellsThePlayer(t *testing.T) {
	f := &fakeRefunds{answer: func(int) (*pb.AssetCommandResult, error) {
		return &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_REJECTED, ErrorCode: pb.ErrorCode_ERROR_CODE_BAG_FULL}, nil
	}}
	r, buf, _ := refundRig(t, f)
	r.reloc.mu.Lock()
	r.reloc.fail = refusedPosition
	r.reloc.mu.Unlock()
	r.dl.take("c-9")
	r.talismanRecall("tl1")
	if got := f.list(); len(got) != 1 {
		t.Fatalf("refunds %+v, want one", got)
	}
	codes := errorCodes(r.dl.take("c-9"))
	found := false
	for _, c := range codes {
		found = found || c == pb.ErrorCode_ERROR_CODE_BAG_FULL
	}
	if !found {
		t.Fatalf("player told %v, want BAG_FULL", codes)
	}
	if !strings.Contains(buf.String(), "talisman refund refused") {
		t.Fatalf("no refusal log: %s", buf.String())
	}
}

// 总指挥 2026-12-30：背包满时退还转入待领取，内核回 SUCCESS（视图带 PENDING_CLAIMS）：不重发、不发
// BAG_FULL，把退还结果推给玩家，日志记“转入待领取”。
func TestTalismanRefundStashedPushesTheResult(t *testing.T) {
	stashed := &pb.AssetCommandResult{RequestId: "refund:tl1", Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE_REFUND,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, Grants: []*pb.RewardGrant{{RefId: "item_return_talisman", Amount: 1}},
		Views: &pb.AssetViewSync{Full: true, KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS,
			pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS}, PendingClaims: &pb.PendingClaimView{Capacity: 20}}}
	f := &fakeRefunds{answer: func(int) (*pb.AssetCommandResult, error) { return stashed, nil }}
	r, buf, _ := refundRig(t, f)
	r.reloc.mu.Lock()
	r.reloc.fail = refusedPosition
	r.reloc.mu.Unlock()
	r.dl.take("c-9")
	r.talismanRecall("tl1")
	if got := f.list(); len(got) != 1 {
		t.Fatalf("refunds %+v, want one", got)
	}
	sent := r.dl.take("c-9")
	for _, c := range errorCodes(sent) {
		if c == pb.ErrorCode_ERROR_CODE_BAG_FULL {
			t.Fatal("player told BAG_FULL for a stashed refund")
		}
	}
	pushed := 0
	for _, o := range sent {
		if res := o.GetAssetCommandResult(); res != nil && res.GetRequestId() == "refund:tl1" && len(res.GetGrants()) == 1 {
			pushed++
		}
	}
	if pushed != 1 {
		t.Fatalf("stashed refund results pushed %d, want 1", pushed)
	}
	if !strings.Contains(buf.String(), "talisman refunded into the reward stash") {
		t.Fatalf("no stash log: %s", buf.String())
	}
}

// ISS-275①：没有装配退还接口时只记日志，不崩溃，玩家照常收到位置失败的错误码。
func TestTalismanRefundWithoutRefunderLogs(t *testing.T) {
	r, buf, _ := refundRig(t, nil)
	r.reloc.mu.Lock()
	r.reloc.fail = refusedPosition
	r.reloc.mu.Unlock()
	r.talismanRecall("tl1")
	if !strings.Contains(buf.String(), "talisman not refunded") {
		t.Fatalf("no log of the missing refund: %s", buf.String())
	}
}

// ISS-275① 补充：循环交出的退还（死亡、离图、营地不可用）由世界在循环外提交，原因原样传到 B 线；角色
// 已不在图上（离图）时照样提交。
func TestSceneTalismanRefundCarriesTheReason(t *testing.T) {
	f := &fakeRefunds{}
	r, _, _ := refundRig(t, f)
	in := r.s.instances[marshMap]
	for i, reason := range []pb.RefundReason{pb.RefundReason_REFUND_REASON_DEATH, pb.RefundReason_REFUND_REASON_LEFT_MAP,
		pb.RefundReason_REFUND_REASON_CAMP_UNAVAILABLE} {
		r.s.refundTalisman(in, scene.TalismanRefund{Character: 9, UseRequestID: "tl1", Reason: reason})
		r.settle(2)
		if got := f.list(); len(got) != i+1 || got[i] != (refundCall{c: 9, use: "tl1", reason: reason}) {
			t.Fatalf("refunds %+v, want the last for %v", got, reason)
		}
	}
	r.s.refundTalisman(in, scene.TalismanRefund{Character: 42, UseRequestID: "gone", Reason: pb.RefundReason_REFUND_REASON_LEFT_MAP})
	if got := f.list(); len(got) != 4 || got[3].c != 42 {
		t.Fatalf("refund of a character off the map %+v", got)
	}
}
