package combat

import (
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// SkillDamageRange is the forecast damage range of one hit of a skill for
// the attacker's current panel (技能提示预计伤害, SkillDisplay.damage_min and
// damage_max). It runs ResolveHit itself — the one damage pipeline, the
// same steps and the same single floor — with its three rolls pinned:
//
//   - low end: the lowest attack sample (ATK_MIN), no crit;
//   - high end: the highest attack sample (ATK_MAX), a crit when the
//     attacker's capped crit chance is above zero, otherwise none;
//   - never blocked (the skill's blockable flag does not narrow a forecast).
//
// The target is a bare standard target: no defense, damage reduction,
// vulnerability, crit resist or crit damage reduction, so the defense step
// multiplies by exactly 1 ("单次命中、未计目标防御", world_combat.proto).
// Configuration has no standard-target defense parameter yet (ISS-248).
// Skill-specific modifiers of behaviour modules (single-target falloff,
// flaw bonus, ...) and conditional stats are not in the forecast; scene is
// the scene modifier row it is read under. A skill with no coefficient and
// no flat value deals no direct damage: 0, 0.
func SkillDamageRange(p Params, attacker attr.Snapshot, scene SceneType, coef num.RatioFP, flat int64) (lo, hi int64, err error) {
	if coef == 0 && flat == 0 {
		return 0, 0, nil
	}
	in := HitInput{Attacker: attacker, TargetAnchors: attr.NodeAnchors{K: 1}, Coefficient: coef, FlatDamage: flat,
		Scene: scene, CanCrit: true}
	low, err := ResolveHit(p, in, boundStreams{})
	if err != nil {
		return 0, 0, err
	}
	crit := critTerms(p.CritCap, &attacker, &in.Target).Chance > 0
	high, err := ResolveHit(p, in, boundStreams{high: true, crit: crit})
	if err != nil {
		return 0, 0, err
	}
	return low.Final, high.Final, nil
}

// boundStreams pins a hit's rolls at one end of their range for the
// forecast: the attack sample at ATK_MIN (u = 0) or ATK_MAX (u = 1: the
// supremum of the [0, 1) draw, so the bound itself), the crit as given,
// never a block.
type boundStreams struct {
	high, crit bool
}

func (b boundStreams) Combat(_, _ uint64, tag string) rng.Stream {
	switch tag {
	case TagAttack:
		if b.high {
			return boundStream{u: 1}
		}
		return boundStream{}
	case TagCrit:
		return boundStream{chance: b.crit}
	}
	return boundStream{}
}

func (boundStreams) Loot(_, _ uint64) rng.Stream { return boundStream{} }
func (boundStreams) Gen(_, _ uint64) rng.Stream  { return boundStream{} }

// boundStream answers every draw with its fixed values.
type boundStream struct {
	u      float64
	chance bool
}

func (boundStream) Uint64() uint64                     { return 0 }
func (boundStream) Uint64N(uint64) uint64              { return 0 }
func (boundStream) IntN(int) int                       { return 0 }
func (s boundStream) Float64() float64                 { return s.u }
func (s boundStream) Chance(_, _ uint64) bool          { return s.chance }
func (boundStream) WeightedPick([]uint64) (int, error) { return 0, nil }
func (boundStream) Audit() rng.Audit                   { return rng.Audit{Purpose: rng.Combat} }
