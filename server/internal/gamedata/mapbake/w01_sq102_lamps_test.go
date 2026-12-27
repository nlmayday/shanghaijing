package mapbake

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P2-D18 (ISS-364, controller 2026-12-28): SQ102's lamp base and four
// lamps stand on the side of the old shrine 月照古祠 facing away from the
// region boss arena and SP-QH-C. Each point, rule by rule:
//   - within 25 m of lm_qh_guci (the one allowance of this group; every
//     other interaction point keeps the 20 m of ISS-333⑧);
//   - 3-8 m off the nearest main loop;
//   - at least 6 m from every other interaction point (MQ106 included);
//   - outside every spawn point's aggro reach by 5 m: point radius plus
//     the largest aggro_m of its pool plus 5 m (the margin used when the
//     training spot was moved, 2026-12-26);
//   - at least 5 m outside the region boss arena's edge.

var sq102ShrineGroup = []string{"int_qh_sq102_base", "int_qh_sq102_lamp_1", "int_qh_sq102_lamp_2",
	"int_qh_sq102_lamp_3", "int_qh_sq102_lamp_4"}

const (
	sq102ShrineStoryMaxMM = 25_000
	dangerMarginMM        = 5_000
)

// reachOf is each w01 spawn circle's aggro reach in mm: its radius plus
// the largest aggro_m of the monsters its spawn groups may place there.
func reachOf(t *testing.T, m *Map) map[string]int64 {
	t.Helper()
	snap := repoSnapshot(t)
	aggro := map[string]int64{}
	for _, row := range snap.ActiveRows("monster/monster_templates") {
		mm, ok := mapsrc.MM(row["aggro_m"])
		if !ok {
			t.Fatalf("monster %v aggro_m %v", row["id"], row["aggro_m"])
		}
		aggro[row["id"].(string)] = mm
	}
	most := map[string]int64{}
	for _, row := range snap.ActiveRows("world/spawn_groups") {
		if row["map_id"] != "w01" {
			continue
		}
		var a int64
		for _, mon := range row["monster_pool"].([]any) {
			a = max(a, aggro[mon.(string)])
		}
		pts, _ := row["points"].([]any)
		for _, p := range pts {
			most[p.(string)] = max(most[p.(string)], a)
		}
	}
	out := map[string]int64{}
	for _, sc := range m.SpawnCircles {
		if a, ok := most[sc.ID]; ok {
			out[sc.ID] = sc.Circle.R + a
		}
	}
	if len(out) == 0 {
		t.Fatal("no w01 spawn point has a spawn group")
	}
	return out
}

func TestW01SQ102ShrineLampsClearOfDanger(t *testing.T) {
	m := w01Map(t)
	marks := map[string]Marker{}
	for _, mk := range m.Markers {
		marks[mk.ID] = mk
	}
	reach := reachOf(t, m)
	shrine, boss := marks["lm_qh_guci"], marks["boss_qh"]
	for _, id := range sq102ShrineGroup {
		mk, ok := marks[id]
		if !ok || mk.Type != "INTERACT" || !mk.Enabled {
			t.Errorf("%s: %+v (found %v), want an enabled INTERACT marker", id, mk, ok)
			continue
		}
		c := mk.Circle.C
		t.Run(id+"/story", func(t *testing.T) {
			if d := ptDist(c, shrine.Circle.C); d > sq102ShrineStoryMaxMM {
				t.Errorf("%s: %d mm from lm_qh_guci, want ≤ %d", id, d, sq102ShrineStoryMaxMM)
			}
		})
		t.Run(id+"/main_loop", func(t *testing.T) {
			if d := nearestMainLoop(m, c); d < interactRouteMinMM || d > interactRouteMaxMM {
				t.Errorf("%s: %d mm from the main loop, want %d-%d", id, d, interactRouteMinMM, interactRouteMaxMM)
			}
		})
		t.Run(id+"/apart", func(t *testing.T) {
			for _, o := range m.Markers {
				if o.Type == "INTERACT" && o.ID != id && ptDist(c, o.Circle.C) < interactApartMM {
					t.Errorf("%s: %d mm from interaction point %s, want ≥ %d", id, ptDist(c, o.Circle.C), o.ID, interactApartMM)
				}
			}
		})
		t.Run(id+"/spawn_aggro", func(t *testing.T) {
			for _, sc := range m.SpawnCircles {
				r, ok := reach[sc.ID]
				if ok && ptDist(c, sc.Circle.C) < r+dangerMarginMM {
					t.Errorf("%s: %d mm from spawn point %s, want ≥ %d (radius + aggro %d + margin %d)", id,
						ptDist(c, sc.Circle.C), sc.ID, r+dangerMarginMM, r, dangerMarginMM)
				}
			}
		})
		t.Run(id+"/boss_arena", func(t *testing.T) {
			if d := ptDist(c, boss.Circle.C) - boss.Circle.R; d < dangerMarginMM {
				t.Errorf("%s: %d mm outside the boss arena edge, want ≥ %d", id, d, dangerMarginMM)
			}
		})
	}
}

// The 25 m allowance belongs to SQ102's shrine group only: every other
// side-quest and chapter-1 interaction point keeps 20 m from its story
// place (checkInteractPlace, interactStoryMaxMM).
func TestW01StoryAllowanceOnlyForSQ102Shrine(t *testing.T) {
	if interactStoryMaxMM != 20_000 {
		t.Errorf("interactStoryMaxMM %d, want the default 20 m", interactStoryMaxMM)
	}
	shrine := map[string]bool{}
	for _, id := range sq102ShrineGroup {
		shrine[id] = true
		if w01SideInteracts2[id] != "lm_qh_guci" {
			t.Errorf("%s: story place %q, want lm_qh_guci", id, w01SideInteracts2[id])
		}
	}
	n := 0
	for id := range w01SideInteracts2 {
		if shrine[id] {
			n++
		}
	}
	if n != len(sq102ShrineGroup) {
		t.Errorf("%d of %d shrine points in the side-quest list", n, len(sq102ShrineGroup))
	}
}
