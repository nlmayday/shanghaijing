package formal

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P2-F01a: the verification half of P2-F01 for all four classes. Expected
// values are the tables of 02_requirements/04 (§2.2 unlock nodes, §4.1/§4.3
// budget, §5.2/§6.2/§7.2/§8.2 skill rows, §5.3–§8.3 manual nodes, §9.2 mana)
// written out below, not read back from the configuration.

const skip = -2 // the design gives no value for this field

type skillExpect struct {
	id        string
	node      int64
	shape     string
	rangeMM   int64 // -1: no range on the row
	radiusMM  int64
	maxTarget int64
	windup    int64
	cooldown  int64
	budgetFP  int64 // §9.2 C; -1 for the fixed basic attacks
	mana      int64
}

var classSkillDesign = map[string][]skillExpect{
	"qmj": {
		{"qmj_a0", 1, "SINGLE", 2200, -1, 1, 100, 0, -1, 0},
		{"qmj_a1", 1, "SECTOR", 2500, 2500, 5, 250, 5000, 16000, 6},
		{"qmj_a2", 2, "SINGLE", 6000, -1, 1, 200, 14000, 40000, 13},
		{"qmj_a3", 3, "SECTOR", 3500, 3500, 5, 350, 9000, 18000, 7},
		{"qmj_s1", 3, "SINGLE", 2200, -1, 1, 650, 16000, 23000, 10},
		{"qmj_s2", 5, "SINGLE", 7000, -1, 1, 200, 18000, 18000, 9},
		{"qmj_q1", 3, "CIRCLE", -1, 3000, 6, 300, 10000, 14000, 7},
		{"qmj_q2", 5, "CIRCLE", 5000, 2500, 5, 800, 20000, 16500, 9},
	},
	"zyw": {
		{"zyw_a0", 1, "SINGLE", 2000, -1, 1, skip, 0, -1, 0},
		{"zyw_a1", 1, "CIRCLE", -1, 2500, 5, 400, 10000, 18000, 8},
		{"zyw_a2", 2, "NONE", -1, -1, skip, 200, 18000, 10000, 8},
		{"zyw_a3", 3, "SINGLE", 4000, -1, skip, 200, 14000, 15000, 8},
		{"zyw_j1", 3, "CIRCLE", -1, 3000, skip, 400, 22000, 50000, 16},
		{"zyw_j2", 5, "SINGLE", 6000, -1, skip, 300, 24000, 10000, 9},
		{"zyw_x1", 3, "NONE", -1, -1, skip, 200, 16000, 18000, 9},
		{"zyw_x2", 5, "CIRCLE", -1, skip, skip, 300, 18000, 19000, 9},
	},
	"bcd": {
		{"bcd_a0", 1, "SINGLE", 7000, -1, 1, skip, 0, -1, 0},
		{"bcd_a1", 1, "CIRCLE", 6000, 2500, skip, 450, 10000, 16000, 7},
		{"bcd_a2", 2, "SINGLE", 7000, -1, skip, 400, 8000, 25000, 9},
		{"bcd_a3", 3, "SINGLE", 7000, -1, skip, 350, 14000, 13000, 7},
		{"bcd_d1", 3, "SINGLE", skip, -1, skip, 300, 12000, 21000, 9},
		{"bcd_d2", 5, "CIRCLE", -1, 3000, skip, 800, 22000, 10000, 8},
		{"bcd_h1", 3, "CIRCLE", skip, 3000, 5, 500, 16000, 14000, 8},
		{"bcd_h2", 5, "SINGLE", 7000, -1, skip, 300, 22000, 23000, 11},
	},
	"wly": {
		{"wly_a0", 1, "SINGLE", 7000, -1, 1, skip, 0, -1, 0},
		{"wly_a1", 1, "SINGLE", 4000, -1, skip, 250, 6000, 12000, 6},
		{"wly_a2", 2, "CIRCLE", 7000, 2000, skip, 500, 11000, 16000, 7},
		{"wly_a3", 3, "NONE", 4500, -1, skip, 200, 15000, 4500, 6},
		{"wly_q1", 3, "SINGLE", 7000, -1, skip, 300, 10000, 14000, 7},
		{"wly_q2", 5, "SINGLE", skip, -1, skip, 650, 20000, 19500, 10},
		{"wly_f1", 3, "CIRCLE", 7000, 3000, skip, 500, 16000, 13000, 8},
		{"wly_f2", 5, "NONE", 6000, -1, skip, 200, 20000, 6000, 7},
	},
}

