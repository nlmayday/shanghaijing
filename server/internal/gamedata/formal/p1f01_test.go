package formal

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P1-F01: the sword cultivator (qmj) skill and sect configuration. Expected
// values are the tables of 02_requirements/04 (§2.2 unlock nodes, §5.2 skill
// rows, §9.2 budget coefficient C and mana cost) and 02_requirements/06 §4.1
// (bare-equipment coefficients), written out below with their source.

type qmjExpect struct {
	id        string
	node      int64
	shape     string
	coefFP    int64 // §5.2 coefficient (a q2 field has none on the skill: its ticks live in the effect)
	rangeMM   int64 // -1 when §5.2 gives no cast range
	radiusMM  int64 // -1 when the shape has no radius
	maxTarget int64 // -1 for single-target and no-limit shapes
	windup    int64
	cooldown  int64
	budgetFP  int64 // §9.2 C
	mana      int64 // §9.2 table
}

var qmjSkills = []qmjExpect{
	{"qmj_a0", 1, "SINGLE", 10000, 2200, -1, 1, 100, 0, 0, 0}, // windup 100: DEC-2026-148②⑥ (the design table gives none)
	{"qmj_a1", 1, "SECTOR", 16000, 2500, 2500, 5, 250, 5000, 16000, 6},
	{"qmj_a2", 2, "SINGLE", 7000, 6000, -1, 1, 200, 14000, 40000, 13},
	{"qmj_a3", 3, "SECTOR", 18000, 3500, 3500, 5, 350, 9000, 18000, 7},
	{"qmj_s1", 3, "SINGLE", 23000, 2200, -1, 1, 650, 16000, 23000, 10},
	{"qmj_s2", 5, "SINGLE", 11000, 7000, -1, 1, 200, 18000, 18000, 9},
	{"qmj_q1", 3, "CIRCLE", 14000, 0, 3000, 6, 300, 10000, 14000, 7},
	{"qmj_q2", 5, "CIRCLE", 0, 5000, 2500, 5, 800, 20000, 16500, 9},
}

func qmjRows(t *testing.T) map[string]map[string]any {
	t.Helper()
	return byKey(t, table(t, "skill/skills"), "id")
}

func optMilli(t *testing.T, v any) int64 {
	t.Helper()
	if v == nil {
		return -1
	}
	return milli(t, v)
}

func optInt(t *testing.T, v any) int64 {
	t.Helper()
	if v == nil {
		return -1
	}
	return ival(t, v)
}

// Four classes exist with the 06 §4.1 coefficients, base MP, speed factor and
// basic attack skill; only the sword cultivator is creatable this phase.
func TestP1F01Classes(t *testing.T) {
	type want struct {
		attack, hp, def, mp, speed int64
		basic                      string
		creatable                  bool
	}
	// 02_requirements/06 §4.1 (fixed point 10000 = 1.00); basic attack 04 §5.2/§6.2/§7.2/§8.2 row 0.
	wants := map[string]want{
		"qmj": {11000, 10000, 10000, 90, 10000, "qmj_a0", true},
		"zyw": {8500, 12500, 12000, 80, 9500, "zyw_a0", false},
		"bcd": {8500, 10000, 9000, 125, 10000, "bcd_a0", false},
		"wly": {10500, 9000, 8500, 110, 10500, "wly_a0", false},
	}
	classes := byKey(t, table(t, "class/classes"), "id")
	stats := byKey(t, table(t, "class/base_stats"), "class_id")
	if len(classes) != 4 {
		t.Fatalf("%d classes, want 4", len(classes))
	}
	for id, w := range wants {
		c, ok := classes[id]
		if !ok {
			t.Errorf("class %s missing", id)
			continue
		}
		s := stats[id]
		got := []int64{ival(t, s["attack_ratio_fp"]), ival(t, s["hp_ratio_fp"]), ival(t, s["defense_ratio_fp"]), ival(t, s["base_mp"]), ival(t, s["move_speed_ratio_fp"])}
		if exp := []int64{w.attack, w.hp, w.def, w.mp, w.speed}; !equalInts(got, exp) {
			t.Errorf("%s base_stats %v, want %v", id, got, exp)
		}
		if str(c["basic_attack_skill_id"]) != w.basic {
			t.Errorf("%s basic attack %q, want %q", id, str(c["basic_attack_skill_id"]), w.basic)
		}
		flag, ok := c["creatable_this_phase"].(bool)
		if !ok {
			t.Errorf("%s: creatable_this_phase missing", id)
		} else if flag != w.creatable {
			t.Errorf("%s: creatable_this_phase %v, want %v", id, flag, w.creatable)
		}
	}
}

