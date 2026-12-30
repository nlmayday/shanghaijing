package formal

import "testing"

// ISS-375 (user ruling 2026-12-30, config only): elite HP coefficient +12%
// against the 10 §2 table, 2.0→2.24 times the node attack anchor, because
// qmj_sha killed m104 (node 2, G1) in a 18.50 s median on the local test
// range, below the 20–45 s elite band of 10 §2/§2.1. Elite HP is the same
// for every sect; rares and bosses keep their own tier coefficients. Both
// COMBAT-MATRIX-V1 (bind.Matrix, world and sim) and
// MONSTER-MONSTER-TEMPLATES-V1 carry the coefficient and must agree.
func TestISS375EliteMonsterHP(t *testing.T) {
	wantInts(t, "COMBAT-MATRIX-V1", map[string]int64{
		"monster.elite.hp_fp": 224000, "monster.rare.hp_fp": 110000,
		"monster.cave_boss.hp_fp": 700000, "monster.region_boss.hp_fp": 2400000,
	})
	wantInts(t, "MONSTER-MONSTER-TEMPLATES-V1", map[string]int64{
		"rank.elite.hp_fp": 224000, "rank.rare.hp_fp": 110000,
		"rank.cave_boss.hp_fp": 700000, "rank.region_boss.hp_fp": 2400000,
	})
}
