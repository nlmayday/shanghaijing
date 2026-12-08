package check

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ExtraPotionEffect: a recovery potion's effect is a timed HEAL carrying the
// ratio field of the resource it restores, and a max_mp_ratio_bps effect is
// a timed HEAL whose whole dose stays within max MP (ISS-263④).
const ExtraPotionEffect = "CFG-X-POTION-EFFECT"

const (
	fieldMaxHPRatio = "max_hp_ratio_bps"
	fieldMaxMPRatio = "max_mp_ratio_bps"
)

// potionRatioField is the ratio field each recovery use reads.
var potionRatioField = map[string]string{"RECOVER_HP": fieldMaxHPRatio, "RECOVER_MP": fieldMaxMPRatio}

func potionBatch() []Check {
	return []Check{
		{ID: ExtraPotionEffect, Title: "药品效果：RECOVER_HP、RECOVER_MP 物品的效果是带时长与跳动间隔的 HEAL，且只带对应的最大 HP、最大 MP 比例字段；按最大 MP 比例的效果总量不超过最大 MP（ISS-263④）",
			Level: LevelBlocking, Domains: []string{"item", "skill"}, Run: checkPotionEffects, Extra: true},
	}
}

func checkPotionEffects(c *Context) []Finding {
	effects := map[string]gamedata.Row{}
	for _, e := range c.rows("skill/effects") {
		effects[rowID(e)] = e
		effects[str(e.Data, "effect_id")] = e
	}
	var out []Finding
	for _, e := range c.rows("skill/effects") {
		if _, ok := e.Data[fieldMaxMPRatio]; ok {
			out = append(out, timedHeal(e)...)
		}
	}
	for _, it := range c.rows("item/item_templates") {
		want, ok := potionRatioField[str(it.Data, "use_kind")]
		if !ok {
			continue
		}
		e, ok := effects[str(it.Data, "use_effect_id")]
		if !ok {
			continue // CFG-CHK-001 reports the dangling reference
		}
		out = append(out, potionRatio(it, e, want)...)
	}
	return out
}

// timedHeal checks a max_mp_ratio_bps row: a HEAL with a duration and a tick
// interval, a positive ratio, and ticks × ratio within the whole max MP.
func timedHeal(e gamedata.Row) []Finding {
	var out []Finding
	if k := str(e.Data, "effect_kind"); k != "HEAL" {
		out = append(out, fail(ExtraPotionEffect, e, "/effect_kind", "effect with %s is %s, want HEAL", fieldMaxMPRatio, k))
	}
	dur, okD := intv(e.Data, "duration_ms")
	tick, okT := intv(e.Data, "tick_interval_ms")
	if !okD || dur <= 0 {
		out = append(out, fail(ExtraPotionEffect, e, "/duration_ms", "effect with %s needs a positive duration_ms", fieldMaxMPRatio))
	}
	if !okT || tick <= 0 {
		out = append(out, fail(ExtraPotionEffect, e, "/tick_interval_ms", "effect with %s needs a positive tick_interval_ms", fieldMaxMPRatio))
	}
	ratio, _ := intv(e.Data, fieldMaxMPRatio)
	switch {
	case ratio <= 0:
		out = append(out, fail(ExtraPotionEffect, e, "/"+fieldMaxMPRatio, "%s must be positive, got %d", fieldMaxMPRatio, ratio))
	case len(out) == 0 && dur/tick*ratio > num.BPSScale:
		out = append(out, fail(ExtraPotionEffect, e, "/"+fieldMaxMPRatio,
			"%d ticks of %d bps exceed the whole max MP", dur/tick, ratio))
	}
	return out
}

// potionRatio checks that a recovery item's effect carries the ratio field of
// its resource and not the other one.
func potionRatio(it, e gamedata.Row, want string) []Finding {
	other := fieldMaxHPRatio
	if want == fieldMaxHPRatio {
		other = fieldMaxMPRatio
	}
	var out []Finding
	if v, _ := intv(e.Data, want); v <= 0 {
		out = append(out, fail(ExtraPotionEffect, it, "/use_effect_id",
			"%s effect %s has no positive %s", str(it.Data, "use_kind"), rowID(e), want))
	}
	if _, ok := e.Data[other]; ok {
		out = append(out, fail(ExtraPotionEffect, it, "/use_effect_id",
			"%s effect %s also carries %s", str(it.Data, "use_kind"), rowID(e), other))
	}
	return out
}
