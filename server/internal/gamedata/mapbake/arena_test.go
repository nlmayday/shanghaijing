package mapbake

import (
	"strings"
	"testing"
)

// ISS-337⑥ (总指挥 2026-12-26): a boss arena (BOSS_ARENA) is a fight area,
// not a building body: it is no footprint, so the boss spawn circles that
// stand inside it are valid. The w01 and w02 arenas are enabled.

// An enabled arena over spawn circles, the respawn point and a landmark
// raises no footprint issue.
func TestBossArenaIsNoFootprint(t *testing.T) {
	const extract = "  - {id: extract_n, marker_type: EXTRACTION, x_m: 30, y_m: 55, radius_m: 1.5}\n"
	for _, add := range []string{
		"  - {id: boss_a, marker_type: BOSS_ARENA, x_m: 8, y_m: 7, radius_m: 2.5}\n",  // on the respawn point
		"  - {id: boss_a, marker_type: BOSS_ARENA, x_m: 46, y_m: 40, radius_m: 14}\n", // around a pool
	} {
		src := edit(t, baseMap, extract, extract+add)
		for _, i := range Check(mustParse(t, src), Rules{}) {
			if i.Check == CheckFootprint {
				t.Fatalf("%s: footprint issue %v", strings.TrimSpace(add), i)
			}
		}
	}
	if footprintMarkers["BOSS_ARENA"] {
		t.Fatal("BOSS_ARENA is listed as a footprint marker")
	}
}

// The w01 and w02 arenas are enabled BOSS_ARENA markers; each region boss
// spawn circle is enabled and lies inside its arena; the maps bake.
func TestRegionBossArenasEnabled(t *testing.T) {
	for _, c := range []struct {
		mapID, arena string
		circles      []string
	}{
		{"w01", "boss_qh", []string{"sc_boss_qh_a", "sc_boss_qh_b", "sc_boss_qh_c"}},
		{"w02", "boss_bs", []string{"sc_boss_bs_a", "sc_boss_bs_b", "sc_boss_bs_c"}},
	} {
		b := bakeRepoMap(t, c.mapID)
		var arena *bakedCircle
		for i := range b.Markers {
			if b.Markers[i].ID == c.arena {
				arena = &b.Markers[i]
			}
		}
		if arena == nil || arena.Type != "BOSS_ARENA" || !arena.Enabled {
			t.Fatalf("%s: arena %+v, want an enabled BOSS_ARENA", c.mapID, arena)
		}
		found := 0
		for _, sc := range b.SpawnCircles {
			for _, id := range c.circles {
				if sc.ID != id {
					continue
				}
				found++
				dx, dy := sc.X-arena.X, sc.Y-arena.Y
				if !sc.Enabled || dx*dx+dy*dy > arena.R*arena.R {
					t.Errorf("%s: boss circle %+v not enabled inside %s", c.mapID, sc, c.arena)
				}
			}
		}
		if found != len(c.circles) {
			t.Errorf("%s: %d of the boss circles %v baked", c.mapID, found, c.circles)
		}
	}
}
