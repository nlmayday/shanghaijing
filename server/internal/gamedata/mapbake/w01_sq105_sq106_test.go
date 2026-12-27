package mapbake

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P2-D19 (ISS-343): SQ105 and SQ106 on w01. The design gives no
// coordinates for the echo, the weakened yaowei, the 断尾石 carving or
// the three damage sites (03_content/08 §2 only names 断尾石 for the
// echo; the yaowei lives at EL-QH-1, 03_content/10 §3.1).
//
// Personal unit triggers (EVENT markers; the circle radius is
// quest/personal_units.trigger_radius_m), rule by rule, the safety idea of
// SQ102's shrine lamps (ISS-364):
//   - the trigger circle's edge stays outside every spawn point's aggro
//     reach by 5 m (point radius + the largest aggro_m of its pool + 5 m);
//   - SQ106's fight unit (KILL) keeps its whole leave circle that far out
//     too, so the fight never drags the player into another pool;
//   - the trigger circle stays 5 m outside the region boss arena's edge;
//   - the centre is at least 16 m from every elite spot centre (10 §6);
//   - the echo's centre lies within 20 m of 断尾石 (08 §2 断尾石旁);
//   - reachable from the spawn at the game's body radius.
//
// The carving and damage sites follow the side-quest interaction rules of
// P2-D17/D18 (story place within 20 m, 3-8 m off the main loop, clear of
// spawn points, 6 m apart, 8 m off the boss arena edge, 16 m off elite
// centres); the damage sites' story place is the yaowei's trigger.

var w01SideInteracts3 = map[string]string{
	"int_qh_sq105_scar":     "lm_qh_duanwei",
	"int_qh_sq106_damage_1": "ev_qh_sq106_guard",
	"int_qh_sq106_damage_2": "ev_qh_sq106_guard",
	"int_qh_sq106_damage_3": "ev_qh_sq106_guard",
}

// personalUnit is one quest/personal_units row as the test needs it.
type personalUnit struct {
	id, marker, kind string
	trigger, leave   int64 // mm
}

func w01PersonalUnits(t *testing.T) []personalUnit {
	t.Helper()
	var out []personalUnit
	for _, row := range repoSnapshot(t).ActiveRows("quest/personal_units") {
		if row["map_id"] != "w01" {
			continue
		}
		tr, ok1 := mapsrc.MM(row["trigger_radius_m"])
		lv, ok2 := mapsrc.MM(row["leave_radius_m"])
		if !ok1 || !ok2 {
			t.Fatalf("personal unit %v radii %v %v", row["unit_id"], row["trigger_radius_m"], row["leave_radius_m"])
		}
		out = append(out, personalUnit{id: row["unit_id"].(string), marker: row["trigger_marker_id"].(string),
			kind: row["objective_event_type"].(string), trigger: tr, leave: lv})
	}
	return out
}

