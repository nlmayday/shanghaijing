package num

import (
	"fmt"
	"math/big"
)

var bigOne = big.NewInt(1)

// MulSqrtRatio returns (cNum/cDen) × sqrt(p/q) rounded by mode, computed
// exactly with integers: with x the exact value, N = cNum²·p and
// D = cDen²·q satisfy x² = N/D, and the result is found by comparing squares,
// never by evaluating a square root in floating point.
//
// It covers formulas such as ceil(base × slot weight × sqrt(A/1600)) from
// 02_requirements/22: pass the rational coefficient as cNum/cDen (for example
// base × weight_bps / 10000) and the radicand as p/q. p must be ≥ 0, q > 0,
// cDen ≠ 0; the sign of the result is the sign of cNum/cDen.
func MulSqrtRatio(cNum, cDen, p, q int64, mode Rounding) (int64, error) {
	if err := checkSqrtArgs(cDen, p, q, mode); err != nil {
		return 0, fmt.Errorf("MulSqrtRatio(%d/%d × sqrt(%d/%d)): %w", cNum, cDen, p, q, err)
	}
	num := big.NewInt(cNum)
	num.Mul(num, num).Mul(num, big.NewInt(p))
	den := big.NewInt(cDen)
	den.Mul(den, den).Mul(den, big.NewInt(q))
	// Rounding: floor. Both operands are non-negative, so Quo truncation is
	// floor, and isqrt(floor(N/D)) = floor(sqrt(N/D)).
	n := new(big.Int).Quo(num, den)
	n.Sqrt(n)
	neg := (cNum < 0) != (cDen < 0)
	if sqrtRoundAway(n, num, den, neg, mode) {
		n.Add(n, bigOne)
	}
	if !n.IsUint64() {
		return 0, fmt.Errorf("MulSqrtRatio(%d/%d × sqrt(%d/%d)): %w", cNum, cDen, p, q, ErrOverflow)
	}
	v, err := toSigned(n.Uint64(), neg)
	if err != nil {
		return 0, fmt.Errorf("MulSqrtRatio(%d/%d × sqrt(%d/%d)): %w", cNum, cDen, p, q, err)
	}
	return v, nil
}

func checkSqrtArgs(cDen, p, q int64, mode Rounding) error {
	if err := checkMode(mode); err != nil {
		return err
	}
	if cDen == 0 || q == 0 {
		return ErrDivideByZero
	}
	if p < 0 || q < 0 {
		return ErrDomain
	}
	return nil
}

// sqrtRoundAway reports whether n = floor(|x|), where |x|² = N/D, must be
// increased by one to honour mode for a value of sign neg.
func sqrtRoundAway(n, num, den *big.Int, neg bool, mode Rounding) bool {
	switch mode {
	case Floor, Ceil:
		sq := new(big.Int).Mul(n, n)
		if sq.Mul(sq, den).Cmp(num) == 0 {
			return false // exact
		}
		return (mode == Floor) == neg
	default: // HalfUp, HalfEven: compare |x| with n + 1/2 via (2n+1)²·D vs 4N
		t := new(big.Int).Lsh(n, 1)
		t.Add(t, bigOne)
		t.Mul(t, t).Mul(t, den)
		c := t.Cmp(new(big.Int).Lsh(num, 2))
		if c != 0 {
			return c < 0
		}
		return mode == HalfUp || n.Bit(0) == 1
	}
}

// MulSqrt returns a × sqrt(b) rounded by mode, computed exactly with integers.
func MulSqrt(a, b int64, mode Rounding) (int64, error) {
	return MulSqrtRatio(a, 1, b, 1, mode)
}

// CeilMulSqrt returns ceil(a × sqrt(b)), for example ceil(100 × √2) = 142.
func CeilMulSqrt(a, b int64) (int64, error) { return MulSqrt(a, b, Ceil) }

// FloorMulSqrt returns floor(a × sqrt(b)).
func FloorMulSqrt(a, b int64) (int64, error) { return MulSqrt(a, b, Floor) }
