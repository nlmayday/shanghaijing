package mapbake

import "testing"

// P2-D17 (ISS-343): the interaction points of side quests SQ103 and SQ104
// on w01 follow the chapter-1 placement rules (ISS-333⑧: near the story
// place, 3-8 m off the nearest main loop, clear of fixed spawn points and
// spawn band centres), stay apart from every other interaction point and
// are reachable from the spawn at the game's body radius.

// interactApartMM keeps two interaction points far enough apart that one
// interaction never sits inside another's circle.
const interactApartMM = 6000

var w01SideInteracts = map[string]string{
	// SQ103 三页信纸：沿驿路草谷环路散落，故事点取最近的叙事点或驿路口。
	"int_qh_sq103_letter_1": "int_qh_sq103_letter_1",
	"int_qh_sq103_letter_2": "int_qh_sq103_letter_2",
	"int_qh_sq103_letter_3": "np_qh_1",
	// SQ103 送信点：月祠界碑 NP-QH-2（03_content/10§3.1）。
	"int_qh_sq103_stele": "np_qh_2",
	// SQ104 狐火三点：狐火迁徙三点（静态，不做迁徙事件）。
	"int_qh_sq104_fox_1": "ev_qh_foxfire_1",
	"int_qh_sq104_fox_2": "ev_qh_foxfire_2",
	"int_qh_sq104_fox_3": "ev_qh_foxfire_3",
	// SQ104 标出兽道：狐火林。
	"int_qh_sq104_trail": "lm_qh_huohuolin",
}

func TestW01SideQuestInteractPoints(t *testing.T) {
	m := w01Map(t)
	marks := map[string]Marker{}
	for _, mk := range m.Markers {
		marks[mk.ID] = mk
	}
	for id, story := range w01SideInteracts {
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
	}
}

func TestW01SideQuestInteractPointsReachable(t *testing.T) {
	m := solidMap(t, "w01")
	g := newBodyGrid(m, bodyRadiusMM(t))
	seen := g.flood(t, mpt(m.SpawnPoints[0].Circle.C))
	var targets []reachTarget
	for _, mk := range m.Markers {
		if _, ok := w01SideInteracts[mk.ID]; ok {
			targets = append(targets, reachTarget{mk.ID, mpt(mk.Circle.C), max(metres(mk.Circle.R), targetTolM)})
		}
	}
	if len(targets) != len(w01SideInteracts) {
		t.Errorf("%d of %d side-quest interaction points on w01", len(targets), len(w01SideInteracts))
	}
	checkReach(t, "w01", g, seen, targets)
}
