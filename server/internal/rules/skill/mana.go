package skill

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ErrBudget is returned when a skill leaves the suggested budget ranges
// without a registered exception (02_requirements/04 §4.1, §4.3).
var ErrBudget = errors.New("skill: outside the budget ranges and not registered")

// RouteSoul marks soul abilities, which cost no mana (02_requirements/08 §7;
// resource_rules.soul_ability_cost=0).
const RouteSoul = "SOUL"

// ManaParams are resource_rules.cost_formula and the budget coefficient
// weights of 02_requirements/04 §9.2, plus the regeneration and the peak
// window used by the static metrics.
type ManaParams struct {
	Base                 num.RatioFP // constant term
	PerBudget            num.RatioFP // × budget coefficient C
	PerCooldownSecond    num.RatioFP // × base cooldown in seconds
	HPRatioWeight        int64       // C per 100% max HP (1% max HP = 20 HP = 0.2 A)
	HardControlPerSecond num.RatioFP // C per second of hard control or root
	DisplacementPerMetre num.RatioFP // C per metre
	LightFunction        num.RatioFP // super armor, knockback, mark, slow, anti-heal, cleanse, heal received
	HeavyFunction        num.RatioFP // damage reduction, block, damage share
	BaseRegen            num.BPS     // MP_REGEN base, share of max MP per second
	PeakWindow           num.Millis  // three-second peak window (§4.1)
}

func (m ManaParams) validate() error {
	if m.Base < 0 || m.PerBudget < 0 || m.PerCooldownSecond < 0 || m.HPRatioWeight < 0 ||
		m.HardControlPerSecond < 0 || m.DisplacementPerMetre < 0 || m.LightFunction < 0 || m.HeavyFunction < 0 ||
		!m.BaseRegen.IsProbability() || m.PeakWindow <= 0 {
		return fmt.Errorf("%w: mana params %+v", ErrInvalidParams, m)
	}
	return nil
}

// BudgetRange is one row of the §4.1 suggested-range table. Zero maxima mean
// the column does not apply to the row.
type BudgetRange struct {
	Class                  string
	CoefMin, CoefMax       num.RatioFP
	CooldownMin            num.Millis
	CooldownMax            num.Millis
	HPRatioMin, HPRatioMax num.BPS
	ControlMin, ControlMax num.Millis
}

// BudgetParams hold the §4.1 ranges and the §4.2 function limits.
type BudgetParams struct {
	Ranges          []BudgetRange
	DisplacementMin num.Millimetres // usual single displacement
	DisplacementMax num.Millimetres
	SelfShieldMax   num.BPS // usual single self shield
}

func (b BudgetParams) validate() error {
	for i, r := range b.Ranges {
		if r.Class == "" || r.CoefMin > r.CoefMax || r.CooldownMin > r.CooldownMax || r.HPRatioMin > r.HPRatioMax || r.ControlMin > r.ControlMax {
			return fmt.Errorf("%w: budget range %q", ErrInvalidParams, r.Class)
		}
		for _, o := range b.Ranges[:i] {
			if o.Class == r.Class {
				return fmt.Errorf("%w: budget range %q twice", ErrInvalidParams, r.Class)
			}
		}
	}
	if b.DisplacementMin > b.DisplacementMax || b.SelfShieldMax < 0 {
		return fmt.Errorf("%w: function limits", ErrInvalidParams)
	}
	return nil
}

// ManaCost is the unified formula of §9.2:
// round_half_up(base + per_budget × C + per_cooldown_second × CD seconds).
// Fixed basic attacks and soul abilities cost 0.
func ManaCost(p Params, c Contract) (int64, error) {
	if c.Route == RouteBasic || c.Route == RouteSoul {
		return 0, nil
	}
	const scale = num.RatioScale * num.RatioScale // terms in units of 1e-8
	n := int64(p.Mana.Base) * num.RatioScale
	budget, ok := num.MulChecked(int64(p.Mana.PerBudget), int64(c.BudgetCoefficient))
	if !ok {
		return 0, fmt.Errorf("%w: %s: budget term overflows", ErrInvalidContract, c.SkillID)
	}
	// PerCooldownSecond (fp) × cooldown ms / 1000 → × 10 in units of 1e-8.
	cd, ok := num.MulChecked(int64(p.Mana.PerCooldownSecond), int64(c.Cooldown)*10)
	if !ok {
		return 0, fmt.Errorf("%w: %s: cooldown term overflows", ErrInvalidContract, c.SkillID)
	}
	return num.DivHalfUp(n+budget+cd, scale)
}

