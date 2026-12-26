package formal

import (
	"slices"
	"testing"
)

// p2d04Skill is one monster skill row of P2-D04 step 3: 10 §4 (N01, N02,
// E01, E02, P01) and §5 (W01, W02 phases), completed by the controller's
// ISS-295 ruling (2026-12-14): elite and boss skills without a written
// recovery 0.6 s; P01 windup 0.9 s with a 6 m × 1.5 m rectangle warning from
// the windup start; E02 warning circle radius 3 m 0.6 s before it lands, then
// one tick a second for 5 ticks; W01's 160% fan as E01 (90°/4 m, 5 targets)
// with windup 0.9 s; W02's 180% tide 8 m × 2 m, 8 targets, windup 1.1 s,
// line warning; fans, lines and charges without a cap 5 targets, circles 8.
// Step 4 adds the ISS-299 ruling (2026-12-14): E02 cast range 6 m (as N02);
// W01 phantoms windup 0.6 s, no damage; W01 spirit field radius 3 m, windup
// 0.9 s, circle warning during the windup; elites and region bosses get a
// basic attack after their melee or ranged type: N01 (100%, 0.35 s / 0.35 s,
// 2 m) or N02 (80%, 6 m; windup, recovery and bolt speed as N02).
// Lengths in millimetres; -1 = not written (null).
type p2d04Skill struct {
	id, owner                    string
	coef                         int64
	rangeMM                      int64
	windup, recovery, cooldown   int64
	shape                        string
	radius, angle, length, width int64
	maxTargets                   int64
	telegraph, hitTiming         string
}