// §2.1/§2.2: manual id -> (shallow, finisher) active skills.
var manualDesign = map[string][]struct{ id, shallow, finisher string }{
	"qmj": {{"qmj_sha", "qmj_s1", "qmj_s2"}, {"qmj_qing", "qmj_q1", "qmj_q2"}},
	"zyw": {{"zyw_jin", "zyw_j1", "zyw_j2"}, {"zyw_xue", "zyw_x1", "zyw_x2"}},
	"bcd": {{"bcd_du", "bcd_d1", "bcd_d2"}, {"bcd_hui", "bcd_h1", "bcd_h2"}},
	"wly": {{"wly_qi", "wly_q1", "wly_q2"}, {"wly_feng", "wly_f1", "wly_f2"}},
}

func skipOrEqual(t *testing.T, id, name string, got, want int64) {
	t.Helper()
	if want == -1 && got == 0 { // an absent range or radius is stored as 0 on some rows
		return
	}
	if want != skip && got != want {
		t.Errorf("%s %s = %d, want %d", id, name, got, want)
	}
}

// Test 1: four classes, 8 active skills and 2 manuals each, and every skill's
// row equals the design table field by field (the sword test generalised).
func TestP2F01aSkillsAndUnlockNodes(t *testing.T) {
	rows := byKey(t, table(t, "skill/skills"), "id")
	manuals := byKey(t, table(t, "skill/manuals"), "id")
	classes := byKey(t, table(t, "class/classes"), "id")
	if len(classes) != 4 {
		t.Fatalf("%d classes", len(classes))
	}
	for cls, design := range classSkillDesign {
		c := classes[cls]
		var wantIDs []string
		for _, w := range design {
			wantIDs = append(wantIDs, w.id)
		}
		got := strs(c["active_skill_ids"])
		if len(got) != 8 || !slices.Equal(sorted(got), sorted(wantIDs)) {
			t.Errorf("class %s active skills %v, want %v", cls, got, wantIDs)
		}
		var wantManuals []string
		for _, m := range manualDesign[cls] {
			wantManuals = append(wantManuals, m.id)
			mr := manuals[m.id]
			if mr == nil {
				t.Errorf("manual %s missing", m.id)
				continue
			}
			if str(mr["class_id"]) != cls || str(mr["shallow_skill_id"]) != m.shallow || str(mr["finisher_skill_id"]) != m.finisher {
				t.Errorf("manual %s: class %v shallow %v finisher %v, want %s %s %s", m.id, mr["class_id"], mr["shallow_skill_id"], mr["finisher_skill_id"], cls, m.shallow, m.finisher)
			}
		}
		if g := strs(c["manual_ids"]); len(g) != 2 || !slices.Equal(sorted(g), sorted(wantManuals)) {
			t.Errorf("class %s manuals %v, want %v", cls, g, wantManuals)
		}
		for _, w := range design {
			s := rows[w.id]
			if s == nil {
				t.Errorf("skill %s missing", w.id)
				continue
			}
			if str(s["class_owner"]) != cls {
				t.Errorf("%s owner %v", w.id, s["class_owner"])
			}
			checks := []struct {
				name      string
				got, want int64
			}{
				{"unlock_node", ival(t, s["unlock_node"]), w.node},
				{"range_mm", optMilli(t, s["range_m"]), w.rangeMM},
				{"radius_mm", optMilli(t, s["radius"]), w.radiusMM},
				{"max_targets", optInt(t, s["max_targets"]), w.maxTarget},
				{"windup_ms", ival(t, s["windup_ms"]), w.windup},
				{"cooldown_ms", ival(t, s["cooldown_ms"]), w.cooldown},
				{"budget_coefficient_fp", optInt(t, s["budget_coefficient_fp"]), w.budgetFP},
			}
			for _, c := range checks {
				skipOrEqual(t, w.id, c.name, c.got, c.want)
			}
			if str(s["shape"]) != w.shape {
				t.Errorf("%s shape %q, want %q", w.id, str(s["shape"]), w.shape)
			}
		}
	}
}

