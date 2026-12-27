package world

import (
	"errors"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-A21 on the assembled world (travel harness, test_marsh), SQ105's
// shape with test values (not formal data): the personal unit pu_test_den
// serves the MECHANIC event mech_test_watch, and the observation obs_test
// lists its template, a 3 s hold within 6 m. Observing the unit to the end
// records one MECHANIC fact through the quest port; nothing is killed.

const (
	obsTestMechanic = "mech_test_watch"
	obsTestHoldMs   = 3000
)

func observeRows(src fixtureSource) {
	personalRows(src)
	u := src.extra[personal.Table][0]
	u["objective_event_type"], u["objective_ref"] = personal.KindMechanic, obsTestMechanic
	src.extra[observe.Table] = append(src.extra[observe.Table], map[string]any{"id": "obs_test",
		"observation_id": "obs_test", "status": "active", "mechanic_event_id": obsTestMechanic,
		"monster_ids": []any{puTemplate}, "duration_ms": int64(obsTestHoldMs), "range_m": int64(6)})
}

func TestObserveThePersonalUnitRecordsTheMechanicFact(t *testing.T) {
	f := &fakeQuests{log: port.QuestLog{Version: 1, Watches: []port.QuestWatch{{Kind: port.QuestMechanic,
		Ref: obsTestMechanic}}}}
	r := travelHarnessDeps(t, observeRows, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	units := r.personalUnits()
	if len(units) != 1 {
		t.Fatalf("%d personal units for the MECHANIC objective", len(units))
	}
	r.dl.take("c-9")
	r.send(&pb.Envelope{RequestId: "ob1", Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{
		TargetEntityId: uint64(units[0].ID)}}})
	r.settle(3)
	var rc *pb.InteractReceipt
	for _, env := range r.dl.take("c-9") {
		if env.GetRequestId() == "ob1" && env.GetInteractReceipt() != nil {
			rc = env.GetInteractReceipt()
		}
	}
	if rc == nil || !rc.Accepted || rc.ChannelId == 0 {
		t.Fatalf("receipt %v", rc)
	}
	if _, recs := f.state(); len(recs) != 0 {
		t.Fatalf("recorded before the hold ended: %+v", recs)
	}
	r.settle(obsTestHoldMs/50 + 10)
	_, recs := f.state()
	if len(recs) != 1 || recs[0].Kind != port.QuestMechanic || recs[0].Ref != obsTestMechanic || recs[0].Character != 9 ||
		recs[0].MapID != "test_marsh" || recs[0].RootEventID == "" {
		t.Fatalf("quest records %+v", recs)
	}
	if got := r.personalUnits(); len(got) != 1 || !got[0].Alive {
		t.Fatalf("the observed unit: %+v", got)
	}
}

func TestAssembleRejectsBadObservation(t *testing.T) {
	for name, mutate := range map[string]func(fixtureSource){
		"unknown monster": func(src fixtureSource) { src.extra[observe.Table][0]["monster_ids"] = []any{"m_nowhere"} },
		"no range":        func(src fixtureSource) { src.extra[observe.Table][0]["range_m"] = int64(0) },
	} {
		src, maps := handoffFixture(t)
		observeRows(src)
		mutate(src)
		if _, err := Assemble(src, Options{Maps: maps}); !errors.Is(err, observe.ErrConfig) {
			t.Errorf("%s: Assemble %v, want observe.ErrConfig", name, err)
		}
	}
}
