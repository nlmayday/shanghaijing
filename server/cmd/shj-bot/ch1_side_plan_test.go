package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// exampleRows reads the rows of a schema example table (data/schema/quest/
// examples), the structure samples the personal unit and observation
// tests bind (they are not formal data).
func exampleRows(t *testing.T, name string) []gamedata.Row {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "schema", "quest", "examples", name+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []map[string]any `yaml:"rows"`
	}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		t.Fatal(err)
	}
	out := make([]gamedata.Row, 0, len(doc.Rows))
	for _, r := range doc.Rows {
		out = append(out, gamedata.Row{File: name, Data: r})
	}
	return out
}

func marker(id string, x, y, r int64) mapdata.Marker {
	return mapdata.Marker{ID: id, Center: geom.Pt{X: x, Y: y}, RadiusMM: r, Enabled: true}
}

// testSideData is the test chain plus side quests of every objective kind
// (made-up IDs; the personal unit and observation rows are the schema
// examples, bound as on a map named w01).
func testSideData(t *testing.T) *ch1Data {
	t.Helper()
	d := testCh1Data()
	d.markers = map[string]mapdata.Marker{}
	for _, mk := range []mapdata.Marker{marker("m1", 11000, 0, 1500), marker("m2", 12000, 0, 1500), marker("m3", 13000, 0, 1500),
		marker("ev_example_guard_den", 50000, 50000, 500), marker("ev_example_tail_stone", 60000, 60000, 500)} {
		d.markers[mk.ID] = mk
	}
	for id, o := range map[string]ch1Objective{
		"o_s_touch":   {kind: objInteract},
		"o_s_group":   {kind: objMechanic, mechanic: "mech_g"},
		"o_s_pu_kill": {kind: objKill, monsters: []string{"qq_example_weak_guard"}},
		"o_s_watch":   {kind: objMechanic, mechanic: "mech_example_watch_echo"},
		"o_s_escort":  {kind: objMechanic, mechanic: "mech_esc"},
		"o_s_faction": {kind: objChoice, dialogue: "dlg_f"},
		"o_s_odd":     {kind: "DEFEND"},
	} {
		d.objectives[id] = o
	}
	rows := map[string][]gamedata.Row{
		"quest/personal_units": exampleRows(t, "personal_units"),
		"quest/observations":   exampleRows(t, "observations"),
	}
	bindSideData(d, func(table string) []gamedata.Row { return rows[table] }, "w01")
	d.groups = map[string]ch1Group{"mech_g": {id: "g1", markers: []string{"m1", "m2", "m3"}}}
	d.escortMech = map[string]bool{"mech_esc": true}
	d.speakers = map[string]string{"dlg_f": "npc_b"}
	d.landmarks = map[string]ch1Landmark{"lm_trig": {center: geom.Pt{X: 30000, Y: 30000}, radiusMm: 8000},
		"lm_pre": {center: geom.Pt{X: 40000, Y: 40000}, radiusMm: 8000}}
	return d
}

func sideQuest(id string, objs ...string) ch1Side {
	return ch1Side{id: id, acceptNPC: "npc_a", submitNPC: "npc_a", prereqs: []string{"qa"}, objectives: objs}
}

// gatedView is qa done, node 1: qb (node 2) is behind its realm gate.
func gatedView(d *ch1Data) ch1View {
	return ch1View{data: d, node: 1, done: map[string]bool{"qa": true}, skip: map[string]bool{}, visited: map[string]bool{}, groups: map[string][]string{}}
}

func activeSide(id string, objs ...*pb.QuestObjective) *pb.QuestTrack {
	return &pb.QuestTrack{QuestId: id, Kind: pb.QuestKind_QUEST_KIND_SIDE, State: pb.QuestState_QUEST_STATE_ACTIVE, Objectives: objs}
}

func wantSide(t *testing.T, got ch1Step, kind stepKind, quest string) {
	t.Helper()
	if got.kind != kind || got.quest != quest || !got.side || !got.gate || got.phase != "pre:qb" || got.needNode != 2 {
		t.Fatalf("want gate side step %v %s (phase pre:qb, node 2), got %+v", kind, quest, got)
	}
}

