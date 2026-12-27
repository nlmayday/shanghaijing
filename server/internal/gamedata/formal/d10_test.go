package formal

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
)

// P0-D10: souls, monster templates, loot, PK numbers, tax and valuation
// (02_requirements/08, 10, 11, 12, 21, 24; 06_data/04 §7, §8, §10, §10.1).

var qualities = []string{"fan", "ling", "bao", "xian", "shen"}

// TestD10Souls is CFG-CHK-004: six species each with its ability, craft only
// fan→ling and ling→bao, top grades only from wild souls; values match the
// B-line soul files.
func TestD10Souls(t *testing.T) {
	species := byKey(t, table(t, "soul/soul_species"), "id")
	skills := byKey(t, table(t, "skill/skills"), "id")
	if len(species) != 6 {
		t.Fatalf("%d species, want 6", len(species))
	}
	for _, f := range textRows(t, "soul", "soul.txt") {
		if f[0] != "species" {
			continue
		}
		sp := species[f[1]]
		if sp == nil {
			t.Errorf("species %s missing", f[1])
			continue
		}
		sk := skills[str(sp["active_skill_id"])]
		if sk == nil || str(sk["soul_owner"]) != f[1] || ival(t, sk["cost"]) != 0 {
			t.Errorf("species %s: ability %v missing, not soul-owned or costs mana", f[1], sp["active_skill_id"])
			continue
		}
		natal := "0"
		if sp["natal_selectable"] == true {
			natal = "1"
		}
		got := []string{natal, str(sp["scaling_target"]), fmt.Sprint(ival(t, sk["windup_ms"])), fmt.Sprint(ival(t, sk["cooldown_ms"]))}
		if !slices.Equal(got, f[3:7]) {
			t.Errorf("species %s %v, B-line %v", f[1], got, f[3:7])
		}
	}
	crafts := table(t, "soul/soul_craft_rules")
	pairs := map[string]bool{}
	for _, c := range crafts {
		pairs[str(c["from_quality_id"])+">"+str(c["to_quality_id"])] = true
	}
	if len(pairs) != 2 || !pairs["fan>ling"] || !pairs["ling>bao"] {
		t.Errorf("craft pairs %v, want fan>ling and ling>bao only", pairs)
	}
	q := table(t, "soul/soul_quality_rules")[0]
	maxq := obj(q["max_quality_by_source_category"])
	for cat, want := range map[string]string{"NATAL": "bao", "WILD": "shen", "GUILD": "bao", "RANGER": "bao", "FUSED": "bao"} {
		if maxq[cat] != want {
			t.Errorf("max quality of %s = %v, want %s", cat, maxq[cat], want)
		}
	}
	grades := map[string][]string{}
	for _, raw := range list(q["grades"]) {
		g := obj(raw)
		grades[str(g["quality_id"])] = []string{fmt.Sprint(ival(t, g["grade_coefficient_fp"])), fmt.Sprint(ival(t, g["passive_budget_index"])),
			fmt.Sprint(ival(t, obj(q["mutation_rate_bps"])[str(g["quality_id"])]))}
	}
	for _, f := range textRows(t, "soul", "soul.txt") {
		if f[0] == "grade" && !slices.Equal(grades[f[1]], []string{f[3], f[4], f[5]}) {
			t.Errorf("soul grade %s %v, B-line %v", f[1], grades[f[1]], f[3:])
		}
	}
	matchSoulCraftFile(t, crafts)
}

func matchSoulCraftFile(t *testing.T, crafts []map[string]any) {
	t.Helper()
	byFrom := byKey(t, crafts, "from_quality_id")
	repair, _ := snap(t).ParamSet("SOUL-REPAIR-V1")
	for _, f := range textRows(t, "soul", "craft.txt") {
		switch f[0] {
		case "fuse":
			c := byFrom[f[1]]
			if c == nil || ival(t, c["essence_cost_amount"]) != atoi(t, f[4]) || paramNum(t, obj(c["spirit_stone_cost"])["base"]) != atoi(t, f[5]) {
				t.Errorf("fuse %s: %v, B-line %v", f[1], c, f)
			}
		case "repair_fragment":
			if got := ival(t, repair.Params["quality_fragment_cost."+f[1]].Value); got != atoi(t, f[2]) {
				t.Errorf("repair fragments %s = %d, B-line %s", f[1], got, f[2])
			}
		case "death_loss":
			found := false
			for _, raw := range list(table(t, "soul/soul_affinity_rules")[0]["death_loss"]) {
				d := obj(raw)
				if d["risk_tier"] == f[1] && ival(t, d["loss"]) == atoi(t, f[2]) {
					found = true
				}
			}
			if !found {
				t.Errorf("affinity death loss %s %s missing", f[1], f[2])
			}
		}
	}
}

