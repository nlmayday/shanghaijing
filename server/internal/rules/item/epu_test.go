package item

import (
	"math/big"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The int64 fast path and the big.Rat fallback agree, including overflow.
func TestEPUArithmetic(t *testing.T) {
	big1 := NewEPU(1<<62, 3)
	sum := big1.Add(big1)
	want := new(big.Rat).Add(big.NewRat(1<<62, 3), big.NewRat(1<<62, 3))
	if sum.rat().Cmp(want) != 0 {
		t.Errorf("overflowing add %v", sum)
	}
	prod := big1.Mul(NewEPU(7, 1))
	if prod.rat().Cmp(new(big.Rat).Mul(big.NewRat(1<<62, 3), big.NewRat(7, 1))) != 0 {
		t.Errorf("overflowing mul %v", prod)
	}
	if !NewEPU(1, 3).Add(NewEPU(1, 6)).Equal(NewEPU(1, 2)) || !NewEPU(3, -6).Equal(NewEPU(-1, 2)) {
		t.Error("fractions")
	}
	if NewEPU(1, 3).Sub(NewEPU(1, 2)).Sign() != -1 || (EPU{}).Sign() != 0 || prod.Sign() != 1 {
		t.Error("sign")
	}
	if NewEPU(2, 3).Div(NewEPU(4, 3)).Cmp(NewEPU(1, 2)) != 0 || prod.Div(prod).Cmp(NewEPU(1, 1)) != 0 {
		t.Error("div")
	}
	if NewEPU(-5, 1).Cmp(NewEPU(3, 1)) != -1 || NewEPU(-5, 1).Cmp(NewEPU(-7, 1)) != 1 || prod.Cmp(big1) != 1 {
		t.Error("cmp")
	}
	cases := []struct {
		e    EPU
		mode num.Rounding
		want int64
	}{
		{NewEPU(5, 2), num.Floor, 2}, {NewEPU(5, 2), num.Ceil, 3}, {NewEPU(5, 2), num.HalfUp, 3},
		{NewEPU(5, 2), num.HalfEven, 2}, {NewEPU(-5, 2), num.HalfUp, -3}, {NewEPU(7, 2), num.HalfEven, 4},
	}
	for _, c := range cases {
		got, err := c.e.Round(c.mode)
		if err != nil || got != c.want {
			t.Errorf("Round(%v, %v) = %d, %v; want %d", c.e, c.mode, got, err, c.want)
		}
		viaBig, err := roundBig(c.e.rat(), c.mode)
		if err != nil || viaBig != c.want {
			t.Errorf("roundBig(%v, %v) = %d, %v", c.e, c.mode, viaBig, err)
		}
	}
	if _, err := roundBig(big.NewRat(1, 2), 0); err == nil {
		t.Error("unknown rounding accepted")
	}
	if _, err := prod.MulInt(1 << 20).Round(num.Floor); err == nil {
		t.Error("overflowing round accepted")
	}
	if s := NewEPU(1, 3).String(); s != "0.333" || NewEPU(1, 4).Float64() != 0.25 {
		t.Errorf("display %s", s)
	}
}
