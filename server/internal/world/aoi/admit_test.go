package aoi_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
)

// An observer admitted between updates sees at once everything within the
// enter radius (not itself, not what is only within the leave radius); the
// next update enters none of them again, and the others see it enter then
// (D12 play test: the later player saw only itself).
func TestAdmitBetweenUpdates(t *testing.T) {
	cfg := config(t)
	a := newAOI(t)
	at := geom.Pt{X: 500_000, Y: 500_000}
	objs := []aoi.Object{
		{ID: 1, Pos: at, Observer: true},
		{ID: 2, Pos: geom.Pt{X: at.X + cfg.Enter, Y: at.Y}},
		{ID: 3, Pos: geom.Pt{X: at.X + cfg.Leave + 7_000, Y: at.Y}},
	}
	a.Update(objs)
	joiner := aoi.Object{ID: 4, Pos: geom.Pt{X: at.X + 7_000, Y: at.Y}, Observer: true}
	all := append(slices.Clone(objs), joiner)
	got := a.Admit(joiner, all)
	if want := []aoi.ID{1, 2}; !slices.Equal(got, want) {
		t.Fatalf("admitted view %v, want %v", got, want)
	}
	if v := a.Visible(4); !slices.Equal(v, []aoi.ID{1, 2}) {
		t.Fatalf("visible after admit %v", v)
	}
	if v := a.Visible(1); slices.Contains(v, 4) {
		t.Fatalf("admit changed another view: %v", v)
	}
	evs := a.Update(all)
	want := []aoi.Event{{Observer: 1, Target: 4, Enter: true}}
	if !slices.Equal(evs, want) {
		t.Fatalf("events after admit %v, want %v", evs, want)
	}
}
