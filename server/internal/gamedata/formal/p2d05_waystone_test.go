package formal

import (
	"slices"
	"testing"
)

// P2-D05 follow-up (ISS-327): the 青丘驿 waystone lm_qh_waystone (w01 marker
// enabled by P2-D05) is a camp waystone in world/landmarks; routes into 青丘
// need it activated first like every other camp (02_requirements/24§6.1);
// the forced tutorial's first step walks to it (02_requirements/14§7.2).
func TestP2D05QingqiuWaystone(t *testing.T) {
	lm, ok := byKey(t, table(t, "world/landmarks"), "id")["lm_qh_waystone"]
	if !ok {
		t.Fatal("world/landmarks has no lm_qh_waystone")
	}
	if lm["is_waystone"] != true || str(lm["map_id"]) != "w01" || str(lm["marker_id"]) != "lm_qh_waystone" {
		t.Errorf("lm_qh_waystone row %v: want a w01 waystone on marker lm_qh_waystone", lm)
	}
	for _, r := range table(t, "npc/transport") {
		if str(r["destination"]) != "w01" {
			continue
		}
		if r["discovery_required"] != true || str(r["requires_landmark_id"]) != "lm_qh_waystone" {
			t.Errorf("route %s into 青丘: discovery_required %v, requires_landmark_id %q; want true, lm_qh_waystone",
				str(r["id"]), r["discovery_required"], str(r["requires_landmark_id"]))
		}
	}
	step, ok := byKey(t, table(t, "quest/tutorial_steps"), "id")["tut_forced_move"]
	if !ok {
		t.Fatal("no tut_forced_move")
	}
	if got := strs(step["world_marker_ids"]); !slices.Equal(got, []string{"lm_qh_waystone"}) {
		t.Errorf("tut_forced_move world_marker_ids %v, want [lm_qh_waystone]", got)
	}
}
