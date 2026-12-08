package bind

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// trigger rate window: the parameter is a per-second count (02_requirements/05 §8.1).
const (
	millisPerSecond = 1000
	mmPerMetre      = 1000
)

// bindCombat reads combat/combat_rules and skill/status (06_data/04 §5.4,
// §5.8). Parameters the row has no field for (ISS-101: PVP self scale,
// secondary-target lifesteal, triggers, minimum control, interruptible
// windup) are read from the same parameter set by key.
func bindCombat(src Source) (combat.Params, error) {
	row, err := oneRow(src, "combat/combat_rules")
	if err != nil {
		return combat.Params{}, err
	}
	r := rowReader{res: Resolver{Src: src}, row: hardDRGroup(row)}
	p := combat.Params{FormulaVersion: r.str("formula_version"), ConfigHash: src.Hash()}
	for _, s := range r.list("step_order") {
		p.StepOrder = append(p.StepOrder, combat.Step(asString(s)))
	}
	set := r.setOf("crit", "base_rate_ref")
	p.CritCap = num.BPS(r.capOf("CRIT_CHANCE", "hard_cap_ref"))
	p.Scenes = r.scenes()
	p.Heal = combat.HealParams{
		RecoveryWindow:     num.Millis(r.ref("recovery_budget", "window_ms_ref")),
		PVPSelfEffect:      num.RatioFP(r.param(set, "pvp_self_effect_scale")),
		ShieldSingleCap:    num.BPS(r.mapEntry(r.refStr("shield_rules", "cap_ref"), "single_combat")),
		ShieldTotalCap:     num.BPS(r.mapEntry(r.refStr("shield_rules", "cap_ref"), "total")),
		LifestealSecondary: num.BPS(r.param(set, "lifesteal.secondary_target_bps")),
		AreaFalloffWindow:  num.Millis(r.ref("aoe_falloff", "same_target_window_ms_ref")),
		AreaFalloff:        r.falloff(),
	}
	p.Control = combat.ControlParams{
		DRReset:                num.Millis(r.ref("control_dr", "reset_ms_ref")),
		MinControl:             num.Millis(r.param(set, "control_dr.min_effective_ms")),
		InterruptibleWindupMin: num.Millis(r.param(set, "interrupt.interruptible_windup_min_ms")),
		PlayerCastStability:    int(r.ref("interrupt_rules", "default_cast_stability", "player_ref")),
		BossCastStability:      int(r.ref("interrupt_rules", "default_cast_stability", "boss_ref")),
		OnInterruptMPCost:      num.BPS(r.ref("interrupt_rules", "default_on_interrupt", "mp_cost_ratio_bps_ref")),
		OnInterruptCooldown:    num.BPS(r.ref("interrupt_rules", "default_on_interrupt", "cooldown_ratio_bps_ref")),
	}
	for _, ref := range asList(r.at("control_dr", "step_ratios_fp_ref")) {
		p.Control.DRSteps = append(p.Control.DRSteps, num.BPS(r.intRef(asString(ref))))
	}
	statuses, err := bindStatuses(src)
	if err != nil {
		return combat.Params{}, err
	}
	p.Control.Statuses = statuses
	p.Triggers = combat.TriggerParams{
		MaxDepth:      int(r.param(set, "trigger.max_depth")),
		DefaultICD:    num.Millis(r.param(set, "trigger.default_icd_ms")),
		MinICD:        num.Millis(r.param(set, "trigger.min_icd_ms")),
		RatePerWindow: int(r.param(set, "trigger.rate_per_second")),
		RateWindow:    millisPerSecond,
	}
	return p, r.err
}

// drGroupHard is the hard-control group whose sequence combat.ControlParams
// carries (02_requirements/05 §7.1).
const drGroupHard = "HARD"

// hardDRGroup returns row with control_dr reduced to the HARD group's entry
// when control_dr is the per-group list of DEC-2026-081 (a shallow copy;
// the snapshot row is not modified).
func hardDRGroup(row map[string]any) map[string]any {
	list, ok := row["control_dr"].([]any)
	if !ok {
		return row
	}
	out := make(map[string]any, len(row))
	for k, v := range row {
		out[k] = v
	}
	for _, e := range list {
		if m := asMap(e); asString(m["dr_group"]) == drGroupHard {
			out["control_dr"] = m
		}
	}
	return out
}

