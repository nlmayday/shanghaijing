package attrs

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Configuration references of the base stats.
const (
	refCritRate = "param:COMBAT-COMBAT-RULES-V1/crit.base_rate"
	refCritMult = "param:COMBAT-COMBAT-RULES-V1/crit.damage_multiplier"
)

// BaseFrom reads Base from the configuration: the crit parameters and
// the bound skill package's base regeneration (resource_rules
// base_regen_bps_ref).
func BaseFrom(src bind.Source, b bind.Bundle) (Base, error) {
	if err := b.Err(bind.Skill); err != nil {
		return Base{}, fmt.Errorf("attrs: base: %w", err)
	}
	res := bind.Resolver{Src: src}
	rate, err := res.Int(refCritRate)
	if err != nil {
		return Base{}, fmt.Errorf("attrs: base: %w", err)
	}
	mult, err := res.Int(refCritMult)
	if err != nil {
		return Base{}, fmt.Errorf("attrs: base: %w", err)
	}
	return Base{CritRate: num.BPS(rate), CritMult: num.BPS(mult), MPRegen: b.Skill.Params.Mana.BaseRegen}, nil
}
