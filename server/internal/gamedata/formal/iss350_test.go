package formal

import "testing"

// ISS-350 (controller 2026-12-26, awaiting design review): normal-monster
// HP coefficients ×1.5 against the 10 §2 table, melee 3.2→4.8 and ranged
// 2.6→3.9 times the node attack anchor, because the TTK matrix put half of
// the G1 monster cells below the floor. Heavy normals, rares, elites and
// bosses keep the table values. The world builds monsters from
// COMBAT-MATRIX-V1 (bind.Matrix); MONSTER-MONSTER-TEMPLATES-V1 carries the
// same coefficients for the template formula and must agree.
func TestISS350NormalMonsterHP(t *testing.T) {
	want := map[string]int64{
		"normal_melee": 48000, "normal_ranged": 39000,
		"normal_heavy": 42000, "rare": 110000, "elite": 224000, // elite +12%: ISS-375

		"cave_boss": 700000, "region_boss": 2400000,
	}
	matrix := map[string]int64{"monster.raid_boss.hp_fp": 6000000}
	ranks := map[string]int64{"rank.team_boss.hp_fp": 6000000}
	for tier, hp := range want {
		matrix["monster."+tier+".hp_fp"] = hp
		ranks["rank."+tier+".hp_fp"] = hp
	}
	wantInts(t, "COMBAT-MATRIX-V1", matrix)
	wantInts(t, "MONSTER-MONSTER-TEMPLATES-V1", ranks)
}
