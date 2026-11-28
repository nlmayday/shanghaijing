package num

import (
	"errors"
	"math"
	"testing"
)

// Required vectors from P0-S03 (docs/tasks/P0/README.md): realm multiplier
// r = sqrt(radicand), 02_requirements/11 §4. All computed with integers only.
func TestCeilMulSqrtRequiredVectors(t *testing.T) {
	cases := []struct{ a, b, want int64 }{
		{100, 2, 142},
		{300, 2, 425},
		{1000, 2, 1415},
		{9000, 8, 25456},
	}
	for _, c := range cases {
		got, err := CeilMulSqrt(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("CeilMulSqrt(%d, %d) = %d, %v; want %d", c.a, c.b, got, err, c.want)
		}
	}
}

func TestMulSqrtModes(t *testing.T) {
	cases := []struct {
		a, b                      int64
		floor, ceil, half, banker int64
	}{
		{100, 2, 141, 142, 141, 141},      // 141.42
		{1000, 2, 1414, 1415, 1414, 1414}, // 1414.21
		{10, 8, 28, 29, 28, 28},           // 28.28
		{7, 4, 14, 14, 14, 14},            // exact: 7×2
		{3, 0, 0, 0, 0, 0},                // sqrt(0)
		{0, 5, 0, 0, 0, 0},
		{-100, 2, -142, -141, -141, -141}, // negative coefficient
		{1, 2, 1, 2, 1, 1},                // 1.414
		{1, 3, 1, 2, 2, 2},                // 1.732
	}
	for _, c := range cases {
		want := map[Rounding]int64{Floor: c.floor, Ceil: c.ceil, HalfUp: c.half, HalfEven: c.banker}
		for mode, w := range want {
			got, err := MulSqrt(c.a, c.b, mode)
			if err != nil || got != w {
				t.Errorf("MulSqrt(%d, %d, %v) = %d, %v; want %d", c.a, c.b, mode, got, err, w)
			}
		}
	}
	if got, err := FloorMulSqrt(100, 2); err != nil || got != 141 {
		t.Errorf("FloorMulSqrt(100,2) = %d, %v; want 141", got, err)
	}
}

func TestMulSqrtRatioTies(t *testing.T) {
	// 1 × sqrt(9/4) = 1.5 and 5 × sqrt(1/4) = 2.5 are exact ties.
	cases := []struct {
		cNum, cDen, p, q int64
		mode             Rounding
		want             int64
	}{
		{1, 1, 9, 4, HalfUp, 2},
		{1, 1, 9, 4, HalfEven, 2},
		{5, 1, 1, 4, HalfUp, 3},
		{5, 1, 1, 4, HalfEven, 2},
		{-5, 1, 1, 4, HalfUp, -3},
		{-5, 1, 1, 4, HalfEven, -2},
		{-5, 1, 1, 4, Floor, -3},
		{-5, 1, 1, 4, Ceil, -2},
		{5, -1, 1, 4, Floor, -3},
		{-5, -1, 1, 4, Floor, 2},
		{3, 2, 1, 1, Ceil, 2}, // 1.5 with no sqrt part
		{3, 2, 1, 1, Floor, 1},
	}
	for _, c := range cases {
		got, err := MulSqrtRatio(c.cNum, c.cDen, c.p, c.q, c.mode)
		if err != nil || got != c.want {
			t.Errorf("MulSqrtRatio(%d,%d,%d,%d,%v) = %d, %v; want %d",
				c.cNum, c.cDen, c.p, c.q, c.mode, got, err, c.want)
		}
	}
}

// 02_requirements/22 §2.2: node 20 (A=1615, 06 §3 growth table) weapon row,
// weight 25% (07 §2), per-level base from 22 §2. The design formula also
// applies max(1, ·), which is the caller's rule, not this package's.
func TestMulSqrtRatioEnhancementRow(t *testing.T) {
	bases := []int64{5, 8, 12, 18, 26, 38, 55, 80, 115, 165, 235, 335}
	want := []int64{2, 3, 4, 5, 7, 10, 14, 21, 29, 42, 60, 85}
	for i, base := range bases {
		got, err := MulSqrtRatio(base*2500, 10000, 1615, 1600, Ceil)
		if err != nil || got != want[i] {
			t.Errorf("+%d weapon = %d, %v; want %d", i+1, got, err, want[i])
		}
	}
}

func TestMulSqrtErrors(t *testing.T) {
	bad := []struct {
		cNum, cDen, p, q int64
		mode             Rounding
		want             error
	}{
		{1, 0, 1, 1, Ceil, ErrDivideByZero},
		{1, 1, 1, 0, Ceil, ErrDivideByZero},
		{1, 1, -1, 1, Ceil, ErrDomain},
		{1, 1, 1, -1, Ceil, ErrDomain},
		{1, 1, 1, 1, Rounding(0), ErrUnknownRounding},
		{math.MaxInt64, 1, 4, 1, Ceil, ErrOverflow},
	}
	for _, b := range bad {
		if _, err := MulSqrtRatio(b.cNum, b.cDen, b.p, b.q, b.mode); !errors.Is(err, b.want) {
			t.Errorf("MulSqrtRatio(%d,%d,%d,%d,%v) err = %v; want %v",
				b.cNum, b.cDen, b.p, b.q, b.mode, err, b.want)
		}
	}
	// Largest magnitude that still fits: -2^63 = -(2^62) × sqrt(4).
	got, err := MulSqrtRatio(-(1 << 62), 1, 4, 1, Floor)
	if err != nil || got != math.MinInt64 {
		t.Errorf("MulSqrtRatio(-2^62,1,4,1) = %d, %v; want MinInt64", got, err)
	}
}
