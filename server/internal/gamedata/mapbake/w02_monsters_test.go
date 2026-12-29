package mapbake

import (
	"path/filepath"
	"testing"

	rgeom "github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// P2-D04: every monster of 黑水泽 (M201–M208, 02_requirements/10§3.2) is
// either placed on w02 where 03_content/10§3.2 places it or, for the cave
// boss prototype M207, deliberately not in the field (cave bosses are
// CAVE-BOSS-* encounters inside the cave maps, P4). Elite points EL-BS-1
// (76,76,8):M204 and EL-BS-2 (164,158,8):M205 and the M206 patrol line are
// opened on spawn groups; every point is walkable, clear of the camp safe
// zone and (elite) inside its ELITE marker circle.
var heishuiMonsters = map[string]bool{
	"m201": true, "m202": true, "m203": true, "m204": true,
	"m205": true, "m206": true, "m207": false, "m208": true,
}

func TestW02MonstersHaveSpawnGroups(t *testing.T) {
	m := mustParse(t, string(readFile(t, filepath.Join("..", "..", "..", "..", "data", "maps", "w02", "map.yaml"))))
	snap := repoSnapshot(t)
	rules := formalRules(t)
	g := newGeom(m)
	circles := map[string]SpawnCircle{}
	for _, c := range m.SpawnCircles {
		circles[c.ID] = c
	}
	routes := map[string]Route{}
	for _, r := range m.Routes {
		routes[r.ID] = r
	}
	markers := map[string]Marker{}
	for _, mk := range m.Markers {
		markers[mk.ID] = mk
	}
	profiles := map[string]bool{}
	for _, r := range snap.Rows("loot/loot_profiles") {
		profiles[r["id"].(string)] = true
	}
	loot := map[string]string{}
	for _, r := range snap.Rows("monster/monster_templates") {
		loot[r["id"].(string)], _ = r["loot_profile_id"].(string)
	}
	for mon, inField := range heishuiMonsters {
		var groups []map[string]any
		for _, r := range snap.Rows("world/spawn_groups") {
			pool, _ := r["monster_pool"].([]any)
			for _, id := range pool {
				if id == mon && r["map_id"] == "w02" {
					groups = append(groups, r)
				}
			}
		}
		if !inField && len(groups) != 0 {
			t.Errorf("%s has no field placement in design, found %d w02 groups", mon, len(groups))
		}
		if inField && len(groups) == 0 {
			t.Errorf("%s: no spawn group on w02", mon)
		}
		if loot[mon] == "" || !profiles[loot[mon]] {
			t.Errorf("%s: loot_profile_id %q is not a loot profile", mon, loot[mon])
		}
		for _, r := range groups {
			id := r["id"].(string)
			pts, _ := r["points"].([]any)
			if route, _ := r["patrol_route_id"].(string); len(pts) == 0 {
				rt, ok := routes[route]
				if !ok || !rt.Enabled {
					t.Errorf("%s/%s: no points and patrol route %q not enabled", mon, id, route)
				}
				for _, p := range rt.Points {
					if !g.standable(p) {
						t.Errorf("%s/%s: route %s vertex %v not standable", mon, id, route, p)
					}
					for _, z := range m.SafeZones {
						if !circleClearOfZone(Circle{C: p}, z.Shape, rules.SpawnSafeGapMM) {
							t.Errorf("%s/%s: route vertex %v inside safe-zone gap of %s", mon, id, p, z.ID)
						}
					}
				}
			}
			for _, p := range pts {
				c, ok := circles[p.(string)]
				if !ok {
					t.Errorf("%s/%s: point %v not on w02", mon, id, p)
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
	// Elite points sit inside their ELITE marker circles, which are enabled.
	for pool, marker := range map[string]string{"heishui_el1_elite": "el_bs_1", "heishui_el2_elite": "el_bs_2"} {
		mk := markers[marker]
		if !mk.Enabled {
			t.Errorf("marker %s is not enabled", marker)
		}
		found := false
		for _, r := range snap.Rows("world/spawn_groups") {
			if r["id"] != pool {
				continue
			}
			found = true
			pts, _ := r["points"].([]any)
			if len(pts) != 3 {
				t.Errorf("%s: %d points, want 3", pool, len(pts))
			}
			for _, p := range pts {
				c := circles[p.(string)].Circle
				if d2 := rgeom.Dist2(c.C, mk.Circle.C); d2 > (mk.Circle.R-c.R)*(mk.Circle.R-c.R) {
					t.Errorf("%s: point %v outside marker %s", pool, p, marker)
				}
			}
		}
		if !found {
			t.Errorf("pool %s missing", pool)
		}
	}
}
