package formal

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// P1-D04: monster templates M101-M103, the monster skills N01 and N02, and the
// three Qingqiu normal spawn pools on map w01. Expected values are the tables of
// 02_requirements/10 (§2 rank table, §3.1 catalogue, §4 behaviour contract, §7
// refresh windows and budgets) and 03_content/10 (§3.1 pool table, §5.1 pool
// allocation), written out below with their source.

type monsterWant struct {
	id        string
	rank      string
	behavior  string
	skill     string
	intervalK string // rank.<k>.attack_interval_ms in MONSTER-MONSTER-TEMPLATES-V1
}

// 10§3.1: M101 and M102 are normal melee with behaviour N01, M103 is normal
// ranged with N02; 10§4 names the skills (M101 bite, M102 punch, M103 short venom).
var p1d04Monsters = []monsterWant{
	{"m101", "NORMAL_MELEE", "n01", "n01_bite", "rank.normal_melee.attack_interval_ms"},
	{"m102", "NORMAL_MELEE", "n01", "n01_punch", "rank.normal_melee.attack_interval_ms"},
	{"m103", "NORMAL_RANGED", "n02", "n02_venom", "rank.normal_ranged.attack_interval_ms"},
}

func monsterRows(t *testing.T) map[string]map[string]any {
	t.Helper()
	return byKey(t, table(t, "monster/monster_templates"), "id")
}

func TestP1D04TemplateRuntimeFields(t *testing.T) {
	rows := monsterRows(t)
	skills := qmjRows(t)
	for _, w := range p1d04Monsters {
		r, ok := rows[w.id]
		if !ok {
			t.Fatalf("template %s missing", w.id)
		}
		if str(r["rank"]) != w.rank || str(r["behavior_tree_id"]) != w.behavior {
			t.Errorf("%s: rank %v behaviour %v, want %s %s", w.id, r["rank"], r["behavior_tree_id"], w.rank, w.behavior)
		}
		if got := strs(r["skill_ids"]); !slices.Equal(got, []string{w.skill}) {
			t.Errorf("%s: skill_ids %v, want [%s]", w.id, got, w.skill)
		}
		if s, ok := skills[w.skill]; !ok || str(s["monster_owner"]) != w.id {
			t.Errorf("%s: skill %s missing or owned by %v", w.id, w.skill, s["monster_owner"])
		}
		if r["move_speed_mm_s"] == nil || ival(t, r["move_speed_mm_s"]) <= 0 {
			t.Errorf("%s: move_speed_mm_s %v", w.id, r["move_speed_mm_s"])
		} else if lim := paramNum(t, "param:COMBAT-COMBAT-RULES-V1/cap.move_speed.combat"); ival(t, r["move_speed_mm_s"]) > lim {
			t.Errorf("%s: move speed above the %d ground cap", w.id, lim)
		}
		if str(r["collision"]) == "" {
			t.Errorf("%s: collision empty", w.id)
		}
		if str(r["asset_bundle_id"]) == "" || str(r["contribution_rule_id"]) == "" || str(r["loot_profile_id"]) == "" {
			t.Errorf("%s: resource or rule reference empty", w.id)
		}
		// Attributes stay a formula over the tier coefficients, never copied numbers.
		f := obj(r["stat_formula_ref"])
		if str(f["formula"]) != "monster.stat_by_rank" || len(f) != 2 {
			t.Errorf("%s: stat_formula_ref %v", w.id, f)
		}
		for _, k := range []string{"hp", "def", "atk", "max_hp", "attack"} {
			if _, bad := r[k]; bad {
				t.Errorf("%s: copied stat field %s", w.id, k)
			}
		}
	}
}