var p2d04Skills = []p2d04Skill{
	// N01 100%, 0.35 s / 0.35 s, 2 m single; N02 80%, 0.45 s / 0.4 s, 6 m (10 §4).
	{"n01_bite_m106", "m106", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n02_bolt_m201", "m201", 8000, 6000, 450, 400, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n01_bite_m202", "m202", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n01_slash_m203", "m203", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n02_bolt_m206", "m206", 8000, 6000, 450, 400, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	// E01 220%, CD 8 s, windup 0.9 s, 90°/4 m（ISS-348 由 120° 改 90°）, 5 targets; recovery 0.6 s (ISS-295①).
	{"e01_m104", "m104", 22000, 4000, 900, 600, 8000, "SECTOR", 4000, 90, -1, -1, 5, "fx_telegraph_sector", "ON_COMMIT"},
	{"e01_m204", "m204", 22000, 4000, 900, 600, 8000, "SECTOR", 4000, 90, -1, -1, 5, "fx_telegraph_sector", "ON_COMMIT"},
	// E02 35%/s × 5 (in the effect), CD 12 s, radius 3 m, 8 per tick; warning 0.6 s (ISS-295③); cast range 6 m (ISS-299①).
	{"e02_m105", "m105", 0, 6000, 600, 600, 12000, "CIRCLE", 3000, -1, -1, -1, 8, "fx_telegraph_zone_poison", "PER_TICK"},
	{"e02_m205", "m205", 0, 6000, 600, 600, 12000, "CIRCLE", 3000, -1, -1, -1, 8, "fx_telegraph_zone_poison", "PER_TICK"},
	// W01 phase 1: 160% fan, CD 9 s (10 §5), geometry and windup per ISS-295④.
	{"w01_fan_m108", "m108", 16000, 4000, 900, 600, 9000, "SECTOR", 4000, 90, -1, -1, 5, "fx_telegraph_sector", "ON_COMMIT"},
	// W01 phase 2: 2 harmless phantoms, 4 s, CD 18 s (10 §5); windup 0.6 s, no damage (ISS-299②); recovery 0.6 s
	// (10 §4 boss default). No hit area, so no shape, targets or warning.
	{"w01_phantom_m108", "m108", 0, 0, 600, 600, 18000, "NONE", -1, -1, -1, -1, -1, "fx_telegraph_circle", "ON_COMMIT"},
	// W01 phase 3: 40%/s × 4 spirit field, CD 14 s (10 §5); radius 3 m, windup 0.9 s, circle warning (ISS-299②);
	// 8 per tick (ISS-295⑥); recovery 0.6 s; centred on the boss (no cast range given).
	{"w01_field_m108", "m108", 0, 0, 900, 600, 14000, "CIRCLE", 3000, -1, -1, -1, 8, "fx_telegraph_circle", "PER_TICK"},
	// W02 phase 1: E02; phase 2: P01 (130%, CD 14 s, 6 m × 1.5 m, 5 targets; windup 0.9 s ISS-295②);
	// phase 3: 180% tide, CD 12 s (10 §5), 8 m × 2 m, 8 targets, windup 1.1 s (ISS-295⑤).
	{"w02_miasma_m208", "m208", 0, 6000, 600, 600, 12000, "CIRCLE", 3000, -1, -1, -1, 8, "fx_telegraph_zone_poison", "PER_TICK"},
	{"w02_pounce_m208", "m208", 13000, 6000, 900, 600, 14000, "RECT", -1, -1, 6000, 1500, 5, "fx_telegraph_line", "ON_COMMIT"},
	{"w02_tide_m208", "m208", 18000, 8000, 1100, 600, 12000, "RECT", -1, -1, 8000, 2000, 8, "fx_telegraph_line", "ON_COMMIT"},
	// Elite and region boss basic attacks (ISS-299⑤): melee N01, ranged N02; the tier damage multiplier is not in the skill.
	{"n01_slash_m104", "m104", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n02_bolt_m105", "m105", 8000, 6000, 450, 400, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n01_bite_m108", "m108", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n01_bite_m204", "m204", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n02_bolt_m205", "m205", 8000, 6000, 450, 400, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n02_bolt_m208", "m208", 8000, 6000, 450, 400, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
}

// p2d04RangedBasics are the N02 basic attacks: a bolt at 10 m/s (10 §4 N02).
var p2d04RangedBasics = []string{"n02_bolt_m201", "n02_bolt_m206", "n02_bolt_m105", "n02_bolt_m205", "n02_bolt_m208"}

// p2d04SkillIDs is each P2 template's skill list. The runtime AI casts the
// first entry as the monster's attack (world/spawn Template.Skill), so the
// basic attack leads; the signature skills follow (bosses in phase order).
var p2d04SkillIDs = map[string][]string{
	"m104": {"n01_slash_m104", "e01_m104"}, "m105": {"n02_bolt_m105", "e02_m105"}, "m106": {"n01_bite_m106"},
	"m108": {"n01_bite_m108", "w01_fan_m108", "w01_phantom_m108", "w01_field_m108"},
	"m201": {"n02_bolt_m201"}, "m202": {"n01_bite_m202"}, "m203": {"n01_slash_m203"}, "m204": {"n01_bite_m204", "e01_m204"},
	"m205": {"n02_bolt_m205", "e02_m205"}, "m206": {"n02_bolt_m206"},
	"m208": {"n02_bolt_m208", "w02_miasma_m208", "w02_pounce_m208", "w02_tide_m208"},
}

func TestP2D04RangedBasicsAreBolts(t *testing.T) {
	skills := qmjRows(t)
	for _, id := range p2d04RangedBasics {
		s := skills[id]
		if str(s["collision"]) != "PROJECTILE" || ival(t, s["projectile_speed_mm_per_s"]) != 10000 || len(strs(s["apply_effect_ids"])) != 0 {
			t.Errorf("%s: collision %v speed %v effects %v, want a 10 m/s bolt without venom",
				id, s["collision"], s["projectile_speed_mm_per_s"], s["apply_effect_ids"])
		}
	}
}

// Boss phases (10 §5): each W01 skill carries its phase tag for the boss AI.
func TestP2D04W01PhaseTags(t *testing.T) {
	skills := qmjRows(t)
	for id, tag := range map[string]string{"w01_fan_m108": "boss_phase.1", "w01_phantom_m108": "boss_phase.2", "w01_field_m108": "boss_phase.3"} {
		if !slices.Contains(strs(skills[id]["ai_tags"]), tag) {
			t.Errorf("%s ai_tags %v, want %s", id, skills[id]["ai_tags"], tag)
		}
	}
}

func TestP2D04MonsterSkillGeometryAndTimeline(t *testing.T) {
	skills := qmjRows(t)
	for _, w := range p2d04Skills {
		s, ok := skills[w.id]
		if !ok {
			t.Errorf("skill %s missing", w.id)
			continue
		}
		if str(s["monster_owner"]) != w.owner || s["class_owner"] != nil || s["soul_owner"] != nil {
			t.Errorf("%s: owners %v %v %v, want monster %s", w.id, s["class_owner"], s["monster_owner"], s["soul_owner"], w.owner)
		}
		got := p2d04Skill{id: w.id, owner: w.owner,
			coef: ival(t, s["coefficient_fp"]), rangeMM: optMilli(t, s["range_m"]),
			windup: ival(t, s["windup_ms"]), recovery: optInt(t, s["recovery_ms"]), cooldown: ival(t, s["cooldown_ms"]),
			shape: str(s["shape"]), radius: optMilli(t, s["radius"]), angle: optInt(t, s["angle"]),
			length: optMilli(t, s["length"]), width: optMilli(t, s["width"]), maxTargets: optInt(t, s["max_targets"]),
			telegraph: str(s["telegraph_asset"]), hitTiming: str(s["hit_timing"])}
		if got != w {
			t.Errorf("%s:\n got %+v\nwant %+v", w.id, got, w)
		}
		if c := ival(t, s["commit_at_ms"]); c != w.windup {
			t.Errorf("%s: commit_at_ms %d, want the windup %d", w.id, c, w.windup)
		}
	}
}

// Red line (AGENTS.md §4): a windup of 0.6 s or more carries a warning, and
// the warning entry draws the hit shape (DEC-2026-114; RECT is the line).
// A skill without a hit area (shape NONE: W01's harmless phantoms, ISS-299②)
// has nothing to warn of; it must then deal no damage and apply no damage.
// zoneTelegraphs are the circle skills drawn with a zone edge (前端 P2-C15):
// the E02 poison zone and W02's miasma, which is E02 (10 §5).
var zoneTelegraphs = map[string]string{
	"e02_m105": "fx_telegraph_zone_poison", "e02_m205": "fx_telegraph_zone_poison",
	"w02_miasma_m208": "fx_telegraph_zone_poison",
}

func TestP2D04MonsterSkillWarnings(t *testing.T) {
	skills := qmjRows(t)
	effects := byKey(t, table(t, "skill/effects"), "id")
	draws := map[string]string{"SECTOR": "fx_telegraph_sector", "CIRCLE": "fx_telegraph_circle", "RECT": "fx_telegraph_line",
		"SINGLE": "fx_telegraph_circle"}
	for _, w := range p2d04Skills {
		s := skills[w.id]
		if s == nil || ival(t, s["windup_ms"]) < 600 {
			continue
		}
		if str(s["shape"]) == "NONE" {
			if ival(t, s["coefficient_fp"]) != 0 || s["damage_type"] != nil {
				t.Errorf("%s: no hit area but coefficient %v damage_type %v", w.id, s["coefficient_fp"], s["damage_type"])
			}
			for _, e := range strs(s["apply_effect_ids"]) {
				if str(effects[e]["effect_kind"]) == "DAMAGE" {
					t.Errorf("%s: no hit area but applies damage effect %s", w.id, e)
				}
			}
			continue
		}
		want := draws[str(s["shape"])]
		if z, ok := zoneTelegraphs[w.id]; ok {
			want = z
		}
		if got := str(s["telegraph_asset"]); got == "" || got != want {
			t.Errorf("%s: windup %v ms, telegraph %q, want %q", w.id, s["windup_ms"], got, want)
		}
	}
}

func TestP2D04TemplateSkillLists(t *testing.T) {
	rows := monsterRows(t)
	for id, want := range p2d04SkillIDs {
		if got := strs(rows[id]["skill_ids"]); !slices.Equal(got, want) {
			t.Errorf("%s skill_ids %v, want %v", id, got, want)
		}
	}
}

// E01 stuns 0.6 s on hit; E02 ticks 35% a second for 5 s and slows 15% in
// the area (10 §4); W02 phase 2 lowers attack 10% for 3 s (10 §5); P01 is a
// charge stopped by obstacles (ISS-295②).
func TestP2D04MonsterSkillEffects(t *testing.T) {
	skills := qmjRows(t)
	effects := byKey(t, table(t, "skill/effects"), "id")
	effectOf := func(skill, kind string) map[string]any {
		for _, id := range strs(skills[skill]["apply_effect_ids"]) {
			if e := effects[id]; e != nil && str(e["effect_kind"]) == kind {
				return e
			}
		}
		t.Fatalf("%s: no %s effect in %v", skill, kind, skills[skill]["apply_effect_ids"])
		return nil
	}
	for _, s := range []string{"e01_m104", "e01_m204"} {
		e := effectOf(s, "TAG")
		if str(e["status_id"]) != "stun" || ival(t, e["duration_ms"]) != 600 {
			t.Errorf("%s stun effect %v, want stun 600 ms", s, e)
		}
	}
	for _, s := range []string{"e02_m105", "e02_m205", "w02_miasma_m208"} {
		d := effectOf(s, "DAMAGE")
		if ival(t, d["coefficient_fp"]) != 3500 || ival(t, d["tick_interval_ms"]) != 1000 || ival(t, d["duration_ms"]) != 5000 {
			t.Errorf("%s area damage %v, want 3500 per 1000 ms over 5000 ms", s, d)
		}
		sl := effectOf(s, "STAT")
		if str(sl["status_id"]) != "slow" || str(sl["stat_id"]) != "MOVE_SPEED_BONUS" || ival(t, sl["flat_value"]) != -1500 {
			t.Errorf("%s slow %v, want MOVE_SPEED_BONUS -1500 (slow)", s, sl)
		}
	}
	p := skills["w02_pounce_m208"]
	// The charge moves 6 m, as long as its 6 m × 1.5 m hit rectangle, and
	// stops in front of an obstacle (ISS-299③).
	if str(p["movement_rule"]) != "DASH" || p["displacement_m"] == nil || milli(t, p["displacement_m"]) != 6000 ||
		str(p["collision"]) != "STOP_AT_WALL" {
		t.Errorf("w02_pounce_m208: movement %v displacement %v collision %v, want a 6 m DASH stopped at walls",
			p["movement_rule"], p["displacement_m"], p["collision"])
	}
	wk := effectOf("w02_pounce_m208", "STAT")
	if str(wk["stat_id"]) != "ATK_AVG" || ival(t, wk["coefficient_fp"]) != -1000 || ival(t, wk["duration_ms"]) != 3000 {
		t.Errorf("w02_pounce_m208 weaken %v, want ATK_AVG -10%% for 3000 ms", wk)
	}
	// ISS-299⑥: a dispellable debuff in the A01 status container, the same
	// source refreshes it without stacking, on the hit target.
	st := byKey(t, table(t, "skill/status"), "id")[str(wk["status_id"])]
	if st == nil {
		t.Fatalf("w02_pounce_weaken status_id %q not in the status dictionary", str(wk["status_id"]))
	}
	if str(st["dispel_level"]) != "NORMAL_CLEANSE" || str(st["stack_rule"]) != "REFRESH_SAME_SOURCE" ||
		!slices.Contains(strs(st["end_rules"]), "EXPIRE") || !slices.Contains(strs(st["end_rules"]), "CLEANSE") ||
		st["max_stacks"] != nil {
		t.Errorf("weaken status %v, want normal-cleanse dispellable, same-source refresh, no layers, ends on expiry or cleanse", st)
	}
	// W01 phase 2: 2 phantoms for 4 s, no damage; phase 3: 40% a second for 4 ticks (10 §5).
	ph := effectOf("w01_phantom_m108", "TAG")
	if ival(t, ph["flat_value"]) != 2 || ival(t, ph["duration_ms"]) != 4000 || ph["status_id"] != nil {
		t.Errorf("w01 phantoms %v, want 2 phantoms for 4000 ms", ph)
	}
	fd := effectOf("w01_field_m108", "DAMAGE")
	if ival(t, fd["coefficient_fp"]) != 4000 || ival(t, fd["tick_interval_ms"]) != 1000 || ival(t, fd["duration_ms"]) != 4000 {
		t.Errorf("w01 field %v, want 4000 per 1000 ms over 4000 ms", fd)
	}
}

// p2d04Active are the templates P2-D04 turns active once their skills are
// in (m105, m205, m208, m108 after the ISS-299 ruling); p2d04Draft stay
// draft (the cave bosses M107, M207 are not enabled this phase).
var (
	p2d04Active = []string{"m101", "m102", "m103", "m104", "m105", "m106", "m108", "m201", "m202", "m203", "m204", "m205",
		"m206", "m208"}
	p2d04Draft = []string{"m107", "m207"}
)

func TestP2D04TemplateStatus(t *testing.T) {
	rows := monsterRows(t)
	for _, id := range p2d04Active {
		if s := str(rows[id]["status"]); s != "active" {
			t.Errorf("%s status %q, want active", id, s)
		}
	}
	for _, id := range p2d04Draft {
		if s := str(rows[id]["status"]); s != "draft" {
			t.Errorf("%s status %q, want draft", id, s)
		}
	}
}

// ---- 异种词缀 (10 §6; ISS-296) ----

var p2d04BannedCodes = []string{"team_boss", "boss_with_shield_phase", "normal_ranged", "newbie_node_1",
	"cave_extraction_zone", "solo_boss"}

// Each affix: its banned targets (10 §6 禁用对象 column, ISS-296 codes).
var p2d04AffixBans = map[string][]string{
	"swift": {"team_boss"}, "hard_shell": {"boss_with_shield_phase"}, "echo": {"normal_ranged"},
	"siphon": {"newbie_node_1"}, "rift": {"cave_extraction_zone"}, "symbiosis": {"solo_boss"},
}

func affixRows(t *testing.T) map[string]map[string]any {
	t.Helper()
	return byKey(t, table(t, "monster/variant_affixes"), "id")
}

func modifier(t *testing.T, affix map[string]any, kind string) map[string]any {
	t.Helper()
	for _, m := range list(affix["modifiers"]) {
		if mm := obj(m); str(mm["kind"]) == kind {
			return mm
		}
	}
	t.Fatalf("affix %v: no %s modifier", affix["id"], kind)
	return nil
}

func TestP2D04AffixBansAndVisuals(t *testing.T) {
	rows := affixRows(t)
	if len(rows) != len(p2d04AffixBans) {
		t.Errorf("%d affixes, want %d", len(rows), len(p2d04AffixBans))
	}
	visuals := map[string]bool{}
	for id, want := range p2d04AffixBans {
		r, ok := rows[id]
		if !ok {
			t.Errorf("affix %s missing", id)
			continue
		}
		if got := strs(r["banned_targets"]); !slices.Equal(got, want) {
			t.Errorf("%s banned_targets %v, want %v", id, got, want)
		}
		for _, c := range strs(r["banned_targets"]) {
			if !slices.Contains(p2d04BannedCodes, c) {
				t.Errorf("%s: banned target %q not an ISS-296 code", id, c)
			}
		}
		v := str(r["visual_tag"])
		if v == "" || visuals[v] {
			t.Errorf("%s visual_tag %q empty or shared", id, v)
		}
		visuals[v] = true
		if n := ival(t, r["extra_loot_rolls"]); n != 0 {
			t.Errorf("%s extra_loot_rolls %d, want 0 (10 §6: no own drop rolls)", id, n)
		}
	}
	// A node-1 monster is never in 吸灵's legal pool.
	if !slices.Contains(strs(rows["siphon"]["banned_targets"]), "newbie_node_1") {
		t.Error("siphon must ban newbie_node_1")
	}
}

func TestP2D04AffixEffects(t *testing.T) {
	rows := affixRows(t)
	sw := rows["swift"]
	if m := modifier(t, sw, "STAT_RATIO"); str(m["stat_id"]) != "MOVE_SPEED" || ival(t, m["value_bps"]) != 1500 {
		t.Errorf("swift move speed %v, want MOVE_SPEED +1500 bps", m)
	}
	if m := modifier(t, sw, "ATTACK_INTERVAL_RATIO"); ival(t, m["value_bps"]) != -1000 {
		t.Errorf("swift attack interval %v, want -1000 bps", m)
	}
	if m := modifier(t, rows["hard_shell"], "STAT_RATIO"); str(m["stat_id"]) != "DEF" || ival(t, m["value_bps"]) != 2000 {
		t.Errorf("hard_shell %v, want DEF +2000 bps", m)
	}
	if m := modifier(t, rows["echo"], "NTH_BASIC_EXTRA_HIT"); ival(t, m["every_n"]) != 3 || ival(t, m["coefficient_fp"]) != 5000 ||
		ival(t, m["warning_ms"]) != 600 || str(m["telegraph_asset"]) != "fx_telegraph_circle" {
		t.Errorf("echo %v, want every 3rd basic attack +50%% with a 600 ms warning", m)
	}
	// 回响's “small area” is 2 m, as 裂地 (ISS-299④); 8 targets (ISS-295⑥).
	if m := modifier(t, rows["echo"], "NTH_BASIC_EXTRA_HIT"); m["radius_m"] == nil || milli(t, m["radius_m"]) != 2000 ||
		ival(t, m["max_targets"]) != 8 {
		t.Errorf("echo %v, want radius 2 m, 8 targets", m)
	}
	if m := modifier(t, rows["siphon"], "ON_HIT_STATUS"); str(m["stat_id"]) != "ANTI_HEAL" || ival(t, m["value_bps"]) != 1000 ||
		ival(t, m["duration_ms"]) != 3000 || m["stackable"] != false {
		t.Errorf("siphon %v, want ANTI_HEAL 1000 bps (healing −10%%, P2-A10) for 3000 ms, not stacking", m)
	}
	if m := modifier(t, rows["rift"], "ON_DEATH_AREA"); ival(t, m["delay_ms"]) != 1000 || ival(t, m["coefficient_fp"]) != 10000 ||
		milli(t, m["radius_m"]) != 2000 {
		t.Errorf("rift %v, want 100%% radius 2 m 1000 ms after death", m)
	}
	if m := modifier(t, rows["symbiosis"], "SAME_AFFIX_AURA"); milli(t, m["radius_m"]) != 10000 || str(m["stat_id"]) != "DAMAGE_REDUCTION" ||
		ival(t, m["per_unit_bps"]) != 1000 || ival(t, m["cap_bps"]) != 2000 {
		t.Errorf("symbiosis %v, want DAMAGE_REDUCTION 1000 bps per same-affix unit within 10 m, cap 2000", m)
	}
}
