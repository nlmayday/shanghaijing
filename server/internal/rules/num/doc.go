// Package num is the numeric contract at the bottom of the rules tree: value
// types, rounding entry points, exact integer square-root products, explicit
// float rounding helpers and 64-bit safety checks. It imports only the
// standard library and holds no state.
//
// # Types (06_data/04 §4)
//
//   - BPS: basis points (_bps), 10000 = 100%.
//   - RatioFP: fixed-point multiplier (_ratio_fp), RatioScale 10000 = 1.0.
//   - RealmRadicand: the major-realm economy multiplier r = sqrt(radicand),
//     radicand ∈ {1, 2, 4, 8, 16} (02_requirements/11 §4), so r is never
//     stored as a float.
//   - Millis: millisecond duration (_ms, _ttl).
//   - Millimetres: world distance; _m is a metre fixed-point value.
//
// # Rounding
//
// 06_data/04 §4 requires every formula to declare one of four rounding points,
// spelled exactly as ParseRounding accepts them:
//
//   - floor: toward negative infinity.
//   - ceil: toward positive infinity.
//   - round_half_up: nearest integer, ties away from zero. This is the
//     "最近整数四舍五入" used by 02_requirements/10 §2 (monster HP/DEF) and
//     02_requirements/21 §3 (instance base values), and matches Python's
//     Decimal ROUND_HALF_UP used by tools/equipment_growth_validator.py.
//     The design only applies it to non-negative values; for negative values
//     ties go away from zero (-2.5 → -3), symmetric with positive values.
//   - bankers: nearest integer, ties to even.
//
// Every int64 division in this package goes through divMagnitude and names
// one of these modes; Go's / (truncation toward zero) is never used bare. The
// only other quotient is the big-integer floor inside MulSqrtRatio, on
// non-negative operands, documented in place. contract_test.go enforces this.
//
// # Floats
//
// Combat formulas may keep float64 intermediates (02_requirements/05 §3.2).
// The Go spec allows a compiler to fuse x*y+z into one FMA instruction (arm64
// does), which changes the last bit compared with amd64. MulF, MulAddF,
// LerpF and ProductF wrap each product in an explicit float64 conversion,
// which the spec guarantees rounds and therefore prevents fusion. Convert to
// an integer only through FloatToInt (or FloorFloat, CeilFloat,
// RoundHalfUpFloat), which also rejects NaN, infinities and out-of-range
// values instead of relying on Go's implementation-defined conversion.
package num

import "errors"

// Sentinel errors. Functions wrap them with context; test with errors.Is.
var (
	// ErrDivideByZero reports a zero divisor or zero denominator.
	ErrDivideByZero = errors.New("num: divide by zero")
	// ErrOverflow reports a result that does not fit in int64.
	ErrOverflow = errors.New("num: int64 overflow")
	// ErrDomain reports an input outside the function's domain.
	ErrDomain = errors.New("num: value out of domain")
	// ErrUnknownRounding reports a Rounding that is not one of the four modes.
	ErrUnknownRounding = errors.New("num: unknown rounding mode")
	// ErrUnsafeMagnitude reports a value beyond SafeMagnitude.
	ErrUnsafeMagnitude = errors.New("num: value beyond 64-bit safety threshold")
)
