package num

import (
	"fmt"
	"math/bits"
)

// SafeMagnitude is the gameplay-independent safety threshold of
// 02_requirements/05 §10.1: single-character HP, attack, defence and any
// single settlement must not exceed 9×10^15 in magnitude.
const SafeMagnitude int64 = 9_000_000_000_000_000

// CheckSafe returns ErrUnsafeMagnitude if |v| exceeds SafeMagnitude.
func CheckSafe(v int64) error {
	if v > SafeMagnitude || v < -SafeMagnitude {
		return fmt.Errorf("CheckSafe(%d): %w", v, ErrUnsafeMagnitude)
	}
	return nil
}

// AddChecked returns a+b and whether it fits in int64.
func AddChecked(a, b int64) (int64, bool) {
	s := a + b
	return s, (a^s)&(b^s) >= 0
}

// SubChecked returns a-b and whether it fits in int64.
func SubChecked(a, b int64) (int64, bool) {
	d := a - b
	return d, (a^b)&(a^d) >= 0
}

// MulChecked returns a×b and whether it fits in int64.
func MulChecked(a, b int64) (int64, bool) {
	hi, lo := bits.Mul64(abs64(a), abs64(b))
	if hi != 0 {
		return 0, false
	}
	v, err := toSigned(lo, (a < 0) != (b < 0) && lo != 0)
	return v, err == nil
}

// SafeAdd returns a+b, failing with ErrOverflow on int64 overflow and with
// ErrUnsafeMagnitude beyond SafeMagnitude.
func SafeAdd(a, b int64) (int64, error) {
	s, ok := AddChecked(a, b)
	if !ok {
		return 0, fmt.Errorf("SafeAdd(%d, %d): %w", a, b, ErrOverflow)
	}
	return s, CheckSafe(s)
}

// SafeMul returns a×b, failing with ErrOverflow on int64 overflow and with
// ErrUnsafeMagnitude beyond SafeMagnitude.
func SafeMul(a, b int64) (int64, error) {
	p, ok := MulChecked(a, b)
	if !ok {
		return 0, fmt.Errorf("SafeMul(%d, %d): %w", a, b, ErrOverflow)
	}
	return p, CheckSafe(p)
}
