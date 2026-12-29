package world

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ISS-274①（总指挥 2026-12-09）与 ISS-388（总指挥 2026-12-29 重裁）：回城键和归营符读条完成后都落在地图配置
// camp_point_id 指的营地落点；黑水泽是泽畔寨界碑 lm_bs_waystone，不是复活点 respawn_bs。两者共用 campFor 的落点
// （scene.Config.Camp），所以这里用真实 w02 地图与正式配置：先看 w02 绑定的营地落点，再走一遍回城键。
func TestW02RecallLandsOnTheCampPoint(t *testing.T) {
	rt, maps := regionRuntime(t)
	mk, ok := maps["w02"].Marker("lm_bs_waystone")
	if !ok {
		t.Fatal("w02 has no lm_bs_waystone")
	}
	want := mk.Center
	at := rt.camps["w02"].at
	if at == nil || *at != want {
		t.Fatalf("w02 camp landing %v, want camp_point_id lm_bs_waystone %v", at, want)
	}

	spawn, _ := maps["w02"].SpawnPoint("spawn_bs")
	r := regionHarness(t, "w02", spawn.Center)
	r.settle(2)
	r.placeAt("w02", 9, geom.Pt{X: 60_000, Y: 150_000})
	before := len(r.reloc.list())
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	for range 600 {
		r.settle(1)
		if e, _ := r.playerOn("w02", 9); e.Move.Pos() == want {
			break
		}
	}
	e, _ := r.playerOn("w02", 9)
	if e.Move.Pos() != want {
		t.Fatalf("recall left the player at %v, want lm_bs_waystone %v", e.Move.Pos(), want)
	}
	calls := r.reloc.list()[before:]
	if len(calls) != 1 || calls[0].PosXMM != int32(want.X) || calls[0].PosYMM != int32(want.Y) {
		t.Fatalf("position transactions %+v, want one at %v", calls, want)
	}
}
