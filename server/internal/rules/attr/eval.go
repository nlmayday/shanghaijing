package attr

import (
	"fmt"
	"math/big"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// mult is the summed bonus of one authorised independent-multiplier group.
type mult struct {
	group Group
	bps   int64
}

// acc accumulates the sources of one stat in one layer.
type acc struct {
	fixed int64  // base sources + fixed modifiers
	ratio int64  // same-group ratio sum, basis points
	mults []mult // independent multipliers, one per group
}

func (a *acc) add(s Source) error {
	var err error
	switch s.Kind {
	case KindFixed:
		a.fixed, err = num.SafeAdd(a.fixed, s.Raw)
	case KindRatio:
		a.ratio, err = num.SafeAdd(a.ratio, s.Raw)
	case KindIndependentMultiplier:
		for i := range a.mults {
			if a.mults[i].group == s.Group {
				a.mults[i].bps, err = num.SafeAdd(a.mults[i].bps, s.Raw)
				return wrapSafe(s, err)
			}
		}
		a.mults = append(a.mults, mult{group: s.Group, bps: s.Raw})
	}
	return wrapSafe(s, err)
}

func wrapSafe(s Source, err error) error {
	if err != nil {
		return fmt.Errorf("attr: source %s on %s: %w", s.ID, s.Stat, err)
	}
	return nil
}

// merged returns a ⊕ b without modifying either.
func (a acc) merged(b acc) (acc, error) {
	out := acc{}
	var err error
	if out.fixed, err = num.SafeAdd(a.fixed, b.fixed); err != nil {
		return acc{}, err
	}
	if out.ratio, err = num.SafeAdd(a.ratio, b.ratio); err != nil {
		return acc{}, err
	}
	if len(a.mults)+len(b.mults) == 0 {
		return out, nil
	}
	out.mults = append(make([]mult, 0, len(a.mults)+len(b.mults)), a.mults...)
	for _, m := range b.mults {
		found := false
		for i := range out.mults {
			if out.mults[i].group == m.group {
				if out.mults[i].bps, err = num.SafeAdd(out.mults[i].bps, m.bps); err != nil {
					return acc{}, err
				}
				found = true
				break
			}
		}
		if !found {
			out.mults = append(out.mults, m)
		}
	}
	return out, nil
}

// factor returns 1 + bps as a basis-point factor, never below zero.
func factor(bps int64) (int64, error) {
	f, err := num.SafeAdd(num.BPSScale, bps)
	if err != nil {
		return 0, err
	}
	return max(f, 0), nil
}

// eval applies 02_requirements/05 §3.1:
// floor((base + fixed) × (1 + ratio sum) × Π authorised multipliers).
// The floor is taken once, on the exact rational product.
func (a acc) eval() (int64, error) {
	f, err := factor(a.ratio)
	if err != nil {
		return 0, err
	}
	if len(a.mults) == 0 {
		v, err := num.MulDiv(a.fixed, f, num.BPSScale, num.Floor)
		if err != nil {
			return 0, err
		}
		return v, num.CheckSafe(v)
	}
	numer := new(big.Int).Mul(big.NewInt(a.fixed), big.NewInt(f))
	denom := big.NewInt(num.BPSScale)
	scale := big.NewInt(num.BPSScale)
	for _, m := range a.mults {
		mf, err := factor(m.bps)
		if err != nil {
			return 0, err
		}
		numer.Mul(numer, big.NewInt(mf))
		denom.Mul(denom, scale)
	}
	// big.Int.Div is Euclidean; with a positive divisor that is floor.
	q := new(big.Int).Div(numer, denom)
	if !q.IsInt64() {
		return 0, num.ErrUnsafeMagnitude
	}
	v := q.Int64()
	return v, num.CheckSafe(v)
}
