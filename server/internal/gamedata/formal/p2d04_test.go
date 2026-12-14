package formal

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	wloot "github.com/nlmayday/shanghaijing/server/internal/world/loot"
)

// p2d04QingqiuNormals are the normal monsters spawning in 青丘外围 (w01) now
// (02_requirements/10 §3.1): P2-D04 moves them off the empty P1 placeholder.
var p2d04QingqiuNormals = []string{"m101", "m102", "m103"}

// P2-D04: the 青丘 normals read the formal normal-tier profile (10 §9 普通),
// which uses the 普通野外 grade pool row (10 §10.1), first-hit ownership
// (10 §7), and carries the protection and first-hit release (ISS-291).
func TestP2D04QingqiuNormalsUseNormalProfile(t *testing.T) {
	rows := monsterRows(t)
	profiles := byKey(t, table(t, "loot/loot_profiles"), "id")
	pools := byKey(t, table(t, "loot/quality_pools"), "id")
	for _, m := range p2d04QingqiuNormals {
		if got := str(rows[m]["loot_profile_id"]); got != "normal" {
			t.Errorf("%s loot_profile_id %q, want normal", m, got)
		}
	}
	p := profiles["normal"]
	checks := map[string]string{
		"ownership":                "FIRST_HIT",
		"quality_pool_ref":         "field",
		"after_protection":         "PUBLIC_PICKUP",
		"protection_ms_ref":        "param:LOOT-LOOT-PROFILES-V1/ownership.protection_ms",
		"first_hit_release_ms_ref": "param:LOOT-LOOT-PROFILES-V1/ownership.first_hit_release_ms",
	}
	for field, want := range checks {
		if got := str(p[field]); got != want {
			t.Errorf("normal %s = %q, want %q", field, got, want)
		}
	}
	if n, _ := p["death_roll_count"].(int64); n != 1 {
		t.Errorf("normal death_roll_count %v, want 1", p["death_roll_count"])
	}
	if src := str(pools["field"]["pool_source"]); src != "NORMAL_FIELD" {
		t.Errorf("field pool_source %q, want NORMAL_FIELD", src)
	}
}

// The game server's kill settlement (P2-A12a world/loot) really plans
// drops for them: the monster resolves to the normal profile with the
// configured ownership times, and over many deaths at node 1 the plan
// carries equipment, soul and material draws and some successful drops.
func TestP2D04QingqiuNormalsPlanDrops(t *testing.T) {
	r, err := wloot.RulesFrom(snap(t))
	if err != nil {
		t.Fatal(err)
	}
	// Ground lifetime the plan stamps on drops: equipment and souls 120 s,
	// materials 60 s (15 §6.4; ISS-291).
	if r.GroundTTL.EquipmentMs != 120000 || r.GroundTTL.MaterialMs != 60000 {
		t.Errorf("ground TTL %+v, want equipment 120000 ms, material 60000 ms", r.GroundTTL)
	}
	for _, m := range p2d04QingqiuNormals {
		prof, ok := r.ProfileOf(m)
		if !ok || prof.ID != "normal" {
			t.Fatalf("%s: profile %+v found %v, want normal", m, prof, ok)
		}
		if prof.Rule != lootplan.RuleFirstHit || prof.ProtectionMs != 10000 || prof.FirstHitReleaseMs != 12000 {
			t.Errorf("%s: profile %+v, want FIRST_HIT, protection 10000 ms, release 12000 ms", m, prof)
		}
		equip, mats := planQingqiuDeaths(t, r, m, 2000)
		if equip == 0 || mats == 0 {
			t.Errorf("%s: 2000 deaths gave %d equipment and %d material drops, want some of each", m, equip, mats)
		}
	}
}

// p2d04Monster is one 青丘 or 黑水 template of 10 §3.1, §3.2 enabled in P2
// (M107, M207 — the cave boss prototypes — are not).
type p2d04Monster struct {
	id, rank, behavior string
	nodeLo, nodeHi     int64
}

var p2d04Monsters = []p2d04Monster{
	{"m101", "NORMAL_MELEE", "n01", 1, 4}, {"m102", "NORMAL_MELEE", "n01", 1, 4}, {"m103", "NORMAL_RANGED", "n02", 1, 4},
	{"m104", "ELITE", "e01", 1, 4}, {"m105", "ELITE", "e02", 1, 4}, {"m106", "RARE", "n01_rare", 1, 4},
	{"m108", "REGION_BOSS", "w01", 1, 4},
	{"m201", "NORMAL_RANGED", "n02", 5, 8}, {"m202", "NORMAL_MELEE", "n01", 5, 8}, {"m203", "NORMAL_HEAVY", "n01", 5, 8},
	{"m204", "ELITE", "e01", 5, 8}, {"m205", "ELITE", "e02", 5, 8}, {"m206", "RARE", "n02_rare", 5, 8},
	{"m208", "REGION_BOSS", "w02", 5, 8},
}

