package formal

import (
	"fmt"
	"slices"
	"testing"
)

// P0-D10 (second batch): the ten build tables (02_requirements/23), the spawn
// budgets and respawn windows (10§7) and the monthly pass (20§6). The literals
// below are the design-table values the data must reproduce.

func bandRows(t *testing.T) map[string]map[string]any {
	t.Helper()
	return byKey(t, table(t, "combat/builds/build_band"), "band_id")
}

// TestD10BuildBands: 23§3 four bands and their hard conditions.
func TestD10BuildBands(t *testing.T) {
	bands := bandRows(t)
	if len(bands) != 4 {
		t.Fatalf("%d bands, want 4", len(bands))
	}
	enhance := map[string]int64{"G0": 0, "G1": 3, "G2": 10, "G3": 12}
	affixes := map[string]int64{"G0": 0, "G1": 3, "G2": 12, "G3": 16}
	for id, want := range enhance {
		b := bands[id]
		if b == nil {
			t.Fatalf("band %s missing", id)
		}
		if got := ival(t, b["enhance_min_level"]); got != want {
			t.Errorf("%s enhance_min_level %d, want %d", id, got, want)
		}
		if got := ival(t, b["min_qualified_affix_count"]); got != affixes[id] {
			t.Errorf("%s min_qualified_affix_count %d, want %d", id, got, affixes[id])
		}
		if ival(t, b["required_slot_count"]) != 8 {
			t.Errorf("%s required_slot_count %v, want 8", id, b["required_slot_count"])
		}
		if !slices.Equal(strs(b["key_slot_ids"]), []string{"weapon", "robe", "necklace", "pendant"}) {
			t.Errorf("%s key slots %v, want weapon, robe, necklace, pendant", id, b["key_slot_ids"])
		}
	}
	if q := obj(bands["G1"]["min_quality_slot_count"]); q["quality_id"] != "ling" || ival(t, q["count"]) != 3 {
		t.Errorf("G1 min_quality_slot_count %v, want 3 ling", q)
	}
	if q := obj(bands["G2"]["min_quality_slot_count"]); q["quality_id"] != "bao" || ival(t, q["count"]) != 5 {
		t.Errorf("G2 min_quality_slot_count %v, want 5 bao (DEC-2026-071)", q)
	}
	// Aptitude floors per DEC-2026-095: G2 none, G3 key slots 1.20 only
	// (formal TestDEC095BandRows).
	if ival(t, bands["G3"]["key_slot_min_aptitude_bps"]) != 12000 {
		t.Errorf("G3 key-slot aptitude floor differs from 23§3")
	}
	if bands["G2"]["judge_realm_id"] != "jindan" || bands["G3"]["judge_realm_id"] != "huashen" {
		t.Errorf("judge realms %v/%v, want jindan/huashen", bands["G2"]["judge_realm_id"], bands["G3"]["judge_realm_id"])
	}
	if w := obj(obj(bands["G3"]["soul_requirement"])["wild_quality_required"]); w["quality_id"] != "xian" {
		t.Errorf("G3 needs a wild xian soul, got %v", w)
	}
}

// TestD10RoleWeights: 23§4.2 weights, each row 100%.
func TestD10RoleWeights(t *testing.T) {
	want := map[string][5]int64{
		"DPS":     {4500, 2000, 1000, 1000, 1500},
		"TANK":    {2000, 4000, 1500, 1500, 1000},
		"HEAL":    {2500, 2000, 3500, 1000, 1000},
		"CONTROL": {3500, 1500, 1000, 2000, 2000},
	}
	rows := byKey(t, table(t, "combat/builds/role_weight_profile"), "role_id")
	for role, w := range want {
		r := rows[role]
		if r == nil {
			t.Fatalf("role %s missing", role)
		}
		m := obj(r["weights_bps"])
		got := [5]int64{ival(t, m["dps"]), ival(t, m["ehp"]), ival(t, m["recovery"]), ival(t, m["control"]), ival(t, m["mobility"])}
		if got != w {
			t.Errorf("%s weights %v, want %v", role, got, w)
		}
	}
}

