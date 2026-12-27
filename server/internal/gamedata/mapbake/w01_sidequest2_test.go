package mapbake

import (
	"slices"
	"testing"
)

// P2-D18 (ISS-343): the interaction points of side quests SQ102 and SQ107
// on w01 follow the placement rules of P2-D17 (ISS-333⑧: near the story
// place, 3-8 m off the nearest main loop, clear of fixed spawn points and
// spawn band centres, apart from every other interaction point, reachable
// from the spawn) and 03_content/10 §6 (8 m off the region boss arena's
// edge, 16 m off elite spot centres). The design gives no coordinates for
// them.

// bossGapMM is 03_content/10 §6: task interaction points at least 8 m
// from the boss arena's edge.
const (
	bossGapMM       = 8000
	eliteCentreGapM = 16000
)

var w01SideInteracts2 = map[string]string{
	// SQ102 松脂 ×3：M102 所在的普通带 SP-QH-A 外沿（故事点即其本身，另查离带心距离）。
	"int_qh_sq102_resin_1": "int_qh_sq102_resin_1",
	"int_qh_sq102_resin_2": "int_qh_sq102_resin_2",
	"int_qh_sq102_resin_3": "int_qh_sq102_resin_3",
	// SQ102 灯座与四盏祠灯：月照古祠。
	"int_qh_sq102_base":   "lm_qh_guci",
	"int_qh_sq102_lamp_1": "lm_qh_guci",
	"int_qh_sq102_lamp_2": "lm_qh_guci",
	"int_qh_sq102_lamp_3": "lm_qh_guci",
	"int_qh_sq102_lamp_4": "lm_qh_guci",
	// SQ107 水面月影、三面铜镜、侧室旧路标：断尾石。
	"int_qh_sq107_pool":     "lm_qh_duanwei",
	"int_qh_sq107_mirror_1": "lm_qh_duanwei",
	"int_qh_sq107_mirror_2": "lm_qh_duanwei",
	"int_qh_sq107_mirror_3": "lm_qh_duanwei",
	"int_qh_sq107_waymark":  "lm_qh_duanwei",
}

// resinBandMM: the resin points lie within the M102 band's radius plus 8 m.
const resinBandExtraMM = 8000

func TestW01SideQuestInteractPoints2(t *testing.T) {
	m := w01Map(t)
	marks := map[string]Marker{}
	for _, mk := range m.Markers {
		marks[mk.ID] = mk
	}
	var band Circle
	for _, sc := range m.SpawnCircles {
		if sc.ID == "sp_qh_a" {
			band = sc.Circle
		}
	}
	for id, story := range w01SideInteracts2 {
		mk, ok := marks[id]
		if !ok || mk.Type != "INTERACT" || !mk.Enabled {
			t.Errorf("%s: %+v (found %v), want an enabled INTERACT marker", id, mk, ok)
			continue
		}
		storyMax := int64(interactStoryMaxMM)
		if slices.Contains(sq102ShrineGroup, id) {
			storyMax = sq102ShrineStoryMaxMM
		}
		checkInteractPlaceWithin(t, m, mk, marks[story], storyMax)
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
		if story == id && ptDist(mk.Circle.C, band.C) > band.R+resinBandExtraMM {
			t.Errorf("%s: %d mm from the M102 band sp_qh_a", id, ptDist(mk.Circle.C, band.C))
		}
	}
}

func TestW01SideQuestInteractPoints2Reachable(t *testing.T) {
	m := solidMap(t, "w01")
	g := newBodyGrid(m, bodyRadiusMM(t))
	seen := g.flood(t, mpt(m.SpawnPoints[0].Circle.C))
	var targets []reachTarget
	for _, mk := range m.Markers {
		if _, ok := w01SideInteracts2[mk.ID]; ok {
			targets = append(targets, reachTarget{mk.ID, mpt(mk.Circle.C), max(metres(mk.Circle.R), targetTolM)})
		}
	}
	if len(targets) != len(w01SideInteracts2) {
		t.Errorf("%d of %d side-quest points on w01", len(targets), len(w01SideInteracts2))
	}
	checkReach(t, "w01", g, seen, targets)
}
