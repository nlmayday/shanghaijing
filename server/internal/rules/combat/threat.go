package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ThreatScale: threat is kept in thousandths of a point, so the per-second
// decay of a small table does not round to nothing (02_requirements/10 §4).
const ThreatScale = 1000

// ThreatParams are a monster's threat rules (02_requirements/10 §4): every
// DecayInterval each entry loses DecayBPS of itself; a new target takes
// over only when its threat is more than SwitchBPS above the current
// target's (hysteresis protection).
type ThreatParams struct {
	DecayBPS      num.BPS
	DecayInterval num.Millis
	SwitchBPS     num.BPS
}

// Validate rejects a non-positive interval or ratios outside [0, 100%].
func (p ThreatParams) Validate() error {
	if p.DecayInterval <= 0 || p.DecayBPS < 0 || p.DecayBPS > num.BPSScale || p.SwitchBPS < 0 {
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
