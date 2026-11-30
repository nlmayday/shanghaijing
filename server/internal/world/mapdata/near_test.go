package mapdata_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// NearSafeZone (spawn placement, P1-A13): inside a zone or less than the
// margin from it is near; exactly the margin away is not.
func TestNearSafeZone(t *testing.T) {
	m := sample(t)
	cases := []struct {
		name string
		p    mapdata.Point
		near bool
	}{
		{"inside the polygon", mapdata.Point{X: 3000, Y: 3000}, true},
		{"999 mm east of the polygon", mapdata.Point{X: 6999, Y: 3000}, true},
		{"1 m east of the polygon", mapdata.Point{X: 7000, Y: 3000}, false},
		{"near the polygon corner diagonally", mapdata.Point{X: 6700, Y: 6700}, true},
		{"beyond the corner", mapdata.Point{X: 6800, Y: 6800}, false},
		{"circle centre", mapdata.Point{X: 17000, Y: 4000}, true},
		{"999 mm outside the circle", mapdata.Point{X: 17000, Y: 6999}, true},
		{"1 m outside the circle", mapdata.Point{X: 17000, Y: 7000}, false},
	}
	for _, c := range cases {
		if got := m.NearSafeZone(c.p, 1000); got != c.near {
			t.Errorf("%s: near %v, want %v", c.name, got, c.near)
		}
	}
	if m.NearSafeZone(mapdata.Point{X: 7000, Y: 3000}, 0) {
		t.Error("margin 0 outside a zone is near")
	}
}
