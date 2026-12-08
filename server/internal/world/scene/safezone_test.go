package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// The snapshot carries in_safe_zone for the player itself (SelfState 26)
// and for every visible entity (EntityAppearance 15) from the map's safe
// zones: in w01 the camp safe_qh is centred at (28, 28) m with radius 18 m.
func TestSnapshotInSafeZone(t *testing.T) {
	m, _, _, _ := w01Spawn(t)
	r := newCastRigOn(t, m, cast.Config{}, scene.Config{MapID: "w01"})
	r.pl.Move = move.NewMover(geom.Pt{X: 26_000, Y: 28_000}, 0, 0)
	r.peer.Move = move.NewMover(geom.Pt{X: 28_000, Y: 33_000}, 0, 0)
	r.dummy.Move = move.NewMover(geom.Pt{X: 60_000, Y: 28_000}, 0, 0)
	r.tick()
	snap := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_ENTER)
	if !snap.GetSelf().GetInSafeZone() {
		t.Fatal("self at the camp centre: in_safe_zone false")
	}
	got := map[uint64]bool{}
	for _, a := range snap.GetVisible() {
		got[a.GetRef().GetEntityId()] = a.GetInSafeZone()
	}
	if v, ok := got[uint64(r.peer.ID)]; !ok || !v {
		t.Fatalf("peer inside the camp: %v (seen %v)", v, ok)
	}
	if v, ok := got[uint64(r.dummy.ID)]; !ok || v {
		t.Fatalf("dummy outside the camp: %v (seen %v)", v, ok)
	}
}
