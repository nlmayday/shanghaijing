package combat

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Displacement geometry shared by the world runtime (world/combat/cast) and
// the timeline kernel (P1-A21), so a dash lands on the same point in both
// (DEC-2026-140②, 141; one rule, one implementation). Integer millimetres;
// facings in millidegrees, 0 = +x, counter-clockwise.

// LandStep is the walk-back granularity of a landing search along the dash
// line (engineering constant, not a gameplay number; DEC-2026-141②).
const LandStep = 100

// Ground answers the terrain questions of a landing.
type Ground interface {
	Standable(p geom.Pt) bool
	SegmentBlocked(a, b geom.Pt) bool
}

// Land is where a displacement from→goal ends on g (SEC-003 as
// DEC-2026-141② restates it): goal when the line is clear and goal
// standable; otherwise the point nearest goal on the line that is standable
// with a clear line from from, in LandStep steps (a wall stops it at the
// last standable point before it, an unstandable end walks back); from when
// there is none.
func Land(g Ground, from, goal geom.Pt) geom.Pt {
	if goal == from || !g.SegmentBlocked(from, goal) && g.Standable(goal) {
		return goal
	}
	n := Isqrt(geom.Dist2(from, goal))
	for d := n - LandStep; d > 0; d -= LandStep {
		p := geom.Pt{X: from.X + (goal.X-from.X)*d/n, Y: from.Y + (goal.Y-from.Y)*d/n}
		if !g.SegmentBlocked(from, p) && g.Standable(p) {
			return p
		}
	}
	return from
}

// Toward is the point at most limit from a toward b (b itself when nearer;
// limit ≤ 0: b), each axis truncated toward a.
func Toward(a, b geom.Pt, limit int64) geom.Pt {
	d2 := geom.Dist2(a, b)
	if limit <= 0 || d2 <= limit*limit {
		return b
	}
	n := Isqrt(d2)
	return geom.Pt{X: a.X + (b.X-a.X)*limit/n, Y: a.Y + (b.Y-a.Y)*limit/n}
}

// Along is the point dist from a along facing, each axis rounded to the
// millimetre.
func Along(a geom.Pt, facing uint32, dist int64) geom.Pt {
	s, c := math.Sincos(float64(facing) / 1000 * math.Pi / 180)
	return geom.Pt{X: a.X + int64(math.Round(c*float64(dist))), Y: a.Y + int64(math.Round(s*float64(dist)))}
}

// Front is the point r from t toward from (t's side facing from); from
// itself when it is already that close.
func Front(t, from geom.Pt, r int64) geom.Pt {
	d2 := geom.Dist2(t, from)
	if d2 <= r*r {
		return from
	}
	n := Isqrt(d2)
	return geom.Pt{X: t.X + (from.X-t.X)*r/n, Y: t.Y + (from.Y-t.Y)*r/n}
}

// OnPath reports whether a body of radius r at p blocks the dash from→goal:
// it lies ahead of from and the path passes within r of it
// (DEC-2026-141①).
func OnPath(from, goal, p geom.Pt, r int64) bool {
	return geom.Dot(geom.Sub(p, from), geom.Sub(goal, from)) > 0 && !geom.SegDistAtLeast(p, from, goal, r)
}

// FacingTo is the facing from a to b in millidegrees (0 when b is a),
// rounded once from math.Atan2 like Shape's sector test.
func FacingTo(a, b geom.Pt) uint32 {
	d := geom.Sub(b, a)
	if d == (geom.Pt{}) {
		return 0
	}
	m := int64(math.Round(math.Atan2(float64(d.Y), float64(d.X)) * mdegPerRad))
	return uint32(((m % fullTurnMdeg) + fullTurnMdeg) % fullTurnMdeg)
}

// Isqrt is floor(sqrt(v)) for v ≥ 0.
func Isqrt(v int64) int64 {
	r := int64(math.Sqrt(float64(v)))
	for r > 0 && (r > v/r || r*r > v) {
		r--
	}
	for (r+1) <= v/(r+1) && (r+1)*(r+1) <= v {
		r++
	}
	return r
}

// KnockbackGoal is where a knockback of dist from src would put a target at
// tgt before terrain (05 §7.0.1 KNOCKBACK): straight away from src, or along
// src's facing when src stands on tgt. Land then stops it at walls.
func KnockbackGoal(src, tgt geom.Pt, facing uint32, dist int64) geom.Pt {
	if src == tgt {
		return Along(tgt, facing, dist)
	}
	n := Isqrt(geom.Dist2(src, tgt))
	return geom.Pt{X: tgt.X + (tgt.X-src.X)*dist/n, Y: tgt.Y + (tgt.Y-src.Y)*dist/n}
}