// TestD10Monsters is the count and formula part of CFG-CHK-005: 40 regional
// templates and 3 raid bosses, stats only through the rank formula, draft
// objects with their node ranges.
func TestD10Monsters(t *testing.T) {
	rows := byKey(t, table(t, "monster/monster_templates"), "id")
	regional, raid := 0, 0
	ps, _ := snap(t).ParamSet("MONSTER-MONSTER-TEMPLATES-V1")
	for id, m := range rows {
		if len(id) == 4 && id[0] == 'm' {
			regional++
		}
		if id[0] == 't' {
			raid++
		}
		f := obj(m["stat_formula_ref"])
		if f["formula"] != "monster.stat_by_rank" {
			t.Errorf("monster %s stat formula %v", id, f)
		}
		rank := strings.ToLower(str(m["rank"]))
		for _, k := range []string{"hp_fp", "def_fp", "atk_fp", "attack_interval_ms"} {
			if _, ok := ps.Params["rank."+rank+"."+k]; !ok {
				t.Errorf("monster %s: rank %s has no %s coefficient", id, rank, k)
			}
		}
		for _, k := range []string{"base_hp", "base_attack", "hp", "attack", "defense"} {
			if _, ok := m[k]; ok {
				t.Errorf("monster %s stores %s directly", id, k)
			}
		}
		// m101–m103 are active since DEC-2026-135② (see p1d04_test.go).
		// m_dev_brute is the dev-only training monster (P1-C14 e2e): it is
		// not one of the 40 regional templates and never loads formally.
		// P2-D04 turns the 青丘 and 黑水 templates whose skills are in active
		// (p2d04Active in p2d04_skills_test.go: since the ISS-299 ruling all
		// of M101–M106, M108, M201–M206, M208; the cave bosses stay draft).
		// W03 M301–M303 are active since 总指挥 2026-12-25 (w03Active).
		// The tutorial fox m101_tut (ISS-330) is a tutorial variant of m101,
		// active, not one of the 40 regional templates. So are the P2-D19
		// personal quest units m106_sq105 and m104_sq106 (tag quest_personal).
		if m["status"] != "draft" && !slices.Contains(append(append([]string{"m_dev_brute", "m101_tut", "m106_sq105", "m104_sq106"}, p2d04Active...), w03Active...), id) {
			t.Errorf("monster %s status %v, want draft until behaviour, skills and assets land", id, m["status"])
		}
		lo, hi := ival(t, m["node_lo"]), ival(t, m["node_hi"])
		if lo < 1 || hi > 20 || lo > hi {
			t.Errorf("monster %s node range %d–%d", id, lo, hi)
		}
	}
	if regional != 40 || raid != 3 {
		t.Fatalf("%d regional and %d raid templates, want 40 and 3", regional, raid)
	}
	// 10 §2 rank coefficients (×A): HP / DEF / ATK and attack interval.
	// Normal melee and ranged HP ×1.5 (ISS-350, controller 2026-12-26).
	want := map[string][4]int64{"normal_melee": {48000, 2500, 4500, 1600}, "normal_ranged": {39000, 2000, 4000, 1800},
		"normal_heavy": {42000, 4000, 5000, 2000}, "rare": {110000, 3500, 6000, 1600}, "elite": {200000, 4500, 7500, 1800},
		"cave_boss": {700000, 5000, 9000, 2000}, "region_boss": {2400000, 5000, 10500, 2000}, "team_boss": {6000000, 6000, 12000, 2000}}
	for r, w := range want {
		got := [4]int64{}
		for i, k := range []string{"hp_fp", "def_fp", "atk_fp", "attack_interval_ms"} {
			got[i] = ival(t, ps.Params["rank."+r+"."+k].Value)
		}
		if got != w {
			t.Errorf("rank %s %v, want %v", r, got, w)
		}
	}
}

