package sync_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-S07h: a waystone entity reads WAYSTONE with its landmark, and
// waystone_active is per viewer (the viewer's activated waystones);
// Reshow sends it again to one viewer only.
func TestWaystoneAppearancePerViewer(t *testing.T) {
	w := stanceWorld(t, kindStance)
	p1 := w.add(entity.Player, 1, 100_000, 100_000)
	p2 := w.add(entity.Player, 2, 101_000, 100_000)
	ws := w.add(entity.Waystone, 0, 102_000, 100_000)
	ws.Profile.LandmarkID, ws.Profile.LandmarkNameKey = "lm_a", "loc.lm.a"
	p1.Skills.Waystones = []string{"lm_a"}
	w.step(append(see(w, p1, p2, ws), see(w, p2, p1, ws)...), nil, nil)
	a1 := appearanceOf(w.dl.take("c1")[0].GetWorldSnapshot().GetVisible(), ws.ID)
	a2 := appearanceOf(w.dl.take("c2")[0].GetWorldSnapshot().GetVisible(), ws.ID)
	if a1.GetRef().GetKind() != pb.EntityKind_ENTITY_KIND_WAYSTONE || a1.GetLandmarkId() != "lm_a" ||
		a1.GetLandmarkNameKey() != "loc.lm.a" || !a1.GetWaystoneActive() {
		t.Fatalf("p1 sees %v", a1)
	}
	if a2.GetWaystoneActive() || a2.GetLandmarkId() != "lm_a" {
		t.Fatalf("p2 sees %v", a2)
	}
	p2.Skills.Waystones = []string{"lm_a"}
	w.sy.Reshow(p2.ID, ws.ID)
	w.step(nil, nil, nil)
	if f := w.dl.take("c1"); len(f) != 0 {
		t.Fatalf("p1 got %v", f)
	}
	f2 := w.dl.take("c2")
	if len(f2) != 1 || !appearanceOf(update(t, f2[0]).GetEntered(), ws.ID).GetWaystoneActive() {
		t.Fatalf("p2 frames %v", f2)
	}
	w.step(nil, nil, nil)
	if f := w.dl.take("c2"); len(f) != 0 {
		t.Fatalf("reshow repeated: %v", f)
	}
}