// p2d04Loot is each rank's loot profile (10 §9 tier), its grade pool row
// (10 §10.1: normal and rare read 普通野外; elite and region boss their own
// rows), its ownership (10 §7) and its contribution rule.
var p2d04Loot = map[string]struct{ profile, pool, ownership, contribution string }{
	"NORMAL_MELEE":  {"normal", "field", "FIRST_HIT", "first_hit"},
	"NORMAL_RANGED": {"normal", "field", "FIRST_HIT", "first_hit"},
	"NORMAL_HEAVY":  {"normal", "field", "FIRST_HIT", "first_hit"},
	"RARE":          {"rare", "field", "FIRST_HIT", "first_hit"},
	"ELITE":         {"elite", "elite", "FIRST_HIT", "first_hit"},
	"REGION_BOSS":   {"region_boss", "region_boss", "CONTRIBUTION", "boss_contribution"},
}

// 10 §4: normal aggro 8 m / leash 20 m, elite 12 m / 30 m; rare and region
// boss 12 m / 30 m as the elite (ISS-297, 总指挥 2026-12-14).
var p2d04Aggro = map[string][2]int64{
	"NORMAL_MELEE": {8, 20}, "NORMAL_RANGED": {8, 20}, "NORMAL_HEAVY": {8, 20}, "ELITE": {12, 30},
	"RARE": {12, 30}, "REGION_BOSS": {12, 30},
}

// Every enabled template reads the profile of its rank, that profile the
// right grade pool row, with ownership, protection and (first hit) release
// filled in; the rank, behaviour and node range are 10 §3's.
func TestP2D04TemplatesLootAndRuntime(t *testing.T) {
	rows := monsterRows(t)
	profiles := byKey(t, table(t, "loot/loot_profiles"), "id")
	for _, w := range p2d04Monsters {
		r, ok := rows[w.id]
		if !ok {
			t.Fatalf("template %s missing", w.id)
		}
		if str(r["rank"]) != w.rank || str(r["behavior_tree_id"]) != w.behavior {
			t.Errorf("%s: rank %v behaviour %v, want %s %s", w.id, r["rank"], r["behavior_tree_id"], w.rank, w.behavior)
		}
		if ival(t, r["node_lo"]) != w.nodeLo || ival(t, r["node_hi"]) != w.nodeHi {
			t.Errorf("%s: nodes %v–%v, want %d–%d", w.id, r["node_lo"], r["node_hi"], w.nodeLo, w.nodeHi)
		}
		if a, ok := p2d04Aggro[w.rank]; ok && (ival(t, r["aggro_m"]) != a[0] || ival(t, r["leash_m"]) != a[1]) {
			t.Errorf("%s: aggro %v leash %v, want %d %d", w.id, r["aggro_m"], r["leash_m"], a[0], a[1])
		}
		if str(r["collision"]) == "" {
			t.Errorf("%s: collision empty", w.id)
		}
		want := p2d04Loot[w.rank]
		if got := str(r["loot_profile_id"]); got != want.profile {
			t.Errorf("%s: loot_profile_id %q, want %q", w.id, got, want.profile)
			continue
		}
		if got := str(r["contribution_rule_id"]); got != want.contribution {
			t.Errorf("%s: contribution_rule_id %q, want %q", w.id, got, want.contribution)
		}
		p := profiles[want.profile]
		if str(p["quality_pool_ref"]) != want.pool || str(p["ownership"]) != want.ownership {
			t.Errorf("%s: profile %s pool %v ownership %v, want %s %s", w.id, want.profile, p["quality_pool_ref"], p["ownership"], want.pool, want.ownership)
		}
		if paramNum(t, p["protection_ms_ref"]) != 10000 {
			t.Errorf("%s: profile %s protection %v, want 10000 ms (10 §12)", w.id, want.profile, p["protection_ms_ref"])
		}
		if want.ownership == "FIRST_HIT" && paramNum(t, p["first_hit_release_ms_ref"]) != 12000 {
			t.Errorf("%s: profile %s first-hit release %v, want 12000 ms (10 §7)", w.id, want.profile, p["first_hit_release_ms_ref"])
		}
	}
	for _, id := range []string{"m107", "m207"} {
		if s := str(rows[id]["status"]); s != "draft" {
			t.Errorf("%s (cave boss prototype) status %q, want draft this phase", id, s)
		}
	}
}

