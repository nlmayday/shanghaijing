package soul

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// Ability value kinds the contract reads.
const KindCoefficient ValueKind = "COEFFICIENT_FP"

// SourceGroupPassive groups soul passive sources.
const SourceGroupPassive attr.Group = "soul.passive"

// AbilityValue returns one numeric component of a species' ability: base ×
// G × A for components that scale, the base otherwise (02_requirements/08 §6,
// §7). Control, displacement, range, durations and counts never scale.
func AbilityValue(p Params, species build.SpeciesID, grade build.Grade, aptitude num.BPS, valueID string) (int64, error) {
	sp, err := p.species(species)
	if err != nil {
		return 0, err
	}
	for _, v := range sp.Values {
		if v.ID == valueID {
			return p.scaleValue(v, grade, aptitude)
		}
	}
	return 0, fmt.Errorf("%w: %s has no ability value %q", ErrUnknown, species, valueID)
}

func (p Params) scaleValue(v ValueComponent, grade build.Grade, aptitude num.BPS) (int64, error) {
	g, err := p.grade(grade)
	if err != nil {
		return 0, err
	}
	if _, err := AptitudeBandOf(p, aptitude); err != nil {
		return 0, err
	}
	if !v.Scales {
		return v.Base, nil
	}
	scaled, err := num.SafeMul(v.Base, int64(g.Coefficient))
	if err != nil {
		return 0, err
	}
	return num.MulDiv(scaled, int64(aptitude), num.RatioScale*num.BPSScale, p.AbilityRounding)
}

// MaxValueMultiplier is the top grade coefficient × the top aptitude, as a
// fixed-point multiplier (1.452 in the design).
func MaxValueMultiplier(p Params) num.RatioFP {
	if len(p.Grades) == 0 || len(p.Bands) == 0 {
		return 0
	}
	g := p.Grades[len(p.Grades)-1].Coefficient
	v, _ := num.MulDiv(int64(g), int64(p.Bands[len(p.Bands)-1].Max), num.BPSScale, num.Floor)
	return num.RatioFP(v)
}

// AbilityContract returns the soul's active ability as a skill contract: the
// species' functional contract with the damage coefficient scaled by grade and
// aptitude. Shield and other scaled components are read with AbilityValue.
func AbilityContract(p Params, inst build.SoulInstance) (skill.Contract, error) {
	sp, err := p.species(inst.SpeciesID)
	if err != nil {
		return skill.Contract{}, err
	}
	c := sp.Skill
	c.ApplyEffectIDs = slices.Clone(c.ApplyEffectIDs)
	c.DispelTags = slices.Clone(c.DispelTags)
	c.FormulaVersion = p.FormulaVersion
	for _, v := range sp.Values {
		if v.Kind != KindCoefficient {
			continue
		}
		x, err := p.scaleValue(v, inst.Grade, inst.Aptitude)
		if err != nil {
			return skill.Contract{}, err
		}
		c.Coefficient = num.RatioFP(x)
	}
	if _, err := p.scaleValue(ValueComponent{}, inst.Grade, inst.Aptitude); err != nil {
		return skill.Contract{}, err
	}
	return c, nil
}

// PassiveBudget is the passive budget index × aptitude, at fixed-point scale
// 10000 (30.8 → 308000).
func PassiveBudget(p Params, grade build.Grade, aptitude num.BPS) (int64, error) {
	g, err := p.grade(grade)
	if err != nil {
		return 0, err
	}
	if _, err := AptitudeBandOf(p, aptitude); err != nil {
		return 0, err
	}
	return num.SafeMul(g.BudgetIndex, int64(aptitude))
}

