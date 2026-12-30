package formal

import (
	"slices"
	"strings"
	"testing"
)

// P0-D10 (third batch): data the parameter binding and the workbench asked
// for (D.md 他方请求 "P0-D11"): skill mana weights, LUCK-EQUIP-V1, loot and
// vendor keys, the reward ledger and cycle parameters, the matrix
// parameters and the scene rules. Expectations are the design-table values
// quoted in each test, cross-checked against the A and B line fixtures.

// valueOf returns a parameter's value, failing when it is absent.
func valueOf(t *testing.T, set, key string) any {
	t.Helper()
	ps, ok := snap(t).ParamSet(set)
	if !ok {
		t.Fatalf("parameter set %s missing", set)
	}
	p, ok := ps.Params[key]
	if !ok {
		t.Fatalf("param:%s/%s missing", set, key)
	}
	return p.Value
}

func pint(t *testing.T, set, key string) int64 {
	t.Helper()
	return ival(t, valueOf(t, set, key))
}

func wantInts(t *testing.T, set string, want map[string]int64) {
	t.Helper()
	for k, w := range want {
		if got := pint(t, set, k); got != w {
			t.Errorf("param:%s/%s = %d, want %d", set, k, got, w)
		}
	}
}

// TestD10cSkillMana: 04 §9.2 mp_cost formula weights, §4.1 three-second
// peak, 05 §10.3 displacement limits.
func TestD10cSkillMana(t *testing.T) {
	const set = "SKILL-SKILLS-V1"
	wantInts(t, set, map[string]int64{
		"mana.hp_ratio_weight":            20,    // 最大HP比例×20
		"mana.hard_control_per_second_fp": 10000, // 硬控/定身每秒+1.0
		"mana.displacement_per_metre_fp":  1000,  // 位移每米+0.1
		"mana.light_function_fp":          3000,  // 霸体、击退、标记、减速、禁疗、净化、受疗提升各+0.3
		"mana.heavy_function_fp":          10000, // 减伤、格挡、伤害分担各+1.0
		"mana.peak_window_ms":             3000,  // 三秒峰值
	})
	if got := milli(t, valueOf(t, set, "displacement.max_single")); got != 6000 {
		t.Errorf("displacement.max_single %d mm, want 6000", got)
	}
	if got := milli(t, valueOf(t, set, "displacement.max_finisher")); got != 8000 {
		t.Errorf("displacement.max_finisher %d mm, want 8000", got)
	}
}

// TestD10cLuckEquip: 07 §10.1 LUCK-EQUIP-V1 and the A-line expectation.
func TestD10cLuckEquip(t *testing.T) {
	const set = "LUCK-EQUIP-V1"
	wantInts(t, set, map[string]int64{"per_point_bps": 25, "cap_bps": 1000, "max_luck": 40})
	var pools struct {
		Luck struct {
			Boosted string   `json:"boosted"`
			Donor   string   `json:"donor"`
			Tiers   []string `json:"tiers"`
		} `json:"luck"`
	}
	jsonFile(t, "loot", "pools.json", &pools)
	if got := strs(valueOf(t, set, "boosted_quality")); !slices.Equal(got, []string{pools.Luck.Boosted}) {
		t.Errorf("boosted_quality %v, want [%s]", got, pools.Luck.Boosted)
	}
	if got := strs(valueOf(t, set, "donor_quality")); !slices.Equal(got, []string{pools.Luck.Donor}) {
		t.Errorf("donor_quality %v, want [%s]", got, pools.Luck.Donor)
	}
	if got := strs(valueOf(t, set, "ordinary_tiers")); !slices.Equal(got, pools.Luck.Tiers) {
		t.Errorf("ordinary_tiers %v, want %v", got, pools.Luck.Tiers)
	}
}

// TestD10cLootKeys: 11 §4 stone base and floor, essence table, 10 §10.1 top
// grade tiers, 10 §11 / 08 §11.2 rare species tiers, 10 §10.2 instance rule.
func TestD10cLootKeys(t *testing.T) {
	const set = "LOOT-LOOT-PROFILES-V1"
	wantInts(t, set, map[string]int64{
		"stone_base_min": 3, "stone_base_max": 5, "stone_min": 1, "normal.vendor_discount": 1,
		"normal.essence_bps": 1000, "normal.essence_qty": 1,
		"rare.essence_bps": 5000, "rare.essence_qty": 1,
		"elite.essence_bps": 10000, "elite.essence_qty": 1,
		"cave_boss.essence_bps": 10000, "cave_boss.essence_qty": 3,
		"region_boss.essence_bps": 10000, "region_boss.essence_qty": 5,
		"raid_boss.essence_bps": 10000, "raid_boss.essence_qty": 10,
	})
	lists := map[string][]string{
		"top_grade_tiers":        {"ELITE", "CAVE_BOSS", "REGION_BOSS", "RAID_BOSS"},
		"rare_species_tiers":     {"RARE", "REGION_BOSS"},
		"instance_no_soul_tiers": {"RAID_BOSS"},
	}
	for k, want := range lists {
		if got := strs(valueOf(t, set, k)); !slices.Equal(got, want) {
			t.Errorf("%s %v, want %v", k, got, want)
		}
	}
}

