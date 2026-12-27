package world

import (
	"context"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// activatedWaystones is a port.WaystoneReader with fixed rows.
type activatedWaystones struct{ ids []string }

func (a activatedWaystones) ActivatedWaystones(context.Context, port.CharacterID) ([]string, error) {
	return slices.Clone(a.ids), nil
}

// P2-S07h: entering the world reads the character's activated waystones
// (B line, landmark_discoveries) into the loadout; the join snapshot's map
// view lists them.
func TestJoinReadsActivatedWaystones(t *testing.T) {
	r := travelHarnessDeps(t, nil, func(d *Deps) {
		d.ActiveWaystones = activatedWaystones{ids: []string{"lm_marsh_camp"}}
	})
	e, ok := r.playerOn(cityMap, 9)
	if !ok || !slices.Equal(e.Skills.Waystones, []string{"lm_marsh_camp"}) {
		t.Fatalf("loadout waystones %v", e.Skills.Waystones)
	}
	res, err := r.leaveAndJoin()
	if err != nil {
		t.Fatal(err)
	}
	v := res.Snapshot.GetMapView()
	if v.GetMapId() != string(cityMap) || len(v.GetWaystones()) != 1 || v.GetWaystones()[0].GetLandmarkId() != "lm_marsh_camp" {
		t.Fatalf("join map view %v", v)
	}
}

// After the activation transaction commits the loop learns it: the
// loadout lists the waystone (carried across map changes) and the player
// gets a map view.
func TestCommittedActivationReachesTheLoop(t *testing.T) {
	r := travelHarness(t)
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 24_000, Y: 50_000})
	r.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: 10,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}},
		ReportedPosition: &pb.Vec2{XMm: 24_000, YMm: 50_000}}}})
	r.settle(40)
	r.send(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: 11}}})
	r.settle(10)
	e, _ := r.playerOn(marshMap, 9)
	if !slices.Contains(e.Skills.Waystones, "lm_marsh_camp") {
		t.Fatalf("loadout waystones after the commit %v (activations %+v)", e.Skills.Waystones, r.ways.list())
	}
	seen := false
	for _, env := range r.dl.take("c-9") {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			seen = seen || ev.GetMapView() != nil
		}
	}
	if !seen {
		t.Error("no map view after the activation")
	}
}

// leaveAndJoin leaves character 9 and enters the world again.
func (r *travelRig) leaveAndJoin() (port.JoinResult, error) {
	r.t.Helper()
	if _, err := r.leave(9, "c-9", port.LeaveLogout); err != nil {
		return port.JoinResult{}, err
	}
	return r.join(9, "c-9")
}