func TestW01PersonalUnitsClearOfDanger(t *testing.T) {
	m := w01Map(t)
	marks := map[string]Marker{}
	for _, mk := range m.Markers {
		marks[mk.ID] = mk
	}
	reach := reachOf(t, m)
	units := w01PersonalUnits(t)
	want := map[string]bool{"ev_qh_sq105_echo": true, "ev_qh_sq106_guard": true}
	for _, u := range units {
		delete(want, u.marker)
	}
	if len(want) != 0 {
		t.Errorf("no w01 personal unit on %v (units %+v)", want, units)
	}
	boss := marks["boss_qh"]
	for _, u := range units {
		mk, ok := marks[u.marker]
		if !ok || mk.Type != "EVENT" || !mk.Enabled {
			t.Errorf("%s: trigger %s %+v (found %v), want an enabled EVENT marker", u.id, u.marker, mk, ok)
			continue
		}
		c := mk.Circle.C
		t.Run(u.id+"/spawn_aggro", func(t *testing.T) {
			r := u.trigger
			if u.kind == "KILL" {
				r = u.leave
			}
			for _, sc := range m.SpawnCircles {
				rr, ok := reach[sc.ID]
				if ok && ptDist(c, sc.Circle.C) < rr+dangerMarginMM+r {
					t.Errorf("%s: %d mm from spawn point %s, want ≥ %d (circle %d + reach %d + margin %d)", u.id,
						ptDist(c, sc.Circle.C), sc.ID, rr+dangerMarginMM+r, r, rr, dangerMarginMM)
				}
			}
		})
		t.Run(u.id+"/boss_arena", func(t *testing.T) {
			if d := ptDist(c, boss.Circle.C) - boss.Circle.R - u.trigger; d < dangerMarginMM {
				t.Errorf("%s: trigger edge %d mm outside the boss arena edge, want ≥ %d", u.id, d, dangerMarginMM)
			}
		})
		t.Run(u.id+"/elite", func(t *testing.T) {
			for _, e := range []string{"el_qh_1", "el_qh_2"} {
				if ptDist(c, marks[e].Circle.C) < eliteCentreGapM {
					t.Errorf("%s: within 16 m of elite spot %s", u.id, e)
				}
			}
		})
	}
	if echo, ok := marks["ev_qh_sq105_echo"]; ok && ptDist(echo.Circle.C, marks["lm_qh_duanwei"].Circle.C) > interactStoryMaxMM {
		t.Errorf("ev_qh_sq105_echo: %d mm from 断尾石, want ≤ %d", ptDist(echo.Circle.C, marks["lm_qh_duanwei"].Circle.C),
			interactStoryMaxMM)
	}
}

func TestW01SideQuestInteractPoints3(t *testing.T) {
	m := w01Map(t)
	marks := map[string]Marker{}
	for _, mk := range m.Markers {
		marks[mk.ID] = mk
	}
	for id, story := range w01SideInteracts3 {
		mk, ok := marks[id]
		if !ok || mk.Type != "INTERACT" || !mk.Enabled {
			t.Errorf("%s: %+v (found %v), want an enabled INTERACT marker", id, mk, ok)
			continue
		}
		checkInteractPlace(t, m, mk, marks[story])
		for _, other := range m.Markers {
			if other.Type == "INTERACT" && other.ID != id && ptDist(mk.Circle.C, other.Circle.C) < interactApartMM {
				t.Errorf("%s: %d mm from interaction point %s", id, ptDist(mk.Circle.C, other.Circle.C), other.ID)
			}
		}
		if b := marks["boss_qh"]; ptDist(mk.Circle.C, b.Circle.C) < b.Circle.R+bossGapMM {
			t.Errorf("%s: %d mm from the boss arena centre", id, ptDist(mk.Circle.C, b.Circle.C))
		}
		for _, e := range []string{"el_qh_1", "el_qh_2"} {
			if ptDist(mk.Circle.C, marks[e].Circle.C) < eliteCentreGapM {
				t.Errorf("%s: within 16 m of elite spot %s", id, e)
			}
		}
	}
}

func TestW01SideQuestPoints3Reachable(t *testing.T) {
	m := solidMap(t, "w01")
	g := newBodyGrid(m, bodyRadiusMM(t))
	seen := g.flood(t, mpt(m.SpawnPoints[0].Circle.C))
	want := map[string]bool{"ev_qh_sq105_echo": true, "ev_qh_sq106_guard": true}
	for id := range w01SideInteracts3 {
		want[id] = true
	}
	var targets []reachTarget
	for _, mk := range m.Markers {
		if want[mk.ID] {
			targets = append(targets, reachTarget{mk.ID, mpt(mk.Circle.C), max(metres(mk.Circle.R), targetTolM)})
		}
	}
	if len(targets) != len(want) {
		t.Errorf("%d of %d SQ105/SQ106 points on w01", len(targets), len(want))
	}
	checkReach(t, "w01", g, seen, targets)
}
