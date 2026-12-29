package mapbake

import (
	"testing"
)

// P2-D04: 青丘五怪 (M103, M105–M108, 02_requirements/10§3.1) must each be
// placed on w01 where design places them: M103 in the B/C normal bands, M105
// on elite point EL-QH-2 (144,172,8), M106 on the rare patrol line, M108 on
// the region boss arena. M107 is a cave-boss prototype (10§3.1 note: cave
// bosses are CAVE-BOSS-* encounters inside the cave maps, P4); design gives it
// no field placement, so it must not have a w01 field group.
var qinqiuFiveMonsters = []string{"m103", "m105", "m106", "m107", "m108"}

func TestW01FiveMonstersHaveSpawnGroups(t *testing.T) {
	m := w01Map(t)
	snap := repoSnapshot(t)
	rules := formalRules(t)
	g := newGeom(m)
	circles := map[string]SpawnCircle{}
	for _, c := range m.SpawnCircles {
		circles[c.ID] = c
	}
	routes := map[string]bool{}
	for _, r := range m.Routes {
		routes[r.ID] = r.Enabled
	}
	profiles := map[string]bool{}
	for _, r := range snap.Rows("loot/loot_profiles") {
		profiles[r["id"].(string)] = true
	}
	loot := map[string]string{}
	for _, r := range snap.Rows("monster/monster_templates") {
		loot[r["id"].(string)], _ = r["loot_profile_id"].(string)
	}
	for _, mon := range qinqiuFiveMonsters {
		var groups []map[string]any
		for _, r := range snap.Rows("world/spawn_groups") {
			if r["map_id"] != "w01" {
				continue
			}
			pool, _ := r["monster_pool"].([]any)
			for _, id := range pool {
				if id == mon {
					groups = append(groups, r)
				}
			}
		}
		if mon == "m107" {
			if len(groups) != 0 {
				t.Errorf("m107 is a cave boss prototype with no field placement, found %d w01 groups", len(groups))
			}
		} else if len(groups) == 0 {
			t.Errorf("%s: no spawn group on w01", mon)
		}
		if loot[mon] == "" || !profiles[loot[mon]] {
			t.Errorf("%s: loot_profile_id %q is not a loot profile", mon, loot[mon])
		}
		for _, r := range groups {
			id := r["id"].(string)
			pts, _ := r["points"].([]any)
			if route, _ := r["patrol_route_id"].(string); len(pts) == 0 && !routes[route] {
				t.Errorf("%s/%s: no points and patrol route %q not enabled", mon, id, route)
			}
			for _, p := range pts {
				c, ok := circles[p.(string)]
				if !ok {
					t.Errorf("%s/%s: point %v not on w01", mon, id, p)
					continue
				}
				if !g.standable(c.Circle.C) {
					t.Errorf("%s/%s: point %s not standable", mon, id, c.ID)
				}
				for _, z := range m.SafeZones {
					if !circleClearOfZone(c.Circle, z.Shape, rules.SpawnSafeGapMM) {
						t.Errorf("%s/%s: point %s inside safe-zone gap of %s", mon, id, c.ID, z.ID)
					}
				}
			}
		}
	}
}