// TestD10LootPools is CFG-CHK-006 and CFG-CHK-020 for loot: six tiers' roll
// counts and success rates, eight equipment grade pools and five soul grade
// pools with integer weights summing to 10000, matching the A-line files.
func TestD10LootPools(t *testing.T) {
	var death struct {
		Params struct {
			Tiers []map[string]any `json:"tiers"`
		} `json:"params"`
	}
	jsonFile(t, "loot", "death.json", &death)
	profiles := byKey(t, table(t, "loot/loot_profiles"), "id")
	// Six tiers plus the empty P1 placeholder loot_profile_p1_none (DEC-2026-135②)
	// and the tutorial fox's empty profile tutorial (ISS-330, iss330_test.go).
	delete(profiles, "loot_profile_p1_none")
	delete(profiles, "tutorial")
	if len(profiles) != 6 {
		t.Fatalf("%d loot profiles, want 6", len(profiles))
	}
	ps, _ := snap(t).ParamSet("LOOT-LOOT-PROFILES-V1")
	for _, w := range death.Params.Tiers {
		id := strings.ToLower(w["tier"].(string))
		p := profiles[id]
		if p == nil {
			t.Errorf("profile %s missing", id)
			continue
		}
		k := id
		got := []int64{ival(t, p["death_roll_count"]), ival(t, ps.Params[k+".equip_bps"].Value), ival(t, ps.Params[k+".soul_bps"].Value),
			ival(t, ps.Params[k+".material_bps"].Value), ival(t, ps.Params[k+".material_qty"].Value), ival(t, ps.Params[k+".reward_multiplier"].Value)}
		exp := []int64{int64(w["equip_rolls"].(float64)), int64(w["equip_bps"].(float64)), int64(w["soul_bps"].(float64)),
			int64(w["material_bps"].(float64)), int64(w["material_qty"].(float64)), int64(w["multiplier"].(float64))}
		if !slices.Equal(got, exp) {
			t.Errorf("profile %s %v, A-line %v", id, got, exp)
		}
	}
	checkPools(t, "loot/quality_pools", "loot", "pools.json", "quality_pools", 9)
	checkPools(t, "soul/soul_quality_pools", "loot", "souls.json", "soul_quality_pools", 5)
	lv := table(t, "loot/item_level_rolls")[0]
	if got := fmt.Sprint(list(lv["level_weight"])); got != "[1500 2000 2500 2500 1500]" {
		t.Errorf("item level weights %s", got)
	}
}

// poolKey maps a config pool row to the A-line pool ID.
var poolKey = map[string]string{"NORMAL_FIELD": "FIELD", "FIELD_ELITE": "ELITE", "TEAM_BOSS_INSTANCE": "RAID_BOSS", "TEAM_BOSS_FIELD_EVENT": "RAID_BOSS"}

func checkPools(t *testing.T, tb, pkg, file, field string, n int) {
	t.Helper()
	var fx map[string]any
	jsonFile(t, pkg, file, &fx)
	want := map[string][]int64{}
	for _, raw := range fx[field].([]any) {
		p := raw.(map[string]any)
		var w []int64
		for _, v := range p["weights"].([]any) {
			w = append(w, int64(v.(float64)))
		}
		want[p["id"].(string)] = w
	}
	rows := table(t, tb)
	if len(rows) != n {
		t.Errorf("%s has %d rows, want %d", tb, len(rows), n)
	}
	for _, r := range rows {
		id := str(r["pool_source"]) + str(r["pool_scene"])
		if k, ok := poolKey[id]; ok {
			id = k
		}
		var got []int64
		var sum int64
		for _, q := range qualities {
			v := ival(t, obj(r["quality_weights"])[q])
			got = append(got, v)
			sum += v
		}
		if sum != 10000 || !slices.Equal(got, want[id]) {
			t.Errorf("%s %s weights %v (sum %d), A-line %v", tb, id, got, sum, want[id])
		}
	}
}

