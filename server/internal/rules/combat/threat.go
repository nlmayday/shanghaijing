package combat

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ThreatScale: threat is kept in thousandths of a point, so the per-second
// decay of a small table does not round to nothing (02_requirements/10 §4).
const ThreatScale = 1000

// ThreatParams are a monster's threat rules (02_requirements/10 §4): every
// DecayInterval each entry loses DecayBPS of itself; a new target takes
// over only when its threat is more than SwitchBPS above the current
// target's (hysteresis protection).
//
// HealBPS and TakenBPS are the weights of effective healing and of
// effective damage taken in H (0.5 and 0.25, WORLD-RUNTIME-V1; P2-A06).
type ThreatParams struct {
	DecayBPS      num.BPS
	DecayInterval num.Millis
	SwitchBPS     num.BPS
	HealBPS       num.BPS
	TakenBPS      num.BPS
}

// Validate rejects a non-positive interval or ratios outside [0, 100%].
func (p ThreatParams) Validate() error {
	if p.DecayInterval <= 0 || p.DecayBPS < 0 || p.DecayBPS > num.BPSScale || p.SwitchBPS < 0 ||
		!p.HealBPS.IsProbability() || !p.TakenBPS.IsProbability() {
		return fmt.Errorf("%w: threat params %+v", ErrInvalidInput, p)
	}
	return nil
}

// ThreatOfDamage is the threat of one hit: its effective HP damage (the
// first term of H = 有效生命伤害 + 0.5×有效治疗 + 0.25×有效承伤 + 技能固定仇恨;
// shield absorption is not effective HP damage). Healing, damage taken and
// fixed threat arrive with their systems (P2).
func ThreatOfDamage(hpDamage int64) int64 {
	return max(hpDamage, 0) * ThreatScale
}

// ThreatOfHit is the threat of one hit: its effective HP damage times the
// attacker class's hit factor (镇岳武宗技能命中 ×3, 02_requirements/10 §4;
// 0 counts as 1), floored in ThreatScale units.
func ThreatOfHit(hpDamage int64, factor num.RatioFP) int64 {
	if factor == 0 || factor == num.RatioOne {
		return ThreatOfDamage(hpDamage)
	}
	return scaled(max(hpDamage, 0)*ThreatScale, int64(factor), num.RatioScale)
}

// ThreatOfHeal is the threat of an effective heal (overheal excluded by
// the caller): HealBPS of it.
func ThreatOfHeal(p ThreatParams, effective int64) int64 {
	return scaled(max(effective, 0)*ThreatScale, int64(p.HealBPS), num.BPSScale)
}

// ThreatOfTaken is the threat of effective damage taken: TakenBPS of it.
func ThreatOfTaken(p ThreatParams, taken int64) int64 {
	return scaled(max(taken, 0)*ThreatScale, int64(p.TakenBPS), num.BPSScale)
}

// FixedThreat is a skill's fixed threat as a share coef of the holder's
// current highest threat top (镇岳击 20%, 04 §6.1), floored; it takes no
// class factor.
func FixedThreat(top int64, coef num.RatioFP) int64 {
	return scaled(max(top, 0), int64(max(coef, 0)), num.RatioScale)
}

// scaled is floor(v × num ÷ den) for non-negative v; an overflow saturates
// (threat values stay far below it).
func scaled(v, n, den int64) int64 {
	out, err := num.MulDiv(v, n, den, num.Floor)
	if err != nil {
		return math.MaxInt64
	}
	return out
}

// DecayThreat applies n decay intervals to h, each removing
// floor(h × DecayBPS / 10000).
func DecayThreat(p ThreatParams, h, n int64) int64 {
	for i := int64(0); i < n && h > 0; i++ {
		h -= h * int64(p.DecayBPS) / num.BPSScale
	}
	return h
}

// TakesOver reports whether cand threat replaces the current target's cur:
// cand > cur × (1 + SwitchBPS).
func TakesOver(p ThreatParams, cur, cand int64) bool {
	return cand*num.BPSScale > cur*(num.BPSScale+int64(p.SwitchBPS))
}
