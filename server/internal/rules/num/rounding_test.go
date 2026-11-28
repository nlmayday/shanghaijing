package num

import (
	"errors"
	"math"
	"testing"
)

// Rounding mode names come from 06_data/04 §4 (each formula field declares one
// of four rounding points).
func TestParseRounding(t *testing.T) {
	cases := []struct {
		in   string
		want Rounding
	}{
		{"floor", Floor},
		{"ceil", Ceil},
		{"round_half_up", HalfUp},
		{"bankers", HalfEven},
	}
	for _, c := range cases {
		got, err := ParseRounding(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseRounding(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
		if got.String() != c.in {
			t.Errorf("%v.String() = %q; want %q", got, got.String(), c.in)
		}
	}
	for _, bad := range []string{"", "round", "FLOOR", "half_even"} {
		if _, err := ParseRounding(bad); !errors.Is(err, ErrUnknownRounding) {
			t.Errorf("ParseRounding(%q) err = %v; want ErrUnknownRounding", bad, err)
		}
	}
	if Rounding(0).Valid() || Rounding(99).Valid() {
		t.Error("zero and out-of-range Rounding must be invalid")
	}
	if Rounding(0).String() == "floor" {
		t.Error("zero Rounding must not stringify as a real mode")
	}
}

type divCase struct {
	a, b                    int64
	floor, ceil, half, bank int64
}

// Boundary cases per P0-S03: exact division, one smallest unit either side of
// a boundary, exact ties, and negative operands (Go's / truncates toward zero,
// which is not floor for negatives).
var divCases = []divCase{
	{a: 10, b: 5, floor: 2, ceil: 2, half: 2, bank: 2},        // exact
	{a: 11, b: 5, floor: 2, ceil: 3, half: 2, bank: 2},        // 2.2
	{a: 9, b: 5, floor: 1, ceil: 2, half: 2, bank: 2},         // 1.8
	{a: 5, b: 2, floor: 2, ceil: 3, half: 3, bank: 2},         // 2.5 tie, even below
	{a: 7, b: 2, floor: 3, ceil: 4, half: 4, bank: 4},         // 3.5 tie, even above
	{a: 14999, b: 10000, floor: 1, ceil: 2, half: 1, bank: 1}, // 1.4999
	{a: 15001, b: 10000, floor: 1, ceil: 2, half: 2, bank: 2}, // 1.5001
	{a: 0, b: 7, floor: 0, ceil: 0, half: 0, bank: 0},
	{a: -10, b: 5, floor: -2, ceil: -2, half: -2, bank: -2}, // exact negative
	{a: -11, b: 5, floor: -3, ceil: -2, half: -2, bank: -2}, // -2.2
	{a: -9, b: 5, floor: -2, ceil: -1, half: -2, bank: -2},  // -1.8
	{a: -5, b: 2, floor: -3, ceil: -2, half: -3, bank: -2},  // -2.5 tie
	{a: -7, b: 2, floor: -4, ceil: -3, half: -4, bank: -4},  // -3.5 tie
	{a: 11, b: -5, floor: -3, ceil: -2, half: -2, bank: -2}, // negative divisor
	{a: -11, b: -5, floor: 2, ceil: 3, half: 2, bank: 2},    // both negative
	{a: -1, b: 10000, floor: -1, ceil: 0, half: 0, bank: 0}, // one unit below zero
	{a: 1, b: 10000, floor: 0, ceil: 1, half: 0, bank: 0},   // one unit above zero
	{a: math.MaxInt64, b: 2, floor: math.MaxInt64 / 2, ceil: math.MaxInt64/2 + 1, half: math.MaxInt64/2 + 1, bank: math.MaxInt64/2 + 1},
	{a: math.MinInt64, b: 2, floor: math.MinInt64 / 2, ceil: math.MinInt64 / 2, half: math.MinInt64 / 2, bank: math.MinInt64 / 2},
	{a: math.MaxInt64, b: math.MinInt64, floor: -1, ceil: 0, half: -1, bank: -1},
}

func TestDivModes(t *testing.T) {
	for _, c := range divCases {
		check := func(name string, got int64, err error, want int64) {
			t.Helper()
			if err != nil || got != want {
				t.Errorf("%s(%d, %d) = %d, %v; want %d", name, c.a, c.b, got, err, want)
			}
		}
		got, err := DivFloor(c.a, c.b)
		check("DivFloor", got, err, c.floor)
		got, err = DivCeil(c.a, c.b)
		check("DivCeil", got, err, c.ceil)
		got, err = DivHalfUp(c.a, c.b)
		check("DivHalfUp", got, err, c.half)
		got, err = DivHalfEven(c.a, c.b)
		check("DivHalfEven", got, err, c.bank)
		got, err = Div(c.a, c.b, Ceil)
		check("Div/Ceil", got, err, c.ceil)
	}
}

func TestDivErrors(t *testing.T) {
	if _, err := DivFloor(1, 0); !errors.Is(err, ErrDivideByZero) {
		t.Errorf("DivFloor(1,0) err = %v; want ErrDivideByZero", err)
	}
	if _, err := DivFloor(math.MinInt64, -1); !errors.Is(err, ErrOverflow) {
		t.Errorf("DivFloor(MinInt64,-1) err = %v; want ErrOverflow", err)
	}
	if _, err := Div(1, 1, Rounding(0)); !errors.Is(err, ErrUnknownRounding) {
		t.Errorf("Div with zero mode err = %v; want ErrUnknownRounding", err)
	}
}

func TestMulDiv(t *testing.T) {
	cases := []struct {
		a, b, c int64
		mode    Rounding
		want    int64
	}{
		{170, 625, 1000, Floor, 106},                                        // 02_requirements/05 §5: floor(170 × 0.625)
		{255, 625, 1000, Floor, 159},                                        // 05 §5: floor(170 × 1.5 × 0.625)
		{95625, 1, 1000, Floor, 95},                                         // 05 §5 PVP: floor(95.625)
		{143437, 1, 1000, Floor, 143},                                       // 05 §5 PVP crit: floor(143.437..)
		{3, 5000, 10000, HalfUp, 2},                                         // 1.5 tie up
		{3, 5000, 10000, HalfEven, 2},                                       // 1.5 tie to even
		{5, 5000, 10000, HalfEven, 2},                                       // 2.5 tie to even
		{-3, 5000, 10000, HalfUp, -2},                                       // -1.5 away from zero
		{-3, 5000, 10000, Floor, -2},                                        // -1.5 floor
		{-3, 5000, 10000, Ceil, -1},                                         // -1.5 ceil
		{3, -5000, -10000, Floor, 1},                                        // signs cancel
		{math.MaxInt64, math.MaxInt64, math.MaxInt64, Floor, math.MaxInt64}, // 128-bit intermediate
		{math.MinInt64, 1, 1, Floor, math.MinInt64},
		{-(1 << 62), 4, 2, Floor, math.MinInt64}, // magnitude 2^63 fits only as negative
	}
	for _, c := range cases {
		got, err := MulDiv(c.a, c.b, c.c, c.mode)
		if err != nil || got != c.want {
			t.Errorf("MulDiv(%d,%d,%d,%v) = %d, %v; want %d", c.a, c.b, c.c, c.mode, got, err, c.want)
		}
	}
	overflow := [][3]int64{
		{1 << 62, 4, 1},
		{math.MaxInt64, math.MaxInt64, 1},
		{math.MinInt64, -1, 1},
	}
	for _, o := range overflow {
		if _, err := MulDiv(o[0], o[1], o[2], Floor); !errors.Is(err, ErrOverflow) {
			t.Errorf("MulDiv(%d,%d,%d) err = %v; want ErrOverflow", o[0], o[1], o[2], err)
		}
	}
	if _, err := MulDiv(1, 1, 0, Floor); !errors.Is(err, ErrDivideByZero) {
		t.Errorf("MulDiv by zero err = %v", err)
	}
	if _, err := MulDiv(1, 1, 1, Rounding(9)); !errors.Is(err, ErrUnknownRounding) {
		t.Errorf("MulDiv bad mode err = %v", err)
	}
}
