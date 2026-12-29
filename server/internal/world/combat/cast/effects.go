package cast

import (
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// collisionProjectile is skills.collision PROJECTILE.
const collisionProjectile = "PROJECTILE"

// actsOnSelf is effects trigger.acts_on SELF (ISS-379).
const actsOnSelf = "SELF"

// EffectDef is one skill/effects row as the kernel's effect container
// reads it (06_data/04 §5.8; architecture §6). Numbers stay the row's: the
// kernel hands them to the formula library (DotTick, ResolveShield,
// ResolveHit) and never computes with them itself.
type EffectDef struct {
	ID, Kind, Status, Handler string
	// StatID is a STAT effect's stat_id (the attribute its flat_value
	// moves: MOVE_SPEED_BONUS for a slow).
	StatID             string
	Duration, Interval num.Millis
	Coef               num.RatioFP
	Flat               int64
	MaxHPRatio         num.BPS
	// MaxMPRatio is max_mp_ratio_bps: a timed heal's share of max MP a
	// tick (回灵散, ISS-263 ④).
	MaxMPRatio num.BPS
	CanCrit    bool
	// Trigger is effects.trigger: the hook timing the kernel lets through
	// (HIT, CRIT, TAKE_HIT, KILL, HEAL; empty: every timing), its condition code
	// and its internal cooldown (0: none declared); Interval is resolved
	// by the trigger source table (registerTriggers).
	Trigger Trigger
	// EndOnCasterDeath and EndOnCasterLeave end a ground area of this row
	// early (CANCELLED) when its caster dies or leaves the map (logs off,
	// changes map): end_on_caster_death (default false) and
	// end_on_caster_leave (default true; P2-C12, 总指挥 2026-12-26).
	EndOnCasterDeath, EndOnCasterLeave bool
	// Cue is vfx_cue: the presentation key a ground area of this row shows
	// with (GroundArea.shape.cue_id) instead of its skill's telegraph_asset;
	// empty: the skill's (P2-F03, 前端与总指挥 2026-12-30: 毒雾标记区).
	Cue string
	// SelfScaled is a row with pvp_self_effect_scale_ref: applied by its
	// holder in player combat (or a scene that always scales) its stat
	// counts at the PVP self-effect scale (05 §6.5; 04 §6.2 金身诀,
	// 不动壁 格挡率; P2-A06).
	SelfScaled bool
}

// Trigger is an effects row's trigger block (06_data/04 §5.8).
type Trigger struct {
	Event, Condition string
	ICD              num.Millis
	// Self is trigger.acts_on SELF: the derived effect acts on the holder
	// (a self buff, its own resource or cooldown) and the source fires once
	// per root event however many targets it hit; TARGET (the default)
	// fires once per target and root (ISS-379, 总指挥 2026-12-29).
	Self bool
	// Counting is trigger.counting: every qualifying hit is let through to
	// count; only the payoff at count completion (api.Context
	// CountComplete) goes through the interval (ISS-380, 总指挥
	// 2026-12-29).
	Counting bool
	// HPBelow is the threshold of condition TARGET_HP_BELOW_<percent>
	// (percent 1–99) in basis points: the other party's HP (before the
	// heal at the post-heal timing) must be below this share of its max
	// HP (P2-F03b, 回春经筑基); 0 for any other condition.
	HPBelow num.BPS
	// Interval is the interval the kernel holds between fires across
	// root events: ICD, or trigger.default_icd_ms when none is declared.
	Interval num.Millis
}

// effectDefs reads every effects row.
func effectDefs(rows map[string]map[string]any) map[string]*EffectDef {
	out := make(map[string]*EffectDef, len(rows))
	for id, e := range rows {
		cc, _ := e["can_crit"].(bool)
		tr, _ := e["trigger"].(map[string]any)
		out[id] = &EffectDef{ID: id, Kind: str(e["effect_kind"]), Status: str(e["status_id"]), Handler: str(e["handler_id"]),
			StatID: str(e["stat_id"]), Duration: num.Millis(i64(e["duration_ms"])), Interval: num.Millis(i64(e["tick_interval_ms"])),
			Coef: num.RatioFP(i64(e["coefficient_fp"])), Flat: i64(e["flat_value"]),
			MaxHPRatio: num.BPS(i64(e["max_hp_ratio_bps"])), MaxMPRatio: num.BPS(i64(e["max_mp_ratio_bps"])), CanCrit: cc,
			Trigger: Trigger{Event: str(tr["event"]), Condition: str(tr["condition"]), ICD: num.Millis(i64(tr["icd_ms"])),
				Self: str(tr["acts_on"]) == actsOnSelf, Counting: flag(tr, "counting", false),
				HPBelow: hpBelowOf(str(tr["condition"]))},
			EndOnCasterDeath: flag(e, "end_on_caster_death", false), EndOnCasterLeave: flag(e, "end_on_caster_leave", true),
			Cue:        str(e["vfx_cue"]),
			SelfScaled: str(e["pvp_self_effect_scale_ref"]) != ""}
	}
	return out
}

// conditionHPBelow prefixes the trigger condition testing the other
// party's HP share (TARGET_HP_BELOW_<percent>).
const conditionHPBelow = "TARGET_HP_BELOW_"

// hpBelowOf is the threshold of condition TARGET_HP_BELOW_<percent> in
// basis points; 0 when cond is another code or the percent is not 1–99.
func hpBelowOf(cond string) num.BPS {
	rest, ok := strings.CutPrefix(cond, conditionHPBelow)
	if !ok {
		return 0
	}
	pct, err := strconv.Atoi(rest)
	if err != nil || pct < 1 || pct > 99 {
		return 0
	}
	return num.BPS(pct * 100)
}

// flag is boolean column k of row r, def when absent.
func flag(r map[string]any, k string, def bool) bool {
	if v, ok := r[k].(bool); ok {
		return v
	}
	return def
}

// appliedEffects is a skill row's apply_effect_ids.
func appliedEffects(row map[string]any) []string {
	ids, _ := row["apply_effect_ids"].([]any)
	out := make([]string, 0, len(ids))
	for _, v := range ids {
		out = append(out, str(v))
	}
	return out
}

// projectileSpeed is a PROJECTILE skill's projectile_speed_mm_per_s, 0
// for any other collision.
func projectileSpeed(collision string, row map[string]any) int64 {
	if collision != collisionProjectile {
		return 0
	}
	return i64(row["projectile_speed_mm_per_s"])
}

func i64(v any) int64 {
	n, _ := v.(int64)
	return n
}
