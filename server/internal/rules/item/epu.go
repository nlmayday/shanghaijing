package item

import (
	"fmt"
	"math/big"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// EPU is an exact Equipment Power Unit amount (02_requirements/07 §6). Unit
// costs such as 2200/A are not integers, and the budget recheck must tell
// "exactly at budget" from "just over", so EPU is a rational number. Values
// are immutable: every operation returns a new EPU.
type EPU struct {
	r *big.Rat // nil means zero; never mutated after construction
}

// NewEPU returns num/den.
func NewEPU(num, den int64) EPU {
	return EPU{r: big.NewRat(num, den)}
}

func (e EPU) rat() *big.Rat {
	if e.r == nil {
		return new(big.Rat)
	}
	return e.r
}

// Add returns e + o.
func (e EPU) Add(o EPU) EPU { return EPU{r: new(big.Rat).Add(e.rat(), o.rat())} }

// Sub returns e − o.
func (e EPU) Sub(o EPU) EPU { return EPU{r: new(big.Rat).Sub(e.rat(), o.rat())} }

// Mul returns e × o.
func (e EPU) Mul(o EPU) EPU { return EPU{r: new(big.Rat).Mul(e.rat(), o.rat())} }

// MulInt returns e × v.
func (e EPU) MulInt(v int64) EPU {
	return EPU{r: new(big.Rat).Mul(e.rat(), new(big.Rat).SetInt64(v))}
}

// MulFrac returns e × num/den.
func (e EPU) MulFrac(num, den int64) EPU {
	return EPU{r: new(big.Rat).Mul(e.rat(), big.NewRat(num, den))}
}

// Div returns e / o; o must be non-zero.
func (e EPU) Div(o EPU) EPU { return EPU{r: new(big.Rat).Quo(e.rat(), o.rat())} }

// Cmp compares e and o: −1, 0 or +1.
func (e EPU) Cmp(o EPU) int { return e.rat().Cmp(o.rat()) }

// Equal reports e == o.
func (e EPU) Equal(o EPU) bool { return e.Cmp(o) == 0 }

// Sign returns −1, 0 or +1.
func (e EPU) Sign() int { return e.rat().Sign() }

// Float64 returns the nearest float, for display and reports only.
func (e EPU) Float64() float64 {
	f, _ := e.rat().Float64()
	return f
}

// String formats e with three decimals, for display and reports only.
func (e EPU) String() string { return e.rat().FloatString(3) }

// Round returns e as an integer rounded by mode.
func (e EPU) Round(mode num.Rounding) (int64, error) {
	r := e.rat()
	n, d := r.Num(), r.Denom()                      // d > 0
	q, m := new(big.Int).DivMod(n, d, new(big.Int)) // floor, 0 <= m < d
	twice := new(big.Int).Lsh(m, 1)
	up := false
	switch mode {
	case num.Floor:
	case num.Ceil:
		up = m.Sign() != 0
	case num.HalfUp:
		c := twice.Cmp(d)
		up = c > 0 || (c == 0 && n.Sign() >= 0)
	case num.HalfEven:
		c := twice.Cmp(d)
		up = c > 0 || (c == 0 && q.Bit(0) == 1)
	default:
		return 0, fmt.Errorf("item: EPU round: %w", num.ErrUnknownRounding)
	}
	if up {
		q.Add(q, big.NewInt(1))
	}
	if !q.IsInt64() {
		return 0, fmt.Errorf("item: EPU round: %w", num.ErrOverflow)
	}
	return q.Int64(), nil
}
