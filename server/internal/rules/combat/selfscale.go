package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// SelfEffectScaled reports whether a self-applied effect whose row
// carries pvp_self_effect_scale_ref is scaled (05 §6.5, DEC-2026-073): it
// is applied by its holder, and the caster is in player combat or the
// scene always scales (formal battlefields). The same test as self heals
// and shields.
func SelfEffectScaled(p Params, scene SceneType, selfCast, casterInPVP bool) (bool, error) {
	sc, ok := p.scene(scene)
	if !ok {
		return false, fmt.Errorf("%w: scene %q has no modifier row", ErrInvalidInput, scene)
	}
	return selfScale(sc, selfCast, casterInPVP, false), nil
}

// SelfScaledStat is a self-scaled stat effect's value: floor(v × the PVP
// self-effect scale) (金身诀 25% → 12.5%, 不动壁 格挡率 25% → 12.5%; 04 §6.2).
func SelfScaledStat(p Params, v int64) int64 {
	out, err := num.MulDiv(v, int64(p.Heal.PVPSelfEffect), num.RatioScale, num.Floor)
	if err != nil {
		return v
	}
	return out
}
