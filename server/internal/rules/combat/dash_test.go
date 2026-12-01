package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// wallGround: everything with x ≥ wall is unstandable and a segment
// reaching it is blocked; pit makes one interval of x unstandable without
// blocking the line.
type wallGround struct {
	wall         int64
	pitLo, pitHi int64
}

func (g wallGround) Standable(p geom.Pt) bool {
	return p.X < g.wall && (p.X < g.pitLo || p.X > g.pitHi)
}

func (g wallGround) SegmentBlocked(a, b geom.Pt) bool { return max(a.X, b.X) >= g.wall }

// SEC-003 as DEC-2026-141② restates it: a clear standable goal is taken;
// a wall stops the dash at the last standable point before it; an
// unstandable end walks back along the line in LandStep steps; with no
// standable point the caster stays.
func TestLand(t *testing.T) {
	from := geom.Pt{X: 0, Y: 0}
	open := wallGround{wall: 1 << 40, pitLo: 1 << 40, pitHi: 1 << 40}
	if got := Land(open, from, geom.Pt{X: 6000}); got != (geom.Pt{X: 6000}) {
		t.Errorf("open ground: %v, want the goal", got)
	}
	wall := wallGround{wall: 4050, pitLo: 1 << 40, pitHi: 1 << 40}
	if got := Land(wall, from, geom.Pt{X: 6000}); got != (geom.Pt{X: 4000}) {
		t.Errorf("wall at 4.05 m: %v, want the last 100 mm step before it (4000, 0)", got)
	}
	pit := wallGround{wall: 1 << 40, pitLo: 5550, pitHi: 6500}
	if got := Land(pit, from, geom.Pt{X: 6000}); got != (geom.Pt{X: 5500}) {
		t.Errorf("goal in a pit: %v, want the nearest standable step back (5500, 0)", got)
	}
	shut := wallGround{wall: 50, pitLo: 1 << 40, pitHi: 1 << 40}
	if got := Land(shut, from, geom.Pt{X: 6000}); got != from {
		t.Errorf("no standable point: %v, want no displacement", got)
	}
}

func TestDashPoints(t *testing.T) {
	a := geom.Pt{X: 0, Y: 0}
	if got := Toward(a, geom.Pt{X: 3000, Y: 4000}, 2500); got != (geom.Pt{X: 1500, Y: 2000}) {
		t.Errorf("Toward 2.5 m along 3-4-5: %v", got)
	}
	if got := Toward(a, geom.Pt{X: 3000, Y: 4000}, 6000); got != (geom.Pt{X: 3000, Y: 4000}) {
		t.Errorf("Toward beyond the point: %v, want the point", got)
	}
	if got := Toward(a, geom.Pt{X: -3000, Y: -4000}, 2500); got != (geom.Pt{X: -1500, Y: -2000}) {
		t.Errorf("Toward is mirror symmetric: %v", got)
	}
	if got := Along(a, 90_000, 6000); got != (geom.Pt{X: 0, Y: 6000}) {
		t.Errorf("Along 90°: %v", got)
	}
	if got := Front(geom.Pt{X: 5000}, a, 500); got != (geom.Pt{X: 4500}) {
		t.Errorf("Front: %v, want one radius in front on the dasher's side", got)
	}
	if got := Front(geom.Pt{X: 300}, a, 500); got != a {
		t.Errorf("Front when already that close: %v, want from", got)
	}
	if !OnPath(a, geom.Pt{X: 6000}, geom.Pt{X: 3000, Y: 400}, 500) {
		t.Error("a body 0.4 m beside the path within its 0.5 m radius blocks it")
	}
	if OnPath(a, geom.Pt{X: 6000}, geom.Pt{X: 3000, Y: 600}, 500) || OnPath(a, geom.Pt{X: 6000}, geom.Pt{X: -1000}, 500) {
		t.Error("a body clear of the path, or behind the dasher, does not block it")
	}
	for _, c := range []struct {
		to   geom.Pt
		want uint32
	}{{geom.Pt{X: 1000}, 0}, {geom.Pt{Y: 1000}, 90_000}, {geom.Pt{X: -1000}, 180_000}, {geom.Pt{Y: -1000}, 270_000}, {geom.Pt{X: 1000, Y: 1000}, 45_000}} {
		if got := FacingTo(a, c.to); got != c.want {
			t.Errorf("FacingTo %v: %d, want %d", c.to, got, c.want)
		}
	}
	for _, v := range []int64{0, 1, 24, 25, 1 << 40, (1<<31 - 1) * (1<<31 - 1)} {
		r := Isqrt(v)
		if r*r > v || (r+1)*(r+1) <= v {
			t.Errorf("Isqrt(%d) = %d", v, r)
		}
	}
}