func sorted(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

type catalogSkill struct {
	ID            string `json:"id"`
	CD            int64  `json:"cd_ms"`
	Windup        *int64 `json:"windup_ms"`
	Coef          int64  `json:"coef_fp"`
	Budget        int64  `json:"budget_fp"`
	Mana          int64  `json:"mana"`
	DispMM        *int64 `json:"disp_mm"`
	ControlMS     *int64 `json:"control_ms"`
	MaxTargets    *int64 `json:"max_targets"`
	SelfShieldBPS *int64 `json:"self_shield_bps"`
	HPBPS         *int64 `json:"hp_bps"`
}

type fixtureSkill struct {
	ID           string `json:"id"`
	RangeMM      int64  `json:"range_mm"`
	MaxTargets   *int64 `json:"max_targets"`
	Interruptibl bool   `json:"interruptible"`
	DispMM       *int64 `json:"displacement_mm"`
}

// movers are the skills that move the caster (§5.2–§8.2); the others do not.
var movers = []string{"qmj_a2", "qmj_s2", "zyw_a3", "wly_a3", "wly_f2"}

// Test 2: runtime fields of all 32 skills are present and the numeric ones
// equal the P0-recorded catalog (rules/skill/testdata).
func TestP2F01aRuntimeFields(t *testing.T) {
	rows := byKey(t, table(t, "skill/skills"), "id")
	effects := byKey(t, table(t, "skill/effects"), "id")
	statuses := byKey(t, table(t, "skill/status"), "id")
	var cat struct {
		Skills []catalogSkill `json:"skills"`
	}
	jsonFile(t, "skill", "catalog.json", &cat)
	var fix struct {
		Skills []fixtureSkill `json:"skills"`
	}
	jsonFile(t, "skill", "skills.json", &fix)
	maxSingle := milli(t, param(t, "param:SKILL-SKILLS-V1/displacement.max_single"))
	maxFinisher := milli(t, param(t, "param:SKILL-SKILLS-V1/displacement.max_finisher"))

	n := 0
	for cls, design := range classSkillDesign {
		for _, w := range design {
			n++
			s := rows[w.id]
			if s == nil {
				continue
			}
			checkRuntimeShape(t, w.id, s, effects, statuses)
			isMover := slices.Contains(movers, w.id)
			if (s["movement_rule"] != nil) != isMover {
				t.Errorf("%s movement_rule %v, mover per design: %v", w.id, s["movement_rule"], isMover)
			}
			if isMover {
				limit := maxSingle
				if s["is_finisher"] == true {
					limit = maxFinisher
				}
				if r := optMilli(t, s["range_m"]); r > limit {
					t.Errorf("%s displacement %d mm above %d", w.id, r, limit)
				}
				if mv := str(s["movement_rule"]); strings.HasPrefix(mv, "DASH") && str(s["collision"]) != "STOP_AT_WALL" {
					t.Errorf("%s dashes but collision is %q (no walking through walls)", w.id, str(s["collision"]))
				}
			}
			c := budgetContract(t, s, effects, statuses)
			c.Coefficient += handlerMultiples(t, s, effects)
			cs := findCatalog(cat.Skills, w.id)
			if cs == nil {
				t.Errorf("%s not in the P0 catalog", w.id)
				continue
			}
			compare := []struct {
				name      string
				got, want int64
			}{
				{"cooldown_ms", ival(t, s["cooldown_ms"]), cs.CD},
				{"coefficient (total)", int64(c.Coefficient), coefWant(cs.Coef, int64(c.Coefficient), w.id == "bcd_d2")},
				{"budget_coefficient", optInt(t, s["budget_coefficient_fp"]), nz(cs.Budget, cs.Budget == 0)},
				{"cost", ival(t, s["cost"]), cs.Mana},
			}
			for _, x := range compare {
				if x.got != x.want {
					t.Errorf("%s %s = %d, P0 catalog %d", w.id, x.name, x.got, x.want)
				}
			}
			optional := []struct {
				name string
				got  int64
				want *int64
			}{
				{"windup_ms", ival(t, s["windup_ms"]), cs.Windup},
				{"displacement", optMilli(t, s["range_m"]), cs.DispMM},
				{"control_ms", int64(c.ControlDuration), cs.ControlMS},
				{"max_targets", optInt(t, s["max_targets"]), cs.MaxTargets},
				{"self_shield_bps", int64(c.SelfShield), cs.SelfShieldBPS},
				{"max_hp_bps", int64(c.MaxHPRatio), cs.HPBPS},
			}
			for _, x := range optional {
				if x.want != nil && x.got != *x.want {
					t.Errorf("%s %s = %d, P0 catalog %d", w.id, x.name, x.got, *x.want)
				}
			}
			if cls == "qmj" {
				t.Run(w.id+"/p0_fixture", func(t *testing.T) { compareFixture(t, w.id, s, fix.Skills) })
			}
		}
	}
	if n != 32 {
		t.Fatalf("%d skills checked, want 32", n)
	}
}

// handlerMultiples adds what the skill row's coefficient repeats through its
// handler: one hit per consumed layer (bcd_d1) and the strikes of a repeat
// (wly_q2) both run flat_value times. bcd_d2 settles 50% of the target's
// remaining DOT: the P0 catalog's 100% is the §9.2 "standard case" convention,
// not a configured coefficient, so it is compared through the budget C only
// (its expected total is skipped via nz above, and 0 here).
func handlerMultiples(t *testing.T, s map[string]any, effects map[string]map[string]any) num.RatioFP {
	t.Helper()
	var extra int64
	for _, eid := range strs(s["apply_effect_ids"]) {
		switch str(effects[eid]["handler_id"]) {
		case "consume_layers_per_layer", "repeat_strikes_on_status":
			extra += ival(t, s["coefficient_fp"]) * (ival(t, effects[eid]["flat_value"]) - 1)
		}
	}
	return num.RatioFP(extra)
}

func coefWant(catalog, got int64, skipIt bool) int64 {
	if skipIt {
		return got
	}
	return catalog
}

func findCatalog(all []catalogSkill, id string) *catalogSkill {
	for i := range all {
		if underscore(strings.ToLower(all[i].ID)) == id {
			return &all[i]
		}
	}
	return nil
}

func compareFixture(t *testing.T, id string, s map[string]any, all []fixtureSkill) {
	t.Helper()
	for _, f := range all {
		if underscore(strings.ToLower(f.ID)) != id {
			continue
		}
		// qmj_s1 (断岳): 04 §5.2 gives no range; the formal config's placeholder (ISS-163②, DEC-2026-133, same as the
		// basic attack) is the baseline and TestP1F01SwordSkillsMatchDesign pins it. The P0 fixture's 2500 mm is stale and
		// retires when the P0 sim reads this config (P2-F01 完成标准), so only this one cell is not compared here.
		if got := optMilli(t, s["range_m"]); got != f.RangeMM && id != "qmj_s1" {
			t.Errorf("%s range %d mm, P0 skills.json %d", id, got, f.RangeMM)
		}
		if f.MaxTargets != nil {
			if got := optInt(t, s["max_targets"]); got != *f.MaxTargets {
				t.Errorf("%s max_targets %d, P0 skills.json %d", id, got, *f.MaxTargets)
			}
		}
		if f.Interruptibl && s["interruptible"] != true {
			t.Errorf("%s must be interruptible (P0 skills.json)", id)
		}
		return
	}
	t.Errorf("%s not in P0 skills.json", id)
}

// checkRuntimeShape: geometry, timeline, targeting, interrupt flag, warning
// and applied statuses exist (06_data/04 §5.3; 04 §4.1 heavy rows).
func checkRuntimeShape(t *testing.T, id string, s map[string]any, effects, statuses map[string]map[string]any) {
	t.Helper()
	for _, f := range []string{"cast_type", "target_rule", "shape", "hit_timing", "collision"} {
		if str(s[f]) == "" {
			t.Errorf("%s: %s missing", id, f)
		}
	}
	for _, f := range []string{"windup_ms", "commit_at_ms", "recovery_ms"} {
		if s[f] == nil {
			t.Errorf("%s: timeline field %s missing", id, f)
		}
	}
	if s["windup_ms"] != nil && s["commit_at_ms"] != nil && ival(t, s["windup_ms"]) != ival(t, s["commit_at_ms"]) {
		t.Errorf("%s: commit_at_ms %v != windup_ms %v", id, s["commit_at_ms"], s["windup_ms"])
	}
	if _, ok := s["interruptible"].(bool); !ok {
		t.Errorf("%s: interruptible flag missing", id)
	}
	need := map[string][]string{"CIRCLE": {"radius"}, "SECTOR": {"radius", "angle"}, "RECT": {"length", "width"}}
	for _, f := range need[str(s["shape"])] {
		if s[f] == nil {
			t.Errorf("%s: shape %s needs %s", id, str(s["shape"]), f)
		}
	}
	windup := ival(t, s["windup_ms"])
	const heavyWindupMS = 600 // 04 §4.1 重型爆发: 0.6 s and above
	if windup >= heavyWindupMS && str(s["telegraph_asset"]) == "" {
		t.Errorf("%s: windup %d ms with no visible warning", id, windup)
	}
	if windup > 0 && str(s["shape"]) != "NONE" && str(s["telegraph_asset"]) == "" {
		t.Errorf("%s: windup with a hit shape and no warning", id)
	}
	if slices.Contains(strs(s["tags"]), "budget.heavy_burst") && windup < heavyWindupMS && !slices.Contains(budgetExceptionIDs(t), id) {
		t.Errorf("%s: heavy burst with windup %d ms and no registered exception", id, windup)
	}
	for _, eid := range strs(s["apply_effect_ids"]) {
		e := effects[eid]
		if e == nil {
			t.Errorf("%s: effect %s missing", id, eid)
			continue
		}
		if st := str(e["status_id"]); st != "" && statuses[st] == nil {
			t.Errorf("%s: effect %s status %s not in the status dictionary", id, eid, st)
		}
	}
}

func budgetExceptionIDs(t *testing.T) []string {
	t.Helper()
	return strs(param(t, "param:SKILL-SKILLS-V1/budget.exceptions"))
}

// Test 3: every class skill's mana cost is the §9.2 formula result (P0 rules
// function) and the §9.2 table.
func TestP2F01aManaCostAllClasses(t *testing.T) {
	p := skillParams(t)
	rows := byKey(t, table(t, "skill/skills"), "id")
	effects := byKey(t, table(t, "skill/effects"), "id")
	statuses := byKey(t, table(t, "skill/status"), "id")
	for _, design := range classSkillDesign {
		for _, w := range design {
			s := rows[w.id]
			c := budgetContract(t, s, effects, statuses)
			c.Route = "CORE"
			if w.budgetFP < 0 {
				c.Route = skill.RouteBasic
			} else {
				c.BudgetCoefficient = num.RatioFP(ival(t, s["budget_coefficient_fp"]))
			}
			got, err := skill.ManaCost(p, c)
			if err != nil {
				t.Fatal(err)
			}
			if got != w.mana || ival(t, s["cost"]) != w.mana {
				t.Errorf("%s: formula %d, row %d, §9.2 table %d", w.id, got, ival(t, s["cost"]), w.mana)
			}
		}
	}
}

type passiveExpect struct {
	manual, realm, status, event string
	icd                          int64 // -1: the design declares none
	nums                         map[string]int64
}

// §5.3–§8.3 炼气 and 筑基 rows.
var passiveDesign = []passiveExpect{
	{"qmj_sha", "lianqi", "flaw", "HIT", -1, map[string]int64{"duration_ms": 5000, "flat_value": 3}},
	{"qmj_sha", "zhuji", "flaw", "HIT", -1, map[string]int64{"coefficient_fp": 2000}},
	{"qmj_qing", "lianqi", "sword_qi", "HIT", -1, map[string]int64{"duration_ms": 6000, "flat_value": 3}},
	{"qmj_qing", "zhuji", "sword_qi", "", -1, map[string]int64{"coefficient_fp": 800}},
	{"zyw_jin", "lianqi", "steadfast", "TAKE_HIT", -1, map[string]int64{"max_hp_ratio_bps": 800}},
	{"zyw_jin", "zhuji", "shield", "", -1, map[string]int64{"max_hp_ratio_bps": 600}},
	{"zyw_xue", "lianqi", "counter", "TAKE_HIT", -1, map[string]int64{"duration_ms": 5000}},
	{"zyw_xue", "zhuji", "counter", "", -1, map[string]int64{"coefficient_fp": 5000}},
	{"bcd_du", "lianqi", "poison_dot", "HIT", -1, map[string]int64{"duration_ms": 6000, "tick_interval_ms": 1000, "coefficient_fp": 1000, "flat_value": 3}},
	{"bcd_du", "zhuji", "anti_heal", "", -1, map[string]int64{"flat_value": 1000}},
	{"bcd_hui", "lianqi", "vitality", "HEAL", -1, map[string]int64{"duration_ms": 8000}},
	{"bcd_hui", "zhuji", "shield", "HEAL", 10000, map[string]int64{"max_hp_ratio_bps": 400}},
	{"wly_qi", "lianqi", "mark", "HIT", -1, map[string]int64{"duration_ms": 5000, "flat_value": 3}},
	{"wly_qi", "zhuji", "mark", "HIT", -1, map[string]int64{"coefficient_fp": 2000}},
	{"wly_feng", "lianqi", "buff_stat", "", -1, map[string]int64{"duration_ms": 2000, "flat_value": 1000}},
	{"wly_feng", "zhuji", "", "HIT", 10000, map[string]int64{"flat_value": 1000}},
}

// Test 4: each manual has one effect on its 炼气 and 筑基 node; trigger-type
// passives have an interval (declared, else the default) not below the floor.
func TestP2F01aManualPassives(t *testing.T) {
	manuals := byKey(t, table(t, "skill/manuals"), "id")
	effects := byKey(t, table(t, "skill/effects"), "id")
	floor := paramNum(t, "param:COMBAT-COMBAT-RULES-V1/trigger.min_icd_ms")
	deflt := paramNum(t, "param:COMBAT-COMBAT-RULES-V1/trigger.default_icd_ms")
	if deflt < floor {
		t.Errorf("default trigger interval %d below the floor %d", deflt, floor)
	}
	if len(manuals) != 8 {
		t.Fatalf("%d manuals", len(manuals))
	}
	for _, w := range passiveDesign {
		var eff map[string]any
		for _, raw := range list(manuals[w.manual]["passive_nodes"]) {
			n := obj(raw)
			if str(n["realm_id"]) != w.realm {
				continue
			}
			ids := strs(n["effect_ids"])
			if len(ids) != 1 {
				t.Errorf("%s %s: %d effects, want exactly one passive", w.manual, w.realm, len(ids))
				continue
			}
			eff = effects[ids[0]]
		}
		if eff == nil {
			t.Errorf("%s %s: no passive effect", w.manual, w.realm)
			continue
		}
		name := w.manual + "/" + w.realm
		if str(eff["status_id"]) != w.status {
			t.Errorf("%s status %q, want %q", name, str(eff["status_id"]), w.status)
		}
		for k, want := range w.nums {
			if eff[k] == nil || ival(t, eff[k]) != want {
				t.Errorf("%s %s = %v, want %d", name, k, eff[k], want)
			}
		}
		trig := obj(eff["trigger"])
		if w.event != "" && str(trig["event"]) != w.event {
			t.Errorf("%s trigger event %q, want %q", name, str(trig["event"]), w.event)
		}
		if w.icd >= 0 && (trig["icd_ms"] == nil || ival(t, trig["icd_ms"]) != w.icd) {
			t.Errorf("%s icd_ms %v, design declares %d", name, trig["icd_ms"], w.icd)
		}
	}
	for _, m := range manuals {
		for _, raw := range list(m["passive_nodes"]) {
			for _, eid := range strs(obj(raw)["effect_ids"]) {
				trig := obj(effects[eid]["trigger"])
				if trig == nil {
					continue
				}
				interval := deflt
				if trig["icd_ms"] != nil {
					interval = ival(t, trig["icd_ms"])
				}
				if interval < floor {
					t.Errorf("%s: trigger interval %d ms below the floor %d", eid, interval, floor)
				}
			}
		}
	}
}

// §4.3 register: skill -> design reason (P0 catalog holds the text).
var budgetExceptionDesign = []string{"bcd_a2", "zyw_a1", "wly_a2", "wly_q1", "bcd_d1", "qmj_a2", "qmj_s2", "wly_f2"}

// Test 5: the exception registry is the §4.3 list, every entry carries its
// design reason, every entry really deviates, and no other skill does.
func TestP2F01aBudgetExceptions(t *testing.T) {
	p := skillParams(t)
	rows := byKey(t, table(t, "skill/skills"), "id")
	effects := byKey(t, table(t, "skill/effects"), "id")
	statuses := byKey(t, table(t, "skill/status"), "id")
	var cat struct {
		Exceptions []struct{ Skill, Reason string } `json:"exceptions"`
	}
	jsonFile(t, "skill", "catalog.json", &cat)
	reasons := map[string]string{}
	for _, e := range cat.Exceptions {
		reasons[underscore(strings.ToLower(e.Skill))] = e.Reason
	}
	reg := budgetExceptionIDs(t)
	if !slices.Equal(sorted(reg), sorted(budgetExceptionDesign)) {
		t.Errorf("exception registry %v, design §4.3 %v", reg, budgetExceptionDesign)
	}
	for _, id := range reg {
		if reasons[id] == "" {
			t.Errorf("exception %s has no design reason", id)
		}
	}
	for _, design := range classSkillDesign {
		for _, w := range design {
			c := budgetContract(t, rows[w.id], effects, statuses)
			err := skill.BudgetCheck(p, c, nil)
			registered := slices.Contains(reg, w.id)
			switch {
			// qmj_a2 is registered in §4.3 for taking the §4.2 limits (6 m, 12%
			// shield) to their inclusive edge, which the range check accepts.
			case registered && err == nil && w.id != "qmj_a2":
				t.Errorf("%s is registered but does not deviate (stale entry)", w.id)
			case !registered && err != nil:
				t.Errorf("unregistered deviation: %v", err)
			}
			if registered {
				if err := skill.BudgetCheck(p, c, []skill.BudgetException{{SkillID: c.SkillID, Reason: reasons[w.id]}}); err != nil {
					t.Errorf("%s: registered exception still fails: %v", w.id, err)
				}
			}
		}
	}
}
