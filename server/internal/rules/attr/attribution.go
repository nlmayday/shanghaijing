package attr

import (
	"math/big"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Attribution splits each stat's value over its sources in the stat's unit
// for the character window (UI-CHAR-002, 02_requirements/05 §10.5; ISS-323
// ruling C, 2026-12-26). It is not a second formula: the values come from
// compute; attribution re-reads the same sources and rounds their exact
// parts to the computed totals.
//
//   - Contribution: every source shows its original part of the uncapped
//     value: a fixed source its raw value, a ratio source the accumulated
//     fixed sum × ratio, an authorised multiplier the value entering its
//     zone × (factor − 1); zones chain in group order. A factor clamped at
//     zero (a sum below −100%) splits exactly −100% over the zone's
//     sources by raw. The exact parts add up to the exact uncapped value.
//   - Layers: permanent sources' parts in the permanent layer are rounded
//     to the floored permanent value; in the combat layer what every source
//     adds on top (a permanent ratio applies to combat fixed sources too)
//     is rounded to the combat increment (combined minus permanent).
//   - The cap cut is never spread over the sources: it is the stat's
//     Overflow, one row of its own (rule:stat_cap in the view). Share
//     equals Contribution, so a source row has no overflow.
//
// Rounding is largest remainder on exact rationals (ties go to the earlier
// source in the aggregation's sorted order), so the shares minus the
// Overflow plus the Adjustment (floor, attack interval) add up to the
// effective value.

// attribute fills Contribution and Share of the panel rows; rows[i] holds
// the rows of stat i in the order of src, as panel builds them.
func (p Params) attribute(layer Layer, src []Source, conds []ConditionTag, res *[NumStats]result, rows *[NumStats][]SourceDetail) {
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
		attributeStat(layer, bySt[i], conds, &res[i], rows[i])
	}
}

// attributeStat attributes one stat's uncapped value over its rows.
func attributeStat(layer Layer, src []Source, conds []ConditionTag, r *result, rows []SourceDetail) {
	if len(src) == 0 {
		return
	}
	permUse := make([]bool, len(src))
	allUse := make([]bool, len(src))
	for k, s := range src {
		allUse[k] = holds(s.Conditions, conds)
		permUse[k] = allUse[k] && s.Layer == LayerPermanent
	}
	permParts := parts(src, permUse)
	out, ok := roundTo(r.permU, permParts)
	if !ok {
		return // the stat's Adjustment carries the value
	}
	if layer == LayerCombat {
		allParts := parts(src, allUse)
		for k := range allParts {
			allParts[k].Sub(allParts[k], permParts[k])
		}
		inc, ok := roundTo(r.combU-r.permU, allParts)
		if !ok {
			return
		}
		for k := range out {
			out[k] += inc[k]
		}
	}
	for k, v := range out {
		rows[k].Contribution, rows[k].Share = v, v
	}
}

// parts returns the exact original part of every used source of src (zero
// for the others); the parts add up to the exact value of the used sources
// (eval before its floor).
func parts(src []Source, use []bool) []*big.Rat {
	out := make([]*big.Rat, len(src))
	var fixed, ratio int64
	var groups []Group
	for k, s := range src {
		out[k] = new(big.Rat)
		if !use[k] {
			continue
		}
		switch s.Kind {
		case KindFixed:
			fixed += s.Raw
			out[k].SetInt64(s.Raw)
		case KindRatio:
			ratio += s.Raw
		case KindIndependentMultiplier:
			if !slices.Contains(groups, s.Group) {
				groups = append(groups, s.Group)
			}
		}
	}
	value := big.NewRat(fixed, 1)
	zone(src, use, out, value, func(s Source) bool { return s.Kind == KindRatio }, ratio)
	slices.SortFunc(groups, func(a, b Group) int { return strings.Compare(string(a), string(b)) })
	for _, g := range groups {
		in := func(s Source) bool { return s.Kind == KindIndependentMultiplier && s.Group == g }
		var bps int64
		for k, s := range src {
			if use[k] && in(s) {
				bps += s.Raw
			}
		}
		zone(src, use, out, value, in, bps)
	}
	return out
}

// zone adds the parts of the used sources in one multiplicative zone (the
// ratio sum or one multiplier group, summing to bps) entering at value,
// and multiplies value by the zone's factor (never below zero, as eval).
func zone(src []Source, use []bool, out []*big.Rat, value *big.Rat, in func(Source) bool, bps int64) {
	clamped := num.BPSScale+bps < 0
	div := big.NewRat(num.BPSScale, 1)
	if clamped {
		div = big.NewRat(-bps, 1) // the zone takes exactly value away
	}
	for k, s := range src {
		if !use[k] || !in(s) {
			continue
		}
		part := new(big.Rat).Mul(value, big.NewRat(s.Raw, 1))
		out[k].Add(out[k], part.Quo(part, div))
	}
	value.Mul(value, big.NewRat(max(num.BPSScale+bps, 0), num.BPSScale))
}

// roundTo rounds the exact parts to integers adding up to target, by
// largest remainder; ok is false when target is out of the parts' reach
// (more than one unit per part above their floors, or below them).
func roundTo(target int64, parts []*big.Rat) ([]int64, bool) {
	out := make([]int64, len(parts))
	rems := make([]*big.Rat, len(parts))
	left := target
	for k, x := range parts {
		fl := new(big.Int).Div(x.Num(), x.Denom()) // Euclidean: floor, the denominator is positive
		if !fl.IsInt64() {
			return nil, false
		}
		out[k] = fl.Int64()
		left -= out[k]
		rems[k] = new(big.Rat).Sub(x, new(big.Rat).SetInt(fl))
	}
	if left < 0 || left > int64(len(parts)) {
		return nil, false
	}
	order := make([]int, len(parts))
	for k := range order {
		order[k] = k
	}
	slices.SortStableFunc(order, func(a, b int) int { return rems[b].Cmp(rems[a]) })
	for k := 0; left > 0; k++ {
		out[order[k]]++
		left--
	}
	return out, true
}

// withAdjustment sets v's Adjustment to what the source rows and the cap
// row (−Overflow) leave of the effective value: the floor and the attack
// interval, or the whole value where a rounding had to give up.
func withAdjustment(v StatValue) StatValue {
	sum := int64(0)
	for _, d := range v.Sources {
		sum += d.Share
	}
	v.Adjustment = v.Effective + v.Overflow - sum
	return v
}
