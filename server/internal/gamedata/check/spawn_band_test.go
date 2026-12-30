package check

import (
	"strings"
	"testing"
)

// ISS-371 (总指挥 2026-12-28): the minimap draws each spawn band circle, so
// every fixed spawn point of the band lies inside it with
// WORLD-MAP-RULES-V1/map_rules.spawn_band_point_margin_m to spare (point
// centre to band centre + margin ≤ band radius). A point belongs to the
// band whose ID it extends with _<number> (sp_qh_c_04 → sp_qh_c), the same
// naming the spawn_groups points follow.

func bandMapEdit(text string) string {
	return strings.Replace(text, "spawn_circles:\n", "spawn_circles:\n"+
		"  - {id: band_x, x_m: 10, y_m: 10, radius_m: 8}\n"+
		// 5 m + 2 m margin = 7 m ≤ 8 m.
		"  - {id: band_x_01, x_m: 10, y_m: 15, radius_m: 1}\n"+
		// 6.5 m + 2 m = 8.5 m > 8 m.
		"  - {id: band_x_02, x_m: 16.5, y_m: 10, radius_m: 1}\n", 1)
}

func bandFixture(t *testing.T) *fixture {
	f := newFixture(t).use("world/maps")
	f.paramSet("world", "WORLD-MAP-RULES-V1", map[string]any{
		"map_rules.spawn_circle_safe_zone_gap_m":   map[string]any{"type": "_m", "value": int64(18)},
		"map_rules.blocker_main_loop_gap_m":        map[string]any{"type": "_m", "value": int64(4)},
		"map_rules.tutorial_spawn_safe_zone_gap_m": map[string]any{"type": "_m", "value": int64(3)},
		"map_rules.camp_to_pool_walk_max_ms":       map[string]any{"type": "_ms", "value": int64(35000)},
		"map_rules.pool_to_extraction_walk_max_ms": map[string]any{"type": "_ms", "value": int64(55000)},
		"map_rules.quest_point_aggro_gap_m":        map[string]any{"type": "_m", "value": int64(3)},
		"map_rules.quest_point_normal_node_gap":    map[string]any{"type": "_count", "value": int64(2)},
		"map_rules.spawn_band_point_margin_m":      map[string]any{"type": "_m", "value": int64(2)},
		"map_rules.gate_spawn_gap_m":               map[string]any{"type": "_m", "value": int64(8)},
		"map_rules.elite_boss_safe_zone_gap_m":     map[string]any{"type": "_m", "value": int64(35)},
		"map_rules.elite_spacing_m":                map[string]any{"type": "_m", "value": int64(60)},
		"map_rules.npc_spacing_m":                  map[string]any{"type": "_m", "value": int64(4)},
	})
	return f
}

func runBand(t *testing.T, f *fixture, edit func(string) string) []Finding {
	t.Helper()
	return runMaps(f, mapSet(t, edit), ExtraSpawnBand)
}

func TestSpawnBandPointOutsideFails(t *testing.T) {
	fs := runBand(t, bandFixture(t), bandMapEdit)
	mustFail(t, fs, ExtraSpawnBand, "fx_square", "band_x", "band_x_02", "8.5 m", "8.0 m")
	for _, f := range fs {
		if strings.Contains(f.Message, "band_x_01") {
			t.Fatalf("band_x_01 is inside with margin:\n%s", findingsText(fs))
		}
	}
}

func TestSpawnBandAllInsidePasses(t *testing.T) {
	fs := runBand(t, bandFixture(t), func(s string) string {
		return strings.Replace(bandMapEdit(s), "{id: band_x_02, x_m: 16.5,", "{id: band_x_02, x_m: 16,", 1)
	})
	if len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

// A circle with no <id>_<n> points is not a band; a point whose prefix
// names no circle is not checked here (CFG-X-MAP-REFS and the bake own it).
func TestSpawnBandOnlyNamedBands(t *testing.T) {
	fs := runBand(t, bandFixture(t), func(s string) string {
		return strings.Replace(s, "spawn_circles:\n", "spawn_circles:\n"+
			"  - {id: lone_x, x_m: 10, y_m: 10, radius_m: 1}\n"+
			"  - {id: orphan_x_01, x_m: 19, y_m: 19, radius_m: 1}\n", 1)
	})
	if len(fs) != 0 {
		t.Fatalf("unexpected findings:\n%s", findingsText(fs))
	}
}

func TestSpawnBandNeedsMarginParameter(t *testing.T) {
	f := bandFixture(t)
	delete(f.params["world/params/WORLD-MAP-RULES-V1.yaml"]["params"].(map[string]any), "map_rules.spawn_band_point_margin_m")
	mustFail(t, runBand(t, f, bandMapEdit), ExtraSpawnBand, "map_rules.spawn_band_point_margin_m")
}
