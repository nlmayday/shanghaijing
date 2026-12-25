package attr

import (
	"math/big"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Attribution splits each stat's value over its sources in the stat's unit
// for the character window (UI-CHAR-002, 02_requirements/05 §10.5). It is
// not a second formula: the values come from compute; attribution re-runs
// the same accumulation (accumulate) and only divides the computed totals.
//
//   - Contribution: permanent sources share the uncapped permanent value,
//     combat sources the uncapped combat increment (combined minus
//     permanent), in proportion to their weight in the accumulator: a fixed
//     source its raw value, a ratio source accumulated base × ratio, an
//     authorised multiplier (base × (1 + ratios)) × multiplier.
//   - Share: the permanent cut (uncapped − capped permanent) is taken from
//     the positive permanent contributions in proportion, the combat cut
//     from the positive combat contributions (§10: permanent caps first,
//     then the combat cap on the sum). Negative sources are never cut.
//
// Every split is exact on integers by largest remainder (ties go to the
// earlier source in the aggregation's sorted order), so the shares plus
// the stat's Adjustment add up to the effective value and the cut parts to
// the overflow.

// attribute fills Contribution and Share of the panel rows; rows[i] holds
// the rows of stat i in the order of src, as panel builds them.
func (p Params) attribute(layer Layer, src []Source, conds []ConditionTag, res *[NumStats]result, rows *[NumStats][]SourceDetail) {
	accs, err := accumulate(layer, src, conds)
	if err != nil {
		return // compute accumulated the same sources without error
	}
	var bySt [NumStats][]Source
	for _, s := range src {
		if s.Layer == LayerCombat && layer == LayerPermanent {
			continue
		}
		lo, hi, two := fanOut(s.Stat)
		bySt[lo] = append(bySt[lo], s)
		if two {
			bySt[hi] = append(bySt[hi], s)
		}
	}
	for i := range bySt {
		r := &res[i]
		split(bySt[i], rows[i], conds, LayerPermanent, accs[i].perm, r.permU, r.permU-r.permC)
		if layer != LayerCombat {
			continue
		}
		all, err := accs[i].perm.merged(accs[i].comb)
		if err != nil {
			continue
		}
		inc := r.combU - r.permU
		split(bySt[i], rows[i], conds, LayerCombat, all, inc, r.permC+inc-r.combC)
	}
}

// split attributes target over the active sources of layer l and takes cut
// from their positive contributions.
func split(src []Source, rows []SourceDetail, conds []ConditionTag, l Layer, a acc, target, cut int64) {
	var idx []int
	var w []*big.Rat
	for k, s := range src {
		if s.Layer == l && holds(s.Conditions, conds) {
			idx = append(idx, k)
			w = append(w, weight(s, a))
		}
	}
	if len(idx) == 0 {
		return
	}
	c, ok := apportion(target, w)
	if !ok {
		return // weights cancel out: the stat's Adjustment carries target
	}
	cuts := make([]int64, len(c))
	if cut > 0 {
		pos := make([]*big.Rat, len(c))
		var sum int64
		for k, v := range c {
			pos[k] = big.NewRat(max(v, 0), 1)
			sum += max(v, 0)
		}
		if cut <= sum {
			cuts, _ = apportion(cut, pos)
		}
	}
	for k, row := range idx {
		rows[row].Contribution = c[k]
		rows[row].Share = c[k] - cuts[k]
	}
}

// weight is a source's part of its accumulator (see the package comment).
func weight(s Source, a acc) *big.Rat {
	scale := big.NewRat(num.BPSScale, 1)
	switch s.Kind {
	case KindRatio:
		w := new(big.Rat).Mul(big.NewRat(a.fixed, 1), big.NewRat(s.Raw, 1))
		return w.Quo(w, scale)
	case KindIndependentMultiplier:
		f, err := factor(a.ratio)
		if err != nil {
			return new(big.Rat)
		}
		w := new(big.Rat).Mul(big.NewRat(a.fixed, 1), big.NewRat(f, 1))
		w.Mul(w, big.NewRat(s.Raw, 1))
		return w.Quo(w, scale.Mul(scale, scale))
	}
	return big.NewRat(s.Raw, 1)
}

// apportion splits target over w in proportion, exactly, by largest
// remainder; ok is false when the weights sum to zero and target does not.
func apportion(target int64, w []*big.Rat) ([]int64, bool) {
	out := make([]int64, len(w))
	total := new(big.Rat)
	for _, x := range w {
		total.Add(total, x)
	}
	if total.Sign() == 0 {
		return out, target == 0
	}
	t := big.NewRat(target, 1)
	rems := make([]*big.Rat, len(w))
	left := target
	for k, x := range w {
		q := new(big.Rat).Mul(t, x)
		q.Quo(q, total)
		fl := new(big.Int).Div(q.Num(), q.Denom()) // Euclidean: floor, the denominator is positive
		if !fl.IsInt64() {
			return make([]int64, len(w)), false
		}
		out[k] = fl.Int64()
		left -= out[k]
		rems[k] = q.Sub(q, new(big.Rat).SetInt(fl))
	}
	order := make([]int, len(w))
	for k := range order {
		order[k] = k
	}
	slices.SortStableFunc(order, func(a, b int) int { return rems[b].Cmp(rems[a]) })
	for k := 0; left > 0 && k < len(order); k++ {
		out[order[k]]++
		left--
	}
	return out, true
}

// withAdjustment sets v's Adjustment to the effective value minus the
// shares, so the rows always add up even where a split had to give up.
func withAdjustment(v StatValue) StatValue {
	sum := int64(0)
	for _, d := range v.Sources {
		sum += d.Share
	}
	v.Adjustment = v.Effective - sum
	return v
}