// TestD10StandardBuilds: 23§5 eight standard builds reference real objects,
// three skills each from their own class, and the qualified-affix rules cover
// eight manuals x eight slots inside the slot's legal families.
func TestD10StandardBuilds(t *testing.T) {
	recs := table(t, "combat/builds/build_recommendation")
	if len(recs) != 8 {
		t.Fatalf("%d standard builds, want 8", len(recs))
	}
	manuals := byKey(t, table(t, "skill/manuals"), "id")
	skills := byKey(t, table(t, "skill/skills"), "id")
	seen := map[string]bool{}
	roles := map[string]int{}
	for _, r := range recs {
		m := str(r["manual_id"])
		seen[m] = true
		roles[str(r["role_id"])]++
		if manuals[m] == nil {
			t.Errorf("build %s: manual %s missing", r["id"], m)
			continue
		}
		ids := strs(r["skill_ids"])
		if len(ids) != 3 {
			t.Errorf("build %s: %d skills, want 3", m, len(ids))
		}
		for _, id := range ids {
			if skills[id] == nil || str(skills[id]["class_owner"]) != str(r["class_id"]) {
				t.Errorf("build %s: skill %s missing or of another class", m, id)
			}
		}
		if len(list(r["gear_plans"])) == 0 || len(list(r["affix_priority"])) == 0 {
			t.Errorf("build %s: no gear plan or affix priority", m)
		}
	}
	if len(seen) != 8 {
		t.Errorf("builds cover %d manuals, want 8", len(seen))
	}
	if roles["DPS"] != 3 || roles["TANK"] != 2 || roles["HEAL"] != 2 || roles["CONTROL"] != 1 {
		t.Errorf("roles %v, want DPS 3, TANK 2, HEAL 2, CONTROL 1 (23§6)", roles)
	}
	legal := map[string]map[string]bool{}
	for _, a := range table(t, "affix/affixes") {
		legal[str(a["id"])] = map[string]bool{}
		for _, s := range strs(a["eligible_slots"]) {
			legal[str(a["id"])][s] = true
		}
	}
	cover := map[string]bool{}
	for _, q := range table(t, "combat/builds/qualified_affix_rule") {
		m, s := str(q["manual_id"]), str(q["slot_id"])
		if str(q["scene"]) != "PVP" {
			cover[m+"/"+s] = true
		}
		if len(strs(q["qualified_affix_ids"])) == 0 {
			t.Errorf("qualified rule %s/%s is empty", m, s)
		}
		for _, a := range strs(q["qualified_affix_ids"]) {
			if !legal[a][s] {
				t.Errorf("qualified rule %s/%s: affix %s is not legal for the slot", m, s, a)
			}
		}
	}
	if len(cover) != 64 {
		t.Errorf("PVE qualified rules cover %d manual/slot pairs, want 64", len(cover))
	}
}

