package num

import (
	"fmt"
	"math"
	"math/bits"
)

// Rounding names one of the four rounding points of 06_data/04 §4. The zero
// value is invalid so that an unset mode is caught rather than defaulted.
type Rounding uint8

// The four rounding modes. See the package documentation for tie handling.
const (
	Floor    Rounding = iota + 1 // floor: toward negative infinity
	Ceil                         // ceil: toward positive infinity
	HalfUp                       // round_half_up: nearest, ties away from zero
	HalfEven                     // bankers: nearest, ties to even
)

var roundingNames = [...]string{
	Floor:    "floor",
	Ceil:     "ceil",
	HalfUp:   "round_half_up",
	HalfEven: "bankers",
}

// Valid reports whether r is one of the four modes.
func (r Rounding) Valid() bool {
	return r >= Floor && r <= HalfEven
}

// String returns the configuration spelling of r.
func (r Rounding) String() string {
	if !r.Valid() {
		return fmt.Sprintf("Rounding(%d)", uint8(r))
	}
	return roundingNames[r]
}

// ParseRounding parses the configuration spelling used by 06_data/04 §4:
// "floor", "ceil", "round_half_up" or "bankers".
func ParseRounding(s string) (Rounding, error) {
	for r := Floor; r <= HalfEven; r++ {
		if roundingNames[r] == s {
			return r, nil
		}
	}
	return 0, fmt.Errorf("parse rounding %q: %w", s, ErrUnknownRounding)
}

func checkMode(mode Rounding) error {
	if !mode.Valid() {
		return fmt.Errorf("%v: %w", mode, ErrUnknownRounding)
	}
	return nil
}

// Div returns a/b rounded by mode.
func Div(a, b int64, mode Rounding) (int64, error) {
	if err := checkMode(mode); err != nil {
		return 0, err
	}
	if b == 0 {
		return 0, fmt.Errorf("Div(%d, %d): %w", a, b, ErrDivideByZero)
	}
	q, err := divMagnitude(0, abs64(a), abs64(b), (a < 0) != (b < 0), mode)
	if err != nil {
		return 0, fmt.Errorf("Div(%d, %d): %w", a, b, err)
	}
	return q, nil
}

// DivFloor returns floor(a/b). Unlike Go's /, it rounds negative quotients
// toward negative infinity.
func DivFloor(a, b int64) (int64, error) { return Div(a, b, Floor) }

// DivCeil returns ceil(a/b).
func DivCeil(a, b int64) (int64, error) { return Div(a, b, Ceil) }

// DivHalfUp returns a/b rounded to nearest, ties away from zero.
func DivHalfUp(a, b int64) (int64, error) { return Div(a, b, HalfUp) }

// DivHalfEven returns a/b rounded to nearest, ties to even.
func DivHalfEven(a, b int64) (int64, error) { return Div(a, b, HalfEven) }

// MulDiv returns a×b/c rounded by mode, using a 128-bit intermediate so the
// product itself never overflows. It fails only if the rounded quotient does
// not fit in int64.
func MulDiv(a, b, c int64, mode Rounding) (int64, error) {
	if err := checkMode(mode); err != nil {
		return 0, err
	}
	if c == 0 {
		return 0, fmt.Errorf("MulDiv(%d, %d, %d): %w", a, b, c, ErrDivideByZero)
	}
	hi, lo := bits.Mul64(abs64(a), abs64(b))
	neg := (a < 0) != (b < 0) != (c < 0)
	q, err := divMagnitude(hi, lo, abs64(c), neg, mode)
	if err != nil {
		return 0, fmt.Errorf("MulDiv(%d, %d, %d): %w", a, b, c, err)
	}
	return q, nil
}

// divMagnitude divides the unsigned 128-bit magnitude hi:lo by d (> 0) and
// rounds the quotient by mode, where neg is the sign of the exact quotient.
// It is the only place in the package that performs an integer quotient.
func divMagnitude(hi, lo, d uint64, neg bool, mode Rounding) (int64, error) {
	if hi >= d {
		return 0, ErrOverflow
	}
	q, r := bits.Div64(hi, lo, d)
	if roundAway(q, r, d, neg, mode) {
		if q == math.MaxUint64 {
			return 0, ErrOverflow
		}
		q++
	}
	return toSigned(q, neg)
}

// roundAway reports whether the truncated magnitude q (with remainder r of
// divisor d) must be increased by one to honour mode.
func roundAway(q, r, d uint64, neg bool, mode Rounding) bool {
	if r == 0 {
		return false
	}
	switch mode {
	case Floor:
		return neg
	case Ceil:
		return !neg
	case HalfUp:
		return r >= d-r
	default: // HalfEven
		rest := d - r
		return r > rest || (r == rest && q&1 == 1)
	}
}

// abs64 returns |v| as uint64; |MinInt64| = 2^63 is representable.
func abs64(v int64) uint64 {
	if v < 0 {
		return uint64(-v) // -MinInt64 wraps to MinInt64, whose uint64 is 2^63
	}
	return uint64(v)
}

// toSigned applies the sign to a magnitude, failing if it does not fit.
func toSigned(mag uint64, neg bool) (int64, error) {
	if neg {
		if mag > 1<<63 {
			return 0, ErrOverflow
		}
		return -int64(mag), nil // mag == 2^63 wraps to MinInt64 as intended
	}
	if mag > math.MaxInt64 {
		return 0, ErrOverflow
	}
	return int64(mag), nil
}
