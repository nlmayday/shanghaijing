package item

import (
	"fmt"
	"math/big"
	"math/bits"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// EPU is an exact Equipment Power Unit amount (02_requirements/07 §6). Unit
// costs such as 2200/A are not integers, and the budget recheck must tell
// "exactly at budget" from "just over", so EPU is a rational number. Values
// are immutable: every operation returns a new EPU.
//
// The common case is a reduced int64 fraction n/d (d > 0), which needs no
// allocation; an operation that would overflow int64 falls back to big.Rat.
type EPU struct {
	n, d int64    // used when r == nil; d == 0 is the zero value and means 0
	r    *big.Rat // never mutated after construction
}

const minInt64 = -1 << 63

// NewEPU returns num/den; den must not be zero.
func NewEPU(num, den int64) EPU {
	if den < 0 {
		if num == minInt64 || den == minInt64 {
			return EPU{r: big.NewRat(num, den)}
		}
		num, den = -num, -den
	}
	return reduce(num, den)
}

func gcd(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func reduce(n, d int64) EPU {
	if n == 0 {
		return EPU{n: 0, d: 1}
	}
	if g := gcd(n, d); g > 1 {
		n, d = n/g, d/g
	}
	return EPU{n: n, d: d}
}

func (e EPU) frac() (int64, int64) {
	if e.d == 0 {
		return 0, 1
	}
	return e.n, e.d
}

func (e EPU) rat() *big.Rat {
	if e.r != nil {
		return e.r
	}
	n, d := e.frac()
	return big.NewRat(n, d)
}

func mul64(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	c := a * b
	if c/b != a || (a == -1 && b == minInt64) || (b == -1 && a == minInt64) {
		return 0, false
	}
	return c, true
}

func add64(a, b int64) (int64, bool) {
	c := a + b
	if (b > 0 && c < a) || (b < 0 && c > a) {
		return 0, false
	}
	return c, true
}

// Add returns e + o.
func (e EPU) Add(o EPU) EPU {
	if e.r == nil && o.r == nil {
		a, b := e.frac()
		c, d := o.frac()
		g := gcd(b, d)
		x, ok1 := mul64(a, d/g)
		y, ok2 := mul64(c, b/g)
		den, ok3 := mul64(b, d/g)
		sum, ok4 := add64(x, y)
		if ok1 && ok2 && ok3 && ok4 {
			return reduce(sum, den)
		}
	}
	return EPU{r: new(big.Rat).Add(e.rat(), o.rat())}
}

// Sub returns e − o.
func (e EPU) Sub(o EPU) EPU { return e.Add(o.neg()) }

func (e EPU) neg() EPU {
	n, d := e.frac()
	if e.r == nil && n != minInt64 {
		return EPU{n: -n, d: d}
	}
	return EPU{r: new(big.Rat).Neg(e.rat())}
}

// Mul returns e × o.
func (e EPU) Mul(o EPU) EPU {
	if e.r == nil && o.r == nil {
		a, b := e.frac()
		c, d := o.frac()
		if a == 0 || c == 0 {
			return EPU{n: 0, d: 1}
		}
		g1, g2 := gcd(a, d), gcd(c, b)
		n, ok1 := mul64(a/g1, c/g2)
		den, ok2 := mul64(b/g2, d/g1)
		if ok1 && ok2 {
			return reduce(n, den)
		}
	}
	return EPU{r: new(big.Rat).Mul(e.rat(), o.rat())}
}

// MulInt returns e × v.
func (e EPU) MulInt(v int64) EPU { return e.Mul(NewEPU(v, 1)) }

// MulFrac returns e × num/den.
func (e EPU) MulFrac(num, den int64) EPU { return e.Mul(NewEPU(num, den)) }

// Div returns e / o; o must be non-zero.
func (e EPU) Div(o EPU) EPU {
	if o.r == nil {
		c, d := o.frac()
		if c != 0 && c != minInt64 {
			return e.Mul(NewEPU(d, c))
		}
	}
	return EPU{r: new(big.Rat).Quo(e.rat(), o.rat())}
}

// Cmp compares e and o: −1, 0 or +1.
func (e EPU) Cmp(o EPU) int {
	if e.r == nil && o.r == nil {
		a, b := e.frac()
		c, d := o.frac()
		return cmp128(a, d, c, b)
	}
	return e.rat().Cmp(o.rat())
}

// cmp128 compares a×d with c×b exactly using 128-bit products.
func cmp128(a, d, c, b int64) int {
	sl, hl, ll := mulSigned(a, d)
	sr, hr, lr := mulSigned(c, b)
	if sl != sr {
		if sl < sr {
			return -1
		}
		return 1
	}
	m := cmpMag(hl, ll, hr, lr)
	if sl < 0 {
		return -m
	}
	return m
}

// mulSigned returns the sign (−1, 0, +1) and 128-bit magnitude of x×y.
func mulSigned(x, y int64) (int, uint64, uint64) {
	if x == 0 || y == 0 {
		return 0, 0, 0
	}
	s := 1
	ux, uy := uint64(x), uint64(y)
	if x < 0 {
		s, ux = -s, -ux
	}
	if y < 0 {
		s, uy = -s, -uy
	}
	hi, lo := bits.Mul64(ux, uy)
	return s, hi, lo
}

func cmpMag(h1, l1, h2, l2 uint64) int {
	switch {
	case h1 < h2 || (h1 == h2 && l1 < l2):
		return -1
	case h1 == h2 && l1 == l2:
		return 0
	}
	return 1
}

// Equal reports e == o.
func (e EPU) Equal(o EPU) bool { return e.Cmp(o) == 0 }

// Sign returns −1, 0 or +1.
func (e EPU) Sign() int {
	if e.r != nil {
		return e.r.Sign()
	}
	n, _ := e.frac()
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// Float64 returns the nearest float, for display and reports only.
func (e EPU) Float64() float64 {
	f, _ := e.rat().Float64()
	return f
}

// String formats e with three decimals, for display and reports only.
func (e EPU) String() string { return e.rat().FloatString(3) }

// Round returns e as an integer rounded by mode.
func (e EPU) Round(mode num.Rounding) (int64, error) {
	if e.r == nil {
		n, d := e.frac()
		v, err := num.Div(n, d, mode)
		if err != nil {
			return 0, fmt.Errorf("item: EPU round: %w", err)
		}
		return v, nil
	}
	return roundBig(e.r, mode)
}

func roundBig(r *big.Rat, mode num.Rounding) (int64, error) {
	n, d := r.Num(), r.Denom() // d > 0
	q, m := new(big.Int).DivMod(n, d, new(big.Int))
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