// 10§4: normal monsters aggro at 8 m and chase 20 m; 10§2: attack interval of
// the tier (melee 1.6 s, ranged 1.8 s).
func TestP1D04AggroLeashAndAttackInterval(t *testing.T) {
	rows := monsterRows(t)
	for _, w := range p1d04Monsters {
		r := rows[w.id]
		if ival(t, r["aggro_m"]) != 8 || ival(t, r["leash_m"]) != 20 {
			t.Errorf("%s: aggro %v leash %v, want 8 and 20", w.id, r["aggro_m"], r["leash_m"])
		}
	}
	want := map[string]int64{
		"rank.normal_melee.attack_interval_ms":  1600,
		"rank.normal_ranged.attack_interval_ms": 1800,
	}
	for k, v := range want {
		if got := paramNum(t, "param:MONSTER-MONSTER-TEMPLATES-V1/"+k); got != v {
			t.Errorf("%s = %d, want %d", k, got, v)
		}
	}
	for _, w := range p1d04Monsters {
		if _, ok := want[w.intervalK]; !ok {
			t.Errorf("%s: tier key %s not covered", w.id, w.intervalK)
		}
	}
}

type monsterSkillWant struct {
	id       string
	coefFP   int64
	rangeMM  int64
	windup   int64
	recovery int64
	shape    string
	collide  string
	speed    int64 // projectile_speed_mm_per_s, -1 when none
}

// 10§4 behaviour contract: N01 100%, windup 0.35 s, recovery 0.35 s, 2 m single
// target; N02 80%, windup 0.45 s, recovery 0.4 s, 6 m, projectile 10 m/s.
var p1d04Skills = []monsterSkillWant{
	{"n01_bite", 10000, 2000, 350, 350, "SINGLE", "NONE", -1},
	{"n01_punch", 10000, 2000, 350, 350, "SINGLE", "NONE", -1},
	{"n02_venom", 8000, 6000, 450, 400, "SINGLE", "PROJECTILE", 10000},
}

func TestP1D04MonsterSkills(t *testing.T) {
	skills := qmjRows(t)
	for _, w := range p1d04Skills {
		s, ok := skills[w.id]
		if !ok {
			t.Fatalf("skill %s missing", w.id)
		}
		if s["class_owner"] != nil || s["soul_owner"] != nil || s["monster_owner"] == nil {
			t.Errorf("%s: owners %v %v %v", w.id, s["class_owner"], s["monster_owner"], s["soul_owner"])
		}
		if got := ival(t, s["coefficient_fp"]); got != w.coefFP {
			t.Errorf("%s: coefficient_fp %d, want %d", w.id, got, w.coefFP)
		}
		if got := milli(t, s["range_m"]); got != w.rangeMM {
			t.Errorf("%s: range %d mm, want %d", w.id, got, w.rangeMM)
		}
		if ival(t, s["windup_ms"]) != w.windup || ival(t, s["commit_at_ms"]) != w.windup || ival(t, s["recovery_ms"]) != w.recovery {
			t.Errorf("%s: windup %v commit %v recovery %v", w.id, s["windup_ms"], s["commit_at_ms"], s["recovery_ms"])
		}
		if str(s["shape"]) != w.shape || str(s["collision"]) != w.collide {
			t.Errorf("%s: shape %v collision %v", w.id, s["shape"], s["collision"])
		}
		if got := optInt(t, s["projectile_speed_mm_per_s"]); got != w.speed {
			t.Errorf("%s: projectile_speed_mm_per_s %d, want %d (DEC-2026-107)", w.id, got, w.speed)
		}
		// Any monster windup needs a warning (CFG-X-SKILL-TELEGRAPH, 2026-12-25), so the SINGLE
		// monster skill names the marker ring under the target (ISS-160,
		// DEC-2026-153①).
		if got := str(s["telegraph_asset"]); got != "fx_telegraph_circle" {
			t.Errorf("%s: telegraph %q, want fx_telegraph_circle", w.id, got)
		}
	}
}

