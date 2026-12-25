package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// 世界没有处理代码的上行命令以原 request_id 回 NOT_IMPLEMENTED，客户端不必等到超时（总指挥 2026-12-25）。
func TestUnhandledWorldCommandAnswersNotImplemented(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	for req, env := range map[string]*pb.Envelope{
		"tskip":   {RequestId: "tskip", Payload: &pb.Envelope_TutorialSkipItem{TutorialSkipItem: &pb.TutorialSkipItem{}}},
		"treplay": {RequestId: "treplay", Payload: &pb.Envelope_TutorialReplay{TutorialReplay: &pb.TutorialReplay{}}},
		"thelp":   {RequestId: "thelp", Payload: &pb.Envelope_TutorialHelpRequest{TutorialHelpRequest: &pb.TutorialHelpRequest{}}},
	} {
		wantError(t, r.step(env), req, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
	}
}

// 移动意图格式不对照旧丢弃，不回错误（移动不带 request_id，回复只会刷屏）。
func TestMalformedMoveStillDropped(t *testing.T) {
	r := newShopRig(t, geom.Pt{X: 24_000, Y: 25_000}, true)
	got := r.step(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{}}})
	for _, g := range got {
		if g.GetError() != nil {
			t.Fatalf("malformed move answered with an error: %v", g)
		}
	}
}
