package formal

import (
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