// 10§4: the young snake's venom is 10% per second for 3 seconds and can be
// dispelled.
func TestP1D04SnakeVenom(t *testing.T) {
	s := qmjRows(t)["n02_venom"]
	ids := strs(s["apply_effect_ids"])
	if len(ids) != 1 {
		t.Fatalf("n02_venom apply_effect_ids %v", ids)
	}
	e, ok := byKey(t, table(t, "skill/effects"), "id")[ids[0]]
	if !ok {
		t.Fatalf("effect %s missing", ids[0])
	}
	if str(e["effect_kind"]) != "DAMAGE" || ival(t, e["coefficient_fp"]) != 1000 ||
		ival(t, e["duration_ms"]) != 3000 || ival(t, e["tick_interval_ms"]) != 1000 {
		t.Errorf("venom effect %v, want DAMAGE 10%% x 1 s ticks over 3 s", e)
	}
	st, ok := byKey(t, table(t, "skill/status"), "id")[str(e["status_id"])]
	if !ok {
		t.Fatalf("venom status %v missing", e["status_id"])
	}
	if str(st["category"]) != "DOT" || str(st["dispel_level"]) != "NORMAL_CLEANSE" {
		t.Errorf("venom status %v: want a dispellable DOT", st)
	}
}

// 03_content/10§3.1 pool table: SP-QH-A M101/M102, SP-QH-B M101/M103, SP-QH-C
// M102/M103. §5.1: normal band alive limit 12, return radius 20 m. 10§7: window
// 8-12 s, budget 1,800 per hour per band, fixed and independent of population.
type poolWant struct {
	id, point string
	monsters  []string
}

var p1d04Pools = []poolWant{
	{"qingqiu_a_normal", "sp_qh_a", []string{"m101", "m102"}},
	{"qingqiu_b_normal", "sp_qh_b", []string{"m101", "m103"}},
	{"qingqiu_c_normal", "sp_qh_c", []string{"m102", "m103"}},
}

func TestP1D04NormalPools(t *testing.T) {
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	if _, old := pools["qingqiu_normal"]; old {
		t.Error("the single P0 qingqiu_normal row must be split into the three band pools")
	}
	for _, w := range p1d04Pools {
		p, ok := pools[w.id]
		if !ok {
			t.Fatalf("pool %s missing", w.id)
		}
		if str(p["pool_id"]) != w.id || str(p["map_id"]) != "w01" {
			t.Errorf("%s: pool_id %v map_id %v", w.id, p["pool_id"], p["map_id"])
		}
		if got := strs(p["monster_pool"]); !slices.Equal(got, w.monsters) {
			t.Errorf("%s: monster_pool %v, want %v", w.id, got, w.monsters)
		}
		// ISS-305④ plan 1: the band spawns on its 18 fixed points
		// <band circle>_01 … _18, one living monster per point.
		want := make([]string, 0, 18)
		for k := 1; k <= 18; k++ {
			want = append(want, fmt.Sprintf("%s_%02d", w.point, k))
		}
		if got := strs(p["points"]); !slices.Equal(got, want) {
			t.Errorf("%s: points %v, want %v", w.id, got, want)
		}
		if p["one_per_point"] != true {
			t.Errorf("%s: one_per_point %v, want true", w.id, p["one_per_point"])
		}
		if p["alive_limit"] == nil || ival(t, p["alive_limit"]) != 12 {
			t.Errorf("%s: alive_limit %v, want 12", w.id, p["alive_limit"])
		}
		if p["return_radius_m"] == nil || ival(t, p["return_radius_m"]) != 20 {
			t.Errorf("%s: return_radius_m %v, want 20", w.id, p["return_radius_m"])
		}
		// P0 values stay: window, budget id, cap and its unit.
		if str(p["respawn_window_ref"]) != "param:WORLD-SPAWN-GROUPS-V1/respawn.normal" || str(p["budget_id"]) != "SPAWN-NORMAL" {
			t.Errorf("%s: window %v budget %v changed", w.id, p["respawn_window_ref"], p["budget_id"])
		}
		b := obj(p["budget"])
		if str(b["cap_ref"]) != "param:WORLD-SPAWN-GROUPS-V1/cap.normal" || str(b["unit"]) != "PER_HOUR_PER_LINE" ||
			str(b["on_exhausted"]) != "DEFER" || b["scale_with_population"] != false {
			t.Errorf("%s: budget %v changed", w.id, b)
		}
		if paramNum(t, b["cap_ref"]) != 1800 {
			t.Errorf("%s: cap %d, want 1800", w.id, paramNum(t, b["cap_ref"]))
		}
		win := list(param(t, p["respawn_window_ref"]))
		if len(win) != 2 || ival(t, win[0]) != 8000 || ival(t, win[1]) != 12000 {
			t.Errorf("%s: window %v, want [8000 12000]", w.id, win)
		}
	}
}

