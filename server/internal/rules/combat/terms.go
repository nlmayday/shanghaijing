package combat

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Steps that exist only in the terms view of a settlement: the floor to the
// integer result, and the parts of a shield's theoretical value (§6.2).
const (
	StepFloor             Step = "floor"
	StepShieldBaseAttack  Step = "shield_base_attack"
	StepShieldCoefficient Step = "shield_coefficient"
	StepShieldMaxHP       Step = "shield_max_hp"
)

// Term is one step of a settlement written as value = previous × Factor +
// Add (the first step's previous is 0), so the steps multiplied and added in
// order restore the result (architecture rule D2, P1-A20). The factors are
// the formula's own (§4, §6.2) and the chain uses its rounding: one product
// rounded, then the addition, exactly as ResolveHit and ResolveShield do.
// The terms are a view for the settlement detail, built on demand, never on
// the hit path.
type Term struct {
	Step   Step
	Factor float64
	Add    float64
	Value  float64
}

// Reconstruct folds terms in order and returns the last value.
func Reconstruct(terms []Term) float64 {
	v := 0.0
	for _, t := range terms {
		v = num.MulAddF(v, t.Factor, t.Add)
	}
	return v
}

// termChain appends terms and keeps the running value.
type termChain struct {
	out []Term
	v   float64
}

func (c *termChain) add(step Step, factor, add float64) {
	c.v = num.MulAddF(c.v, factor, add)
	c.out = append(c.out, Term{Step: step, Factor: factor, Add: add, Value: c.v})
}

// floor appends the floor to the integer result (negative values to 0, as
// the formulas floor max(v, 0)); v − floor is exact below 2^52.
func (c *termChain) floor() {
	f := math.Floor(max(c.v, 0))
	c.add(StepFloor, 1, f-c.v)
}

// HitTerms writes the hit in → hit (ResolveHit's input and result) as
// terms: attack sample, skill coefficient and flat damage, then one factor
// per step of §4.4 with the hit's own crit and block outcome, then the floor
// to hit.Final. A DOT tick passes DotInstance.HitInput.
func HitTerms(p Params, in HitInput, hit HitResult) ([]Term, error) {
	sc, err := p.checkHit(&in)
	if err != nil {
		return nil, err
	}
	critFactor, blockFactor := 1.0, 1.0
	if hit.Critical {
		critFactor = critTerms(p.CritCap, &in.Attacker, &in.Target).Multiplier
	}
	if hit.Blocked {
		blockFactor = oneMinus(get(&in.Target, attr.StatBlockReduction))
	}
	c := termChain{out: make([]Term, 0, 11)}
	c.add(StepAttackSample, 0, hit.AttackSample)
	c.add(StepSkillCoefficient, in.Coefficient.Float64(), float64(in.FlatDamage))
	c.add(StepCrit, critFactor, 0)
	c.add(StepDamageBonus, onePlus(get(&in.Attacker, attr.StatDamageBonus)), 0)
	c.add(StepVulnerability, onePlus(get(&in.Target, attr.StatVulnerability)), 0)
	c.add(StepDefense, DefenseMultiplier(in.TargetAnchors.K, effectiveDefense(&in.Attacker, &in.Target)), 0)
	c.add(StepDamageReduction, oneMinus(get(&in.Target, attr.StatDamageReduction)), 0)
	c.add(StepScene, sc.Damage.Float64(), 0)
	c.add(StepBlock, blockFactor, 0)
	c.floor()
	if c.v != float64(hit.Final) {
		return nil, fmt.Errorf("%w: terms restore %v, hit final %d", ErrInvalidInput, c.v, hit.Final)
	}
	return c.out, nil
}

// ShieldTerms writes the shield in → res (ResolveShield's input and result)
// as terms: average attack, coefficient and flat value, the max HP share,
// the shield bonus, the PVP self scaling, the floor, and the amount the
// single cap, the same-kind rule and the total capacity removed
// (shield_capacity ends on res.Effective).
func ShieldTerms(p Params, in ShieldInput, res ShieldResult) ([]Term, error) {
	sc, ok := p.scene(in.Scene)
	if !ok {
		return nil, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, in.Scene)
	}
	self := 1.0
	if selfScale(sc, in.SelfCast, in.CasterInPVPCombat, in.SelfScaleExempt) {
		self = p.Heal.PVPSelfEffect.Float64()
	}
	maxHP := get(&in.Target, attr.StatHPMax)
	c := termChain{out: make([]Term, 0, 8)}
	c.add(StepShieldBaseAttack, 0, averageAttack(&in.Caster))
	c.add(StepShieldCoefficient, in.Coefficient.Float64(), float64(in.Flat))
	c.add(StepShieldMaxHP, 1, num.MulF(float64(maxHP), in.MaxHPRatio.Float64()))
	c.add(StepHealTheoretical, onePlus(get(&in.Caster, attr.StatShieldBonus)), 0)
	c.add(StepHealSelfScale, self, 0)
	c.floor()
	c.add(StepShieldCapacity, 1, float64(res.Effective)-c.v)
	return c.out, nil
}
