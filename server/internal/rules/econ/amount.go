package econ

import "math/big"

// Amount is an exact rational spirit-stone (or count) amount used where the
// design's expectations are fractional (hourly averages, risk expectation).
// Values are immutable: operations return new Amounts.
type Amount struct {
	r *big.Rat // nil = 0; never mutated after construction
}

// NewAmount returns num/den.
func NewAmount(num, den int64) Amount { return Amount{r: big.NewRat(num, den)} }

func (a Amount) rat() *big.Rat {
	if a.r == nil {
		return new(big.Rat)
	}
	return a.r
}

func amountOf(r *big.Rat) Amount { return Amount{r: r} }

// Add returns a + b.
func (a Amount) Add(b Amount) Amount { return amountOf(new(big.Rat).Add(a.rat(), b.rat())) }

// Sub returns a − b.
func (a Amount) Sub(b Amount) Amount { return amountOf(new(big.Rat).Sub(a.rat(), b.rat())) }

// Mul returns a × b.
func (a Amount) Mul(b Amount) Amount { return amountOf(new(big.Rat).Mul(a.rat(), b.rat())) }

// MulFrac returns a × num/den.
func (a Amount) MulFrac(num, den int64) Amount {
	return amountOf(new(big.Rat).Mul(a.rat(), big.NewRat(num, den)))
}

// Cmp compares a and b.
func (a Amount) Cmp(b Amount) int { return a.rat().Cmp(b.rat()) }

// Equal reports a == b.
func (a Amount) Equal(b Amount) bool { return a.Cmp(b) == 0 }

// Float64 returns the nearest float, for reports.
func (a Amount) Float64() float64 {
	f, _ := a.rat().Float64()
	return f
}

// String formats a with four decimals, for reports.
func (a Amount) String() string { return a.rat().FloatString(4) }
