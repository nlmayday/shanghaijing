package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// P2-A10: the 青丘 rare patrol route (03_content/10 §3.1 稀有巡线 M106) is
// enabled and loaded from the bake, its vertices standable; an unknown ID
// answers nothing.
func TestW01PatrolRoute(t *testing.T) {
	m := w01(t)
	r, ok := m.Route("rare_qh_m106")
	if !ok || len(r) < 5 {
		t.Fatalf("rare_qh_m106 %v %v, want an enabled route of at least five vertices", r, ok)
	}
	if r[0] != (mapdata.Point{X: 58_000, Y: 112_000}) || r[len(r)-1] != (mapdata.Point{X: 118_000, Y: 88_000}) {
		t.Errorf("route ends %v %v, want (58,112) and (118,88)", r[0], r[len(r)-1])
	}
	for i, p := range r {
		if !m.Standable(p) {
			t.Errorf("vertex %d %v is not standable", i, p)
		}
	}
	if _, ok := m.Route("no_such_route"); ok {
		t.Error("unknown route found")
	}
}