// TestD10SetSources: set/sources lists exactly the set and unique pools of
// 21 §6, §7 per field and raid source, as the A-line pools.json (whose routes
// P0-A11 enumerates) does; cave sources wait for the cave monsters.
func TestD10SetSources(t *testing.T) {
	var fx struct {
		SetSources []struct {
			Source string   `json:"source"`
			Sets   []string `json:"sets"`
		} `json:"set_sources"`
		UniqueSources []struct {
			Source  string   `json:"source"`
			Uniques []string `json:"uniques"`
		} `json:"unique_sources"`
	}
	jsonFile(t, "loot", "pools.json", &fx)
	sets, uniques := map[string][]string{}, map[string][]string{}
	for _, s := range table(t, "set/sources") {
		for _, m := range strs(s["monster_ids"]) {
			key := strings.ToUpper(m)
			if s["variant"] == "FIELD_EVENT" {
				key += "-FIELD"
			}
			sets[key] = append(sets[key], strs(s["set_ids"])...)
			uniques[key] = append(uniques[key], strs(s["unique_ids"])...)
		}
	}
	norm := func(v []string) []string {
		out := make([]string, len(v))
		for i, s := range v {
			out[i] = underscore(strings.ToUpper(s))
		}
		sort.Strings(out)
		return slices.Compact(out)
	}
	for _, w := range fx.SetSources {
		src := w.Source
		if strings.HasPrefix(src, "CAVE-") {
			continue // cave sources land with the cave monsters (ISS-108)
		}
		want := w.Sets
		if dec093Jindan[src] {
			// DEC-2026-093: the jindan pool adds 镇岳 and 万灵; the A-line
			// fixture still has the old pool (A line request in ISSUES).
			want = append(slices.Clone(want), "SET-ZY", "SET-WL")
		}
		if got := norm(sets[src]); !slices.Equal(got, norm(want)) {
			t.Errorf("sets of %s %v, A-line %v", w.Source, got, norm(w.Sets))
		}
	}
	for _, w := range fx.UniqueSources {
		if strings.HasPrefix(w.Source, "CAVE-") {
			continue
		}
		if got := norm(uniques[w.Source]); !slices.Equal(got, norm(w.Uniques)) {
			t.Errorf("uniques of %s %v, A-line %v", w.Source, got, norm(w.Uniques))
		}
	}
	reach := map[string]bool{}
	for _, v := range uniques {
		for _, u := range v {
			reach[u] = true
		}
	}
	for _, u := range table(t, "set/unique_items") {
		if !reach[str(u["id"])] {
			t.Errorf("unique %s has no source", u["id"])
		}
	}
}

// TestD10PK: sin points, red-name tiers, confiscation, soul drop rates and
// collateral match the A-line pk.json; the repair rules hold only parameter
// references (CFG-CHK-016, enforced by the loader for x-param-only tables).
func TestD10PK(t *testing.T) {
	var fx struct {
		Params struct {
			AttackPoints int64            `json:"attack_points"`
			AttackWindow int64            `json:"attack_window_ms"`
			KillPoints   int64            `json:"kill_points"`
			Tiers        []map[string]any `json:"tiers"`
			Decay        map[string]int64 `json:"decay"`
			Caves        []map[string]any `json:"caves"`
		} `json:"params"`
	}
	jsonFile(t, "pk", "pk.json", &fx)
	sin := table(t, "pk/sin_rules")[0]
	if paramNum(t, sin["attack_points_ref"]) != fx.Params.AttackPoints || paramNum(t, sin["attack_repeat_window_ms_ref"]) != fx.Params.AttackWindow ||
		paramNum(t, sin["kill_points_ref"]) != fx.Params.KillPoints {
		t.Errorf("sin points differ from the A-line file")
	}
	tiers := list(sin["tiers"])
	if len(tiers) != len(fx.Params.Tiers) {
		t.Fatalf("%d sin tiers, A-line %d", len(tiers), len(fx.Params.Tiers))
	}
	for i, w := range fx.Params.Tiers {
		tr := obj(tiers[i])
		num := func(k string) int64 {
			if v, ok := w[k]; ok {
				return int64(v.(float64))
			}
			return 0
		}
		got := []int64{paramNum(t, tr["min_sin_ref"]), paramNum(t, tr["spirit_penalty_bps_ref"]), paramNum(t, tr["penalty_cap_ref"]), paramNum(t, tr["soul_drop_rate_ref"])}
		exp := []int64{num("min"), num("penalty_bps"), num("cap_units"), num("soul_drop_bps")}
		if !slices.Equal(got, exp) || str(tr["status"]) != w["status"] {
			t.Errorf("sin tier %d %v %v, A-line %v %v", i, tr["status"], got, w["status"], exp)
		}
	}
	dec := obj(sin["decay"])
	if paramNum(t, dec["interval_ms_ref"]) != fx.Params.Decay["interval_ms"] || paramNum(t, dec["daily_cap_ref"]) != fx.Params.Decay["daily_cap"] {
		t.Errorf("sin decay differs from the A-line file")
	}
	rates := map[string]int64{}
	minq := map[string]string{}
	for _, c := range table(t, "pk/risk_collateral_rules") {
		rates[str(c["cave_tier"])] = paramNum(t, c["forfeit_roll_rate_ref"])
		minq[str(c["cave_tier"])] = str(c["min_soul_quality"])
	}
	for _, c := range fx.Params.Caves {
		tier := c["tier"].(string)
		if rates[tier] != int64(c["drop_bps"].(float64)) || minq[tier] != c["min_grade"] {
			t.Errorf("cave tier %s rate %d min %s, A-line %v %v", tier, rates[tier], minq[tier], c["drop_bps"], c["min_grade"])
		}
	}
	for _, r := range table(t, "soul/soul_repair_rules") {
		for k, v := range r {
			if s, ok := v.(int64); ok && k != "schema_version" && k != "content_version" {
				t.Errorf("soul_repair_rules.%s holds the literal %d", k, s)
			}
		}
	}
}

