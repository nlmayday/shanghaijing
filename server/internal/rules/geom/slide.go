package geom

// Wall slide (总指挥 2026-12-08, user feedback): a direction walk that runs
// into a blocker keeps its component along the wall and drops the one into
// it; only where both axes are blocked (an inner corner) does it stop. The
// rule is the client predictor's (web/src/world/predict/step.ts
// walkDirection) so both sides walk the same path:
//
//  1. the whole step from→full is clear: go to full;
//  2. otherwise bisect the step slideRounds times (fractions k/1024 of the
//     step) for the farthest clear point; if it is at least one millimetre
//     from `from`, stop there (the wall is reached this step);
//  3. otherwise the walker is already against the blocker: step along x
//     only, (full.X, from.Y), if that moves and is clear; else along y
//     only, (from.X, full.Y), if that moves and is clear; else stay.
//
// “Clear” is step.ts stepClear: both ends rounded to whole millimetres (half
// away from zero; the client's Math.round on positive map coordinates),
// the same rounded point needs no check, anything else asks the map's
// segment test (an end not standable, or touching a blocker edge).

// slideRounds is the bisection depth of step.ts (BISECT_ROUNDS).
const slideRounds = 10

// SlideKind says which rule of Slide produced the step's end.
type SlideKind uint8

// Slide outcomes.
const (
	SlideFull  SlideKind = iota + 1 // the whole step was clear
	SlideReach                      // stopped at the farthest clear point
	SlideAxis                       // already against a blocker: slid on one axis
	SlideStuck                      // blocked on both axes: did not move
)

// Slide is one direction-walk step from `from` toward `full`, both in
// 1/unit millimetres (unit 1000: micrometres, so the bisection keeps
// sub-millimetre precision like the client's float position). blocked
// answers whether the step between two whole-millimetre points is blocked.
func Slide(from, full Pt, unit int64, blocked func(a, b Pt) bool) (Pt, SlideKind) {
	if clearStep(from, full, unit, blocked) {
		return full, SlideFull
	}
	d := Sub(full, from)
	lo, hi := int64(0), int64(1)<<slideRounds
	for range slideRounds {
		mid := (lo + hi) / 2
		if clearStep(from, along(from, d, mid), unit, blocked) {
			lo = mid
		} else {
			hi = mid
		}
	}
	if reach := along(from, d, lo); Dist2(reach, from) >= unit*unit {
		return reach, SlideReach
	}
	if x := (Pt{X: full.X, Y: from.Y}); full.X != from.X && clearStep(from, x, unit, blocked) {
		return x, SlideAxis
	}
	if y := (Pt{X: from.X, Y: full.Y}); full.Y != from.Y && clearStep(from, y, unit, blocked) {
		return y, SlideAxis
	}
	return from, SlideStuck
}

// along is from + d × k/2^slideRounds, each axis rounded half away from zero.
func along(from, d Pt, k int64) Pt {
	const den = int64(1) << slideRounds
	return Pt{X: from.X + RoundDiv(d.X*k, den), Y: from.Y + RoundDiv(d.Y*k, den)}
}

// clearStep is step.ts stepClear on points in 1/unit millimetres.
func clearStep(a, b Pt, unit int64, blocked func(a, b Pt) bool) bool {
	ra, rb := ToMM(a, unit), ToMM(b, unit)
	return ra == rb || !blocked(ra, rb)
}

// ToMM is p (in 1/unit millimetres) in whole millimetres, each axis
// rounded half away from zero.
func ToMM(p Pt, unit int64) Pt {
	return Pt{X: RoundDiv(p.X, unit), Y: RoundDiv(p.Y, unit)}
}

// RoundDiv is a/b rounded half away from zero, b > 0.
func RoundDiv(a, b int64) int64 {
	neg := a < 0
	if neg {
		a = -a
	}
	q, r := a/b, a%b
	if r >= b-r {
		q++
	}
	if neg {
		return -q
	}
	return q
}