// BudgetParts are the items of the budget coefficient C (§9.2).
type BudgetParts struct {
	Damage       num.RatioFP     // all damage coefficients of one single-target cast
	HealShield   num.RatioFP     // attack coefficients of heals and shields
	MaxHPRatio   num.BPS         // heals and shields as a share of max HP
	HardControl  num.Millis      // hard control or root duration
	Displacement num.Millimetres // displacement
	Light        int             // count of light function items
	Heavy        int             // count of heavy function items
}

// BudgetCoefficient sums the §9.2 items into C.
func BudgetCoefficient(p Params, b BudgetParts) num.RatioFP {
	m := p.Mana
	c := int64(b.Damage) + int64(b.HealShield) + int64(b.MaxHPRatio)*m.HPRatioWeight
	ctl, _ := num.MulDiv(int64(b.HardControl), int64(m.HardControlPerSecond), num.MillisPerSecond, num.Floor)
	disp, _ := num.MulDiv(int64(b.Displacement), int64(m.DisplacementPerMetre), num.MillimetresPerMetre, num.Floor)
	c += ctl + disp + int64(b.Light)*int64(m.LightFunction) + int64(b.Heavy)*int64(m.HeavyFunction)
	return num.RatioFP(c)
}

// BudgetException is one row of the §4.3 exception register.
type BudgetException struct {
	SkillID build.SkillID
	Reason  string
}

// BudgetCheck checks a skill against its §4.1 row and the §4.2 function
// limits (displacement range, self-shield cap). A skill listed in the
// exception register passes.
func BudgetCheck(p Params, c Contract, exceptions []BudgetException) error {
	if slices.ContainsFunc(exceptions, func(e BudgetException) bool { return e.SkillID == c.SkillID }) {
		return nil
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s: %s", ErrBudget, c.SkillID, fmt.Sprintf(format, args...))
	}
	b := p.Budget
	if c.Displacement > 0 && (c.Displacement < b.DisplacementMin || c.Displacement > b.DisplacementMax) {
		return bad("displacement %d mm outside [%d, %d]", c.Displacement, b.DisplacementMin, b.DisplacementMax)
	}
	if c.SelfShield > b.SelfShieldMax {
		return bad("self shield %d bps above %d", c.SelfShield, b.SelfShieldMax)
	}
	if c.BudgetClass == "" {
		return nil
	}
	i := slices.IndexFunc(b.Ranges, func(r BudgetRange) bool { return r.Class == c.BudgetClass })
	if i < 0 {
		return fmt.Errorf("%w: %s: unknown budget class %q", ErrInvalidContract, c.SkillID, c.BudgetClass)
	}
	r := b.Ranges[i]
	switch {
	case r.CoefMax > 0 && (c.Coefficient < r.CoefMin || c.Coefficient > r.CoefMax):
		return bad("coefficient %d outside [%d, %d]", c.Coefficient, r.CoefMin, r.CoefMax)
	case r.CooldownMax > 0 && (c.Cooldown < r.CooldownMin || c.Cooldown > r.CooldownMax):
		return bad("cooldown %d outside [%d, %d]", c.Cooldown, r.CooldownMin, r.CooldownMax)
	case r.HPRatioMax > 0 && (c.MaxHPRatio < r.HPRatioMin || c.MaxHPRatio > r.HPRatioMax):
		return bad("max HP share %d outside [%d, %d]", c.MaxHPRatio, r.HPRatioMin, r.HPRatioMax)
	case r.ControlMax > 0 && (c.ControlDuration < r.ControlMin || c.ControlDuration > r.ControlMax):
		return bad("control %d outside [%d, %d]", c.ControlDuration, r.ControlMin, r.ControlMax)
	}
	return nil
}