// TestD10cVendor: 24 §7.1 min(2, max(1, floor(2×…))) with DEC-2026-044.
func TestD10cVendor(t *testing.T) {
	wantInts(t, "ECO-VALUATION-RULES-V1", map[string]int64{"vendor.base": 2, "vendor.min": 1, "vendor.cap": 2})
}

// ledgerKey turns CULT-QUEST / BUD-QUEST / QUEST-MAIN / RESERVE into the
// lower-case parameter-key word.
func ledgerKey(s string) string {
	s = strings.ToLower(s)
	s = strings.TrimPrefix(s, "bud-")
	s = strings.TrimPrefix(s, "quest-")
	return strings.ReplaceAll(s, "-", "_")
}

// TestD10cRewardLedger: 00 §2, §3, §3.1–§3.4, §5 against the B-line ledger fixture.
func TestD10cRewardLedger(t *testing.T) {
	const set = "ECO-REWARD-LEDGER-V1"
	tier := ""
	for _, r := range textRows(t, "econ", "ledger.txt") {
		switch r[0] {
		case "realm":
			if got := pint(t, set, "realm."+r[1]+".stay_h") * 1000; got != atoi(t, r[4]) {
				t.Errorf("realm %s stay %d milli-hours, want %s", r[1], got, r[4])
			}
		case "stone_source":
			id := strings.ToLower(r[1])
			wantInts(t, set, map[string]int64{"stone_source." + id + ".cap_r": atoi(t, r[2]), "stone_source." + id + ".expected_r": atoi(t, r[3])})
		case "normal_cultivation_share_bps":
			wantInts(t, set, map[string]int64{"cultivation.normal_share_bps": atoi(t, r[1])})
		case "cult_account":
			id := ledgerKey(r[1])
			if r[4] == "1" {
				if !slices.Contains(strs(valueOf(t, set, "cultivation.independent_accounts")), id) {
					t.Errorf("%s not listed as independent", id)
				}
				continue
			}
			wantInts(t, set, map[string]int64{"cultivation." + id + ".cap_bps": atoi(t, r[2]), "cultivation." + id + ".expected_bps": atoi(t, r[3])})
		case "budget":
			id := ledgerKey(strings.SplitN(r[1], "/", 2)[0])
			wantInts(t, set, map[string]int64{"budget." + id + ".stone_cap_r": atoi(t, r[2]), "budget." + id + ".material_cap_milli": atoi(t, r[4])})
			if got := str(valueOf(t, set, "budget."+id+".cultivation_account")); got != ledgerKey(r[3]) {
				t.Errorf("budget %s cultivation account %q, want %q", id, got, ledgerKey(r[3]))
			}
		case "material_pool_cap_milli":
			wantInts(t, set, map[string]int64{"budget.material_pool_cap_milli": atoi(t, r[1])})
		case "r_vector":
			wantInts(t, set, map[string]int64{"r_vector.cultivation_share_bps": atoi(t, r[1]), "r_vector.minutes": atoi(t, r[2]),
				"r_vector.stone_r": atoi(t, r[3]), "r_vector.material_milli": atoi(t, r[4]), "r_vector.equipment_milli": atoi(t, r[5])})
		case "quest_tier":
			tier = "quest.tier_" + r[1] + "_" + r[2]
			wantInts(t, set, map[string]int64{tier + ".from_node": atoi(t, r[1]), tier + ".to_node": atoi(t, r[2])})
		case "quest_sub":
			k := tier + "." + ledgerKey(r[1])
			wantInts(t, set, map[string]int64{k + ".stone_r": atoi(t, r[2]), k + ".cultivation_bps": atoi(t, r[3]), k + ".material_milli": atoi(t, r[4])})
		}
	}
	if got := str(valueOf(t, set, "quest.budget")); got != "quest" {
		t.Errorf("quest.budget %q, want quest", got)
	}
}

// TestD10cCycle: 00 §4, §5, §9 item 4, §10; 22 §2.1.1; 23 §7 against cycle.txt.
func TestD10cCycle(t *testing.T) {
	const set = "ECO-CYCLE-V1"
	for _, r := range textRows(t, "econ", "cycle.txt") {
		switch r[0] {
		case "material_expected_per_hour", "material_conservative_per_hour", "stone_budget_per_hour", "stone_per_material",
			"enhance_stone_share_bps", "p90_factor", "kills_per_hour", "equip_draw_bps", "slot_count", "class_count",
			"bao_share_bps", "target_probability_bps":
			wantInts(t, set, map[string]int64{r[0]: atoi(t, r[1])})
		case "redline":
			b := strings.ToLower(r[1])
			wantInts(t, set, map[string]int64{"redline." + b + ".min_bps": atoi(t, r[2]), "redline." + b + ".max_bps": atoi(t, r[3])})
		case "audit":
			k := "audit." + strings.ToLower(r[1]) + ".node_" + r[2]
			wantInts(t, set, map[string]int64{k + ".from_level": atoi(t, r[3]), k + ".to_level": atoi(t, r[4]),
				k + ".inherit_node": atoi(t, r[5]), k + ".inherit_level": atoi(t, r[6])})
		}
	}
}

