package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// A fixture waystone 8 m east of the player, discover radius 3 m.
var waystoneAt = geom.Pt{X: start + 8000, Y: start}

func newWaystoneRig(t *testing.T) (*castRig, *[]scene.DiscoverRequest) {
	t.Helper()
	var got []scene.DiscoverRequest
	r := newRecallRig(t, func(c *scene.Config) {
		c.Waystones = []scene.Waystone{{ID: "lm_fx_camp", Center: waystoneAt, RadiusMM: 3000}}
		c.Discover = func(d scene.DiscoverRequest) { got = append(got, d) }
	})
	return r, &got
}

// walk moves the player toward angle (millidegrees) for n ticks, the
// client reporting from where the server holds it.
func walk(r *castRig, seq, angle uint32, n int) {
	in := dir(seq, angle)
	p := r.pl.Move.Pos()
	in.ReportedPosition = &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: in}})
	for range n - 1 {
		r.tick()
	}
}

// P2-A15：第一次徒步走进营地界碑的发现范围：交出一次激活请求（B 线事务在循环外提交）；走出再走进
// 不重复请求。
func TestWaystoneFirstWalkInActivates(t *testing.T) {
	r, got := newWaystoneRig(t)
	walk(r, 1, 0, 30) // 5 m/s × 1.5 s: reaches x+7.5 m, inside the 3 m circle
	if len(*got) != 1 || (*got)[0].Waystone != "lm_fx_camp" || (*got)[0].Character != 9 || (*got)[0].Map != "w01" {
		t.Fatalf("discoveries %+v (at %v)", *got, r.pl.Move.Pos())
	}
	walk(r, 2, 0, 40)        // out the far side
	walk(r, 3, 180_000, 40)  // back in
	walk(r, 4, 180_000, 100) // and out west
	if len(*got) != 1 {
		t.Fatalf("walking in again asked again: %+v", *got)
	}
}

// 加入或被服务器放进界碑范围（传送、回城落点）不算徒步到达；之后走出再走进才激活。
func TestWaystoneNotByPlacement(t *testing.T) {
	r, got := newWaystoneRig(t)
	r.n++
	r.sc.Teleport(zone.Tick{Seq: r.n, At: r.at()}, r.pl, waystoneAt)
	for range 5 {
		r.tick()
	}
	if len(*got) != 0 {
		t.Fatalf("placement discovered %+v", *got)
	}
	walk(r, 1, 0, 30)
	walk(r, 2, 180_000, 30)
	if len(*got) != 1 {
		t.Fatalf("walk-in after placement: %+v", *got)
	}
}

// 激活事务失败时可以再次走进重试。
func TestWaystoneRetryAfterFailure(t *testing.T) {
	r, got := newWaystoneRig(t)
	walk(r, 1, 0, 30)
	if len(*got) != 1 {
		t.Fatalf("discoveries %+v", *got)
	}
	r.n++
	r.sc.WaystoneFailed(zone.Tick{Seq: r.n, At: r.at()}, 9, "lm_fx_camp")
	walk(r, 2, 0, 40)
	walk(r, 3, 180_000, 40)
	if len(*got) != 2 {
		t.Fatalf("no retry after a failed activation: %+v", *got)
	}
}

// P2-S07e (ISS-333②): an ordinary landmark (world/landmarks without
// is_waystone, its map marker enabled) is discovered the same way: the
// first walk-in asks once, marked Plain (no teleport activation).
func TestPlainLandmarkFirstWalkInDiscovers(t *testing.T) {
	var got []scene.DiscoverRequest
	r := newRecallRig(t, func(c *scene.Config) {
		c.Waystones = []scene.Waystone{{ID: "lm_fx_stone", Center: waystoneAt, RadiusMM: 3000, Plain: true}}
		c.Discover = func(d scene.DiscoverRequest) { got = append(got, d) }
	})
	walk(r, 1, 0, 30)
	walk(r, 2, 0, 40)
	walk(r, 3, 180_000, 40)
	if len(got) != 1 || got[0].Waystone != "lm_fx_stone" || !got[0].Plain || got[0].Character != 9 {
		t.Fatalf("discoveries %+v", got)
	}
}
