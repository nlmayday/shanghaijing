package move_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// cliff is w01's west cliff blk_qh_1 (data/maps/w01/map.yaml, mm) behind a
// WallsNear that, like mapdata's, lists only the edges whose bounding boxes
// meet the asked box. The other test terrains list every edge whatever the
// box, which hid the frontend's diag-drift repro (build a08f5439): sliding
// south along the east face round the inner corner at (18.9, 79.4) m, the
// step's own box no longer reached the next edge down, the slide did not
// see it, and the walker went into the cliff and on through it.
type cliff struct{}

var cliffPoly = []geom.Pt{{X: 7700, Y: 59700}, {X: 10700, Y: 60000}, {X: 13300, Y: 62100}, {X: 16300, Y: 62300}, {X: 18700, Y: 63600}, {X: 19000, Y: 66700},
	{X: 19200, Y: 69900}, {X: 18600, Y: 73100}, {X: 18800, Y: 76300}, {X: 18900, Y: 79400}, {X: 19900, Y: 82500}, {X: 20000, Y: 85700}, {X: 19400, Y: 88900},
	{X: 19600, Y: 92100}, {X: 19700, Y: 95200}, {X: 20800, Y: 98400}, {X: 18600, Y: 100800}, {X: 15900, Y: 101700}, {X: 12900, Y: 101800}, {X: 9900, Y: 101600},
	{X: 7600, Y: 103900}, {X: 5500, Y: 102400}, {X: 4600, Y: 99300}, {X: 5700, Y: 96100}, {X: 6900, Y: 93000}, {X: 6100, Y: 89800}, {X: 6000, Y: 86700},
	{X: 4300, Y: 83600}, {X: 5800, Y: 80400}, {X: 6100, Y: 77300}, {X: 6900, Y: 74200}, {X: 6300, Y: 71000}, {X: 4700, Y: 67900}, {X: 5600, Y: 64700}, {X: 5500, Y: 61600}}

func (cliff) Size() geom.Pt                    { return geom.Pt{X: 220_000, Y: 220_000} }
func (cliff) Standable(p geom.Pt) bool         { return !geom.InsideOrOn(cliffPoly, p) }
func (cliff) SegmentBlocked(_, _ geom.Pt) bool { return false }
func (cliff) WallsNear(lo, hi geom.Pt, buf []geom.Seg) []geom.Seg {
	for k, a := range cliffPoly {
		b := cliffPoly[(k+1)%len(cliffPoly)]
		if max(a.X, b.X) < lo.X || min(a.X, b.X) > hi.X || max(a.Y, b.Y) < lo.Y || min(a.Y, b.Y) > hi.Y {
			continue
		}
		buf = append(buf, geom.Seg{A: a, B: b})
	}
	return buf
}

const cliffSpeed = 4500 // mm/s, the dev-host walk speed of the repro

// walkOutside steps m for n ticks and fails at the first position inside
// the cliff.
func walkOutside(t *testing.T, m *move.Mover, at num.Millis, n int, what string) num.Millis {
	t.Helper()
	for i := 0; i < n; i++ {
		at += tickMs
		m.Step(at, cliffSpeed, cliff{}, move.Free)
		if !(cliff{}).Standable(m.Pos()) {
			t.Fatalf("%s: tick %d at %v, inside the cliff", what, i, m.Pos())
		}
	}
	return at
}

// The repro: slide south-west along the east face (key S), then turn into
// the cliff (key A+S, due west) or on south-south-west at any moment of the
// slide; no tick may end inside the cliff.
func TestSlideRoundInnerCornerStaysOutside(t *testing.T) {
	for k := 0; k < 60; k++ {
		for _, turn := range []uint32{180_000, 200_000, 160_000, 225_000, 270_000} {
			m := move.NewMover(geom.Pt{X: 19_800, Y: 82_000}, 0, 0)
			m.Direction(1, 225_000, move.Free)
			at := walkOutside(t, &m, 0, k, "slide")
			m.Direction(2, turn, move.Free)
			walkOutside(t, &m, at, 40, "after the turn")
		}
	}
}

// blind is a map whose WallsNear misses its one blocker: whatever the
// slide gets wrong, the step that would end inside a blocker is refused.
type blind struct{}

var blindPoly = []geom.Pt{{X: 50_000, Y: 0}, {X: 60_000, Y: 0}, {X: 60_000, Y: 100_000}, {X: 50_000, Y: 100_000}}

func (blind) Size() geom.Pt                                     { return geom.Pt{X: 200_000, Y: 200_000} }
func (blind) Standable(p geom.Pt) bool                          { return !geom.InsideOrOn(blindPoly, p) }
func (blind) SegmentBlocked(_, _ geom.Pt) bool                  { return false }
func (blind) WallsNear(_, _ geom.Pt, buf []geom.Seg) []geom.Seg { return buf }

// A direction step that would end inside a blocker (from a standable
// position) is rejected: the walker keeps its last position and stops.
func TestStepIntoBlockerRejected(t *testing.T) {
	m := move.NewMover(geom.Pt{X: 49_000, Y: 50_000}, 0, 0)
	m.Direction(1, 0, move.Free)
	var last geom.Pt
	for at := num.Millis(tickMs); at <= 1000; at += tickMs {
		last = m.Pos()
		m.Step(at, 5000, blind{}, move.Free)
		if !(blind{}).Standable(m.Pos()) {
			t.Fatalf("t=%d: at %v inside the blocker", at, m.Pos())
		}
	}
	if m.Moving() || m.Pos() != last || m.Pos().X < 49_750 {
		t.Fatalf("at %v moving %v, want stopped at the last step before the blocker (last %v)", m.Pos(), m.Moving(), last)
	}
	// Walking away afterwards is free.
	m.Direction(2, 180_000, move.Free)
	m.Step(1050, 5000, blind{}, move.Free)
	if p := m.Pos(); p.X >= last.X || !m.Moving() {
		t.Fatalf("walking away: at %v moving %v", p, m.Moving())
	}
}

// A walker already inside a blocker (placed there before this guard) may
// still move, so it can walk out.
func TestStepInsideBlockerMayLeave(t *testing.T) {
	m := move.NewMover(geom.Pt{X: 55_000, Y: 50_000}, 0, 0)
	m.Direction(1, 180_000, move.Free)
	for at := num.Millis(tickMs); at <= 2000; at += tickMs {
		m.Step(at, 5000, blind{}, move.Free)
	}
	if p := m.Pos(); !(blind{}).Standable(p) {
		t.Fatalf("still inside at %v", p)
	}
}

// Head-on and oblique walks into the cliff from points within 1 cm of its
// inner corner (18.9, 79.4) m and outer corner (18.8, 76.3) m, both
// adopted claims (whole mm) and points the slide itself reaches.
func TestWalkIntoCliffCornersStaysOutside(t *testing.T) {
	for _, v := range []geom.Pt{{X: 18_900, Y: 79_400}, {X: 18_800, Y: 76_300}} {
		for dx := int64(-10); dx <= 10; dx++ {
			for dy := int64(-10); dy <= 10; dy++ {
				start := geom.Pt{X: v.X + dx, Y: v.Y + dy}
				if !(cliff{}).Standable(start) {
					continue
				}
				for a := uint32(90_000); a <= 270_000; a += 15_000 {
					m := move.NewMover(start, 0, 0)
					m.Direction(1, a, move.Free)
					walkOutside(t, &m, 0, 20, "corner walk")
				}
			}
		}
	}
}