// At a gate the bot accepts an available side quest at its NPC before
// grinding; with none available (prerequisite missing, refused by the
// server, unsupported objectives) it grinds as before.
func TestPlanGateTakesSideQuestFirst(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sa", "o_s_touch")}
	got := planCh1(gatedView(d))
	wantSide(t, got, stepTalk, "sa")
	if got.npc != "npc_a" || got.pos != (geom.Pt{X: 1000, Y: 2000}) {
		t.Fatalf("accept at npc_a: %+v", got)
	}
	v := gatedView(d)
	v.skip["sa"] = true
	if got := planCh1(v); got.kind != stepGrind {
		t.Fatalf("server refused sa: want grind, got %+v", got)
	}
	d.side = []ch1Side{{id: "sb", acceptNPC: "npc_a", prereqs: []string{"qb"}, objectives: []string{"o_s_touch"}}}
	if got := planCh1(gatedView(d)); got.kind != stepGrind {
		t.Fatalf("prerequisite not done: want grind, got %+v", got)
	}
	d.side = []ch1Side{{id: "sn", acceptNPC: "npc_a", requiredNode: 3, objectives: []string{"o_s_touch"}}}
	if got := planCh1(gatedView(d)); got.kind != stepGrind {
		t.Fatalf("side node not reached: want grind, got %+v", got)
	}
}

// Escorts (and any objective kind the bot cannot do) skip the side quest.
func TestPlanSkipsUnsupportedSideQuests(t *testing.T) {
	d := testSideData(t)
	for _, obj := range []string{"o_s_escort", "o_s_odd", "o_missing"} {
		d.side = []ch1Side{sideQuest("se", "o_s_touch", obj)}
		if got := planCh1(gatedView(d)); got.kind != stepGrind {
			t.Fatalf("%s: want grind, got %+v", obj, got)
		}
	}
}

// Outside a gate the main chain comes first, even with a side quest
// active; once the chain is done the run finishes.
func TestPlanMainChainFirstOutsideGates(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sa", "o_s_touch")}
	v := gatedView(d)
	v.node = 2
	v.quests = []*pb.QuestTrack{activeSide("sa", objective("o_s_touch", false, &pb.Vec2{XMm: 7000, YMm: 7000}))}
	got := planCh1(v)
	if got.kind != stepTalk || got.quest != "qb" || got.side {
		t.Fatalf("gate open: accept qb first, got %+v", got)
	}
	v.done["qb"] = true
	if got := planCh1(v); got.kind != stepFinished {
		t.Fatalf("chain done with a side quest active: want finished, got %+v", got)
	}
}

// An accepted side quest is worked on at the gate (as gate time) before
// grinding.
func TestPlanGateWorksActiveSideQuest(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sa", "o_s_touch")}
	v := gatedView(d)
	touch := objective("o_s_touch", false, &pb.Vec2{XMm: 7000, YMm: 7000})
	touch.InteractMarkerId = "int_s"
	v.quests = []*pb.QuestTrack{activeSide("sa", touch)}
	got := planCh1(v)
	wantSide(t, got, stepInteract, "sa")
	if got.marker != "int_s" {
		t.Fatalf("marker: %+v", got)
	}
}

// A side quest completed without a hand-in NPC is delivered by the
// server: the bot does not try to talk to nobody.
func TestPlanNoSubmitForAutoDeliveredSideQuest(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{{id: "st", trigger: "lm_trig", prereqs: []string{"qa"}, objectives: []string{"o_s_touch"}}}
	v := gatedView(d)
	v.quests = []*pb.QuestTrack{{QuestId: "st", Kind: pb.QuestKind_QUEST_KIND_SIDE, State: pb.QuestState_QUEST_STATE_COMPLETABLE}}
	if got := planCh1(v); got.kind == stepTalk {
		t.Fatalf("no hand-in NPC: must not talk, got %+v", got)
	}
}

// Ordered interaction groups (P2-A19): the markers in the group's order,
// from the server's done list; after a RESET (empty list) from the first.
func TestPlanOrderedInteractGroup(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sg", "o_s_group")}
	cases := []struct {
		done []string
		want string
	}{{nil, "m1"}, {[]string{"m1"}, "m2"}, {[]string{"m1", "m2"}, "m3"}, {[]string{}, "m1"}}
	for _, c := range cases {
		v := gatedView(d)
		v.groups["g1"] = c.done
		v.quests = []*pb.QuestTrack{activeSide("sg", objective("o_s_group", false, nil))}
		got := planCh1(v)
		wantSide(t, got, stepInteract, "sg")
		if got.marker != c.want || got.pos != d.markers[c.want].Center || !got.hasPos {
			t.Fatalf("done %v: want marker %s, got %+v", c.done, c.want, got)
		}
	}
}

