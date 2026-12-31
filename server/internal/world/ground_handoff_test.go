package world

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// Pickup stage latency (总指挥 2026-12-31): the loop's hand-out stamps the
// platform clock on the request, and every drop's kernel request carries
// that time (the queue stage starts there).
func TestPickupHandOffStampsTheHandOutTime(t *testing.T) {
	got := make(chan lootplan.PickupRequest, 2)
	f := &fakeGround{pick: func(_ int, r lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
		got <- r
		return picked(r), nil
	}}
	r := groundHarness(t, f)
	before := r.s.deps.Clock.Now()
	r.s.pickupHandOff(r.s.instances[cityMap])(scene.PickupRequest{Character: 9, RequestID: "q", Drops: []int64{1, 2}})
	after := r.s.deps.Clock.Now()
	var first time.Time
	for i := range 2 {
		select {
		case p := <-got:
			if p.HandedAt.IsZero() || p.HandedAt.Before(before) || p.HandedAt.After(after) {
				t.Fatalf("drop %d handed at %v, want within [%v, %v]", p.DropID, p.HandedAt, before, after)
			}
			if i == 1 && !p.HandedAt.Equal(first) {
				t.Errorf("drops handed at %v and %v", first, p.HandedAt)
			}
			first = p.HandedAt
		case <-time.After(5 * time.Second):
			t.Fatal("pickup not committed")
		}
	}
}
