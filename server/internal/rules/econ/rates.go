package econ

import (
	"math"
	"math/big"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// milli is the fixed-point scale of reward vectors and frequencies.
const milli = 1000

// RewardVector is the four-component reward of 00 §3.1, each component in
// thousandths of its unit: cultivation points, spirit stones, material
// pieces, expected equipment pieces. Components never convert into each
// other.
type RewardVector struct {
	Cultivation int64
	SpiritStone int64
	Material    int64
	Equipment   int64
}

// Scale returns v with every component × n/d, rounded down.
func (v RewardVector) Scale(n, d int64) RewardVector {
	f := func(x int64) int64 {
		r, err := num.MulDiv(x, n, d, num.Floor)
		if err != nil {
			return 0
		}
		return r
	}
	return RewardVector{Cultivation: f(v.Cultivation), SpiritStone: f(v.SpiritStone), Material: f(v.Material), Equipment: f(v.Equipment)}
}

// IsZero reports whether every component is zero.
func (v RewardVector) IsZero() bool { return v == RewardVector{} }

func (v RewardVector) negative() bool {
	return v.Cultivation < 0 || v.SpiritStone < 0 || v.Material < 0 || v.Equipment < 0
}

// Component names one reward component.
type Component string

// The four components.
const (
	ComponentCultivation Component = "CULTIVATION"
	ComponentSpiritStone Component = "SPIRIT_STONE"
	ComponentMaterial    Component = "MATERIAL"
	ComponentEquipment   Component = "EQUIPMENT"
)

// rates holds exact per-hour amounts (or totals) per component in whole
// units. Values are treated as immutable.
type rates struct {
	cult, stone, material, equipment *big.Rat
}

func zeroRates() rates {
	return rates{new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)}
}

// vectorRates converts a milli vector × num/den into whole units.
func vectorRates(v RewardVector, n, d int64) rates {
	f := func(x int64) *big.Rat {
		r := new(big.Rat).SetFrac64(x, milli)
		return r.Mul(r, big.NewRat(n, d))
	}
	return rates{f(v.Cultivation), f(v.SpiritStone), f(v.Material), f(v.Equipment)}
}

func (a rates) add(b rates) rates {
	if a.cult == nil {
		a = zeroRates()
	}
	return rates{
		new(big.Rat).Add(a.cult, b.cult), new(big.Rat).Add(a.stone, b.stone),
		new(big.Rat).Add(a.material, b.material), new(big.Rat).Add(a.equipment, b.equipment),
	}
}

func (a rates) scale(r *big.Rat) rates {
	return rates{
		new(big.Rat).Mul(a.cult, r), new(big.Rat).Mul(a.stone, r),
		new(big.Rat).Mul(a.material, r), new(big.Rat).Mul(a.equipment, r),
	}
}

// RateView is a float rendering of exact rates, for reports and tests.
type RateView struct {
	Stone       float64 // spirit stone, absolute
	StoneR      float64 // spirit stone in r units
	Cultivation float64 // cultivation, absolute
	CultS       float64 // cultivation as a share of S
	Material    float64
	Equipment   float64
}

func ratFloat(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}

func (a rates) view(realm RealmRow) RateView {
	if a.cult == nil {
		a = zeroRates()
	}
	stone := ratFloat(a.stone)
	cult := ratFloat(a.cult)
	return RateView{
		Stone: stone, StoneR: stone / math.Sqrt(float64(realm.Radicand)),
		Cultivation: cult, CultS: cult / float64(realm.StdCultivationPerHour),
		Material: ratFloat(a.material), Equipment: ratFloat(a.equipment),
	}
}

// caps are the limits of one account in whole units; the stone cap is in r
// units and is compared exactly against stone ≤ capR × sqrt(radicand).
type caps struct {
	stoneR    int64
	cult      *big.Rat
	material  *big.Rat
	equipment *big.Rat
}

// stoneWithin reports x ≤ capR × sqrt(radicand) exactly.
func stoneWithin(x *big.Rat, capR int64, radicand num.RealmRadicand) bool {
	if x.Sign() <= 0 {
		return true
	}
	if capR <= 0 {
		return false
	}
	lhs := new(big.Rat).Mul(x, x)
	rhs := new(big.Rat).SetInt64(capR)
	rhs.Mul(rhs, rhs)
	rhs.Mul(rhs, new(big.Rat).SetInt64(int64(radicand)))
	return lhs.Cmp(rhs) <= 0
}

// over returns the components of a that exceed c.
func (a rates) over(c caps, radicand num.RealmRadicand) []Component {
	var out []Component
	if a.cult.Cmp(c.cult) > 0 {
		out = append(out, ComponentCultivation)
	}
	if !stoneWithin(a.stone, c.stoneR, radicand) {
		out = append(out, ComponentSpiritStone)
	}
	if a.material.Cmp(c.material) > 0 {
		out = append(out, ComponentMaterial)
	}
	if a.equipment.Cmp(c.equipment) > 0 {
		out = append(out, ComponentEquipment)
	}
	return out
}
