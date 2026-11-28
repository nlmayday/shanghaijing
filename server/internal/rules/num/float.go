package num

import (
	"fmt"
	"math"
)

// The Go spec lets the compiler fuse x*y+z into one FMA, skipping the
// rounding of x*y; arm64 does this, amd64 (default GOAMD64=v1) does not. An
// explicit float64(...) conversion forces that rounding, so every product
// below is wrapped in one. Formula code must build float chains from these
// helpers instead of writing a*b+c directly.

// MulF returns a×b rounded to float64.
func MulF(a, b float64) float64 { return float64(a * b) }

// MulAddF returns a×b+c with the product rounded before the addition (never
// fused).
func MulAddF(a, b, c float64) float64 { return float64(a*b) + c }

// LerpF returns lo + (hi-lo)×u with the product rounded before the addition,
// the attack-sampling shape of 02_requirements/05 §3.2.
func LerpF(lo, hi, u float64) float64 { return lo + float64((hi-lo)*u) }

// ProductF multiplies xs left to right, rounding after every step. The empty
// product is 1.
func ProductF(xs ...float64) float64 {
	p := 1.0
	for _, x := range xs {
		p = float64(p * x)
	}
	return p
}

// int64 range as float64: [-2^63, 2^63).
const (
	minInt64Float = -0x1p63
	maxInt64Float = 0x1p63
)

// FloatToInt rounds x by mode and converts it to int64. NaN, infinities and
// results outside the int64 range return ErrDomain (Go's own conversion of
// such values is implementation-defined and differs between CPUs).
func FloatToInt(x float64, mode Rounding) (int64, error) {
	if err := checkMode(mode); err != nil {
		return 0, err
	}
	var r float64
	switch mode {
	case Floor:
		r = math.Floor(x)
	case Ceil:
		r = math.Ceil(x)
	case HalfUp:
		r = math.Round(x) // ties away from zero
	default:
		r = math.RoundToEven(x)
	}
	if math.IsNaN(r) || r < minInt64Float || r >= maxInt64Float {
		return 0, fmt.Errorf("FloatToInt(%v, %v): %w", x, mode, ErrDomain)
	}
	return int64(r), nil
}

// FloorFloat returns floor(x) as int64.
func FloorFloat(x float64) (int64, error) { return FloatToInt(x, Floor) }

// CeilFloat returns ceil(x) as int64.
func CeilFloat(x float64) (int64, error) { return FloatToInt(x, Ceil) }

// RoundHalfUpFloat returns x rounded to nearest, ties away from zero.
func RoundHalfUpFloat(x float64) (int64, error) { return FloatToInt(x, HalfUp) }