// TestD10cMatrix: 10 §2, §2.1; 04 §3.1, §10.2; 00 §9 item 1, DEC-2026-012;
// 07_qa/02 §4.1 against the A-line matrix fixture.
func TestD10cMatrix(t *testing.T) {
	const set = "COMBAT-MATRIX-V1"
	var f struct {
		Tiers []struct {
			Tier      string `json:"tier"`
			HP        int64  `json:"hp_fp"`
			Def       int64  `json:"def_fp"`
			Atk       int64  `json:"atk_fp"`
			IntervalM int64  `json:"interval_ms"`
			Util      int64  `json:"util_bps"`
			Players   int64  `json:"players"`
		} `json:"monster_tiers"`
		Spread    int64 `json:"monster_spread_bps"`
		Tolerance int64 `json:"table_tolerance_bps"`
		Cells     struct {
			Group int64 `json:"group_targets"`
			PVE   int64 `json:"pve_limit_ms"`
			PVP   int64 `json:"pvp_limit_ms"`
		} `json:"cells"`
		Duels struct {
			Limit int64 `json:"limit_ms"`
		} `json:"duels"`
		Judge map[string]struct {
			OMin int64 `json:"observe_min_ms"`
			OMax int64 `json:"observe_max_ms"`
			BMin int64 `json:"block_min_ms"`
			BMax int64 `json:"block_max_ms"`
		} `json:"judge"`
		StaticPlayer struct {
			K    int64 `json:"k_over_a_fp"`
			Hits int64 `json:"hits_per_second_fp"`
			Crit int64 `json:"crit_expectation_fp"`
		} `json:"static_player"`
	}
	jsonFile(t, "combat/matrix", "matrix.json", &f)
	if len(f.Tiers) != 8 {
		t.Fatalf("fixture has %d tiers", len(f.Tiers))
	}
	// The fixture keeps the 10 §2 table; normal melee and ranged HP are ×1.5
	// in configuration (ISS-350, controller 2026-12-26, TestISS350NormalMonsterHP);
	// elite HP is +12% (ISS-375, user 2026-12-30, TestISS375EliteMonsterHP).
	hpOverride := map[string]int64{"NORMAL_MELEE": 48000, "NORMAL_RANGED": 39000, "ELITE": 224000}
	for _, m := range f.Tiers {
		k := "monster." + strings.ToLower(m.Tier)
		if hp, ok := hpOverride[m.Tier]; ok {
			m.HP = hp
		}
		wantInts(t, set, map[string]int64{k + ".hp_fp": m.HP, k + ".def_fp": m.Def, k + ".atk_fp": m.Atk,
			k + ".interval_ms": m.IntervalM, k + ".util_bps": m.Util, k + ".players": m.Players})
	}
	wantInts(t, set, map[string]int64{
		"monster.spread_bps": f.Spread, "table_tolerance_bps": f.Tolerance,
		"static_player.k_over_a_fp": f.StaticPlayer.K, "static_player.hits_per_second_fp": f.StaticPlayer.Hits,
		"static_player.crit_expectation_fp": f.StaticPlayer.Crit,
		"cells.group_targets":               f.Cells.Group, "cells.pve_limit_ms": f.Cells.PVE, "cells.pvp_limit_ms": f.Cells.PVP,
		"duels.limit_ms": f.Duels.Limit,
	})
	for class, j := range f.Judge {
		c := strings.ToLower(class)
		wantInts(t, set, map[string]int64{"duration." + c + ".observe_min_ms": j.OMin, "duration." + c + ".observe_max_ms": j.OMax,
			"duration." + c + ".block_min_ms": j.BMin, "duration." + c + ".block_max_ms": j.BMax})
	}
	if got := strs(valueOf(t, set, "duels.long_manual_ids")); !slices.Equal(got, []string{"zyw_jin", "zyw_xue", "bcd_hui"}) {
		t.Errorf("duels.long_manual_ids %v", got)
	}
}

// TestD10cSceneRulesActive: pk/scene_rules rows are active (ten scene types
// of 12 §2) so pk.Scenes is not empty.
func TestD10cSceneRulesActive(t *testing.T) {
	rows := table(t, "pk/scene_rules")
	if len(rows) != 10 {
		t.Fatalf("%d scene rows, want 10", len(rows))
	}
	for _, r := range rows {
		if str(r["status"]) != "active" {
			t.Errorf("scene %s status %q, want active", r["id"], r["status"])
		}
	}
	if n := len(snap(t).ActiveRows("pk/scene_rules")); n != 10 {
		t.Errorf("%d active scene rows, want 10", n)
	}
}