// scenes reads scene_modifiers; the recovery cap is a per-scene map.
// VEIN_WAR is the formal battlefield of DEC-2026-050, where self heals and
// shields always scale (DEC-2026-073; combat.SceneModifier.AlwaysSelfScale).
func (r *rowReader) scenes() []combat.SceneModifier {
	capRef := r.refStr("recovery_budget", "cap_ref")
	var out []combat.SceneModifier
	for _, e := range asList(r.row["scene_modifiers"]) {
		m := asMap(e)
		scene := asString(m["scene_type"])
		out = append(out, combat.SceneModifier{
			Scene:           combat.SceneType(scene),
			Damage:          num.RatioFP(r.intRef(asString(m["damage_coefficient_fp_ref"]))),
			Heal:            num.RatioFP(r.intRef(asString(m["heal_coefficient_fp_ref"]))),
			Lifesteal:       num.RatioFP(r.intRef(asString(m["lifesteal_efficiency_fp_ref"]))),
			SelfEffect:      num.RatioFP(r.intRef(asString(m["block_and_self_shield_efficiency_fp_ref"]))),
			RecoveryCap:     num.BPS(r.mapEntry(capRef, scene)),
			AlwaysSelfScale: combat.SceneType(scene) == combat.SceneVeinWar,
		})
	}
	return out
}

// falloff reads aoe_falloff.thresholds: a map from_<n> → factor.
func (r *rowReader) falloff() []combat.FalloffStep {
	m := asMap(r.value(r.refStr("aoe_falloff", "thresholds_ref")))
	var out []combat.FalloffStep
	for k, v := range m {
		n, err := strconv.Atoi(strings.TrimPrefix(k, "from_"))
		if err != nil || !strings.HasPrefix(k, "from_") {
			r.fail(fmt.Errorf("aoe_falloff.thresholds: key %q", k))
			continue
		}
		f, _ := v.(int64)
		out = append(out, combat.FalloffStep{FromSeq: n, Factor: num.BPS(f)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FromSeq < out[j].FromSeq })
	return out
}

// capOf reads one attribute_caps row's cap reference for a stat.
func (r *rowReader) capOf(stat, field string) int64 {
	for _, e := range asList(r.row["attribute_caps"]) {
		m := asMap(e)
		if asString(m["stat_id"]) == stat {
			return r.intRef(asString(m[field]))
		}
	}
	r.fail(fmt.Errorf("attribute_caps: no %s row", stat))
	return 0
}

// bindStatuses reads the status dictionary. A LAYERS status without
// max_stacks cannot be validated and is left out (reported by the
// workbench's GetConfigStatus as a binding note is future work).
func bindStatuses(src Source) ([]combat.StatusDef, error) {
	var out []combat.StatusDef
	for _, row := range src.ActiveRows("skill/status") {
		d := combat.StatusDef{
			ID: asString(row["status_id"]), Category: combat.StatusCategory(asString(row["category"])),
			Stack: combat.StackRule(asString(row["stack_rule"])), Dispel: combat.DispelLevel(asString(row["dispel_level"])),
			DRGroup: asString(row["dr_group"]), SuperArmorImmune: row["super_armor_immune"] == true,
			InterruptsChannel: row["interrupts_channel"] == true,
		}
		if v, ok := row["interrupt_power"].(int64); ok {
			d.InterruptPower = int(v)
		}
		if v, ok := row["max_stacks"].(int64); ok {
			d.MaxStacks = int(v)
		}
		for _, e := range asList(row["end_rules"]) {
			d.EndRules = append(d.EndRules, combat.EndRule(asString(e)))
		}
		dm := asMap(row["death_map_change"])
		d.KeepOnDeath = dm["on_death"] != nil && dm["on_death"] != "REMOVE"
		d.KeepOnMapChange = dm["on_map_change"] != nil && dm["on_map_change"] != "REMOVE"
		if kb := asMap(row["knockback"]); kb != nil {
			mm, err := metresToMillimetres(kb["default_distance_m"])
			if err != nil {
				return nil, fmt.Errorf("skill/status %s: %w", d.ID, err)
			}
			d.KnockbackDistance = num.Millimetres(mm)
			w, _ := kb["same_target_window_ms"].(int64)
			d.KnockbackWindow = num.Millis(w)
		}
		if d.Stack == combat.StackLayers && d.MaxStacks < 1 {
			continue // max_stacks not entered yet (reported to the data line)
		}
		out = append(out, d)
	}
	return out, nil
}

// metresToMillimetres converts a _m value (integer or decimal with at most
// three places, data/README.md §5) to millimetres without floats.
func metresToMillimetres(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x * mmPerMetre, nil
	case yamlx.Decimal:
		whole, frac, _ := strings.Cut(string(x), ".")
		if len(frac) > 3 {
			return 0, fmt.Errorf("metres %s: more than three decimals", x)
		}
		return strconv.ParseInt(whole+frac+strings.Repeat("0", 3-len(frac)), 10, 64)
	}
	return 0, fmt.Errorf("metres: %#v", v)
}
