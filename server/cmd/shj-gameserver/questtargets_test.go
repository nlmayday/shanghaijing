package main

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// formalMaps are the formal maps baked once per test binary (baking every
// map took 10-15 s under -race and load; the maps are read-only).
var formalMaps struct {
	once sync.Once
	maps []loadedMap
	err  error
}

// formalQuestRules binds the formal quest rules with the formal maps.
func formalQuestRules(t *testing.T) (quest.Rules, mapLandings) {
	t.Helper()
	p := formalPrepared(t, account.EnvDev)
	formalMaps.once.Do(func() {
		formalMaps.maps, formalMaps.err = loadMaps(filepath.Join("..", "..", "..", "data", "maps"), p.snap)
	})
	if formalMaps.err != nil {
		t.Fatal(formalMaps.err)
	}
	maps := formalMaps.maps
	p.landings = mapLandings{}
	for _, m := range maps {
		p.landings[m.id] = m.input.Map
	}
	r, err := bindQuests(p)
	if err != nil {
		t.Fatal(err)
	}
	return r, p.landings
}

// P2-S07f part 2: objective targets are resolved once at bind from the
// map data. INTERACT: the marker the objective waits for and its position;
// VISIT: the landmark's marker position; KILL: the centre of the spawn pool
// holding the monster nearest the quest giver (MQ103 m102: qingqiu_a_normal,
// the centroid of its 18 points); CHOICE: nothing.
func TestQuestObjectiveTargets(t *testing.T) {
	r, maps := formalQuestRules(t)
	for i, want := range [][2]int64{{57_000, 120_000}, {107_000, 168_000}, {135_000, 126_000}} {
		id := fmt.Sprintf("obj_mq102_trace_%d", i+1)
		got, ok := r.Target(id)
		if !ok || got.MarkerID != fmt.Sprintf("int_qh_mq102_%d", i+1) || got.MapID != "w01" || got.X != want[0] ||
			got.Y != want[1] {
			t.Errorf("%s target %+v %v, want int_qh_mq102_%d at %v", id, got, ok, i+1, want)
		}
	}
	if got, ok := r.Target("obj_mq103_find"); !ok || got.MapID != "w01" || got.X != 70_000 || got.Y != 91_000 ||
		got.MarkerID != "" {
		t.Errorf("obj_mq103_find target %+v %v, want w01 (70000, 91000) without a marker", got, ok)
	}
	w01 := maps["w01"]
	var sx, sy int64
	for i := 1; i <= 18; i++ {
		c, ok := w01.SpawnCircle(fmt.Sprintf("sp_qh_a_%02d", i))
		if !ok {
			t.Fatalf("sp_qh_a_%02d missing", i)
		}
		sx, sy = sx+c.Center.X, sy+c.Center.Y
	}
	if got, ok := r.Target("obj_mq103_kill"); !ok || got.MapID != "w01" || got.X != sx/18 || got.Y != sy/18 ||
		got.MarkerID != "" {
		t.Errorf("obj_mq103_kill target %+v %v, want w01 (%d, %d)", got, ok, sx/18, sy/18)
	}
	for _, id := range []string{"obj_mq101_meet", "obj_mq104_trial", "obj_mq105_dodge"} {
		if got, ok := r.Target(id); ok {
			t.Errorf("%s has a target %+v", id, got)
		}
	}
}

// Without map data (tools that bind the quests alone) INTERACT objectives
// still carry their marker ID, and nothing has a position.
func TestQuestObjectiveTargetsWithoutMaps(t *testing.T) {
	r, err := bindQuests(formalPrepared(t, account.EnvDev))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := r.Target("obj_mq102_trace_1"); !ok || got.MarkerID != "int_qh_mq102_1" || got.MapID != "" {
		t.Errorf("without maps: %+v %v", got, ok)
	}
	if got, ok := r.Target("obj_mq103_kill"); ok {
		t.Errorf("without maps the kill objective has a target %+v", got)
	}
	if got, ok := r.SubmitStand("mq102"); ok {
		t.Errorf("without maps mq102 has a submit stand %+v", got)
	}
}

// P2-S07f 补 (前端 P2-C17): the hand-in NPC's stand is resolved once at
// bind from npc/npcs (map_id, stand_marker_id) and the map markers. MQ102
// is handed in to npc_wl_02 (鹿青崖), standing in the w01 camp at
// (35 m, 42.5 m), not to its giver npc_qh_01. Every configured submit NPC
// of the formal quests is placed.
func TestQuestSubmitStands(t *testing.T) {
	r, _ := formalQuestRules(t)
	want := quest.Stand{NPC: "npc_wl_02", MapID: "w01", X: 35_000, Y: 42_500}
	if got, ok := r.SubmitStand("mq102"); !ok || got != want {
		t.Errorf("mq102 submit stand %+v %v, want %+v", got, ok, want)
	}
	for _, id := range r.QuestIDs() {
		q, _ := r.Quest(id)
		if got, ok := r.SubmitStand(id); q.SubmitNPC != "" && (!ok || got.NPC != q.SubmitNPC || got.MapID == "") {
			t.Errorf("%s (submit %s) stand %+v %v", id, q.SubmitNPC, got, ok)
		}
	}
}