// PassiveSources returns a soul's passive stat sources computed from the
// wearer's current node anchors, not soul_realm (02_requirements/08 §3, §8).
func PassiveSources(p Params, inst build.SoulInstance, wearer attr.NodeAnchors) ([]attr.Source, error) {
	ps, err := p.passive(inst.PassiveAffix)
	if err != nil {
		return nil, err
	}
	if !allows(ps.Species, inst.SpeciesID) {
		return nil, fmt.Errorf("%w: passive %s not allowed on %s", ErrBadInput, ps.Passive, inst.SpeciesID)
	}
	budget, err := PassiveBudget(p, inst.Grade, inst.Aptitude)
	if err != nil {
		return nil, err
	}
	basis, err := passiveBasis(ps.Basis, wearer)
	if err != nil {
		return nil, err
	}
	scaled, err := num.SafeMul(basis, int64(ps.PerPoint))
	if err != nil {
		return nil, err
	}
	raw, err := num.MulDiv(scaled, budget, num.RatioScale*num.BPSScale, p.PassiveRounding)
	if err != nil {
		return nil, err
	}
	return passiveSourceList(inst, ps, raw), nil
}

func passiveBasis(b ScaleBasis, a attr.NodeAnchors) (int64, error) {
	switch b {
	case BasisFlat:
		return 1, nil
	case BasisNodeAttack:
		return a.Attack, nil
	case BasisNodeHP:
		return a.HP, nil
	case BasisNodeDefense:
		return a.Defense, nil
	}
	return 0, fmt.Errorf("%w: scale basis %q", ErrInvalidParams, b)
}

func passiveSourceList(inst build.SoulInstance, ps PassiveRow, raw int64) []attr.Source {
	key := string(inst.SpeciesID)
	if inst.InstanceID != 0 {
		key = fmt.Sprint(inst.InstanceID)
	}
	var cond []attr.ConditionTag
	if ps.Condition != "" {
		cond = []attr.ConditionTag{ps.Condition}
	}
	out := make([]attr.Source, 0, len(ps.Stats))
	for _, stat := range ps.Stats {
		out = append(out, attr.Source{
			ID:    attr.SourceID(fmt.Sprintf("%s.%s.%s.%s", SourceGroupPassive, key, ps.Passive, stat)),
			Group: SourceGroupPassive, Stat: stat, Kind: attr.KindFixed, Layer: attr.LayerPermanent,
			Conditions: slices.Clone(cond), Raw: raw,
		})
	}
	return out
}

// Triggers returns the soul's mutation as a trigger with its internal cooldown.
func Triggers(p Params, inst build.SoulInstance) ([]combat.Trigger, error) {
	if inst.MutationID == "" {
		return nil, nil
	}
	m, err := p.mutation(inst.MutationID)
	if err != nil {
		return nil, err
	}
	if !allows(m.Species, inst.SpeciesID) {
		return nil, fmt.Errorf("%w: mutation %s not allowed on %s", ErrBadInput, m.Mutation, inst.SpeciesID)
	}
	return []combat.Trigger{{ID: "soul.mutation." + string(m.Mutation), Source: string(m.Mutation),
		EffectID: m.EffectID, MinInterval: m.ICD}}, nil
}

// SoulRealmFor returns soul_realm by source category (02_requirements/08 §3):
// wild souls take the drop region's realm, natal, guild and ranger souls the
// character's current realm, fused souls the highest parent realm.
func SoulRealmFor(p Params, cat SourceCategory, region, character build.RealmID, parents []build.RealmID) (build.RealmID, error) {
	var out build.RealmID
	switch cat {
	case CategoryWild:
		out = region
	case CategoryNatal, CategoryGuild, CategoryRanger:
		out = character
	case CategoryFused:
		best := -1
		for _, r := range parents {
			row, err := p.realm(r)
			if err != nil {
				return "", err
			}
			if row.Order > best {
				best, out = row.Order, r
			}
		}
	default:
		return "", fmt.Errorf("%w: source category %q", ErrUnknown, cat)
	}
	if _, err := p.realm(out); err != nil {
		return "", err
	}
	return out, nil
}
