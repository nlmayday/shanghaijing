package formal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// W03 赤炎山 normal monsters (10 §3.3, 总指挥 2026-12-25, the monster part
// of P3-D05 done early, as w02's m201–m203): M301 火鸦 普通远程 N02,
// M302 炎猿 普通近战 N01, M303 赤甲兽 普通重甲 N01, nodes 9–12, stats only
// through the rank formula (10 §2), the normal loot profile (10 §9).
var w03Monsters = []struct {
	id, rank, behavior string
	skills             []string
}{
	{"m301", "NORMAL_RANGED", "n02", []string{"n02_feather_m301"}},
	{"m302", "NORMAL_MELEE", "n01", []string{"n01_punch_m302"}},
	{"m303", "NORMAL_HEAVY", "n01", []string{"n01_bite_m303"}},
}

// w03Active are the W03 templates turned active (d10_test.go allows them).
var w03Active = []string{"m301", "m302", "m303"}

// 10 §4: N01 100%, windup 0.35 s, recovery 0.35 s, 2 m single; N02 80%,
// windup 0.45 s, recovery 0.4 s, 6 m, bolt 10 m/s. Normal monsters have
// no signature skill, so no ai_priority or ai_weight.
var w03Skills = []p2d04Skill{
	{"n02_feather_m301", "m301", 8000, 6000, 450, 400, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n01_punch_m302", "m302", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
	{"n01_bite_m303", "m303", 10000, 2000, 350, 350, 0, "SINGLE", -1, -1, -1, -1, 1, "fx_telegraph_circle", "ON_COMMIT"},
}

func TestW03MonstersActive(t *testing.T) {
	rows := byKey(t, table(t, "monster/monster_templates"), "id")
	ps, _ := snap(t).ParamSet("MONSTER-MONSTER-TEMPLATES-V1")
	for _, w := range w03Monsters {
		m, ok := rows[w.id]
		if !ok {
			t.Fatalf("template %s missing", w.id)
		}
		if str(m["status"]) != "active" {
			t.Errorf("%s status %v, want active", w.id, m["status"])
		}
		if str(m["rank"]) != w.rank || str(m["behavior_tree_id"]) != w.behavior || !slices.Equal(strs(m["skill_ids"]), w.skills) {
			t.Errorf("%s: rank %v behaviour %v skills %v, want %s %s %v", w.id, m["rank"], m["behavior_tree_id"], m["skill_ids"], w.rank, w.behavior, w.skills)
		}
		if _, ok := ps.Params["rank."+strings.ToLower(w.rank)+".attack_interval_ms"]; !ok {
			t.Errorf("%s: rank %s has no attack interval", w.id, w.rank)
		}
		if ival(t, m["node_lo"]) != 9 || ival(t, m["node_hi"]) != 12 || !slices.Equal(strs(m["region_tags"]), []string{"chiyan"}) {
			t.Errorf("%s: nodes %v–%v regions %v, want 9–12 chiyan", w.id, m["node_lo"], m["node_hi"], m["region_tags"])
		}
		if str(m["collision"]) != "BODY" || str(m["loot_profile_id"]) != "normal" || str(m["contribution_rule_id"]) != "first_hit" ||
			ival(t, m["aggro_m"]) != 8 || ival(t, m["leash_m"]) != 20 {
			t.Errorf("%s: collision %v loot %v contribution %v aggro %v leash %v", w.id, m["collision"], m["loot_profile_id"],
				m["contribution_rule_id"], m["aggro_m"], m["leash_m"])
		}
		if !slices.Contains(strs(m["tags"]), "soul_pool_p3") {
			t.Errorf("%s tags %v, want soul_pool_p3 (species pool in P3, as m201–m203)", w.id, m["tags"])
		}
	}
}

func TestW03MonsterSkills(t *testing.T) {
	skills := byKey(t, table(t, "skill/skills"), "id")
	fx := readYAML(t, filepath.Join(repoData, "schema", "_common", "fx_keys.yaml"))
	known := strs(obj(fx)["keys"])
	for _, w := range w03Skills {
		s, ok := skills[w.id]
		if !ok {
			t.Fatalf("skill %s missing", w.id)
		}
		if st := str(s["status"]); st != "" && st != "active" {
			t.Errorf("%s status %v", w.id, st)
		}
		if str(s["monster_owner"]) != w.owner || s["class_owner"] != nil || s["soul_owner"] != nil {
			t.Errorf("%s: owners %v %v %v", w.id, s["class_owner"], s["monster_owner"], s["soul_owner"])
		}
		if ival(t, s["coefficient_fp"]) != w.coef || milli(t, s["range_m"]) != w.rangeMM || ival(t, s["windup_ms"]) != w.windup ||
			ival(t, s["commit_at_ms"]) != w.windup || ival(t, s["recovery_ms"]) != w.recovery || ival(t, s["cooldown_ms"]) != w.cooldown ||
			str(s["shape"]) != w.shape || ival(t, s["max_targets"]) != w.maxTargets || str(s["hit_timing"]) != w.hitTiming {
			t.Errorf("%s: coef %v range %v windup %v commit %v recovery %v cd %v shape %v targets %v timing %v", w.id, s["coefficient_fp"],
				s["range_m"], s["windup_ms"], s["commit_at_ms"], s["recovery_ms"], s["cooldown_ms"], s["shape"], s["max_targets"], s["hit_timing"])
		}
		tg := str(s["telegraph_asset"])
		if w.windup > 0 && (tg != w.telegraph || !slices.Contains(known, tg)) {
			t.Errorf("%s: telegraph %q, want %s registered in fx_keys (%v)", w.id, tg, w.telegraph, known)
		}
	}
	feather := skills["n02_feather_m301"]
	if str(feather["collision"]) != "PROJECTILE" || ival(t, feather["projectile_speed_mm_per_s"]) != 10000 {
		t.Errorf("n02_feather_m301: collision %v speed %v, want a 10 m/s projectile", feather["collision"], feather["projectile_speed_mm_per_s"])
	}
}

// The three band pools run, and stage_scope carries the monsters, their
// skills, sprites, codex art and skill icons.
func TestW03InStageScope(t *testing.T) {
	pools := byKey(t, table(t, "world/spawn_groups"), "id")
	for _, w := range w03Pools {
		if st := str(pools[w.id]["status"]); st != "" && st != "active" {
			t.Errorf("%s status %v, want active", w.id, st)
		}
	}
	scope := obj(readYAML(t, filepath.Join(repoData, "schema", "_common", "stage_scope.yaml")))
	skills := byKey(t, table(t, "skill/skills"), "id")
	for _, w := range w03Monsters {
		if !slices.Contains(strs(scope["monsters"]), w.id) {
			t.Errorf("stage_scope monsters lacks %s", w.id)
		}
		up := strings.ToUpper(w.id)
		for _, res := range []string{"MON_" + up + "_DEFAULT_SPRITE_V001", "MON_" + up + "_DEFAULT_ART_V001"} {
			if !slices.Contains(strs(scope["resources"]), res) {
				t.Errorf("stage_scope resources lacks %s", res)
			}
		}
		for _, s := range w.skills {
			if !slices.Contains(strs(scope["skills"]), s) {
				t.Errorf("stage_scope skills lacks %s", s)
			}
			if icon := str(skills[s]["icon_id"]); !slices.Contains(strs(scope["resources"]), icon) {
				t.Errorf("stage_scope resources lacks %s's icon %q", s, icon)
			}
		}
	}
}

// Placeholder sprites: each M30x sprite maps to a Flare enemy and has its
// own Flare licence row (docs/tasks/README.md §8, as m201–m203).
func TestW03SpritesMapToFlare(t *testing.T) {
	reg := obj(obj(readYAML(t, filepath.Join(repoData, "assets", "registry.yaml")))["flare_sprites"])
	lic, err := os.ReadFile(filepath.Join(repoData, "..", "ASSET_LICENSES.csv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range w03Monsters {
		id := "MON_" + strings.ToUpper(w.id) + "_DEFAULT_SPRITE_V001"
		if p := str(reg[id]); !strings.HasPrefix(p, "sprites/enemies/") {
			t.Errorf("registry flare_sprites %s = %v, want a Flare enemy", id, reg[id])
		}
		if !strings.Contains(string(lic), "\n"+id+",\"External: Flare") {
			t.Errorf("ASSET_LICENSES.csv has no Flare row for %s", id)
		}
	}
}

// 赤霄驿使 NPC-CY-07 (24 §4: 赤炎关传送台, 区域传送) carries a transport to
// 山海城, priced and blocked like the other camps' city routes (24 §6).
func TestW03TransportToCity(t *testing.T) {
	npc := byKey(t, table(t, "npc/npcs"), "id")["npc_cy_07"]
	svcs := byKey(t, table(t, "npc/shops"), "id")
	routes := byKey(t, table(t, "npc/transport"), "id")
	if !slices.Contains(strs(npc["service_ids"]), "svc_cy_07_transport") {
		t.Fatalf("npc_cy_07 services %v, want svc_cy_07_transport", npc["service_ids"])
	}
	svc := svcs["svc_cy_07_transport"]
	if str(svc["type"]) != "TRANSPORT" || !slices.Equal(strs(svc["route_ids"]), []string{"route_cy_city"}) {
		t.Fatalf("svc_cy_07_transport %v", svc)
	}
	r, ref := routes["route_cy_city"], routes["route_bs_city"]
	if str(r["origin"]) != "w03" || str(r["destination"]) != "town01" || str(r["spawn_id"]) != "town_pad" ||
		str(r["r_source"]) != "FIXED_ONE" || r["discovery_required"] != false {
		t.Errorf("route_cy_city %v", r)
	}
	for _, k := range []string{"cost", "currency_id", "risk_id"} {
		if str(r[k]) != str(ref[k]) {
			t.Errorf("route_cy_city %s %v, want %v as route_bs_city", k, r[k], ref[k])
		}
	}
	if !slices.Equal(strs(r["blocked_states"]), strs(ref["blocked_states"])) || !slices.Equal(strs(r["fee_waived_for"]), strs(ref["fee_waived_for"])) {
		t.Errorf("route_cy_city states %v / %v differ from route_bs_city", r["blocked_states"], r["fee_waived_for"])
	}
}

// 山海城驿丞 NPC-SH-11 carries a route to 赤炎关, mirroring the city route to
// 黑水泽 (24 §6.1: a camp destination needs its waystone walked first, priced
// by the destination region's realm, landing on the camp spawn; 总指挥 2026-12-25).
func TestTownTransportToW03(t *testing.T) {
	svc := byKey(t, table(t, "npc/shops"), "id")["svc_sh_11_transport"]
	routes := byKey(t, table(t, "npc/transport"), "id")
	if !slices.Contains(strs(svc["route_ids"]), "route_city_cy") {
		t.Fatalf("svc_sh_11_transport routes %v, want route_city_cy", svc["route_ids"])
	}
	r, ref := routes["route_city_cy"], routes["route_city_bs"]
	if str(r["origin"]) != "town01" || str(r["destination"]) != "w03" || str(r["spawn_id"]) != "spawn_cy" ||
		r["discovery_required"] != true || str(r["requires_landmark_id"]) != "lm_cy_waystone" {
		t.Errorf("route_city_cy %v", r)
	}
	for _, k := range []string{"cost", "r_source", "currency_id", "risk_id"} {
		if str(r[k]) != str(ref[k]) {
			t.Errorf("route_city_cy %s %v, want %v as route_city_bs", k, r[k], ref[k])
		}
	}
	if !slices.Equal(strs(r["blocked_states"]), strs(ref["blocked_states"])) || !slices.Equal(strs(r["fee_waived_for"]), strs(ref["fee_waived_for"])) {
		t.Errorf("route_city_cy states %v / %v differ from route_city_bs", r["blocked_states"], r["fee_waived_for"])
	}
}

func readYAML(t *testing.T, path string) any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := yamlx.Parse(b)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v
}