// Locked objectives (P2-B21) wait for their prerequisites.
func TestPlanSkipsLockedObjectives(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sg", "o_s_group", "o_s_touch")}
	group := objective("o_s_group", false, nil)
	group.Locked = true
	touch := objective("o_s_touch", false, &pb.Vec2{XMm: 7000, YMm: 7000})
	touch.InteractMarkerId = "int_s"
	v := gatedView(d)
	v.quests = []*pb.QuestTrack{activeSide("sg", group, touch)}
	if got := planCh1(v); got.kind != stepInteract || got.marker != "int_s" {
		t.Fatalf("locked group first: want the unlocked interact, got %+v", got)
	}
}

// Personal quest units (P2-A20): a KILL row of a personal unit walks into
// the trigger circle and fights only the personal unit.
func TestPlanPersonalUnitKill(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sp", "o_s_pu_kill")}
	v := gatedView(d)
	v.quests = []*pb.QuestTrack{activeSide("sp", objective("o_s_pu_kill", false, nil))}
	got := planCh1(v)
	wantSide(t, got, stepKill, "sp")
	if !got.personal || got.pos != (geom.Pt{X: 50000, Y: 50000}) || !got.hasPos || got.withinMm != 8000 ||
		!sameStrings(got.templates, []string{"qq_example_weak_guard"}) {
		t.Fatalf("personal kill at the trigger circle: %+v", got)
	}
}

// A dodge mechanic and a kill on the same personal unit, unordered
// (ISS-369④): the dodge fights the personal unit at its trigger circle
// (the heavy hit is dodged by the existing telegraph logic); once the unit
// is dead with the dodge still open the same step stands (fight walks out
// of the circle and back in for a new unit).
func TestPlanDodgeAndKillOnOnePersonalUnit(t *testing.T) {
	d := testSideData(t)
	d.objectives["o_s_dodge"] = ch1Objective{kind: objMechanic, mechanic: "mech_dodge"}
	d.side = []ch1Side{sideQuest("sd", "o_s_dodge", "o_s_pu_kill")}
	for _, killed := range []bool{false, true} {
		v := gatedView(d)
		v.quests = []*pb.QuestTrack{activeSide("sd", objective("o_s_dodge", false, nil), objective("o_s_pu_kill", killed, nil))}
		got := planCh1(v)
		wantSide(t, got, stepKill, "sd")
		if !got.mechanic || !got.personal || got.pos != (geom.Pt{X: 50000, Y: 50000}) || got.withinMm != 8000 ||
			!sameStrings(got.templates, []string{"qq_example_weak_guard"}) {
			t.Fatalf("killed=%v: dodge on the personal unit, got %+v", killed, got)
		}
	}
	if !d.sideSupported(d.side[0]) {
		t.Fatal("dodge + personal kill must be supported")
	}
}

// Hold-to-observe (P2-A21): a MECHANIC row of an observation observes the
// listed templates within range_m; the personal unit of the same mechanic
// gives the place (its trigger circle).
func TestPlanObservation(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("so", "o_s_watch")}
	v := gatedView(d)
	v.quests = []*pb.QuestTrack{activeSide("so", objective("o_s_watch", false, nil))}
	got := planCh1(v)
	wantSide(t, got, stepObserve, "so")
	if got.rangeMm != 8500 || !got.personal || got.pos != (geom.Pt{X: 60000, Y: 60000}) || got.withinMm != 6000 ||
		!sameStrings(got.templates, []string{"qq_example_weak_guard", "qingqiu_fox_normal"}) {
		t.Fatalf("observe: %+v", got)
	}
}

