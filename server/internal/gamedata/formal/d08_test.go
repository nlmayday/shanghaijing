package formal

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P0-D08: realm, class, skill and combat rules (02_requirements/04, 05, 06;
// 06_data/04 §5; 主数值表 §2, §3.3).

// testClassIDs maps the test class IDs of rules/realm/testdata to the
// formal class IDs (lowercase machine codes, ISS-081).
var testClassIDs = map[string]string{"sword": "qmj", "guard": "zyw", "herb": "bcd", "beast": "wly"}

// TestD08Counts is CFG-CHK-002: 4 classes, 8 manuals, 32 class skills, 5
// realms, 20 nodes, every class with 8 skills and 2 manuals of its own.
func TestD08Counts(t *testing.T) {
	classes := table(t, "class/classes")
	manuals := byKey(t, table(t, "skill/manuals"), "id")
	skills := byKey(t, table(t, "skill/skills"), "id")
	if len(classes) != 4 || len(manuals) != 8 || len(table(t, "realm/realms")) != 5 || len(table(t, "realm/realm_nodes")) != 20 {
		t.Fatalf("classes %d manuals %d realms %d nodes %d, want 4/8/5/20", len(classes), len(manuals),
			len(table(t, "realm/realms")), len(table(t, "realm/realm_nodes")))
	}
	classSkills := 0
	for _, s := range skills {
		if str(s["class_owner"]) != "" {
			classSkills++
		}
	}
	if classSkills != 32 {
		t.Fatalf("%d class skills, want 32", classSkills)
	}
	for _, c := range classes {
		id := str(c["id"])
		ids := strs(c["active_skill_ids"])
		if len(ids) != 8 || !slices.Contains(ids, str(c["basic_attack_skill_id"])) {
			t.Errorf("class %s: active skills %v must be 8 and hold the basic attack", id, ids)
		}
		for _, sid := range ids {
			if s, ok := skills[sid]; !ok || str(s["class_owner"]) != id {
				t.Errorf("class %s: skill %s missing or owned by another class", id, sid)
			}
		}
		for _, mid := range strs(c["manual_ids"]) {
			if m, ok := manuals[mid]; !ok || str(m["class_id"]) != id {
				t.Errorf("class %s: manual %s missing or of another class", id, mid)
			}
		}
	}
}

// realmParams binds realm.Params from the formal configuration. Rounding
// modes the design has not settled (ISS-064, ISS-065) and the monthly pass
// multiplier (commerce/monthly_pass, P0-D07) come from the B-line files.
func realmParams(t *testing.T) realm.Params {
	t.Helper()
	nodes := table(t, "realm/realm_nodes")
	sort.Slice(nodes, func(i, j int) bool { return ival(t, nodes[i]["node_id"]) < ival(t, nodes[j]["node_id"]) })
	realms := table(t, "realm/realms")
	sort.Slice(realms, func(i, j int) bool { return ival(t, realms[i]["realm_order"]) < ival(t, realms[j]["realm_order"]) })
	p := realm.Params{FormulaVersion: "formal", NodesPerRealm: len(nodes) / len(realms)}
	for _, n := range nodes {
		p.Nodes = append(p.Nodes, realm.NodeRow{
			Node: build.Node(ival(t, n["node_id"])), Realm: build.RealmID(str(n["realm_id"])), Stage: int(ival(t, n["stage_index"])),
			CultivationRequired: ival(t, n["cultivation_required"]), Attack: ival(t, n["base_attack"]), HP: ival(t, n["base_hp"]),
			Defense: ival(t, n["base_defense"]), K: ival(t, n["K"]),
		})
	}
	for _, r := range realms {
		fp := ival(t, r["r_ratio_fp"])
		p.Realms = append(p.Realms, realm.RealmRow{
			Realm: build.RealmID(str(r["id"])), Order: int(ival(t, r["realm_order"])),
			Radicand:              num.RealmRadicand((fp*fp + 500_000_000_000) / 1_000_000_000_000),
			StdCultivationPerHour: ival(t, r["std_cultivation_per_hour"]), NormalKillCultivation: ival(t, r["normal_kill_cultivation"]),
		})
	}
	stats := table(t, "class/base_stats")
	for _, c := range stats {
		p.Classes = append(p.Classes, realm.ClassBase{
			Class: build.ClassID(str(c["class_id"])), HPRatio: num.RatioFP(ival(t, c["hp_ratio_fp"])),
			AttackRatio: num.RatioFP(ival(t, c["attack_ratio_fp"])), DefenseRatio: num.RatioFP(ival(t, c["defense_ratio_fp"])),
			BaseMP: ival(t, c["base_mp"]), MoveSpeedRatio: num.RatioFP(ival(t, c["move_speed_ratio_fp"])),
		})
	}
	c0 := stats[0]
	p.BareShare = realm.BareShare{Attack: num.BPS(paramNum(t, c0["bare_attack_share_bps_ref"])),
		HP: num.BPS(paramNum(t, c0["bare_hp_share_bps_ref"])), Defense: num.BPS(paramNum(t, c0["bare_defense_share_bps_ref"]))}
	p.BaseMoveSpeed = paramNum(t, c0["base_move_speed_mm_s_ref"])
	shared := keyValues(t, "realm", "shared.txt")
	mode := func(s string) num.Rounding {
		m, err := num.ParseRounding(s)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	p.BareRounding = mode(shared["bare_rounding"])
	p.Cultivation = cultivationParams(t, mode)
	if err := p.Validate(); err != nil {
		t.Fatalf("realm.Params from config: %v", err)
	}
	return p
}

func cultivationParams(t *testing.T, mode func(string) num.Rounding) realm.CultivationParams {
	t.Helper()
	kv := keyValues(t, "realm", "cultivation.txt")
	src := byKey(t, table(t, "realm/cultivation_sources"), "source_id")
	auto := table(t, "realm/auto_battle_rules")[0]
	manual := table(t, "skill/manuals")[0]["switch_rule"].(map[string]any)
	off := obj(src["OFFLINE"]["offline_meditation"])
	const cs = "param:REALM-CULTIVATION-SOURCES-V1/"
	const cu = "param:REALM-CATCHUP-V1/"
	minute := int64(60_000)
	return realm.CultivationParams{
		KillsPerStdHour: paramNum(t, cs+"kills_per_std_hour"),
		NormalKillShare: num.BPS(paramNum(t, cs+"normal_kill_share")),
		Rounding:        mode(kv["cultivation_rounding"]),
		Catchup: realm.CatchupParams{PerNode: num.BPS(paramNum(t, cu+"per_node_bonus")), Cap: num.BPS(paramNum(t, cu+"bonus_cap")),
			MinNodeDiff: int(paramNum(t, cu+"min_node_diff"))},
		PassMultiplier: num.RatioFP(atoi(t, kv["pass_multiplier_fp"])),
		Offline: realm.OfflineParams{Rate: num.BPS(paramNum(t, off["rate_ref"])),
			DailyCapStd:     num.Millis(paramNum(t, off["daily_cap_std_hours_ref"]) * minute),
			PassDailyCapStd: num.Millis(paramNum(t, off["pass_daily_cap_std_hours_ref"]) * minute)},
		Auto: realm.AutoBattleParams{DailyBudget: num.Millis(paramNum(t, auto["account_daily_budget_ref"]) * minute),
			Tick: num.Millis(paramNum(t, auto["settlement_tick_ref"])), Cultivation: num.BPS(paramNum(t, auto["cultivation_rate_ref"])),
			StoneMaterial: num.BPS(paramNum(t, auto["spirit_rate_ref"])), EquipDraw: num.BPS(paramNum(t, auto["equipment_roll_rate_ref"]))},
		Switch: realm.SwitchParams{StdStonePerHour: paramNum(t, "param:SKILL-MANUALS-V1/switch_rule.std_stone_per_hour"),
			Minutes: paramNum(t, manual["cost_ref"]), Cooldown: num.Millis(paramNum(t, manual["cooldown_ms_ref"])),
			Rounding: mode(kv["switch_rounding"])},
		Accounts: realm.Accounts{Kill: realm.AccountID(str(src["KILL"]["budget_id"])), Quest: realm.AccountID(str(src["QUEST"]["budget_id"])),
			Catchup: realm.AccountID(str(table(t, "realm/catchup")[0]["budget_id"])), Pass: realm.AccountID(kv["account_pass"]),
			Offline: realm.AccountID(str(off["budget_id"])), Auto: realm.AccountID(str(src["AUTO"]["budget_id"]))},
	}
}

// TestD08NodeTableAndCultivation: the node columns follow the generation rule
// (realm.Params.Validate) and the cumulative hours match 02_requirements/06 §6.
func TestD08NodeTableAndCultivation(t *testing.T) {
	p := realmParams(t)
	var sum int64
	for _, seg := range textRows(t, "realm", "closure.txt") {
		if seg[0] != "segment" {
			continue
		}
		mh, err := realm.StdMilliHoursToNext(p, build.Node(atoi(t, seg[1])))
		if err != nil {
			t.Fatal(err)
		}
		sum += mh
		if mh != atoi(t, seg[2]) || sum != atoi(t, seg[3]) {
			t.Errorf("node %s: %d/%d milli-hours, want %s/%s", seg[1], mh, sum, seg[2], seg[3])
		}
	}
	if sum != 140_000 {
		t.Fatalf("cumulative %d milli-hours, want 140 hours", sum)
	}
}

// skillParams binds the mana formula and the budget table from the config.
func skillParams(t *testing.T) skill.Params {
	t.Helper()
	const rr = "param:CLASS-RESOURCE-RULES-V1/"
	const sk = "param:SKILL-SKILLS-V1/"
	res := table(t, "class/resource_rules")[0]
	p := skill.Params{Mana: skill.ManaParams{
		Base: num.RatioFP(paramNum(t, rr+"cost_formula.base")), PerBudget: num.RatioFP(paramNum(t, rr+"cost_formula.per_budget")),
		PerCooldownSecond: num.RatioFP(paramNum(t, rr+"cost_formula.per_cooldown_second")),
		BaseRegen:         num.BPS(paramNum(t, res["base_regen_bps_ref"])),
	}}
	// Budget ranges (02_requirements/04 §4.1) are keys budget.range.<class>.<column>.
	ps, ok := snap(t).ParamSet("SKILL-SKILLS-V1")
	if !ok {
		t.Fatal("param set SKILL-SKILLS-V1 missing")
	}
	cols := map[string]map[string]int64{}
	for k, v := range ps.Params {
		rest, ok := strings.CutPrefix(k, "budget.range.")
		if !ok {
			continue
		}
		cls, col, _ := strings.Cut(rest, ".")
		if cols[cls] == nil {
			cols[cls] = map[string]int64{}
		}
		cols[cls][col] = ival(t, v.Value)
	}
	for cls, g := range cols {
		p.Budget.Ranges = append(p.Budget.Ranges, skill.BudgetRange{Class: strings.ToUpper(cls),
			CoefMin: num.RatioFP(g["coef_min"]), CoefMax: num.RatioFP(g["coef_max"]),
			CooldownMin: num.Millis(g["cd_min"]), CooldownMax: num.Millis(g["cd_max"]),
			HPRatioMin: num.BPS(g["hp_min"]), HPRatioMax: num.BPS(g["hp_max"]),
			ControlMin: num.Millis(g["control_min"]), ControlMax: num.Millis(g["control_max"])})
	}
	if len(p.Budget.Ranges) != 6 {
		t.Fatalf("%d budget ranges, want the 6 rows of 02_requirements/04 §4.1", len(p.Budget.Ranges))
	}
	p.Budget.DisplacementMin = num.Millimetres(milli(t, param(t, sk+"budget.displacement_min")))
	p.Budget.DisplacementMax = num.Millimetres(milli(t, param(t, sk+"budget.displacement_max")))
	p.Budget.SelfShieldMax = num.BPS(paramNum(t, sk+"budget.self_shield_max"))
	return p
}

// budgetContract derives the §4.1 inputs of one skill from its row and its
// effects: total single-target coefficient (ticks counted), heal or shield
// share of max HP on the caster, hard control or root, displacement.
func budgetContract(t *testing.T, s map[string]any, effects, statuses map[string]map[string]any) skill.Contract {
	t.Helper()
	c := skill.Contract{SkillID: build.SkillID(str(s["id"])), Cooldown: num.Millis(ival(t, s["cooldown_ms"])),
		Coefficient: num.RatioFP(ival(t, s["coefficient_fp"]))}
	for _, tag := range strs(s["tags"]) {
		if cls, ok := strings.CutPrefix(tag, "budget."); ok {
			c.BudgetClass = strings.ToUpper(cls)
		}
	}
	if s["movement_rule"] != nil {
		c.Displacement = num.Millimetres(milli(t, s["range_m"]))
	}
	for _, eid := range strs(s["apply_effect_ids"]) {
		e, ok := effects[eid]
		if !ok {
			t.Fatalf("skill %s: effect %s missing", c.SkillID, eid)
		}
		self := e["pvp_self_effect_scale_ref"] != nil
		switch str(e["effect_kind"]) {
		case "DAMAGE":
			ticks := int64(1)
			if e["tick_interval_ms"] != nil {
				ticks = ival(t, e["duration_ms"]) / ival(t, e["tick_interval_ms"])
			}
			c.Coefficient += num.RatioFP(ival(t, e["coefficient_fp"]) * ticks)
		case "SHIELD", "HEAL":
			if self && e["max_hp_ratio_bps"] != nil {
				v := num.BPS(ival(t, e["max_hp_ratio_bps"]))
				c.MaxHPRatio = max(c.MaxHPRatio, v)
				if str(e["effect_kind"]) == "SHIELD" {
					c.SelfShield = max(c.SelfShield, v)
				}
			}
		case "TAG":
			if st, ok := statuses[str(e["status_id"])]; ok && (st["category"] == "HARD_CC" || st["category"] == "ROOT") {
				c.ControlDuration = num.Millis(ival(t, e["duration_ms"]))
			}
		}
	}
	return c
}

// TestD08SkillManaAndBudget: every class skill's cost is the §9.2 formula
// result and matches the A-line catalog; every skill is inside its §4.1 row
// or registered in §4.3.
func TestD08SkillManaAndBudget(t *testing.T) {
	p := skillParams(t)
	effects := byKey(t, table(t, "skill/effects"), "id")
	statuses := byKey(t, table(t, "skill/status"), "id")
	basics := map[string]bool{}
	for _, c := range table(t, "class/classes") {
		basics[str(c["basic_attack_skill_id"])] = true
	}
	var cat struct {
		Exceptions []struct{ Skill string } `json:"exceptions"`
		Skills     []struct {
			ID     string
			Mana   int64
			Budget int64 `json:"budget_fp"`
			CD     int64 `json:"cd_ms"`
			Class  string
		} `json:"skills"`
	}
	jsonFile(t, "skill", "catalog.json", &cat)
	want := map[string]int{}
	for i, s := range cat.Skills {
		want[underscore(strings.ToLower(s.ID))] = i
	}
	var exceptions []skill.BudgetException
	for _, id := range strs(param(t, "param:SKILL-SKILLS-V1/budget.exceptions")) {
		exceptions = append(exceptions, skill.BudgetException{SkillID: build.SkillID(id)})
	}
	if len(exceptions) != len(cat.Exceptions) {
		t.Errorf("%d budget exceptions, catalog has %d", len(exceptions), len(cat.Exceptions))
	}
	for _, s := range table(t, "skill/skills") {
		id := str(s["id"])
		if str(s["class_owner"]) == "" {
			continue
		}
		c := budgetContract(t, s, effects, statuses)
		c.Route = "CORE"
		if basics[id] {
			c.Route = skill.RouteBasic
		}
		if s["budget_coefficient_fp"] != nil {
			c.BudgetCoefficient = num.RatioFP(ival(t, s["budget_coefficient_fp"]))
		}
		cost, err := skill.ManaCost(p, c)
		if err != nil {
			t.Fatal(err)
		}
		i, ok := want[id]
		if !ok {
			t.Errorf("skill %s not in the A-line catalog", id)
			continue
		}
		cs := cat.Skills[i]
		if got := ival(t, s["cost"]); got != cost || got != cs.Mana || int64(c.BudgetCoefficient) != cs.Budget || int64(c.Cooldown) != cs.CD {
			t.Errorf("skill %s: cost %d formula %d catalog %d; C %d/%d; CD %d/%d", id, got, cost, cs.Mana, c.BudgetCoefficient, cs.Budget, c.Cooldown, cs.CD)
		}
		if c.BudgetClass != cs.Class {
			t.Errorf("skill %s: budget class %q, catalog %q", id, c.BudgetClass, cs.Class)
		}
		if err := skill.BudgetCheck(p, c, exceptions); err != nil {
			t.Errorf("budget: %v", err)
		}
	}
}

// TestD08ManualsAndUnlocks: each manual has five passive nodes (one per realm,
// in order) and its skills unlock at the nodes of 02_requirements/04 §2.2.
func TestD08ManualsAndUnlocks(t *testing.T) {
	realms := table(t, "realm/realms")
	sort.Slice(realms, func(i, j int) bool { return ival(t, realms[i]["realm_order"]) < ival(t, realms[j]["realm_order"]) })
	skills := byKey(t, table(t, "skill/skills"), "id")
	effects := byKey(t, table(t, "skill/effects"), "id")
	for _, m := range table(t, "skill/manuals") {
		id := str(m["id"])
		nodes := list(m["passive_nodes"])
		if len(nodes) != 5 {
			t.Fatalf("manual %s: %d passive nodes", id, len(nodes))
		}
		for i, raw := range nodes {
			n := obj(raw)
			if str(n["realm_id"]) != str(realms[i]["id"]) || len(list(n["effect_ids"])) == 0 {
				t.Errorf("manual %s node %d: realm %v effects %v", id, i, n["realm_id"], n["effect_ids"])
			}
			for _, e := range strs(n["effect_ids"]) {
				if _, ok := effects[e]; !ok {
					t.Errorf("manual %s: effect %s missing", id, e)
				}
			}
		}
		for key, wantFinisher := range map[string]bool{"shallow_skill_id": false, "finisher_skill_id": true} {
			s := skills[str(m[key])]
			if s == nil || str(s["route"]) != id || s["is_finisher"] != wantFinisher {
				t.Errorf("manual %s: %s %v route/finisher mismatch", id, key, m[key])
			}
		}
	}
	// 02_requirements/04 §2.2: A0/A1 node 1, A2 node 2, A3 and shallow skills
	// node 3, finishers node 5.
	unlock := map[string]int64{"a0": 1, "a1": 1, "a2": 2, "a3": 3}
	for id, s := range skills {
		if str(s["class_owner"]) == "" {
			continue
		}
		suffix := id[strings.LastIndex(id, "_")+1:]
		want, ok := unlock[suffix]
		if !ok {
			want = 3
			if s["is_finisher"] == true {
				want = 5
			}
		}
		if got := ival(t, s["unlock_node"]); got != want {
			t.Errorf("skill %s unlocks at node %d, want %d", id, got, want)
		}
	}
}

// TestD08StatusCapsScenes: 13 status categories plus STAT_DEBUFF (ISS-302, P2-A11); attribute caps cover every
// stat of 02_requirements/05 §10; the four scene rows of §6.4 (and DUEL) have
// their coefficients and recovery caps.
func TestD08StatusCapsScenes(t *testing.T) {
	cats := map[string]bool{}
	for _, s := range table(t, "skill/status") {
		cats[str(s["category"])] = true
	}
	if len(cats) != 14 {
		t.Errorf("status categories %v, want 14 (13 of 05 §7.0.1 and STAT_DEBUFF)", sortedSet(cats))
	}
	rules := table(t, "combat/combat_rules")[0]
	capped := map[string]bool{}
	for _, raw := range list(rules["attribute_caps"]) {
		c := obj(raw)
		capped[str(c["stat_id"])] = true
		paramNum(t, c["soft_cap_ref"])
		paramNum(t, c["hard_cap_ref"])
	}
	for _, st := range []string{"ATK_MIN", "ATK_MAX", "HP_MAX", "DEF", "MP_MAX", "MP_REGEN", "CRIT_CHANCE", "CRIT_RESIST",
		"CRIT_MULT", "CRIT_DAMAGE_REDUCE", "ATTACK_SPEED", "MOVE_SPEED", "MOVE_SPEED_BONUS", "COOLDOWN_REDUCTION",
		"PERCENT_ARMOR_BREAK", "PERCENT_PEN", "DAMAGE_REDUCTION", "BLOCK_CHANCE", "BLOCK_REDUCTION", "TENACITY",
		"DAMAGE_BONUS", "VULNERABILITY", "HEAL_BONUS", "HEAL_RECEIVED", "ANTI_HEAL", "SHIELD_BONUS", "POTION_BONUS",
		"BASIC_LIFESTEAL", "SKILL_LIFESTEAL", "FLAT_ARMOR_BREAK", "FLAT_PEN"} {
		if !capped[st] {
			t.Errorf("attribute cap for %s missing", st)
		}
	}
	var raw struct {
		Scenes []map[string]any `json:"scenes"`
	}
	jsonFile(t, "combat", "params.json", &raw)
	caps := obj(param(t, obj(rules["recovery_budget"])["cap_ref"]))
	scenes := map[string]map[string]any{}
	for _, s := range list(rules["scene_modifiers"]) {
		scenes[str(obj(s)["scene_type"])] = obj(s)
	}
	for _, w := range raw.Scenes {
		name := w["scene"].(string)
		s, ok := scenes[name]
		if !ok {
			t.Errorf("scene %s missing", name)
			continue
		}
		for field, key := range map[string]string{"damage_coefficient_fp_ref": "damage_fp", "heal_coefficient_fp_ref": "heal_fp",
			"lifesteal_efficiency_fp_ref": "lifesteal_fp", "block_and_self_shield_efficiency_fp_ref": "self_effect_fp"} {
			if got, want := paramNum(t, s[field]), int64(w[key].(float64)); got != want {
				t.Errorf("scene %s %s = %d, A-line file %d", name, field, got, want)
			}
		}
		if got, want := ival(t, caps[name]), int64(w["recovery_cap_bps"].(float64)); got != want {
			t.Errorf("scene %s recovery cap %d, A-line file %d", name, got, want)
		}
	}
	if w := paramNum(t, obj(rules["recovery_budget"])["window_ms_ref"]); w != 5000 {
		t.Errorf("recovery window %d ms", w)
	}
}

// TestD08StepOrderSignature: combat_rules.step_order equals the fixed order of
// the formula library (02_requirements/05 §4.4).
func TestD08StepOrderSignature(t *testing.T) {
	rules := table(t, "combat/combat_rules")[0]
	var want []string
	for _, s := range combat.StepOrder() {
		want = append(want, string(s))
	}
	if got := strs(rules["step_order"]); !slices.Equal(got, want) {
		t.Fatalf("step_order %v, formula library %v", got, want)
	}
}

// TestD08MatchesLineFiles compares the entered values with the A and B line
// expectation files item by item.
func TestD08MatchesLineFiles(t *testing.T) {
	nodes := byKey(t, table(t, "realm/realm_nodes"), "id")
	for _, f := range textRows(t, "realm", "realm_nodes.txt") {
		n := nodes[fmt.Sprintf("node_%02s", f[0])]
		if n == nil {
			t.Errorf("node %s missing", f[0])
			continue
		}
		got := []string{fmt.Sprint(ival(t, n["node_id"])), str(n["realm_id"]), fmt.Sprint(ival(t, n["stage_index"])),
			fmt.Sprint(ival(t, n["cultivation_required"])), fmt.Sprint(ival(t, n["base_attack"])), fmt.Sprint(ival(t, n["base_hp"])),
			fmt.Sprint(ival(t, n["base_defense"])), fmt.Sprint(ival(t, n["K"]))}
		if !slices.Equal(got, f) {
			t.Errorf("realm_nodes %v, B-line file %v", got, f)
		}
	}
	p := realmParams(t)
	for _, f := range textRows(t, "realm", "realms.txt") {
		i := slices.IndexFunc(p.Realms, func(r realm.RealmRow) bool { return string(r.Realm) == f[0] })
		if i < 0 {
			t.Errorf("realm %s missing", f[0])
			continue
		}
		r := p.Realms[i]
		got := []string{string(r.Realm), fmt.Sprint(r.Order), fmt.Sprint(int64(r.Radicand)), fmt.Sprint(r.StdCultivationPerHour), fmt.Sprint(r.NormalKillCultivation)}
		if !slices.Equal(got, f) {
			t.Errorf("realms %v, B-line file %v", got, f)
		}
	}
	for _, f := range textRows(t, "realm", "classes.txt") {
		i := slices.IndexFunc(p.Classes, func(c realm.ClassBase) bool { return string(c.Class) == testClassIDs[f[0]] })
		if i < 0 {
			t.Errorf("class %s missing", f[0])
			continue
		}
		c := p.Classes[i]
		got := []string{f[0], fmt.Sprint(int64(c.HPRatio)), fmt.Sprint(int64(c.AttackRatio)), fmt.Sprint(int64(c.DefenseRatio)), fmt.Sprint(c.BaseMP), fmt.Sprint(int64(c.MoveSpeedRatio))}
		if !slices.Equal(got, f) {
			t.Errorf("base_stats %v, B-line file %v", got, f)
		}
	}
	shared := keyValues(t, "realm", "shared.txt")
	for k, got := range map[string]int64{"nodes_per_realm": int64(p.NodesPerRealm), "bare_attack_share_bps": int64(p.BareShare.Attack),
		"bare_hp_share_bps": int64(p.BareShare.HP), "bare_defense_share_bps": int64(p.BareShare.Defense), "base_move_speed_mm_s": p.BaseMoveSpeed} {
		if want := atoi(t, shared[k]); got != want {
			t.Errorf("%s = %d, B-line file %d", k, got, want)
		}
	}
	cult := keyValues(t, "realm", "cultivation.txt")
	c := p.Cultivation
	for k, got := range map[string]int64{"kills_per_std_hour": c.KillsPerStdHour, "normal_kill_share_bps": int64(c.NormalKillShare),
		"catchup_per_node_bps": int64(c.Catchup.PerNode), "catchup_cap_bps": int64(c.Catchup.Cap), "catchup_min_node_diff": int64(c.Catchup.MinNodeDiff),
		"offline_rate_bps": int64(c.Offline.Rate), "offline_daily_cap_std_ms": int64(c.Offline.DailyCapStd),
		"offline_pass_daily_cap_std_ms": int64(c.Offline.PassDailyCapStd), "auto_daily_budget_ms": int64(c.Auto.DailyBudget),
		"auto_tick_ms": int64(c.Auto.Tick), "auto_cultivation_bps": int64(c.Auto.Cultivation), "auto_stone_material_bps": int64(c.Auto.StoneMaterial),
		"auto_equip_draw_bps": int64(c.Auto.EquipDraw), "switch_std_stone_per_hour": c.Switch.StdStonePerHour, "switch_minutes": c.Switch.Minutes,
		"switch_cooldown_ms": int64(c.Switch.Cooldown)} {
		if want := atoi(t, cult[k]); got != want {
			t.Errorf("%s = %d, B-line file %d", k, got, want)
		}
	}
	for k, got := range map[string]string{"account_quest": string(c.Accounts.Quest), "account_catchup": string(c.Accounts.Catchup),
		"account_offline": string(c.Accounts.Offline)} {
		if got != cult[k] {
			t.Errorf("%s = %s, B-line file %s", k, got, cult[k])
		}
	}
	matchStatusFile(t)
	matchCapsFile(t)
}

// matchStatusFile compares skill/status and the control rules with the
// A-line combat/testdata/status.json.
func matchStatusFile(t *testing.T) {
	t.Helper()
	var fx struct {
		Control  map[string]any   `json:"control"`
		Statuses []map[string]any `json:"statuses"`
	}
	jsonFile(t, "combat", "status.json", &fx)
	rows := byKey(t, table(t, "skill/status"), "id")
	for _, w := range fx.Statuses {
		id := underscore(strings.ToLower(w["id"].(string)))
		if w["category"] == "SCHOOL_RESOURCE" || w["category"] == "INSTANCE_MECHANIC" {
			continue // the file uses sample IDs for these two categories
		}
		r := rows[id]
		if r == nil {
			t.Errorf("status %s missing", id)
			continue
		}
		if r["category"] != w["category"] || r["dispel_level"] != w["dispel"] || r["stack_rule"] != w["stack"] {
			t.Errorf("status %s: %v/%v/%v, A-line file %v/%v/%v", id, r["category"], r["dispel_level"], r["stack_rule"], w["category"], w["dispel"], w["stack"])
		}
		if g, ok := w["max_stacks"]; ok && (r["max_stacks"] == nil || ival(t, r["max_stacks"]) != int64(g.(float64))) {
			t.Errorf("status %s max_stacks %v, A-line file %v", id, r["max_stacks"], g)
		}
		if g, ok := w["dr_group"]; ok && r["dr_group"] != g {
			t.Errorf("status %s dr_group %v, A-line file %v", id, r["dr_group"], g)
		}
		if g, ok := w["interrupt_power"]; ok && (r["interrupt_power"] == nil || ival(t, r["interrupt_power"]) != int64(g.(float64))) {
			t.Errorf("status %s interrupt_power %v, A-line file %v", id, r["interrupt_power"], g)
		}
		if g, ok := w["knockback_distance_mm"]; ok {
			kb := obj(r["knockback"])
			if milli(t, kb["default_distance_m"]) != int64(g.(float64)) || ival(t, kb["same_target_window_ms"]) != int64(w["knockback_window_ms"].(float64)) {
				t.Errorf("status %s knockback %v", id, kb)
			}
		}
	}
	rules := table(t, "combat/combat_rules")[0]
	var want []int64
	for _, v := range fx.Control["dr_steps_bps"].([]any) {
		want = append(want, int64(v.(float64)))
	}
	for _, raw := range list(rules["control_dr"]) { // one row per dr_group, same sequence (05§7.1)
		dr := obj(raw)
		var steps []int64
		for _, ref := range list(dr["step_ratios_fp_ref"]) {
			steps = append(steps, paramNum(t, ref))
		}
		if !slices.Equal(steps, want) || paramNum(t, dr["reset_ms_ref"]) != int64(fx.Control["dr_reset_ms"].(float64)) {
			t.Errorf("control DR %v %v reset %d, A-line file %v %v", dr["dr_group"], steps, paramNum(t, dr["reset_ms_ref"]), want, fx.Control["dr_reset_ms"])
		}
	}
	ir := obj(rules["interrupt_rules"])
	cs, oi := obj(ir["default_cast_stability"]), obj(ir["default_on_interrupt"])
	checks := []struct {
		got  int64
		want string
	}{{paramNum(t, cs["player_ref"]), "player_cast_stability"}, {paramNum(t, cs["boss_ref"]), "boss_cast_stability"},
		{paramNum(t, oi["mp_cost_ratio_bps_ref"]), "on_interrupt_mp_cost_bps"}, {paramNum(t, oi["cooldown_ratio_bps_ref"]), "on_interrupt_cooldown_bps"}}
	for _, c := range checks {
		if c.got != int64(fx.Control[c.want].(float64)) {
			t.Errorf("%s = %d, A-line file %v", c.want, c.got, fx.Control[c.want])
		}
	}
}

// matchCapsFile compares combat_rules.attribute_caps with the A-line
// attr/testdata/caps.json.
func matchCapsFile(t *testing.T) {
	t.Helper()
	var fx struct {
		Params struct {
			Caps []map[string]any `json:"caps"`
		} `json:"params"`
	}
	jsonFile(t, "attr", "caps.json", &fx)
	type pair struct{ soft, hard int64 }
	got := map[string]pair{}
	for _, raw := range list(table(t, "combat/combat_rules")[0]["attribute_caps"]) {
		c := obj(raw)
		key := str(c["stat_id"])
		if str(c["overflow_rule"]) == "TRUNCATE_OUT_OF_COMBAT" {
			key += "/OUT_OF_COMBAT"
		}
		got[key] = pair{paramNum(t, c["soft_cap_ref"]), paramNum(t, c["hard_cap_ref"])}
	}
	for _, w := range fx.Params.Caps {
		key := w["stat"].(string)
		if key == "ATK_AVG" {
			key = "ATK_MAX"
		}
		if cond, ok := w["condition"]; ok {
			key += "/" + cond.(string)
		}
		var soft int64
		if p, ok := w["permanent"]; ok {
			soft = int64(p.(float64))
		}
		want := pair{soft, int64(w["combat"].(float64))}
		if got[key] != want {
			t.Errorf("cap %s = %v, A-line file %v", key, got[key], want)
		}
	}
}
