package move

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

const (
	umPerMM = 1000
	// unitScale is the length of a direction's integer vector. A direction
	// is turned into integers once per intent and never accumulated, so
	// the float trigonometry below cannot drift (angle error about 2^-24
	// rad, under 0.02 mm after 250 m).
	unitScale = 1 << 24
	// exactLenMax2 bounds |v|² for which the leg length is computed in
	// micrometres exactly (|v|² × 10^6 fits in int64; legs up to 3 km).
	exactLenMax2 = 9_000_000_000_000
	mdegPerRad   = 180000 / math.Pi
)

// unitVector is angle (millidegrees, 0 = +x, counter-clockwise) as an
// integer vector of length about unitScale.
func unitVector(angleMdeg uint32) geom.Pt {
	s, c := math.Sincos(float64(angleMdeg) / mdegPerRad)
	return geom.Pt{X: int64(math.Round(c * unitScale)), Y: int64(math.Round(s * unitScale))}
}

// facingOf is v's direction in millidegrees, [0, 360000).
func facingOf(v geom.Pt) uint32 {
	a := int64(math.Round(math.Atan2(float64(v.Y), float64(v.X)) * mdegPerRad))
	a %= MaxFacing
	if a < 0 {
		a += MaxFacing
	}
	return uint32(a)
}

// legDen is a leg's length in micrometres, the denominator of the
// position on it: exact to 0.5 µm for legs up to 3 km, and to |v| rounded
// to whole units (× 1000) beyond, which only direction legs reach (their
// vector is about 2^24 long, relative error 3×10^-8).
func legDen(v geom.Pt) int64 {
	n := geom.Dot(v, v)
	if n <= exactLenMax2 {
		return isqrtRound(n * umPerMM * umPerMM)
	}
	return isqrtRound(n) * umPerMM
}

// isqrtFloor is floor(sqrt(n)) for n ≥ 0, integers only.
func isqrtFloor(n int64) int64 {
	if n <= 0 {
		return 0
	}
	x := int64(math.Sqrt(float64(n))) // seed, corrected exactly below
	for x*x > n {
		x--
	}
	for (x+1)*(x+1) <= n {
		x++
	}
	return x
}

// isqrtRound is sqrt(n) rounded to nearest: r with (r-½)² ≤ n < (r+½)²,
// i.e. 4n compared with (2r±1)², computed without overflow for n < 2^62.
func isqrtRound(n int64) int64 {
	r := isqrtFloor(n)
	// round up when n ≥ (r+½)² = r² + r + ¼, i.e. n - r² > r (integers).
	if n-r*r > r {
		r++
	}
	return r
}

// roundDiv is a/b rounded half away from zero, b > 0.
func roundDiv(a, b int64) int64 {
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