// The map lists its pools, every reference exists in the w01 source with the
// right kind, and a pool's monsters all exist as templates.
func TestP1D04PoolReferences(t *testing.T) {
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	maps, err := mapsrc.Load(reg, filepath.Join(repoData, "maps"))
	if err != nil {
		t.Fatal(err)
	}
	w01, ok := maps.Map("w01")
	if !ok {
		t.Fatal("map w01 not loaded")
	}
	mrow := byKey(t, table(t, "world/maps"), "id")["w01"]
	var want []string
	for _, w := range p1d04Pools {
		want = append(want, w.id)
	}
	if got := strs(mrow["spawn_refs"]); !slices.Equal(got, want) {
		t.Errorf("w01 spawn_refs %v, want %v", got, want)
	}
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	monsters := monsterRows(t)
	for _, w := range p1d04Pools {
		p := pools[w.id]
		for _, id := range strs(p["points"]) {
			if k, ok := w01.Kind(id); !ok || k != "spawn_circles" {
				t.Errorf("%s: point %s kind %q found %v", w.id, id, k, ok)
			}
		}
		for _, m := range strs(p["monster_pool"]) {
			if _, ok := monsters[m]; !ok {
				t.Errorf("%s: monster %s missing", w.id, m)
			}
		}
	}
}

// DEC-2026-135②: M101-M103 are active so the spawner needs no draft branch.
// The explicit empty placeholder stays (drops nothing; the dev training
// monster uses it); P2-D04 filled in their drops with the normal profile.
func TestDEC135QingqiuTemplatesActiveWithEmptyLoot(t *testing.T) {
	rows := monsterRows(t)
	profiles := byKey(t, table(t, "loot/loot_profiles"), "id")
	none, ok := profiles["loot_profile_p1_none"]
	if !ok {
		t.Fatal("loot profile loot_profile_p1_none missing")
	}
	if n, _ := none["death_roll_count"].(int64); n != 0 {
		t.Errorf("loot_profile_p1_none death_roll_count %v, want 0 (drops nothing)", none["death_roll_count"])
	}
	for _, w := range p1d04Monsters {
		r := rows[w.id]
		if str(r["status"]) != "active" {
			t.Errorf("%s status %v, want active", w.id, r["status"])
		}
		if str(r["loot_profile_id"]) != "normal" {
			t.Errorf("%s loot_profile_id %v, want normal (P2-D04)", w.id, r["loot_profile_id"])
		}
	}
}

// Drops stay empty this phase and say so (the checker lets them pass).
func TestP1D04LootLeftForP2(t *testing.T) {
	rows := monsterRows(t)
	for _, w := range p1d04Monsters {
		r := rows[w.id]
		if len(list(r["soul_species_pool"])) != 0 {
			t.Errorf("%s: soul_species_pool filled before P2", w.id)
		}
		if !slices.Contains(strs(r["tags"]), "p2_fill") {
			t.Errorf("%s: tags %v lack the p2_fill mark", w.id, r["tags"])
		}
	}
}