func equalInts(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Each of the 8 sword skills equals the §5.2 row field by field.
func TestP1F01SwordSkillsMatchDesign(t *testing.T) {
	rows := qmjRows(t)
	effects := byKey(t, table(t, "skill/effects"), "id")
	cls := byKey(t, table(t, "class/classes"), "id")["qmj"]
	if got := strs(cls["active_skill_ids"]); len(got) != 8 {
		t.Fatalf("qmj active skills %v", got)
	}
	for _, w := range qmjSkills {
		s, ok := rows[w.id]
		if !ok {
			t.Errorf("skill %s missing", w.id)
			continue
		}
		coef := ival(t, s["coefficient_fp"])
		if w.id == "qmj_q2" { // 3 s × 55% a second, in the field effect
			e := effects["qmj_q2_field"]
			coef = ival(t, e["coefficient_fp"]) * ival(t, e["duration_ms"]) / ival(t, e["tick_interval_ms"])
			if want := int64(16500); coef != want || ival(t, s["coefficient_fp"]) != 0 {
				t.Errorf("qmj_q2 field total %d (skill coefficient %d)", coef, ival(t, s["coefficient_fp"]))
			}
		} else if coef != w.coefFP {
			t.Errorf("%s coefficient %d, want %d", w.id, coef, w.coefFP)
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
			{"budget_coefficient", optInt(t, s["budget_coefficient_fp"]), nz(w.budgetFP, w.id == "qmj_a0")},
		}
		for _, c := range checks {
			if c.got != c.want {
				t.Errorf("%s %s = %d, want %d", w.id, c.name, c.got, c.want)
			}
		}
		if str(s["shape"]) != w.shape {
			t.Errorf("%s shape %q, want %q", w.id, str(s["shape"]), w.shape)
		}
	}
}

// nz maps a fixed-basic-attack budget (none) to -1.
func nz(v int64, none bool) int64 {
	if none {
		return -1
	}
	return v
}

// The mana cost of every sword skill is the §9.2 formula result (P0 formula
// function) and equals the §9.2 table.
func TestP1F01SwordManaCost(t *testing.T) {
	p := skillParams(t)
	rows := qmjRows(t)
	effects := byKey(t, table(t, "skill/effects"), "id")
	statuses := byKey(t, table(t, "skill/status"), "id")
	for _, w := range qmjSkills {
		s := rows[w.id]
		c := budgetContract(t, s, effects, statuses)
		c.Route = "CORE"
		if w.id == "qmj_a0" {
			c.Route = skill.RouteBasic
		}
		if s["budget_coefficient_fp"] != nil {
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

// Timeline: windup does not pass the commit point, the commit point does not
// pass the end of the action (commit plus recovery), and every sword skill
// carries a recovery (placeholder 0, ISS-145: the design gives none and the
// P0 dummy values assume none).
func TestP1F01TimelineMonotone(t *testing.T) {
	for id, s := range qmjRows(t) {
		if !strings.HasPrefix(id, "qmj_") {
			continue
		}
		if s["recovery_ms"] == nil {
			t.Errorf("%s: recovery_ms missing", id)
			continue
		}
		w, c, r := ival(t, s["windup_ms"]), ival(t, s["commit_at_ms"]), ival(t, s["recovery_ms"])
		if r < 0 || w > c || c > c+r {
			t.Errorf("%s: windup %d, commit %d, recovery %d", id, w, c, r)
		}
	}
}

// Sector skills carry a hit angle; a windup of at least the interruptible
// minimum (0.6 s) is interruptible and has a telegraph asset reference.
func TestP1F01InterruptAndTelegraph(t *testing.T) {
	minWindup := paramNum(t, "param:COMBAT-COMBAT-RULES-V1/interrupt.interruptible_windup_min_ms")
	if minWindup != 600 {
		t.Fatalf("interruptible_windup_min_ms %d, want 600 (05 §7.0)", minWindup)
	}
	// DEC-2026-114: the warning names a client registry entry (P1-F03).
	resource := regexp.MustCompile(`^fx_telegraph_(circle|sector|line)$`)
	rows := qmjRows(t)
	long := 0
	for _, w := range qmjSkills {
		s := rows[w.id]
		if str(s["shape"]) == "SECTOR" {
			if a := optInt(t, s["angle"]); a <= 0 || a > 360 {
				t.Errorf("%s: sector without hit angle (%d)", w.id, a)
			}
		}
		if ival(t, s["windup_ms"]) < minWindup {
			continue
		}
		long++
		if b, _ := s["interruptible"].(bool); !b {
			t.Errorf("%s: windup %d ms but not interruptible", w.id, ival(t, s["windup_ms"]))
		}
		if a := str(s["telegraph_asset"]); !resource.MatchString(a) {
			t.Errorf("%s: telegraph_asset %q is not an fx_telegraph_* entry", w.id, a)
		}
	}
	if long != 2 {
		t.Errorf("%d sword skills with windup >= 0.6 s, want 2 (断岳, 青冥剑阵)", long)
	}
}

// Displacement (DEC-2026-089/098): 御剑突进 6 m (04 §5.2); the others none.
func TestP1F01Displacement(t *testing.T) {
	rows := qmjRows(t)
	for _, w := range qmjSkills {
		d := rows[w.id]["displacement_m"]
		switch w.id {
		case "qmj_a2":
			if d == nil || milli(t, d) != 6000 {
				t.Errorf("qmj_a2 displacement_m %v, want 6", d)
			}
		default:
			if d != nil && milli(t, d) != 0 {
				t.Errorf("%s displacement_m %v, want 0 or empty", w.id, d)
			}
		}
	}
	if rows["qmj_s2"]["displacement_m"] != nil {
		t.Errorf("qmj_s2 distance follows the target: displacement_m stays empty (06_data/04 §5.3)")
	}
}

// School resource states and the lianqi passive nodes (04 §5.1, §5.3).
func TestP1F01ResourceStatesAndNodes(t *testing.T) {
	st := byKey(t, table(t, "skill/status"), "id")
	ef := byKey(t, table(t, "skill/effects"), "id")
	for id, layers := range map[string]int64{"flaw": 1, "sword_qi": 3} {
		s, ok := st[id]
		if !ok || str(s["category"]) != "SCHOOL_RESOURCE" {
			t.Errorf("status %s missing or not SCHOOL_RESOURCE", id)
			continue
		}
		if ival(t, s["max_stacks"]) != layers {
			t.Errorf("status %s max_stacks %d, want %d", id, ival(t, s["max_stacks"]), layers)
		}
		for _, r := range strs(s["end_rules"]) {
			if r == "OUT_OF_COMBAT" {
				goto ok
			}
		}
		t.Errorf("status %s is not cleared out of combat (04 §5.1)", id)
	ok:
	}
	// 04 §5.3 炼气: 杀伐 same target 3 effective hits → 破绽 5 s; 青元 normal hit → 剑气 1 layer, max 3, 6 s.
	nodes := map[string]struct {
		status   string
		duration int64
		flat     int64
	}{"qmj_sha_lianqi": {"flaw", 5000, 3}, "qmj_qing_lianqi": {"sword_qi", 6000, 3}}
	for id, w := range nodes {
		e, ok := ef[id]
		if !ok {
			t.Errorf("effect %s missing", id)
			continue
		}
		if str(e["status_id"]) != w.status || ival(t, e["duration_ms"]) != w.duration || ival(t, e["flat_value"]) != w.flat || str(e["handler_id"]) != id {
			t.Errorf("effect %s = status %q duration %v flat %v handler %q", id, str(e["status_id"]), e["duration_ms"], e["flat_value"], str(e["handler_id"]))
		}
	}
	man := byKey(t, table(t, "skill/manuals"), "id")
	for m, eff := range map[string]string{"qmj_sha": "qmj_sha_lianqi", "qmj_qing": "qmj_qing_lianqi"} {
		n := list(man[m]["passive_nodes"])
		if len(n) == 0 || strs(obj(n[0])["effect_ids"])[0] != eff || str(obj(n[0])["realm_id"]) != "lianqi" {
			t.Errorf("manual %s first node is not %s", m, eff)
		}
	}
}

var iconRE = regexp.MustCompile(`^SKL_[A-Z0-9]+_DEFAULT_ICON_V001$`)

// Icons: four statuses and two manuals, SKL_<id without underscores>_DEFAULT_ICON_V001
// (docs/tasks/README.md §8).
func TestP1F01Icons(t *testing.T) {
	check := func(tbl, id string, rows map[string]map[string]any) {
		want := "SKL_" + strings.ToUpper(strings.ReplaceAll(id, "_", "")) + "_DEFAULT_ICON_V001"
		got := str(rows[id]["icon_id"])
		if got != want || !iconRE.MatchString(got) {
			t.Errorf("%s %s icon_id %q, want %q", tbl, id, got, want)
		}
	}
	st := byKey(t, table(t, "skill/status"), "id")
	for _, id := range []string{"flaw", "sword_qi", "shield", "super_armor"} {
		check("status", id, st)
	}
	man := byKey(t, table(t, "skill/manuals"), "id")
	for _, id := range []string{"qmj_sha", "qmj_qing"} {
		check("manual", id, man)
	}
	rows := qmjRows(t)
	for _, w := range qmjSkills {
		check("skill", w.id, rows)
	}
}

// Name and description keys of the sword skills, statuses, manuals and
// classes exist in the client copy table.
func TestP1F01CopyKeys(t *testing.T) {
	raw := clientCopy(t)
	have := map[string]bool{}
	for _, m := range regexp.MustCompile(`"(loc\.[a-z0-9_.]+)":`).FindAllStringSubmatch(string(raw), -1) {
		have[m[1]] = true
	}
	var keys []string
	for id, s := range qmjRows(t) {
		if strings.HasPrefix(id, "qmj_") {
			keys = append(keys, str(s["name_key"]), str(s["desc_key"]))
		}
	}
	for _, tb := range []string{"skill/status", "skill/manuals"} {
		for _, r := range table(t, tb) {
			id := str(r["id"])
			if tb == "skill/manuals" && !strings.HasPrefix(id, "qmj_") || tb == "skill/status" && id != "flaw" && id != "sword_qi" && id != "shield" && id != "super_armor" {
				continue
			}
			keys = append(keys, str(r["display_name_key"]))
		}
	}
	for _, r := range table(t, "class/classes") {
		keys = append(keys, str(r["display_name_key"]))
	}
	if len(keys) < 16+4+2+4 {
		t.Fatalf("only %d keys collected", len(keys))
	}
	for _, k := range keys {
		if k == "" || !have[k] {
			t.Errorf("copy key %q is not in the client copy tables (web/src/i18n/locales/zh-CN*.ts)", k)
		}
	}
}

// clientCopy is the client copy table: zh-CN.ts and the per-scene tables
// split off it (c4e116cb), without the sample page's table.
func clientCopy(t *testing.T) []byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "web", "src", "i18n", "locales", "zh-CN*.ts"))
	if err != nil || len(files) == 0 {
		t.Fatalf("client copy tables: %v (%d files)", err, len(files))
	}
	var all []byte
	for _, f := range files {
		if strings.HasSuffix(f, "zh-CN-gallery.ts") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, raw...)
	}
	return all
}
