package cast

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Configuration codes the runtime reads of skills and effects.
const (
	// effectDamage is skill/effects effect_kind DAMAGE.
	effectDamage = "DAMAGE"
	// collisionProjectile is skills.collision PROJECTILE.
	collisionProjectile = "PROJECTILE"
)

// DotDef is a damage-over-time effect a skill applies to what it hits
// (skill apply_effect_ids → skill/effects: effect_kind DAMAGE with a
// status and a tick interval, e.g. the young snake's venom n02_venom_dot):
// per-tick coefficient and flat value, duration and interval
// (02_requirements/05 §8). The runtime ticks it with combat.DotTick.
type DotDef struct {
	Effect, Status     string
	Coef               num.RatioFP
	Flat               int64
	Duration, Interval num.Millis
}

// dotDefs reads the DOT effects a skill row applies.
func dotDefs(row map[string]any, effects map[string]map[string]any) []DotDef {
	ids, _ := row["apply_effect_ids"].([]any)
	var out []DotDef
	for _, v := range ids {
		e, ok := effects[str(v)]
		if !ok || str(e["effect_kind"]) != effectDamage || str(e["status_id"]) == "" || i64(e["tick_interval_ms"]) <= 0 {
			continue
		}
		out = append(out, DotDef{Effect: str(e["effect_id"]), Status: str(e["status_id"]), Coef: num.RatioFP(i64(e["coefficient_fp"])),
			Flat: i64(e["flat_value"]), Duration: num.Millis(i64(e["duration_ms"])), Interval: num.Millis(i64(e["tick_interval_ms"]))})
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
