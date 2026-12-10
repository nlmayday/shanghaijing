package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-275① 补充（总指挥 2026-12-09）：扣了符但人没到营地就退 1 张，退还带原因。循环只交出退还请求
// （Config.RefundTalisman，循环外由世界经 B 线提交）：
//   - DEATH：消耗提交后、位置事务前已死亡；
//   - LEFT_MAP：离开地图（含断线），消耗在离图后才提交；
//   - CAMP_UNAVAILABLE：消耗提交时营地落点不可用；
//   - RELOCATE_FAILED：位置事务失败（世界侧，world/talisman_refund.go）。
// 一次使用至多交出一次；到了营地（交了位置事务）的不退。

// switchSpots are respawn points a test can take away (the camp then
// becomes unavailable).
type switchSpots struct {
	flat
	spots *[]mapdata.Spot
}

func (s switchSpots) RespawnPoints() []mapdata.Spot { return *s.spots }

// refundTalismanRig is newTalismanRig on switchable respawn points, with
// the refund requests and the position requests captured.
type refundTalismanRig struct {
	*talismanRig
	spots   *[]mapdata.Spot
	refunds []scene.TalismanRefund
	recalls []scene.RecallRequest
}

func newRefundTalismanRig(t *testing.T) *refundTalismanRig {
	t.Helper()
	spots := []mapdata.Spot{nearSpot, farSpot}
	rr := &refundTalismanRig{spots: &spots}
	k := &useKernel{}
	g, err := assets.New(assets.Config{Kernel: k, Downlink: &assetDownlink{}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := scene.Config{MapID: "w01", Session: &session.Rules{PVE: 5000, PVP: 10_000}, Recall: fixtureRecall(),
		RecallBlocks: fixtureRecallBlocks(t, scene.DefaultExitBlocks()), Assets: g,
		RecallTo:       func(q scene.RecallRequest) { rr.recalls = append(rr.recalls, q) },
		RefundTalisman: func(q scene.TalismanRefund) { rr.refunds = append(rr.refunds, q) }}
	r := newCastRigOn(t, switchSpots{spots: &spots}, cast.Config{}, cfg)
	setStat(r.pl, attr.StatMoveSpeed, 5000)
	g.Track(9, "c9")
	g.Refresh(9, nil)
	k.views[0](port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS},
		Stacks:        []*pb.StackView{{StackId: "rt1", TemplateId: "item_return_talisman", Amount: 5}}}})
	r.tick()
	r.fr.take()
	rr.talismanRig = &talismanRig{castRig: r, k: k}
	return rr
}

// channelDone uses the talisman tl1 and runs its channel to completion:
// the use is with the kernel, not yet answered.
func (r *refundTalismanRig) channelDone(t *testing.T) {
	t.Helper()
	r.use("tl1")
	for range 170 {
		r.tick()
	}
	if got := r.submitted(); len(got) != 1 || got[0].RequestID != "tl1" || got[0].Refused != 0 {
		t.Fatalf("submitted %+v, want the use tl1", got)
	}
}

func (r *refundTalismanRig) leave() {
	r.n++
	r.sc.Leave(zone.Tick{Seq: r.n, At: r.at()}, 9, "", true)
	r.tick()
}

func (r *refundTalismanRig) expectRefund(t *testing.T, reason pb.RefundReason) {
	t.Helper()
	want := scene.TalismanRefund{Character: 9, UseRequestID: "tl1", Reason: reason}
	if len(r.refunds) != 1 || r.refunds[0] != want {
		t.Fatalf("refunds %+v, want one %+v", r.refunds, want)
	}
	if len(r.recalls) != 0 {
		t.Fatalf("position requested for a refunded talisman: %+v", r.recalls)
	}
}

// DEATH：读条完成、消耗还在提交时死亡，消耗随后提交：退一张，原因 DEATH；之后离图不再退。
func TestTalismanRefundOnDeath(t *testing.T) {
	r := newRefundTalismanRig(t)
	r.channelDone(t)
	r.hit(r.pl.Combat.HP)
	if r.pl.Alive {
		t.Fatal("still alive")
	}
	r.commitLast()
	r.expectRefund(t, pb.RefundReason_REFUND_REASON_DEATH)
	r.leave()
	r.expectRefund(t, pb.RefundReason_REFUND_REASON_DEATH)
}

// LEFT_MAP：读条完成、消耗还在提交时离图（断线），消耗随后提交：退一张，原因 LEFT_MAP；同一结果再到
// 也只退一次。
func TestTalismanRefundWhenLeftMap(t *testing.T) {
	r := newRefundTalismanRig(t)
	r.channelDone(t)
	r.leave()
	if len(r.refunds) != 0 {
		t.Fatalf("refunded before the use committed: %+v", r.refunds)
	}
	_, done := r.k.last()
	ok := port.AssetReply{Result: &pb.AssetCommandResult{RequestId: "tl1", Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(r.at())}}
	done(ok)
	r.tick()
	r.expectRefund(t, pb.RefundReason_REFUND_REASON_LEFT_MAP)
	done(ok)
	r.tick()
	r.expectRefund(t, pb.RefundReason_REFUND_REASON_LEFT_MAP)
}

// 离图后消耗被拒（什么都没扣）：不退。读条中离图（消耗未交内核）：不退。
func TestTalismanNoRefundWhenNothingSpent(t *testing.T) {
	r := newRefundTalismanRig(t)
	r.channelDone(t)
	r.leave()
	_, done := r.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: "tl1", Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE,
		Result: pb.AssetResult_ASSET_RESULT_REJECTED, ErrorCode: pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE}})
	r.tick()
	if len(r.refunds) != 0 {
		t.Fatalf("refunded a refused use: %+v", r.refunds)
	}

	q := newRefundTalismanRig(t)
	q.use("tl1")
	q.tick()
	q.leave()
	if len(q.refunds) != 0 || len(q.submitted()) != 0 {
		t.Fatalf("refunds %+v submitted %+v for a use left mid-channel", q.refunds, q.submitted())
	}
}

// CAMP_UNAVAILABLE：消耗提交时营地落点已不可用：退一张，原因 CAMP_UNAVAILABLE，不交位置事务。
func TestTalismanRefundWhenCampUnavailable(t *testing.T) {
	r := newRefundTalismanRig(t)
	r.channelDone(t)
	*r.spots = nil
	r.commitLast()
	r.expectRefund(t, pb.RefundReason_REFUND_REASON_CAMP_UNAVAILABLE)
}

// 正常：消耗提交、活着、营地可用：交位置事务（到营地），不退。
func TestTalismanNoRefundWhenLanding(t *testing.T) {
	r := newRefundTalismanRig(t)
	r.channelDone(t)
	r.commitLast()
	if len(r.refunds) != 0 || len(r.recalls) != 1 || r.recalls[0].UseRequestID != "tl1" {
		t.Fatalf("refunds %+v recalls %+v", r.refunds, r.recalls)
	}
}
