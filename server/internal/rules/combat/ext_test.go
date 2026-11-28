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
	p.Control = loadControl(t)
	var tr struct {
		Triggers struct {
			MaxDepth      int   `json:"max_depth"`
			DefaultICDMS  int64 `json:"default_icd_ms"`
			MinICDMS      int64 `json:"min_icd_ms"`
			RatePerWindow int   `json:"rate_per_window"`
			RateWindowMS  int64 `json:"rate_window_ms"`
		} `json:"triggers"`
	}
	loadJSON(t, "testdata/params.json", &tr)
	p.Triggers = TriggerParams{
		MaxDepth: tr.Triggers.MaxDepth, DefaultICD: num.Millis(tr.Triggers.DefaultICDMS), MinICD: num.Millis(tr.Triggers.MinICDMS),
		RatePerWindow: tr.Triggers.RatePerWindow, RateWindow: num.Millis(tr.Triggers.RateWindowMS),
	}
}

type jsonStatus struct {
	Control struct {
		DRStepsBPS               []int64 `json:"dr_steps_bps"`
		DRResetMS                int64   `json:"dr_reset_ms"`
		MinControlMS             int64   `json:"min_control_ms"`
		InterruptibleWindupMinMS int64   `json:"interruptible_windup_min_ms"`
		PlayerCastStability      int     `json:"player_cast_stability"`
		BossCastStability        int     `json:"boss_cast_stability"`
		OnInterruptMPCostBPS     int64   `json:"on_interrupt_mp_cost_bps"`
		OnInterruptCooldownBPS   int64   `json:"on_interrupt_cooldown_bps"`
	} `json:"control"`
	Statuses []struct {
		ID               string   `json:"id"`
		Category         string   `json:"category"`
		Stack            string   `json:"stack"`
		Dispel           string   `json:"dispel"`
		End              []string `json:"end"`
		DRGroup          string   `json:"dr_group"`
		InterruptPower   int      `json:"interrupt_power"`
		SuperArmorImmune bool     `json:"super_armor_immune"`
		MaxStacks        int      `json:"max_stacks"`
		KnockbackMM      int64    `json:"knockback_distance_mm"`
		KnockbackMS      int64    `json:"knockback_window_ms"`
	} `json:"statuses"`
}

func loadControl(t testing.TB) ControlParams {
	t.Helper()
	var j jsonStatus
	loadJSON(t, "testdata/status.json", &j)
	c := j.Control
	out := ControlParams{
		DRReset:                num.Millis(c.DRResetMS),
		MinControl:             num.Millis(c.MinControlMS),
		InterruptibleWindupMin: num.Millis(c.InterruptibleWindupMinMS),
		PlayerCastStability:    c.PlayerCastStability,
		BossCastStability:      c.BossCastStability,
		OnInterruptMPCost:      num.BPS(c.OnInterruptMPCostBPS),
		OnInterruptCooldown:    num.BPS(c.OnInterruptCooldownBPS),
	}
	for _, v := range c.DRStepsBPS {
		out.DRSteps = append(out.DRSteps, num.BPS(v))
	}
	for _, s := range j.Statuses {
		d := StatusDef{
			ID: s.ID, Category: StatusCategory(s.Category), Stack: StackRule(s.Stack), Dispel: DispelLevel(s.Dispel),
			DRGroup: s.DRGroup, InterruptPower: s.InterruptPower, SuperArmorImmune: s.SuperArmorImmune,
			MaxStacks: s.MaxStacks, KnockbackDistance: num.Millimetres(s.KnockbackMM), KnockbackWindow: num.Millis(s.KnockbackMS),
		}
		for _, e := range s.End {
			d.EndRules = append(d.EndRules, EndRule(e))
		}
		out.Statuses = append(out.Statuses, d)
	}
	return out
}
