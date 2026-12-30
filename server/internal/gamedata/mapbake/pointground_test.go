package mapbake

import "testing"

// MAP-POINT-WALKABLE (P2-D05 walkthrough, 总指挥 2026-12-30): player spawn
// and respawn points, enabled spawn circle centres, elite spots, boss
// arenas and NPC stands stand on walkable ground: not in a blocker and not
// on deep water paint (the ground layer is client-only, so the walk grid
// does not see it). The paint order is README §3.1: default, then areas,
// then paths, the later on top.
func TestPointWalkable(t *testing.T) {
	cases := []struct {
		name, ground, obj string
	}{
		{"elite on deep water", "  areas:\n    - {material: deep, polygon: [[48, 48], [52, 48], [52, 52], [48, 52]]}\n", "el_1"},
		{"boss arena on deep water", "  areas:\n    - {material: deep, polygon: [[28, 38], [32, 38], [32, 42], [28, 42]]}\n", "boss_a"},
		{"npc stand on a deep path", "  paths:\n    - {material: deep, width_m: 2, points: [[6, 9], [10, 9]]}\n", "npc_a"},
		{"spawn circle centre on deep water", "  areas:\n    - {material: deep, polygon: [[39, 39], [41, 39], [41, 41], [39, 41]]}\n", "pool_a"},
		{"spawn point on deep water", "  areas:\n    - {material: deep, polygon: [[5, 5], [7, 5], [7, 7], [5, 7]]}\n", "spawn_main"},
		{"respawn point on deep water", "  areas:\n    - {material: deep, polygon: [[7, 3], [9, 3], [9, 5], [7, 5]]}\n", "respawn_camp"},
		{"deep default ground", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			def := "grass"
			if c.obj == "" {
				def = "deep"
			}
			m := mustParse(t, levelMap+"ground:\n  default: "+def+"\n"+c.ground)
			got := map[string]bool{}
			for _, is := range Check(m, levelRules) {
				if is.Check == CheckPointWalkable {
					got[is.Object] = true
				}
			}
			if c.obj == "" {
				if len(got) < 6 {
					t.Fatalf("deep default ground flagged %v, want every point", got)
				}
				return
			}
			if !got[c.obj] || len(got) != 1 {
				t.Fatalf("%s: flagged %v, want only %s", c.name, got, c.obj)
			}
		})
	}
}

// Paint on top wins: a plank path laid over deep water is walkable, and an
// elite spot outside the deep polygon is fine; disabled objects are skipped.
func TestPointWalkablePaintOrder(t *testing.T) {
	ground := "ground:\n  default: grass\n  areas:\n    - {material: deep, polygon: [[45, 45], [55, 45], [55, 55], [45, 55]]}\n" +
		"  paths:\n    - {material: plank, width_m: 3, points: [[44, 50], [56, 50]]}\n"
	m := mustParse(t, levelMap+ground)
	for _, is := range Check(m, levelRules) {
		if is.Check == CheckPointWalkable {
			t.Errorf("unexpected %v", is)
		}
	}
	off := edit(t, levelMap, "id: el_1, marker_type: ELITE, x_m: 50, y_m: 50, radius_m: 3", "id: el_1, marker_type: ELITE, x_m: 50, y_m: 52, radius_m: 3, enabled: false")
	m = mustParse(t, off+"ground:\n  default: grass\n  areas:\n    - {material: deep, polygon: [[45, 45], [55, 45], [55, 55], [45, 55]]}\n")
	for _, is := range Check(m, levelRules) {
		if is.Check == CheckPointWalkable {
			t.Errorf("disabled elite flagged: %v", is)
		}
	}
}
