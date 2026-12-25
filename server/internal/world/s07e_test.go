package world

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-S07e: the quest world event sources outside the loop: an accepted
// interaction is recorded as an INTERACT fact (root per character and
// point) and answered; an ordinary landmark walk-in records the discovery
// (B line, Plain) and a VISIT fact; a heavy-hit dodge becomes a MECHANIC
// fact.

// The formal w01 binds the six chapter-1 interaction points, enabled, and
// 断尾石 as a plain landmark (its map marker enabled).
func TestAssembleBindsW01InteractsAndPlainLandmarks(t *testing.T) {
	rt := formalRuntime(t, Options{})
	got := map[string]scene.Interact{}
	for _, it := range rt.interacts["w01"] {
		got[it.ID] = it
	}
	for _, id := range []string{"int_qh_mq102_1", "int_qh_mq102_2", "int_qh_mq102_3", "int_qh_mq106_1", "int_qh_mq106_2",
		"int_qh_mq106_3"} {
		if it, ok := got[id]; !ok || !it.Enabled || it.RadiusMM != 2500 {
			t.Errorf("%s: %+v (bound %v)", id, it, ok)
		}
	}
	if it, ok := got["int_qh_djq101_1"]; !ok || it.Enabled {
		t.Errorf("int_qh_djq101_1 (disabled) %+v %v", it, ok)
	}
	var stone *scene.Waystone
	for i, w := range rt.waystones["w01"] {
		if w.ID == "lm_qh_duanwei" {
			stone = &rt.waystones["w01"][i]
		}
	}
	if stone == nil || !stone.Plain || stone.Center != (geom.Pt{X: 70_000, Y: 91_000}) || stone.RadiusMM != 8000 {
		t.Fatalf("lm_qh_duanwei %+v", stone)
	}
}

func interactWatch(markers ...string) port.QuestLog {
	l := port.QuestLog{Version: 1}
	for _, m := range markers {
		l.Watches = append(l.Watches, port.QuestWatch{Kind: port.QuestInteract, Ref: m})
	}
	return l
}

// An accepted interaction is recorded once per character and point and
// answered accepted; a failed record answers UNAVAILABLE.
func TestInteractRecordsTheQuestFact(t *testing.T) {
	f := &fakeQuests{log: interactWatch("camp_marsh_pt")}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 11_000, Y: 52_500})
	r.settle(2)
	r.send(&pb.Envelope{RequestId: "int-1", Payload: &pb.Envelope_InteractRequest{
		InteractRequest: &pb.InteractRequest{MarkerId: "camp_marsh_pt"}}})
	var rec *pb.InteractReceipt
	for range 80 {
		r.settle(1)
		for _, env := range r.dl.take("c-9") {
			if x := env.GetInteractReceipt(); x != nil && env.GetRequestId() == "int-1" {
				rec = x
			}
		}
		if rec != nil {
			break
		}
	}
	if rec == nil || !rec.GetAccepted() || rec.GetMarkerId() != "camp_marsh_pt" {
		t.Fatalf("receipt %v", rec)
	}
	_, recs := f.state()
	if len(recs) != 1 || recs[0].Character != 9 || recs[0].Kind != port.QuestInteract || recs[0].Ref != "camp_marsh_pt" ||
		recs[0].MapID != string(marshMap) || recs[0].RootEventID != "interact:9:test_marsh:camp_marsh_pt" {
		t.Fatalf("quest records %+v", recs)
	}
}

// Walking into an ordinary landmark records the discovery through the B
// line (Plain, its own request ID) and counts a VISIT_LANDMARK fact under
// that request ID; the waystone is activated as before.
func TestPlainLandmarkDiscoveryRecordedAndCounted(t *testing.T) {
	f := &fakeQuests{log: port.QuestLog{Version: 1}}
	r := travelHarnessDeps(t, nil, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 45_000, Y: 50_000})
	r.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: 10,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}},
		ReportedPosition: &pb.Vec2{XMm: 45_000, YMm: 50_000}}}})
	var recs []port.QuestEvent
	for range 80 {
		r.settle(1)
		if _, recs = f.state(); len(recs) > 0 {
			break
		}
	}
	ways := r.ways.list()
	if len(ways) != 1 || !ways[0].Plain || ways[0].LandmarkID != "lm_marsh_view" || ways[0].RequestID != "landmark:9:lm_marsh_view" {
		t.Fatalf("discoveries %+v", ways)
	}
	if len(recs) != 1 || recs[0].Kind != port.QuestVisitLandmark || recs[0].Ref != "lm_marsh_view" ||
		recs[0].RootEventID != "landmark:9:lm_marsh_view" {
		t.Fatalf("quest records %+v", recs)
	}
}

// The dodge fact's root event names the map, the tick time, the cast and
// the character, so two dodges never share a root and a resend of the
// same one counts once.
func TestHeavyDodgeFactEvent(t *testing.T) {
	ev := factEvent(scene.QuestFact{Character: 9, Kind: port.QuestMechanic, Ref: port.MechanicHeavyHitDodged, Map: "w01",
		At: 123_450, Root: 77})
	if ev.Character != 9 || ev.Kind != port.QuestMechanic || ev.Ref != "mech_heavy_hit_dodged" || ev.MapID != "w01" ||
		ev.RootEventID != "MECHANIC:w01:123450:77:9" {
		t.Fatalf("event %+v", ev)
	}
}
