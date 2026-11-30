package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The sync phase updates the views from the positions after movement:
// players observe, monsters and dummies are only seen (P1-A06).
func TestSceneViews(t *testing.T) {
	sc := newScene(t, flat{}, scene.Config{AOI: aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}}})
	add := func(k entity.Kind, c int64, x int64) *entity.Entity {
		e, err := sc.Entities().Add(entity.Entity{Kind: k, Character: port.CharacterID(c), Alive: true,
			Move: move.NewMover(geom.Pt{X: x, Y: 100_000}, 0, 0)})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	pl := add(entity.Player, 9, 100_000)
	mob := add(entity.Monster, 0, 130_000)
	far := add(entity.Monster, 0, 200_000)
	tk := zone.Tick{Seq: 1, At: 50}
	sc.Phase(tk, zone.PhaseMovement)
	sc.Phase(tk, zone.PhaseSync)
	got := sc.ViewChanges()
	if len(got) != 1 || got[0] != (aoi.Event{Observer: aoi.ID(pl.ID), Target: aoi.ID(mob.ID), Enter: true}) {
		t.Fatalf("view changes %v", got)
	}
	sc.Place(far, geom.Pt{X: 120_000, Y: 100_000})
	sc.Place(mob, geom.Pt{X: 150_000, Y: 100_000})
	tk = zone.Tick{Seq: 2, At: 100}
	sc.Phase(tk, zone.PhaseMovement)
	sc.Phase(tk, zone.PhaseSync)
	got = sc.ViewChanges()
	want := []aoi.Event{{Observer: aoi.ID(pl.ID), Target: aoi.ID(mob.ID)}, {Observer: aoi.ID(pl.ID), Target: aoi.ID(far.ID), Enter: true}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("view changes %v, want %v", got, want)
	}
}
