package scene_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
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
	for _, a := range snap.GetVisible() {
		if a.GetInSafeZone() != slices.Contains(a.GetFlags(), pb.EntityFlag_ENTITY_FLAG_IN_SAFE_ZONE) {
			t.Fatalf("appearance %d: in_safe_zone %v, flags %v", a.GetRef().GetEntityId(), a.GetInSafeZone(), a.GetFlags())
		}
	}
}

// flagChanges are the EntityFlagsChanged of entity id that connection c
// received since the last take; the frames are dropped.
func flagChanges(r *castRig, c port.ConnID, id uint64) [][]pb.EntityFlag {
	var out [][]pb.EntityFlag
	for i, env := range r.fr.list {
		if r.fr.conns[i] != c {
			continue
		}
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if f := ev.GetEntityFlagsChanged(); f != nil && f.GetEntityId() == id {
				out = append(out, f.GetFlags())
			}
		}
	}
	return out
}

// Walking into the camp sets ENTITY_FLAG_IN_SAFE_ZONE through
// EntityFlagsChanged, walking out clears it; the player and whoever sees
// it both hear it, once per crossing.
func TestSafeZoneFlagOnCrossing(t *testing.T) {
	m, _, _, _ := w01Spawn(t)
	r := newCastRigOn(t, m, cast.Config{}, scene.Config{MapID: "w01"})
	out := geom.Pt{X: 60_000, Y: 28_000}
	r.pl.Move = move.NewMover(out, 0, 0)
	r.peer.Move = move.NewMover(geom.Pt{X: 60_000, Y: 30_000}, 0, 0)
	r.ticks(3)
	r.fr.take()
	pl := uint64(r.pl.ID)
	r.pl.Move = move.NewMover(geom.Pt{X: 26_000, Y: 28_000}, 0, 0)
	r.ticks(3)
	want := [][]pb.EntityFlag{{pb.EntityFlag_ENTITY_FLAG_IN_SAFE_ZONE}}
	for _, c := range []port.ConnID{"c9", "c8"} {
		if got := flagChanges(r, c, pl); !slices.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("%s entering: %v", c, got)
		}
	}
	r.fr.take()
	r.pl.Move = move.NewMover(out, 0, 0)
	r.ticks(3)
	for _, c := range []port.ConnID{"c9", "c8"} {
		if got := flagChanges(r, c, pl); len(got) != 1 || len(got[0]) != 0 {
			t.Fatalf("%s leaving: %v", c, got)
		}
	}
}
