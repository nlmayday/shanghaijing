package mapbake

import (
	"strings"
	"testing"
)

// Footprint objects (landmarks, tribulation platforms; not boss arenas, ISS-337⑥) keep
// play space free (docs/architecture/world-projection.md §4): an enabled
// footprint does not overlap a spawn circle, an extraction channel circle,
// an NPC stand, a spawn or respawn point, nor another footprint. A failure
// names both objects.

// footprintIssue finds a footprint issue naming both objects.
func footprintIssue(is []Issue, a, b string) bool {
	for _, i := range is {
		if i.Check == CheckFootprint && ((i.Object == a && strings.Contains(i.Message, b)) || (i.Object == b && strings.Contains(i.Message, a))) {
			return true
		}
	}
	return false
}

func TestFootprintOverlaps(t *testing.T) {
	const extract = "  - {id: extract_n, marker_type: EXTRACTION, x_m: 30, y_m: 55, radius_m: 1.5}\n"
	cases := []struct {
		name, add string
		a, b      string // "" when no issue is expected
	}{
		{"landmark on a pool", "  - {id: lm_a, marker_type: LANDMARK, x_m: 46, y_m: 40, radius_m: 4}\n", "lm_a", "pool_a"},
		{"tribulation on an extraction circle", "  - {id: dj_a, marker_type: TRIBULATION, x_m: 33, y_m: 55, radius_m: 2}\n", "dj_a", "extract_n"},
		{"boss arena is no footprint (ISS-337⑥)", "  - {id: boss_a, marker_type: BOSS_ARENA, x_m: 8, y_m: 7, radius_m: 2.5}\n", "", ""},
		{"landmark on the spawn point", "  - {id: lm_a, marker_type: LANDMARK, x_m: 6, y_m: 8, radius_m: 1.5}\n", "lm_a", "spawn_main"},
		{"landmark on an NPC stand", "  - {id: npc_a, marker_type: NPC, x_m: 50, y_m: 20, radius_m: 1}\n  - {id: lm_a, marker_type: LANDMARK, x_m: 50, y_m: 22, radius_m: 1.5}\n", "lm_a", "npc_a"},
		{"two landmarks", "  - {id: lm_a, marker_type: LANDMARK, x_m: 50, y_m: 20, radius_m: 3}\n  - {id: lm_b, marker_type: LANDMARK, x_m: 54, y_m: 20, radius_m: 3}\n", "lm_a", "lm_b"},
		{"landmark on a tribulation platform", "  - {id: lm_a, marker_type: LANDMARK, x_m: 50, y_m: 20, radius_m: 3}\n  - {id: dj_a, marker_type: TRIBULATION, x_m: 50, y_m: 21, radius_m: 5}\n", "lm_a", "dj_a"},
		{"touching is not overlapping", "  - {id: lm_a, marker_type: LANDMARK, x_m: 47, y_m: 40, radius_m: 4}\n", "", ""},
		{"disabled landmark skipped", "  - {id: lm_a, marker_type: LANDMARK, x_m: 46, y_m: 40, radius_m: 4, enabled: false}\n", "", ""},
		{"disabled pool skipped", "  - {id: lm_a, marker_type: LANDMARK, x_m: 35, y_m: 15, radius_m: 2}\n", "", ""},
		{"elite point is no footprint", "  - {id: el_a, marker_type: ELITE, x_m: 46, y_m: 40, radius_m: 4}\n", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := edit(t, baseMap, extract, extract+c.add)
			is := Check(mustParse(t, src), Rules{})
			if c.a == "" {
				for _, i := range is {
					if i.Check == CheckFootprint {
						t.Fatalf("unexpected footprint issue %v", i)
					}
				}
				return
			}
			if !footprintIssue(is, c.a, c.b) {
				t.Fatalf("want MAP-FOOTPRINT naming %s and %s, got %v", c.a, c.b, is)
			}
		})
	}
}
