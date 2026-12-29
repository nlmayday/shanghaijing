package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-B15 world side: the tutorial is read and moved outside the loop; the
// loop applies the state by version (TutorialLoaded → TutorialStepUpdate,
// SelfState.tutorial), reports the facts the active step waits for, and
// hands the skip, replay and help requests out.

type tutorialLog struct {
	facts    []port.TutorialFact
	reloads  []port.CharacterID
	requests []scene.TutorialRequest
}

var tutorialMarkerAt = geom.Pt{X: 30_000, Y: 25_000}

func withTutorials(l *tutorialLog) func(*scene.Config) {
	return func(c *scene.Config) {
		c.Tutorials = &scene.TutorialConfig{
			Marker: func(id string) (geom.Pt, bool) { return tutorialMarkerAt, id == "lm_t" },
			Record: func(_ port.CharacterID, f port.TutorialFact) { l.facts = append(l.facts, f) },
			Reload: func(ch port.CharacterID) { l.reloads = append(l.reloads, ch) },
			Command: func(q scene.TutorialRequest) {
				l.requests = append(l.requests, q)
			},
		}
	}
}

// bare is f without where it happened (ISS-331 adds the position to every
// fact; tests about the fact itself ignore it).
func bare(f port.TutorialFact) port.TutorialFact {
	f.At = port.TutorialSpot{}
	return f
}

func gnow(g *groundRig) zone.Tick { return zone.Tick{Seq: g.n + 1, At: g.at()} }

func gstep(g *groundRig, envs ...*pb.Envelope) []*pb.Envelope {
	g.tick(envs...)
	return g.fr.take()
}

func tutorialUpdates(envs []*pb.Envelope) []*pb.TutorialStepUpdate {
	return worldEvents(envs, (*pb.WorldEvent).GetTutorialStepUpdate, func(m *pb.TutorialStepUpdate) bool { return m == nil })
}

func moveStep(markers ...string) port.TutorialState {
	hl := []*pb.TutorialHighlight{}
	for _, m := range markers {
		hl = append(hl, &pb.TutorialHighlight{Target: &pb.TutorialHighlight_World{World: &pb.TutorialWorldMarker{MarkerId: m,
			RadiusMm: 3000}}})
	}
	return port.TutorialState{Version: 1, Update: &pb.TutorialStepUpdate{FlowId: "tut_forced", Step: &pb.TutorialStep{
		FlowId: "tut_forced", StepId: "move", Index: 1, Total: 5, Highlights: hl}},
		Watch: port.TutorialWatch{Step: "move", Completion: port.TutorialEnterRadius, MapID: "w01", Markers: markers,
			RadiusMM: 3000}}
}

// A reload that ends the flow (一键跳过教学) carries no update; the loop
// that held an active step pushes the flow's end (no step) and clears it,
// and a loop that held no step pushes nothing.
func TestTutorialReloadEndingFlowPushesEnd(t *testing.T) {
	var l tutorialLog
	g := newGroundRig(t, withTutorials(&l))
	g.sc.TutorialLoaded(gnow(g), 9, port.TutorialState{Version: 1}) // nothing held, nothing to end
	if ups := tutorialUpdates(gstep(g)); len(ups) != 0 {
		t.Fatalf("no step held, pushed %v", ups)
	}
	st := moveStep("lm_t")
	st.Version = 2
	g.sc.TutorialLoaded(gnow(g), 9, st)
	gstep(g)
	g.sc.TutorialLoaded(gnow(g), 9, port.TutorialState{Version: 3})
	ups := tutorialUpdates(gstep(g))
	if len(ups) != 1 || ups[0].GetFlowId() != "tut_forced" || ups[0].GetStep() != nil {
		t.Fatalf("end updates %v", ups)
	}
	if s := g.sc.Snapshot(g.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME).GetSelf(); s.GetTutorial() != nil {
		t.Fatalf("self tutorial %v", s.GetTutorial())
	}
	g.sc.TutorialLoaded(gnow(g), 9, port.TutorialState{Version: 4})
	if ups := tutorialUpdates(gstep(g)); len(ups) != 0 {
		t.Fatalf("ended twice: %v", ups)
	}
}

