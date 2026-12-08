package check

import "testing"

// ISS-263④: a recovery potion's effect is a timed HEAL carrying the ratio
// field of the resource it restores (RECOVER_HP: max_hp_ratio_bps,
// RECOVER_MP: max_mp_ratio_bps); a max_mp_ratio_bps effect is a timed HEAL.

func potionFixture(t *testing.T, use string, mutate func(e map[string]any)) *fixture {
	f := newFixture(t).use("item/item_templates", "skill/effects")
	e := deep(f.row("skill/effects", 0)).(map[string]any)
	for _, k := range []string{"status_id", "coefficient_fp", "flat_value", "max_hp_ratio_bps", "stat_id", "trigger", "handler_id"} {
		delete(e, k)
	}
	e["id"], e["effect_id"], e["effect_kind"] = "eff_potion", "eff_potion", "HEAL"
	e["duration_ms"], e["tick_interval_ms"] = int64(5000), int64(1000)
	e["snapshot_on_commit"] = []any{}
	e["max_mp_ratio_bps"] = int64(400)
	if mutate != nil {
		mutate(e)
	}
	f.setRows("skill/effects", []map[string]any{e})
	it := f.row("item/item_templates", 0)
	it["use_kind"], it["use_effect_id"] = use, "eff_potion"
	return f
}

func TestPotionEffectCarriesTheRatioOfItsResource(t *testing.T) {
	mustPass(t, potionFixture(t, "RECOVER_MP", nil).run(ExtraPotionEffect))
	mustFail(t, potionFixture(t, "RECOVER_HP", nil).run(ExtraPotionEffect), ExtraPotionEffect, "item_hp_potion", "max_hp_ratio_bps")
	mustFail(t, potionFixture(t, "RECOVER_MP", func(e map[string]any) {
		delete(e, "max_mp_ratio_bps")
		e["flat_value"] = int64(400)
	}).run(ExtraPotionEffect), ExtraPotionEffect, "item_hp_potion", "max_mp_ratio_bps")
	mustFail(t, potionFixture(t, "RECOVER_MP", func(e map[string]any) {
		e["max_hp_ratio_bps"] = int64(300)
	}).run(ExtraPotionEffect), ExtraPotionEffect, "item_hp_potion", "max_hp_ratio_bps")
}

func TestMaxMPRatioEffectIsATimedHeal(t *testing.T) {
	mustFail(t, potionFixture(t, "RECOVER_MP", func(e map[string]any) { e["effect_kind"] = "STAT" }).run(ExtraPotionEffect),
		ExtraPotionEffect, "eff_potion", "HEAL")
	mustFail(t, potionFixture(t, "RECOVER_MP", func(e map[string]any) { delete(e, "tick_interval_ms") }).run(ExtraPotionEffect),
		ExtraPotionEffect, "eff_potion", "tick_interval_ms")
	mustFail(t, potionFixture(t, "RECOVER_MP", func(e map[string]any) { delete(e, "duration_ms") }).run(ExtraPotionEffect),
		ExtraPotionEffect, "eff_potion", "duration_ms")
	mustFail(t, potionFixture(t, "RECOVER_MP", func(e map[string]any) { e["max_mp_ratio_bps"] = int64(0) }).run(ExtraPotionEffect),
		ExtraPotionEffect, "eff_potion", "max_mp_ratio_bps")
}