// TestD10GraduationAndSources: 00§5 hour targets (as minutes), 23§7.4 shares.
func TestD10GraduationAndSources(t *testing.T) {
	type key struct{ band, realm string }
	want := map[key][2]int64{
		{"G0", ""}: {30, 120}, {"G1", "lianqi"}: {120, 240}, {"G1", "zhuji"}: {180, 360}, {"G1", "jindan"}: {360, 720},
		{"G1", "yuanying"}: {480, 960}, {"G1", "huashen"}: {480, 960}, {"G2", "jindan"}: {1800, 3600}, {"G3", "huashen"}: {7200, 14400},
	}
	rows := table(t, "combat/builds/graduation_target")
	if len(rows) != len(want) {
		t.Errorf("%d graduation targets, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		k := key{str(r["band_id"]), str(r["realm_id"])}
		w, ok := want[k]
		if !ok {
			t.Errorf("unexpected graduation target %v", k)
			continue
		}
		got := [2]int64{paramNum(t, r["p50_effective_min_ref"]), paramNum(t, r["p90_effective_min_ref"])}
		if got != w {
			t.Errorf("%v P50/P90 %v min, want %v", k, got, w)
		}
	}
	shares := map[string][2]int64{
		"FIELD/G1": {4500, 6500}, "FIELD/G2": {1000, 2500}, "FIELD/G3": {0, 1000},
		"CAVE_ELITE_REGION_BOSS/G1": {1000, 2500}, "CAVE_ELITE_REGION_BOSS/G2": {3500, 5000}, "CAVE_ELITE_REGION_BOSS/G3": {3000, 4500},
		"RAID_WORLD_EVENT/G1": {0, 500}, "RAID_WORLD_EVENT/G2": {1000, 2000}, "RAID_WORLD_EVENT/G3": {2500, 4000},
		"TRADE_CRAFT/G1": {2000, 3500}, "TRADE_CRAFT/G2": {1500, 3000}, "TRADE_CRAFT/G3": {1000, 2500},
	}
	src := table(t, "combat/builds/source_contribution_target")
	if len(src) != len(shares) {
		t.Errorf("%d source rows, want %d", len(src), len(shares))
	}
	for _, r := range src {
		k := fmt.Sprintf("%s/%s", r["path_id"], r["band_id"])
		got := [2]int64{ival(t, r["min_bps"]), ival(t, r["max_bps"])}
		if got != shares[k] {
			t.Errorf("%s share %v, want %v", k, got, shares[k])
		}
	}
}

// TestD10BandRanges: 23§6 attribute bands and the G3/G1 ratio lines.
func TestD10BandRanges(t *testing.T) {
	type key struct{ band, role, axis, scene string }
	want := map[key][2]int64{
		{"G0", "", "ATK", ""}: {8200, 10000}, {"G0", "", "HP", ""}: {8200, 10500}, {"G0", "", "DEF", ""}: {8000, 10500},
		{"G1", "DPS", "ATK", ""}: {10000, 11200}, {"G1", "DPS", "HP", ""}: {9200, 10600}, {"G1", "DPS", "DEF", ""}: {9000, 10300},
		{"G1", "TANK", "ATK", ""}: {8800, 10000}, {"G1", "TANK", "HP", ""}: {11000, 12500}, {"G1", "TANK", "DEF", ""}: {10800, 12000},
		{"G1", "HEAL", "ATK", ""}: {9000, 10000}, {"G1", "HEAL", "HP", ""}: {9500, 10800}, {"G1", "HEAL", "DEF", ""}: {9000, 10300},
		{"G1", "CONTROL", "ATK", ""}: {9500, 11000}, {"G1", "CONTROL", "HP", ""}: {9200, 10200}, {"G1", "CONTROL", "DEF", ""}: {9000, 10000},
		{"G2", "", "CORE_METRIC_VS_G1", ""}:    {11500, 14500},
		{"G3", "", "CORE_METRIC_VS_G1", ""}:    {14000, 18000},
		{"G3", "", "CORE_METRIC_VS_G1", "PVP"}: {14000, 18500},
	}
	rows := table(t, "combat/builds/band_attribute_range")
	if len(rows) != len(want) {
		t.Errorf("%d attribute ranges, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		k := key{str(r["band_id"]), str(r["role_id"]), str(r["axis"]), str(r["scene"])}
		got := [2]int64{ival(t, r["min_fp"]), ival(t, r["max_fp"])}
		if w, ok := want[k]; !ok || got != w {
			t.Errorf("%v range %v, want %v", k, got, w)
		}
	}
	ratios := map[string][3]int64{"PVE_DPS": {16000, 18000, 12000}, "PVP_EHP": {16500, 18500, 12000}}
	rr := table(t, "combat/builds/band_ratio_limit")
	if len(rr) != 2 {
		t.Fatalf("%d ratio limits, want 2", len(rr))
	}
	for _, r := range rr {
		w := ratios[str(r["metric"])]
		got := [3]int64{ival(t, r["observation_fp"]), ival(t, r["blocking_fp"]), ival(t, r["floor_fp"])}
		if got != w || r["numerator_band_id"] != "G3" || r["denominator_band_id"] != "G1" {
			t.Errorf("%v limits %v, want %v for G3/G1", r["metric"], got, w)
		}
	}
}

// TestD10PowerAndSimulation: 23§4 power metrics and 23§10 simulation inputs.
func TestD10PowerAndSimulation(t *testing.T) {
	pf := table(t, "combat/builds/power_formula_version")
	if len(pf) != 1 {
		t.Fatalf("%d power formula versions, want 1", len(pf))
	}
	var metrics []string
	for _, m := range list(pf[0]["metrics"]) {
		metrics = append(metrics, str(obj(m)["metric_id"]))
	}
	if !slices.Equal(metrics, []string{"DPS_60", "Burst_3", "EHP", "Recovery_5", "Control_60", "Mobility_60"}) {
		t.Errorf("metrics %v", metrics)
	}
	clamp := obj(pf[0]["display_clamp"])
	if ival(t, clamp["min_fp"]) != 5000 || ival(t, clamp["max_fp"]) != 18000 {
		t.Errorf("display clamp %v, want 0.50 to 1.80", clamp)
	}
	if ival(t, obj(pf[0]["upgrade_compare"])["other_core_metric_max_drop_bps"]) != 200 {
		t.Errorf("upgrade compare drop %v, want 200 bps", pf[0]["upgrade_compare"])
	}
	if !slices.Equal(strs(pf[0]["role_weight_profile_ids"]), []string{"dps", "tank", "heal", "control"}) {
		t.Errorf("role profile ids %v", pf[0]["role_weight_profile_ids"])
	}
	sim := table(t, "combat/builds/simulation_scenario")
	if len(sim) != 1 {
		t.Fatalf("%d simulation scenarios, want 1", len(sim))
	}
	s := sim[0]
	if ival(t, s["virtual_character_count"]) != 1000000 {
		t.Errorf("virtual characters %v, want 1,000,000", s["virtual_character_count"])
	}
	if sh := obj(s["class_population_share"]); ival(t, sh["min_bps"]) != 1500 || ival(t, sh["max_bps"]) != 3500 {
		t.Errorf("class population share %v, want 15%%-35%%", sh)
	}
	if len(list(s["required_outputs"])) != 8 || len(list(s["modeled_factors"])) != 5 || len(list(s["source_breakdown"])) != 5 {
		t.Errorf("simulation outputs/factors/sources incomplete")
	}
	if got := list(s["newcomer_server_age_d"]); len(got) != 3 {
		t.Errorf("newcomer server ages %v, want 90/180/365", got)
	}
}

// TestD10SpawnWindows: 10§7 respawn windows and spawn-pool budgets.
func TestD10SpawnWindows(t *testing.T) {
	rows := table(t, "world/spawn_groups")
	kinds := map[string]int{}
	budget := map[string]int64{"normal": 1800, "elite": 15, "rare": 7, "region_boss": 2}
	window := map[string][2]int64{
		"normal": {8000, 12000}, "elite": {240000, 480000}, "rare": {480000, 900000}, "region_boss": {2100000, 3600000},
	}
	for _, r := range rows {
		id := str(r["pool_id"])
		if slices.Contains(strs(r["tags"]), "dev_only") {
			continue // the dev training spot is tooling, not 10§7 content (CFG-CHK-025 keeps it out of formal environments)
		}
		if slices.Contains(strs(r["tags"]), "tutorial_only") {
			continue // the tutorial fox point (ISS-330) respawns on 14§7.2's 5 s, not a 10§7 window (iss330_test.go)
		}
		kind := ""
		for k := range budget {
			if len(id) > len(k) && id[len(id)-len(k):] == k {
				kind = k
			}
		}
		if kind == "" {
			t.Errorf("pool %s has no known kind suffix", id)
			continue
		}
		kinds[kind]++
		b := obj(r["budget"])
		if got := paramNum(t, b["cap_ref"]); got != budget[kind] {
			t.Errorf("%s budget cap %d, want %d", id, got, budget[kind])
		}
		if b["unit"] != "PER_HOUR_PER_LINE" || b["scale_with_population"] != false {
			t.Errorf("%s budget %v: want per hour per line, no population scaling", id, b)
		}
		w := list(param(t, r["respawn_window_ref"]))
		if len(w) != 2 || ival(t, w[0]) != window[kind][0] || ival(t, w[1]) != window[kind][1] {
			t.Errorf("%s respawn window %v, want %v", id, w, window[kind])
		}
		if len(strs(r["monster_pool"])) == 0 {
			t.Errorf("%s has an empty monster pool", id)
		}
	}
	// 03_content/10§5.1 "每个普通带": Qingqiu (P1-D04), Heishui (w02, controller 2026-12-17) and Chiyan (w03, controller 2026-12-25)
	// have three normal bands each, the other two areas one.
	wantPools := map[string]int{"normal": 11, "elite": 5, "rare": 5, "region_boss": 5}
	for k := range budget {
		if kinds[k] != wantPools[k] {
			t.Errorf("%d %s pools, want %d", kinds[k], k, wantPools[k])
		}
	}
}

// TestD10MonthlyPass: 20§6 monthly pass, cultivation bonus only.
func TestD10MonthlyPass(t *testing.T) {
	rows := table(t, "commerce/monthly_pass")
	if len(rows) != 1 {
		t.Fatalf("%d monthly pass rows, want 1", len(rows))
	}
	r := rows[0]
	if paramNum(t, r["duration_ref"]) != 30 || paramNum(t, r["stack_days_ref"]) != 180 {
		t.Errorf("duration/stack days differ from 20§6 (30 / 180)")
	}
	cb := obj(r["cultivation_bonus"])
	if paramNum(t, cb["multiplier_fp_ref"]) != 11000 {
		t.Errorf("cultivation multiplier %d, want 11000 (x1.10)", paramNum(t, cb["multiplier_fp_ref"]))
	}
	if paramNum(t, r["listing_cap_bonus_ref"]) != 5 {
		t.Errorf("listing cap bonus %d, want 5", paramNum(t, r["listing_cap_bonus_ref"]))
	}
	// 0.75 standard hours, written as minutes (REALM-CULTIVATION-SOURCES-V1).
	if paramNum(t, r["offline_daily_cap_std_hours_ref"]) != 45 {
		t.Errorf("pass offline cap %d minutes, want 45", paramNum(t, r["offline_daily_cap_std_hours_ref"]))
	}
	if r["other_resource_delta"] != "ZERO" {
		t.Errorf("other_resource_delta %v, want ZERO", r["other_resource_delta"])
	}
}