// TestD10TaxValuation is CFG-CHK-024: the system minimum valuation covers
// equipment, souls, materials and fragments at every quality; tax and
// valuation numbers match the B-line econ file.
func TestD10TaxValuation(t *testing.T) {
	kv := keyValues(t, "econ", "trade.txt")
	v := table(t, "eco/valuation_rules")[0]
	have := map[string]bool{}
	got := map[string]int64{}
	for _, raw := range list(v["system_min_table"]) {
		r := obj(raw)
		k := str(r["asset_type"]) + "/" + str(r["quality_id"])
		have[k] = true
		got[k] = paramNum(t, r["base_ref"])
	}
	for _, at := range []string{"EQUIPMENT", "SOUL", "REFINE_MATERIAL", "SOUL_FRAGMENT"} {
		for _, q := range qualities {
			if !have[at+"/"+q] {
				t.Errorf("valuation for %s %s missing", at, q)
			}
		}
	}
	for _, f := range textRows(t, "econ", "trade.txt") {
		switch f[0] {
		case "equip_value":
			if got["EQUIPMENT/"+f[1]] != atoi(t, f[2]) {
				t.Errorf("equipment %s valuation %d, B-line %s", f[1], got["EQUIPMENT/"+f[1]], f[2])
			}
		case "soul_value":
			if got["SOUL/"+f[1]] != atoi(t, f[2]) {
				t.Errorf("soul %s valuation %d, B-line %s", f[1], got["SOUL/"+f[1]], f[2])
			}
		}
	}
	if got["REFINE_MATERIAL/fan"] != atoi(t, kv["material_value_base"]) || got["SOUL_FRAGMENT/fan"] != atoi(t, kv["soul_fragment_value"]) {
		t.Errorf("material or fragment valuation differs from the B-line file")
	}
	m := obj(v["equipment_multipliers"])
	if paramNum(t, m["set_or_unique_ref"]) != atoi(t, kv["set_or_unique_mult"]) || paramNum(t, m["top_aptitude_ref"]) != atoi(t, kv["top_aptitude_mult"]) ||
		paramNum(t, m["natural_limit_ref"]) != atoi(t, kv["natural_limit_mult"]) || paramNum(t, m["enhance_invest_share_ref"]) != atoi(t, kv["enhance_invest_share_bps"]) {
		t.Errorf("equipment valuation multipliers differ from the B-line file")
	}
	tax := table(t, "eco/tax_rules")[0]
	if paramNum(t, obj(tax["trade_tax"])["rate_bps_ref"]) != atoi(t, kv["trade_tax_rate_bps"]) ||
		paramNum(t, obj(tax["transfer_tax"])["rate_bps_ref"]) != atoi(t, kv["transfer_tax_rate_bps"]) {
		t.Errorf("tax rates differ from the B-line file")
	}
	if off := obj(v["off_table_action"]); off["direct_trade"] != "DENY" {
		t.Errorf("off-table direct trade %v, want DENY", off["direct_trade"])
	}
}
