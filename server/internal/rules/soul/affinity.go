package soul

import (
	"fmt"
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AffinityResult is the state a compatibility value puts a soul in.
type AffinityResult struct {
	State         string
	PassiveScale  num.BPS
	ActiveEnabled bool
}

// AffinityState returns the compatibility tier (02_requirements/08 §15): the
// low tier scales the passive, silence stops both; 守元 keeps part of the
// passive while silent only. Categories outside the affinity rule (natal)
// are always in the top tier.
func AffinityState(p Params, compat int, mutation build.MutationID, cat SourceCategory) (AffinityResult, error) {
	c := p.Craft
	if compat < 0 || compat > c.Repair.Cap {
		return AffinityResult{}, fmt.Errorf("%w: compatibility %d", ErrBadInput, compat)
	}
	if !slices.Contains(c.AffinityCategories, cat) {
		compat = c.Repair.Cap
	}
	for _, t := range c.Affinity {
		if compat < t.Min || compat > t.Max {
			continue
		}
		r := AffinityResult{State: t.State, PassiveScale: t.PassiveScale, ActiveEnabled: t.ActiveEnabled}
		if t.PassiveScale == 0 && mutation != "" && mutation == c.StableMutation {
			r.PassiveScale = c.StablePassiveScale
		}
		return r, nil
	}
	return AffinityResult{}, fmt.Errorf("%w: compatibility %d in no tier", ErrInvalidParams, compat)
}

// ScaledPassiveSources is PassiveSources with the compatibility tier applied
// to each source (one rounding by PassiveRounding).
func ScaledPassiveSources(p Params, inst build.SoulInstance, cat SourceCategory, wearer attr.NodeAnchors) ([]attr.Source, error) {
	st, err := AffinityState(p, inst.Compatibility, inst.MutationID, cat)
	if err != nil {
		return nil, err
	}
	if st.PassiveScale == 0 {
		return nil, nil
	}
	srcs, err := PassiveSources(p, inst, wearer)
	if err != nil || st.PassiveScale == num.BPSScale {
		return srcs, err
	}
	for i := range srcs {
		if srcs[i].Raw, err = st.PassiveScale.Apply(srcs[i].Raw, p.PassiveRounding); err != nil {
			return nil, err
		}
	}
	return srcs, nil
}

// DeathLossInput describes one death for compatibility settlement.
type DeathLossInput struct {
	Category      SourceCategory
	Compatibility int
	RiskTier      string // HUANG, XUAN, DI, TIAN; empty for ordinary field
	Formal        bool   // formal guild war, vein war or tournament
	Dropped       bool   // this soul dropped; it keeps its compatibility
}

// DeathAffinityLoss returns the compatibility lost on a risk-zone death
// (02_requirements/08 §15.1): natal souls, ordinary field, formal battles and
// the dropped soul lose nothing; the loss never goes below zero.
func DeathAffinityLoss(p Params, in DeathLossInput) (int, error) {
	if in.RiskTier == "" || in.Formal || in.Dropped || !slices.Contains(p.Craft.AffinityCategories, in.Category) {
		return 0, nil
	}
	loss, ok := p.Craft.DeathLoss[in.RiskTier]
	if !ok {
		return 0, fmt.Errorf("%w: risk tier %q", ErrUnknown, in.RiskTier)
	}
	return min(loss, max(in.Compatibility, 0)), nil
}

// RepairResult is the price of restoring compatibility.
type RepairResult struct {
	FormulaVersion     string
	Units              int64
	Fragments          int64
	SpiritStone        int64
	CompatibilityAfter int
}

// RepairCost prices restoring up to points of compatibility with
// SOUL-REPAIR-V1: every started unit of points costs grade fragments and
// ceil(base × r_soul) spirit stone, base being the grade's own stone base
// when it has one (凡品, DEC-2026-112) and StoneBase otherwise;
// compatibility never exceeds the cap.
func RepairCost(p Params, inst build.SoulInstance, cat SourceCategory, points int) (RepairResult, error) {
	r := p.Craft.Repair
	if !slices.Contains(p.Craft.AffinityCategories, cat) {
		return RepairResult{}, fmt.Errorf("%w: %s souls are not repaired", ErrBadInput, cat)
	}
	frag, ok := r.Fragments[inst.Grade]
	if !ok || points < 0 {
		return RepairResult{}, fmt.Errorf("%w: grade %q points %d", ErrBadInput, inst.Grade, points)
	}
	points = min(points, max(r.Cap-inst.Compatibility, 0))
	units, err := num.DivCeil(int64(points), int64(r.PointsPerUnit))
	if err != nil {
		return RepairResult{}, err
	}
	per, err := p.realmFee(inst.SoulRealm, r.stoneBase(inst.Grade))
	if err != nil {
		return RepairResult{}, err
	}
	return RepairResult{FormulaVersion: p.FormulaVersion, Units: units, Fragments: units * frag,
		SpiritStone: units * per, CompatibilityAfter: inst.Compatibility + points}, nil
}

// stoneBase is the per-unit spirit stone base of grade g before × r_soul.
func (r RepairParams) stoneBase(g build.Grade) int64 {
	if b, ok := r.StoneBaseByGrade[g]; ok {
		return b
	}
	return r.StoneBase
}

// Fraction is an exact non-negative ratio Num/Den.
type Fraction struct{ Num, Den int64 }

// Float64 returns the fraction as a float, for reports only.
func (f Fraction) Float64() float64 { return float64(f.Num) / float64(f.Den) }

// RepairCapInput is what the cap check reads from other packages: system
// minimum soul valuation bases (02_requirements/11 §7.6), cave drop rates by
// risk tier (02_requirements/08 §16) and the fragment value.
type RepairCapInput struct {
	Valuation     map[build.Grade]int64
	DropRate      map[string]num.BPS
	FragmentValue int64
}

// RepairCapRow is one grade × risk tier × realm line of the cap check.
type RepairCapRow struct {
	Grade    build.Grade
	RiskTier string
	Realm    build.RealmID
	Cost     int64    // one repair unit: spirit stone + fragments × fragment value
	HalfLoss Fraction // cap ratio × drop rate × ceil(valuation × r_soul)
	RatioBPS int64    // Cost / HalfLoss, rounded up
	Over     bool
}

// RepairCapCheck lists, for every grade, risk tier and soul realm, the cost
// of one repair unit against the cap ratio of the conditional soul-loss
// expectation (02_requirements/24 §5). Rows are reported as they are; the
// caller decides which ones must pass (bound ling and bao souls) and reports
// the rest (wild fan souls, P0-G08).
func RepairCapCheck(p Params, in RepairCapInput) ([]RepairCapRow, error) {
	tiers := make([]string, 0, len(in.DropRate))
	for t := range in.DropRate {
		tiers = append(tiers, t)
	}
	sort.Slice(tiers, func(i, j int) bool { return in.DropRate[tiers[i]] < in.DropRate[tiers[j]] })
	var rows []RepairCapRow
	for _, g := range p.Grades {
		for _, tier := range tiers {
			for _, realm := range p.Realms {
				row, err := p.capRow(in, g.Grade, tier, realm)
				if err != nil {
					return nil, err
				}
				rows = append(rows, row)
			}
		}
	}
	return rows, nil
}

func (p Params) capRow(in RepairCapInput, g build.Grade, tier string, realm RealmRow) (RepairCapRow, error) {
	r := p.Craft.Repair
	stone, err := realm.Radicand.Scale(r.stoneBase(g), p.Craft.FeeRounding)
	if err != nil {
		return RepairCapRow{}, err
	}
	val, err := realm.Radicand.Scale(in.Valuation[g], num.Ceil)
	if err != nil {
		return RepairCapRow{}, err
	}
	row := RepairCapRow{Grade: g, RiskTier: tier, Realm: realm.Realm, Cost: stone + r.Fragments[g]*in.FragmentValue,
		HalfLoss: Fraction{Num: int64(r.ExpectedLossCapRatio) * int64(in.DropRate[tier]) * val, Den: num.BPSScale * num.BPSScale}}
	if row.HalfLoss.Num <= 0 {
		return RepairCapRow{}, fmt.Errorf("%w: zero expected loss for %s %s", ErrBadInput, g, tier)
	}
	if row.RatioBPS, err = num.MulDiv(row.Cost*num.BPSScale, row.HalfLoss.Den, row.HalfLoss.Num, num.Ceil); err != nil {
		return RepairCapRow{}, err
	}
	row.Over = row.Cost*row.HalfLoss.Den > row.HalfLoss.Num
	return row, nil
}

// NatalGrade returns the natal soul grade for the character's realm
// (02_requirements/08 §10).
func NatalGrade(p Params, realm build.RealmID) (build.Grade, error) {
	g, ok := p.Craft.NatalGrades[realm]
	if !ok {
		return "", fmt.Errorf("%w: realm %q", ErrUnknown, realm)
	}
	return g, nil
}

// NatalState is a character's natal reselect record.
type NatalState struct {
	FreeUsedRealm build.RealmID // realm whose free reselect (or initial choice) has been used
}

// NatalReselectResult is the price of a natal reselect.
type NatalReselectResult struct {
	FormulaVersion string
	Cost           int64
	Free           bool
	State          NatalState
}

// NatalReselectCost prices reselecting the natal soul: ceil(base × r) of the
// character's realm, free once after each major breakthrough.
func NatalReselectCost(p Params, realm build.RealmID, st NatalState) (NatalReselectResult, error) {
	fee, err := p.realmFee(realm, p.Craft.NatalReselectBase)
	if err != nil {
		return NatalReselectResult{}, err
	}
	res := NatalReselectResult{FormulaVersion: p.FormulaVersion, State: NatalState{FreeUsedRealm: realm}}
	if st.FreeUsedRealm != realm {
		res.Free = true
		return res, nil
	}
	res.Cost = fee
	return res, nil
}
