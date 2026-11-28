package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type rngStream = rng.Stream

type jsonHeal struct {
	Heal struct {
		RecoveryWindowMS      int64 `json:"recovery_window_ms"`
		PVPSelfEffectFP       int64 `json:"pvp_self_effect_fp"`
		ShieldSingleCapBPS    int64 `json:"shield_single_cap_bps"`
		ShieldTotalCapBPS     int64 `json:"shield_total_cap_bps"`
		LifestealSecondaryBPS int64 `json:"lifesteal_secondary_bps"`
		AreaFalloffWindowMS   int64 `json:"area_falloff_window_ms"`
		AreaFalloff           []struct {
			FromSeq   int   `json:"from_seq"`
			FactorBPS int64 `json:"factor_bps"`
		} `json:"area_falloff"`
	} `json:"heal"`
}

// extendParams fills the parameters later tasks add (heal, control, triggers).
func extendParams(t testing.TB, p *Params) {
	t.Helper()
	var j jsonHeal
	loadJSON(t, "testdata/params.json", &j)
	h := j.Heal
	p.Heal = HealParams{
		RecoveryWindow:     num.Millis(h.RecoveryWindowMS),
		PVPSelfEffect:      num.RatioFP(h.PVPSelfEffectFP),
		ShieldSingleCap:    num.BPS(h.ShieldSingleCapBPS),
		ShieldTotalCap:     num.BPS(h.ShieldTotalCapBPS),
		LifestealSecondary: num.BPS(h.LifestealSecondaryBPS),
		AreaFalloffWindow:  num.Millis(h.AreaFalloffWindowMS),
	}
	for _, f := range h.AreaFalloff {
		p.Heal.AreaFalloff = append(p.Heal.AreaFalloff, FalloffStep{FromSeq: f.FromSeq, Factor: num.BPS(f.FactorBPS)})
	}
}
