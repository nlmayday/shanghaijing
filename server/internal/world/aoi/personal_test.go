package aoi_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
)

// P2-A18: an object marked Only is seen by that observer alone (a personal
// escort NPC); one marked Hide is seen by everyone but that observer (the
// stand-in NPC the escorter's own escort replaces). Changing the marks
// makes the object leave or enter at the next update; Admit obeys them.
func TestOnlyAndHideFilterViews(t *testing.T) {
	a := newAOI(t)
	p := geom.Pt{X: 100_000, Y: 100_000}
	objs := []aoi.Object{
		{ID: 1, Pos: p, Observer: true},
		{ID: 2, Pos: p, Observer: true},
		{ID: 3, Pos: p, Hide: 1},
		{ID: 4, Pos: p, Only: 1},
	}
	a.Update(objs)
	if v := a.Visible(1); !slices.Equal(v, []aoi.ID{2, 4}) {
		t.Fatalf("escorter sees %v, want [2 4]", v)
	}
	if v := a.Visible(2); !slices.Equal(v, []aoi.ID{1, 3}) {
		t.Fatalf("other sees %v, want [1 3]", v)
	}
	objs[2].Hide, objs[3].Only = 0, 0
	ev := a.Update(objs)
	if v := a.Visible(1); !slices.Equal(v, []aoi.ID{2, 3, 4}) || len(ev) != 2 {
		t.Fatalf("marks cleared: view %v events %v", v, ev)
	}
	objs[3].Only = 2
	a.Update(objs)
	if v := a.Visible(1); !slices.Equal(v, []aoi.ID{2, 3}) {
		t.Fatalf("Only moved to 2: observer 1 sees %v", v)
	}
	got := a.Admit(aoi.Object{ID: 5, Pos: p, Observer: true}, objs)
	if !slices.Equal(got, []aoi.ID{1, 2, 3}) {
		t.Fatalf("admitted view %v", got)
	}
}