// A newer state pushes one TutorialStepUpdate with the marker's world
// position filled in and becomes SelfState.tutorial; the same or an
// older version pushes nothing.
func TestTutorialStateByVersion(t *testing.T) {
	var l tutorialLog
	g := newGroundRig(t, withTutorials(&l))
	g.sc.TutorialLoaded(gnow(g), 9, moveStep("lm_t"))
	ups := tutorialUpdates(gstep(g))
	if len(ups) != 1 {
		t.Fatalf("updates %v", ups)
	}
	pos := ups[0].GetStep().GetHighlights()[0].GetWorld().GetPosition()
	if pos.GetXMm() != int32(tutorialMarkerAt.X) || pos.GetYMm() != int32(tutorialMarkerAt.Y) {
		t.Fatalf("marker position %v", pos)
	}
	for _, v := range []int64{1, 0} {
		st := moveStep("lm_t")
		st.Version = v
		g.sc.TutorialLoaded(gnow(g), 9, st)
		if ups := tutorialUpdates(gstep(g)); len(ups) != 0 {
			t.Fatalf("version %d pushed %v", v, ups)
		}
	}
	if s := g.sc.Snapshot(g.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME).GetSelf(); s.GetTutorial().GetStep().GetStepId() != "move" {
		t.Fatalf("self tutorial %v", s.GetTutorial())
	}
}