// Faction-view line (P2-B19): the screen's speaker is the faction walker;
// the host NPC is the dialogue row's own speaker.
func TestPlanFactionViewChoiceTalksToHost(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{sideQuest("sf", "o_s_faction")}
	o := objective("o_s_faction", false, nil)
	o.Dialogue = &pb.DialogueView{DialogueId: "dlg_f", Lines: []*pb.DialogueLine{{DialogueId: "dlg_f", SpeakerNpcId: "npc_walker",
		FactionClassId: "qmj", Options: []*pb.DialogueOption{{OptionId: "heard"}}}}}
	v := gatedView(d)
	v.quests = []*pb.QuestTrack{activeSide("sf", o)}
	got := planCh1(v)
	wantSide(t, got, stepTalk, "sf")
	if got.npc != "npc_b" || got.pos != (geom.Pt{X: 5000, Y: 5000}) {
		t.Fatalf("talk to the host npc_b: %+v", got)
	}
}

// Landmark auto-accept (P2-B20): no accept NPC, walk into the trigger
// landmark's discover radius.
func TestPlanLandmarkTriggeredAccept(t *testing.T) {
	d := testSideData(t)
	d.side = []ch1Side{{id: "st", trigger: "lm_trig", prereqs: []string{"qa"}, objectives: []string{"o_s_touch"}}}
	got := planCh1(gatedView(d))
	wantSide(t, got, stepTrigger, "st")
	if got.pos != (geom.Pt{X: 30000, Y: 30000}) || got.withinMm != 8000 || got.npc != "" {
		t.Fatalf("trigger at lm_trig: %+v", got)
	}
}

// Landmark prerequisite: visit the landmark, then go to the accept NPC.
func TestPlanLandmarkPrerequisite(t *testing.T) {
	d := testSideData(t)
	sq := sideQuest("sl", "o_s_touch")
	sq.landmarks = []string{"lm_pre"}
	d.side = []ch1Side{sq}
	got := planCh1(gatedView(d))
	wantSide(t, got, stepWalk, "sl")
	if got.pos != (geom.Pt{X: 40000, Y: 40000}) || got.withinMm != 8000 {
		t.Fatalf("visit lm_pre first: %+v", got)
	}
	v := gatedView(d)
	v.visited["lm_pre"] = true
	if got := planCh1(v); got.kind != stepTalk || got.npc != "npc_a" {
		t.Fatalf("visited: accept at npc_a, got %+v", got)
	}
}

// The real w01 configuration binds its side quests and every one the data
// enters is one the bot can do (escorts excepted, which are not entered).
func TestRealSideQuestsBind(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "data")
	e, err := loadEnv(dir, "w01")
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadCh1Data(dir, e.nv.m)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.side) == 0 || len(d.groups) == 0 || d.stoneWallet == "" {
		t.Fatalf("side %d groups %d stone %q", len(d.side), len(d.groups), d.stoneWallet)
	}
	triggers := 0
	for _, q := range d.side {
		if !d.sideSupported(q) {
			t.Errorf("side quest %s not supported by the bot", q.id)
		}
		if q.trigger != "" {
			triggers++
		}
	}
	if triggers == 0 {
		t.Error("no landmark-triggered side quest bound")
	}
}

// The side quest tables bind from their rows: personal units by map, an
// observation by mechanic event.
func TestBindSideTablesFromExamples(t *testing.T) {
	d := testSideData(t)
	if len(d.personal) != 2 {
		t.Fatalf("personal units %+v", d.personal)
	}
	pu := d.personal[0]
	if pu.monster != "qq_example_weak_guard" || pu.event != objKill || pu.ref != "qq_example_weak_guard" || pu.radiusMm != 8000 ||
		pu.center != (geom.Pt{X: 50000, Y: 50000}) {
		t.Fatalf("first unit %+v", pu)
	}
	ob, ok := d.observe["mech_example_watch_echo"]
	if !ok || ob.rangeMm != 8500 || !sameStrings(ob.monsters, []string{"qq_example_weak_guard", "qingqiu_fox_normal"}) {
		t.Fatalf("observation %+v", ob)
	}
	other := testCh1Data()
	other.markers = d.markers
	rows := exampleRows(t, "personal_units")
	bindSideData(other, func(table string) []gamedata.Row {
		if table == "quest/personal_units" {
			return rows
		}
		return nil
	}, "w99")
	if len(other.personal) != 0 {
		t.Fatalf("units of another map bound: %+v", other.personal)
	}
}