// The soul species pool field stays but is marked for P3 (P2-D04).
func TestP2D04SoulPoolMarkedP3(t *testing.T) {
	rows := monsterRows(t)
	for _, w := range p2d04Monsters {
		if !slices.Contains(strs(rows[w.id]["tags"]), "soul_pool_p3") {
			t.Errorf("%s: tags %v lack soul_pool_p3", w.id, rows[w.id]["tags"])
		}
		if _, ok := rows[w.id]["soul_species_pool"]; !ok {
			t.Errorf("%s: soul_species_pool field dropped", w.id)
		}
	}
}

// Contribution rules (10 §7; 06_data/04 §8.1 DEC-2026-082): first hit
// releases after 12 s idle; boss contribution weighs damage 60%, healing
// 20%, damage taken 10%, mechanics 10%, absent parts prorated, below 3%
// out of the shared pool unless a key mechanic gives the independent mark,
// and invalid healing, damage taken from one's own summons and friendly
// fire count nothing.
func TestP2D04ContributionRules(t *testing.T) {
	rules := byKey(t, table(t, "monster/contribution_rules"), "id")
	fh, ok := rules["first_hit"]
	if !ok {
		t.Fatal("contribution rule first_hit missing")
	}
	if str(fh["basis"]) != "FIRST_HIT" || paramNum(t, fh["release_idle_ms_ref"]) != 12000 {
		t.Errorf("first_hit: basis %v release %v, want FIRST_HIT 12000 ms", fh["basis"], fh["release_idle_ms_ref"])
	}
	b, ok := rules["boss_contribution"]
	if !ok {
		t.Fatal("contribution rule boss_contribution missing")
	}
	if str(b["basis"]) != "CONTRIBUTION" || str(b["absent_weight_rule"]) != "PRORATE" || b["mechanic_mark_independent"] != true {
		t.Errorf("boss_contribution: %v", b)
	}
	w := obj(b["weights_bps_ref"])
	for part, want := range map[string]int64{"damage": 6000, "heal": 2000, "tank": 1000, "mechanic": 1000} {
		if got := paramNum(t, w[part]); got != want {
			t.Errorf("boss_contribution %s weight %d, want %d", part, got, want)
		}
	}
	if got := paramNum(t, b["min_total_bps_ref"]); got != 300 {
		t.Errorf("boss_contribution min total %d bps, want 300", got)
	}
	ex := strs(b["excluded"])
	slices.Sort(ex)
	if !slices.Equal(ex, []string{"FRIENDLY_FIRE", "INVALID_HEAL", "OWN_SUMMON_DAMAGE_TAKEN"}) {
		t.Errorf("boss_contribution excluded %v", ex)
	}
	for id, r := range monsterRows(t) {
		if c := str(r["contribution_rule_id"]); c != "" && rules[c] == nil {
			t.Errorf("%s: contribution rule %q missing", id, c)
		}
	}
}

func planQingqiuDeaths(t *testing.T, r wloot.Rules, monster string, n uint64) (equip, mats int) {
	t.Helper()
	const killedAt, char = int64(1_000_000), int64(9001)
	planner := wloot.NewPlanner(r)
	for death := uint64(1); death <= n; death++ {
		e := wloot.Engagement{
			Death: lootplan.DeathEventID(death),
			Source: lootplan.Source{MapID: "w01", MapInstance: "w01#1", Region: "qingqiu", MonsterTemplateID: monster,
				MonsterEntityID: death, LootProfileID: "normal", Node: 1},
			KilledAtUnixMs: killedAt,
			FirstHit:       lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: char},
			Participants:   []lootplan.Participant{{CharacterID: char, FirstActionUnixMs: killedAt - 5000, LastActionUnixMs: killedAt, Damage: 100}},
		}
		d, err := wloot.Freeze(r, e, id.NewSequence(int64(death)*1000+1))
		if err != nil {
			t.Fatalf("%s death %d: freeze: %v", monster, death, err)
		}
		p, err := planner.Plan(d)
		if err != nil {
			t.Fatalf("%s death %d: plan: %v", monster, death, err)
		}
		if len(p.Rolls) == 0 {
			t.Fatalf("%s death %d: plan has no draws", monster, death)
		}
		for _, dr := range p.Drops {
			switch dr.Kind {
			case lootplan.RollEquipment:
				equip++
			case lootplan.RollMaterial:
				mats++
			}
		}
	}
	return equip, mats
}
