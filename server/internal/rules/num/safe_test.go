package num

import (
	"errors"
	"math"
	"testing"
)

// 02_requirements/05 §10.1: gameplay-independent safety threshold 9×10^15 for
// single-character HP, attack, defence and any single settlement.
func TestSafeThreshold(t *testing.T) {
	if SafeMagnitude != 9_000_000_000_000_000 {
		t.Fatalf("SafeMagnitude = %d", SafeMagnitude)
	}
	for _, v := range []int64{0, SafeMagnitude, -SafeMagnitude, 1} {
		if err := CheckSafe(v); err != nil {
			t.Errorf("CheckSafe(%d) = %v; want nil", v, err)
		}
	}
	for _, v := range []int64{SafeMagnitude + 1, -SafeMagnitude - 1, math.MaxInt64, math.MinInt64} {
		if err := CheckSafe(v); !errors.Is(err, ErrUnsafeMagnitude) {
			t.Errorf("CheckSafe(%d) = %v; want ErrUnsafeMagnitude", v, err)
		}
	}
}

type checkedCase struct {
	a, b int64
	ok   bool
}

func runChecked(t *testing.T, name string, op func(a, b int64) (int64, bool),
	exact func(a, b int64) int64, cases []checkedCase) {
	t.Helper()
	for _, c := range cases {
		got, ok := op(c.a, c.b)
		if ok != c.ok || (ok && got != exact(c.a, c.b)) {
			t.Errorf("%s(%d,%d) = %d,%v; want ok=%v", name, c.a, c.b, got, ok, c.ok)
		}
	}
}

func TestAddChecked(t *testing.T) {
	runChecked(t, "AddChecked", AddChecked, func(a, b int64) int64 { return a + b }, []checkedCase{
		{1, 2, true},
		{math.MaxInt64, 0, true},
		{math.MaxInt64, 1, false},
		{math.MinInt64, -1, false},
		{math.MinInt64, math.MaxInt64, true},
		{-5, 3, true},
	})
}

func TestSubChecked(t *testing.T) {
	runChecked(t, "SubChecked", SubChecked, func(a, b int64) int64 { return a - b }, []checkedCase{
		{5, 3, true},
		{math.MinInt64, 1, false},
		{math.MaxInt64, -1, false},
		{0, math.MinInt64, false},
		{-1, math.MinInt64, true},
	})
}

func TestMulChecked(t *testing.T) {
	runChecked(t, "MulChecked", MulChecked, func(a, b int64) int64 { return a * b }, []checkedCase{
		{3, 4, true},
		{0, math.MinInt64, true},
		{math.MinInt64, 1, true},
		{math.MinInt64, -1, false},
		{-1, math.MinInt64, false},
		{1 << 32, 1 << 31, false},
		{1 << 31, 1 << 31, true},
		{-(1 << 31), 1 << 32, true},
		{math.MaxInt64, 2, false},
		{-3, -4, true},
	})
}

func TestSafeArithmetic(t *testing.T) {
	if v, err := SafeAdd(SafeMagnitude-1, 1); err != nil || v != SafeMagnitude {
		t.Errorf("SafeAdd at threshold = %d, %v", v, err)
	}
	if _, err := SafeAdd(SafeMagnitude, 1); !errors.Is(err, ErrUnsafeMagnitude) {
		t.Errorf("SafeAdd past threshold err = %v", err)
	}
	if _, err := SafeAdd(math.MaxInt64, 1); !errors.Is(err, ErrOverflow) {
		t.Errorf("SafeAdd int64 overflow err = %v", err)
	}
	if v, err := SafeMul(3_000_000_000_000_000, 3); err != nil || v != SafeMagnitude {
		t.Errorf("SafeMul at threshold = %d, %v", v, err)
	}
	if _, err := SafeMul(3_000_000_000_000_001, 3); !errors.Is(err, ErrUnsafeMagnitude) {
		t.Errorf("SafeMul past threshold err = %v", err)
	}
	if _, err := SafeMul(math.MaxInt64, 2); !errors.Is(err, ErrOverflow) {
		t.Errorf("SafeMul int64 overflow err = %v", err)
	}
}
