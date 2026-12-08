package geom

import "math/bits"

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

// floorDiv is ⌊n/d⌋ for d ≠ 0.
func floorDiv(n, d int64) int64 {
	q := n / d
	if (n%d != 0) && ((n < 0) != (d < 0)) {
		q--
	}
	return q
}

// mulDiv is ⌊a·b/c⌋ for 0 ≤ a < c and b, c > 0, exact through 128 bits.
func mulDiv(a, b, c int64) int64 {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	q, _ := bits.Div64(hi, lo, uint64(c))
	return int64(q)
}

func absInt(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
