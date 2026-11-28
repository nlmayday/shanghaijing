package skill

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// extendParams fills the mana and budget parameters (P0-A08) from
// testdata/catalog.json.
func extendParams(t testing.TB, p *Params) {
	t.Helper()
	var f catalogFile
	loadJSON(t, "testdata/catalog.json", &f)
	m := f.Mana
	p.Mana = ManaParams{
		Base:                 num.RatioFP(m.BaseFP),
		PerBudget:            num.RatioFP(m.PerBudgetFP),
		PerCooldownSecond:    num.RatioFP(m.PerCooldownSFP),
		HPRatioWeight:        m.HPRatioWeight,
		HardControlPerSecond: num.RatioFP(m.HardControlFP),
		DisplacementPerMetre: num.RatioFP(m.DisplacementFP),
		LightFunction:        num.RatioFP(m.LightFunctionFP),
		HeavyFunction:        num.RatioFP(m.HeavyFunctionFP),
		BaseRegen:            num.BPS(m.BaseRegenBPS),
		PeakWindow:           num.Millis(m.PeakWindowMS),
	}
	for _, r := range f.Ranges {
		p.Budget.Ranges = append(p.Budget.Ranges, BudgetRange{
			Class: r.Class, CoefMin: num.RatioFP(r.CoefMinFP), CoefMax: num.RatioFP(r.CoefMaxFP),
			CooldownMin: num.Millis(r.CDMinMS), CooldownMax: num.Millis(r.CDMaxMS),
			HPRatioMin: num.BPS(r.HPMinBPS), HPRatioMax: num.BPS(r.HPMaxBPS),
			ControlMin: num.Millis(r.ControlMinMS), ControlMax: num.Millis(r.ControlMaxMS),
		})
	}
	p.Budget.DisplacementMin = num.Millimetres(f.Limits.DispMinMM)
	p.Budget.DisplacementMax = num.Millimetres(f.Limits.DispMaxMM)
	p.Budget.SelfShieldMax = num.BPS(f.Limits.SelfShieldBPS)
}
