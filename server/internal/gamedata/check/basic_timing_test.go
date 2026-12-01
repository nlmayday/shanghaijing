package check

import "testing"

// P1-S07 (DEC-2026-148②): a basic attack's windup plus recovery fits in its
// attack interval — a class basic attack within the basic interval floor
// (attack speed can bring it there), a monster's attacks within its rank's
// attack_interval_ms.

func timingFixture(t *testing.T, monsterInterval, floor int64, basicRow bool) *fixture {
	f := newFixture(t)
	f.use("skill/skills", "monster/monster_templates")
	tpl := f.row("monster/monster_templates", 0)
	tpl["rank"], tpl["skill_ids"] = "NORMAL_MELEE", []any{"mon_boar_charge"} // commit 1200 + recovery 800
	if basicRow {
		sk := f.row("skill/skills", 0) // qmj_s1: commit 650 + recovery 300
		sk["cast_type"] = "BASIC_ATTACK"
	}
	f.paramSet("monster", "MONSTER-MONSTER-TEMPLATES-V1", map[string]any{
		"rank.normal_melee.attack_interval_ms": p("_ms", monsterInterval),
	})
	f.paramSet("combat", "COMBAT-COMBAT-RULES-V1", map[string]any{
		"action_floor": p("_ms", map[string]any{"min_cooldown": int64(500), "basic_interval": floor}),
	})
	return f
}

func TestBasicTimingFitsTheInterval(t *testing.T) {
	mustPass(t, timingFixture(t, 2000, 950, true).run(ExtraBasicTiming))
}

func TestBasicTimingMonsterOverInterval(t *testing.T) {
	mustFail(t, timingFixture(t, 1600, 950, false).run(ExtraBasicTiming), ExtraBasicTiming, "mon_boar_charge", "1600")
}

func TestBasicTimingClassBasicOverFloor(t *testing.T) {
	mustFail(t, timingFixture(t, 2000, 400, true).run(ExtraBasicTiming), ExtraBasicTiming, "qmj_s1", "400")
}