// ISS-331: a tutorial state that carries the weapon's ground drop of this
// map instance puts it on the ground (owner-only: protected until its
// expiry, shown to the owner as owned); the same state again leaves it as
// it is, and a drop of another map instance is not placed here.
func TestTutorialDropPlacedOnItsMapInstance(t *testing.T) {
	var l tutorialLog
	g := newGroundRig(t, withTutorials(&l))
	rec := g.record(77)
	rec.DeathEvent, rec.DrawSeq, rec.ProtectedUntilUnixMs = 0, 0, rec.ExpiresAtUnixMs
	other := rec
	other.DropID, other.MapInstance = 78, "w01#9"
	st := moveStep("lm_t")
	st.Drop = &other
	g.sc.TutorialLoaded(gnow(g), 9, st)
	g.tick()
	if n := g.sc.GroundDrops(); n != 0 {
		t.Fatalf("%d drops from another map instance", n)
	}
	for i := range 2 {
		st.Version, st.Drop = int64(i+2), &rec
		g.sc.TutorialLoaded(gnow(g), 9, st)
		g.tick()
		if n := g.sc.GroundDrops(); n != 1 {
			t.Fatalf("round %d: %d drops", i, n)
		}
	}
	snap := g.sc.Snapshot(g.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	if d := snap.GetGroundDrops(); len(d) != 1 || !d[0].GetOwnedByYou() || d[0].GetProtectedUntilUnixMs() != d[0].GetExpiresAtUnixMs() {
		t.Fatalf("snapshot drops %v", d)
	}
}

// Walking into the active step's marker circle reports ENTER_RADIUS once;
// outside it nothing is reported.
func TestTutorialEnterRadiusReportedOnce(t *testing.T) {
	var l tutorialLog
	g := newGroundRig(t, withTutorials(&l))
	g.sc.TutorialLoaded(gnow(g), 9, moveStep("lm_t"))
	g.tick()
	if len(l.facts) != 0 {
		t.Fatalf("reported outside the circle: %v", l.facts)
	}
	g.sc.Teleport(gnow(g), g.pl, geom.Pt{X: tutorialMarkerAt.X + 2000, Y: tutorialMarkerAt.Y})
	g.tick()
	g.tick()
	if len(l.facts) != 1 || bare(l.facts[0]) != (port.TutorialFact{Kind: port.TutorialEnterRadius, Ref: "lm_t"}) {
		t.Fatalf("facts %v", l.facts)
	}
}

// A committed kill of the step's target reports LEGAL_KILL for the eligible
// watcher; SkillHit is set only when a skill other than the basic attack
// hit that monster.
func TestTutorialKillReported(t *testing.T) {
	for _, basic := range []bool{true, false} {
		var l tutorialLog
		g := newGroundRig(t, withTutorials(&l))
		g.pl.Skills.Basic = "qmj_x0"
		if basic {
			g.pl.Skills.Basic = "qmj_a0"
		}
		g.sc.TutorialLoaded(gnow(g), 9, port.TutorialState{Version: 1, Update: &pb.TutorialStepUpdate{FlowId: "f"},
			Watch: port.TutorialWatch{Step: "s", Completion: port.TutorialSkillKill, Targets: []string{"m101"}}})
		g.killDummy(t)
		p := g.plans[0]
		g.sc.KillSettled(zone.Tick{Seq: g.n + 1, At: g.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
		want := port.TutorialFact{Kind: port.TutorialKill, Ref: "m101", SkillHit: !basic}
		if len(l.facts) != 1 || bare(l.facts[0]) != want {
			t.Fatalf("basic %v: facts %v", basic, l.facts)
		}
	}
}

// The skip item, replay and help requests are handed out with the
// envelope request ID; the answers go back with it.
func TestTutorialCommandsHandedOutAndAnswered(t *testing.T) {
	var l tutorialLog
	g := newGroundRig(t, withTutorials(&l))
	g.tick(&pb.Envelope{RequestId: "s1", Payload: &pb.Envelope_TutorialSkipItem{TutorialSkipItem: &pb.TutorialSkipItem{FlowId: "tut_lock"}}},
		&pb.Envelope{RequestId: "r1", Payload: &pb.Envelope_TutorialReplay{TutorialReplay: &pb.TutorialReplay{FlowId: "tut_forced"}}},
		&pb.Envelope{RequestId: "h1", Payload: &pb.Envelope_TutorialHelpRequest{TutorialHelpRequest: &pb.TutorialHelpRequest{}}})
	want := []scene.TutorialRequest{
		{Character: 9, RequestID: "s1", Kind: pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_SKIP_ITEM, FlowID: "tut_lock"},
		{Character: 9, RequestID: "r1", Kind: pb.TutorialCommandKind_TUTORIAL_COMMAND_KIND_REPLAY, FlowID: "tut_forced"},
		{Character: 9, RequestID: "h1"},
	}
	if len(l.requests) != len(want) {
		t.Fatalf("requests %v", l.requests)
	}
	for i := range want {
		if l.requests[i] != want[i] {
			t.Fatalf("request %d %+v, want %+v", i, l.requests[i], want[i])
		}
	}
	g.sc.TutorialAnswered(gnow(g), l.requests[0], &pb.TutorialCommandReceipt{FlowId: "tut_lock", Accepted: true}, nil, 0)
	g.sc.TutorialAnswered(gnow(g), l.requests[2], nil, &pb.TutorialHelpList{Entries: []*pb.TutorialHelpEntry{{FlowId: "x"}}}, 0)
	g.sc.TutorialAnswered(gnow(g), l.requests[1], nil, nil, pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
	got := gstep(g)
	if a := answers(got, "s1"); len(a) != 1 || !a[0].GetTutorialCommandReceipt().GetAccepted() {
		t.Fatalf("receipt %v", a)
	}
	if a := answers(got, "h1"); len(a) != 1 || len(a[0].GetTutorialHelpList().GetEntries()) != 1 {
		t.Fatalf("help %v", a)
	}
	wantError(t, got, "r1", pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
}

// Opening the step NPC's menu reports SUBMIT_DIALOGUE; an item comparison
// reports the compare panel action when that step waits for it.
func TestTutorialDialogueAndCompareReported(t *testing.T) {
	var l tutorialLog
	q := newQuestRig(t)
	withTutorials(&l)(q.sc.ConfigForTest())
	q.sc.TutorialLoaded(q.now(), 9, port.TutorialState{Version: 1, Update: &pb.TutorialStepUpdate{FlowId: "f"},
		Watch: port.TutorialWatch{Step: "s", Completion: port.TutorialDialogue, NPC: "npc_lu"}})
	q.tick(&pb.Envelope{RequestId: "open", Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{
		NpcEntityId: uint64(q.npcID)}}})
	if len(l.facts) != 1 || bare(l.facts[0]) != (port.TutorialFact{Kind: port.TutorialDialogue, Ref: "npc_lu"}) {
		t.Fatalf("facts %v", l.facts)
	}
}
