package geom_test

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// w01's west cliff blk_qh_1 (data/maps/w01/map.yaml), mm. (18.9, 79.4) m
// is an inner corner of the walkable side (a reflex polygon vertex),
// (18.8, 76.3) m an outer one.
var qhCliff = []geom.Pt{{X: 7700, Y: 59700}, {X: 10700, Y: 60000}, {X: 13300, Y: 62100}, {X: 16300, Y: 62300}, {X: 18700, Y: 63600}, {X: 19000, Y: 66700},
	{X: 19200, Y: 69900}, {X: 18600, Y: 73100}, {X: 18800, Y: 76300}, {X: 18900, Y: 79400}, {X: 19900, Y: 82500}, {X: 20000, Y: 85700}, {X: 19400, Y: 88900},
	{X: 19600, Y: 92100}, {X: 19700, Y: 95200}, {X: 20800, Y: 98400}, {X: 18600, Y: 100800}, {X: 15900, Y: 101700}, {X: 12900, Y: 101800}, {X: 9900, Y: 101600},
	{X: 7600, Y: 103900}, {X: 5500, Y: 102400}, {X: 4600, Y: 99300}, {X: 5700, Y: 96100}, {X: 6900, Y: 93000}, {X: 6100, Y: 89800}, {X: 6000, Y: 86700},
	{X: 4300, Y: 83600}, {X: 5800, Y: 80400}, {X: 6100, Y: 77300}, {X: 6900, Y: 74200}, {X: 6300, Y: 71000}, {X: 4700, Y: 67900}, {X: 5600, Y: 64700}, {X: 5500, Y: 61600}}

var w01Size = geom.Pt{X: 220_000, Y: 220_000}

func umPoly(p []geom.Pt) []geom.Pt {
	out := make([]geom.Pt, len(p))
	for i, a := range p {
		out[i] = geom.Pt{X: a.X * geom.SlideUnit, Y: a.Y * geom.SlideUnit}
	}
	return out
}

// The frontend's diag-drift repro point (18.903, 79.406) m: due west into
// the cliff 0.4 m stays outside, east of the face.
func TestSlideWestAtCliffInnerCornerStaysOutside(t *testing.T) {
	from := geom.Pt{X: 18_903_000, Y: 79_406_000}
	got := geom.Slide(from, geom.Pt{X: from.X - 400_000, Y: from.Y}, w01Size, edges(qhCliff))
	if got.X < 18_880_000 || geom.InsideOrOn(umPoly(qhCliff), got) {
		t.Fatalf("west from %v: %v", from, got)
	}
}

// From every point within 1 cm of the inner and the outer corner (0.5 mm
// grid) that is outside the cliff, head-on and oblique steps in 72
// directions, five in a row: no step ends inside.
func TestSlideAtCliffCornersNeverEndsInside(t *testing.T) {
	walls, poly := edges(qhCliff), umPoly(qhCliff)
	for _, v := range []geom.Pt{{X: 18_900, Y: 79_400}, {X: 18_800, Y: 76_300}} {
		for dx := int64(-10_000); dx <= 10_000; dx += cornerGridStep {
			for dy := int64(-10_000); dy <= 10_000; dy += cornerGridStep {
				start := geom.Pt{X: v.X*geom.SlideUnit + dx, Y: v.Y*geom.SlideUnit + dy}
				if geom.InsideOrOn(poly, start) {
					continue
				}
				slideNeverInside(t, start, walls, poly)
			}
		}
	}
}

func slideNeverInside(t *testing.T, start geom.Pt, walls []geom.Seg, poly []geom.Pt) {
	t.Helper()
	for a := 0; a < 360; a += 5 {
		r := float64(a) * math.Pi / 180
		step := geom.Pt{X: int64(math.Round(225_000 * math.Cos(r))), Y: int64(math.Round(225_000 * math.Sin(r)))}
		p := start
		for i := 0; i < 5; i++ {
			q := geom.Slide(p, add(p, step), w01Size, walls)
			if geom.InsideOrOn(poly, q) {
				t.Fatalf("from %v at %d°, step %d: %v -> %v inside", start, a, i, p, q)
			}
			p = q
		}
	}
}
