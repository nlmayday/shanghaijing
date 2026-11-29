//go:build !race

// The walk fixtures are a 300 m square (360 000 grid cells); they run in the
// non-race step (make check-go-norace) only.

package mapbake

import (
	"strings"
	"testing"
)

// 02_requirements/09§3.1 walking-time limits as bake rules, read from
// WORLD-MAP-RULES-V1 (limits) and CLASS-BASE-STATS-V1 (walking speed). The
// fixture is a 300 m square so the formal limits can be exceeded.
const walkMap = `map_id: fixture_walk
format_version: 1
navmesh_version: 1
sources: [x]
size_m: {x_m: 300, y_m: 300}
blockers: []
safe_zones:
  - {id: safe_camp, polygon: [[2, 2], [22, 2], [22, 22], [2, 22]], projectile_rule: VOID_ON_ENTER, summon_rule: VOID_ON_ENTER, enter_exit_notice_key: loc.a}
spawn_points:
  - {id: spawn_main, x_m: 10, y_m: 10, radius_m: 1, rotation_deg: 0}
respawn_points:
  - {id: respawn_camp, x_m: 12, y_m: 8, radius_m: 1, rotation_deg: 0}
spawn_circles:
  - {id: pool_a, x_m: 100, y_m: 100, radius_m: 3}
routes: []
markers:
  - {id: extract_a, marker_type: EXTRACTION, x_m: 100, y_m: 130, radius_m: 2}
`

func TestWalkRules(t *testing.T) {
	rules := formalRules(t)
	cases := []struct {
		name     string
		from, to string
		check    string // "" for a clean map
		obj      string
	}{
		{"clean", "", "", "", ""},
		{"camp to pool too far", "pool_a, x_m: 100, y_m: 100", "pool_a, x_m: 250, y_m: 250", CheckCampWalk, "spawn_main"},
		{"pool to extraction too far", "extract_a, marker_type: EXTRACTION, x_m: 100, y_m: 130", "extract_a, marker_type: EXTRACTION, x_m: 290, y_m: 290", CheckExtractWalk, "pool_a"},
		// DEC-2026-111④: disabled objects skip distance checks; with no
		// enabled extraction point the rule has nothing to measure.
		{"disabled extraction skipped", "x_m: 100, y_m: 130, radius_m: 2}", "x_m: 290, y_m: 290, radius_m: 2, enabled: false}", "", ""},
		{"disabled pool skipped", "pool_a, x_m: 100, y_m: 100, radius_m: 3}", "pool_a, x_m: 250, y_m: 250, radius_m: 3, enabled: false}", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := mustParse(t, edit(t, walkMap, c.from, c.to))
			is := Check(m, rules)
			if c.check == "" {
				if len(is) != 0 {
					t.Fatalf("issues: %v", is)
				}
				return
			}
			if !hasIssue(is, c.check, c.obj) {
				t.Fatalf("want %s on %s, got %v", c.check, c.obj, is)
			}
			if off := Check(m, Rules{}); len(off) != 0 {
				t.Errorf("walk rules not switched off with the distance rules: %v", off)
			}
		})
	}
}

func TestWalkRuleMessageNamesTarget(t *testing.T) {
	m := mustParse(t, edit(t, walkMap, "x_m: 100, y_m: 130", "x_m: 290, y_m: 290"))
	for _, i := range Check(m, formalRules(t)) {
		if i.Check == CheckExtractWalk && !strings.Contains(i.Message, "extract_a") {
			t.Errorf("message does not name the nearest extraction point: %s", i)
		}
	}
}
