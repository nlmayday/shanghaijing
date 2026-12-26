package world

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Assembly refuses a group of a run map naming a marker that is not one
// of the map's INTERACT markers.
func TestAssembleRejectsGroupWithUnknownMarker(t *testing.T) {
	src, maps := handoffFixture(t)
	groupRows("RESET")(src)
	src.extra["quest/interact_groups"][0]["marker_ids"] = []any{"grp_marsh_a", "lm_marsh_view_pt"}
	if _, err := Assemble(src, Options{Maps: maps}); err == nil || !errors.Is(err, igroup.ErrConfig) {
		t.Fatalf("Assemble: %v, want igroup.ErrConfig", err)
	}
}

// P2-A19 on the assembled world (travel harness, test_marsh): an ordered
// interaction group from configuration rows (test values, not formal
// data). Doing its markers in order hands out one MECHANIC fact (the
// group's mechanic event, root per character, map and group) once the
// last one is done; the steps before it hand out nothing; a wrong one
// resets (or is refused, by the row) and tells the player; the steps
// belong to the character and are gone after leaving the map.

const (
	grpMech = "mech_test_marsh_lamps"
	grpID   = "grp_test_marsh"
	grpRoot = "igroup:9:test_marsh:grp_test_marsh"
)

var grpStand = geom.Pt{X: 15_000, Y: 54_000}

func groupRows(wrong string) func(fixtureSource) {
	return func(src fixtureSource) {
		src.extra["quest/interact_groups"] = append(src.extra["quest/interact_groups"], map[string]any{
			"id": grpID, "group_id": grpID, "map_id": "test_marsh", "status": "active",
			"marker_ids":        []any{"grp_marsh_a", "grp_marsh_b", "grp_marsh_c"},
			"mechanic_event_id": grpMech, "wrong_order": wrong})
	}
}

func mechWatch(mech string) port.QuestLog {
	return port.QuestLog{Version: 1, Watches: []port.QuestWatch{{Kind: port.QuestMechanic, Ref: mech}}}
}

// groupRig is the travel harness with the group rows, character 9 at the
// group's markers on test_marsh and its log watching the group's event.
func groupRig(t *testing.T, wrong string) (*travelRig, *fakeQuests) {
	t.Helper()
	f := &fakeQuests{log: mechWatch(grpMech)}
	r := travelHarnessDeps(t, groupRows(wrong), func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, grpStand)
	r.settle(2)
	return r, f
}

// interactAs sends character c's interaction with marker under request id
// and waits for its receipt.
func (r *travelRig) interactAs(c port.CharacterID, conn port.ConnID, id, marker string) *pb.InteractReceipt {
	r.t.Helper()
	if err := r.s.Deliver(port.Command{Character: c, Conn: conn, Envelope: &pb.Envelope{RequestId: id,
		Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{MarkerId: marker}}}}); err != nil {
		r.t.Fatal(err)
	}
	for range 100 {
		r.settle(1)
		for _, env := range r.dl.take(conn) {
			if x := env.GetInteractReceipt(); x != nil && env.GetRequestId() == id {
				return x
			}
		}
	}
	r.t.Fatalf("no receipt for %s (%s)", id, marker)
	return nil
}

func (r *travelRig) interact(id, marker string) *pb.InteractReceipt {
	r.t.Helper()
	return r.interactAs(9, "c-9", id, marker)
}

func wantStep(t *testing.T, what string, rec *pb.InteractReceipt, accepted, reset, completed bool, done ...string) {
	t.Helper()
	g := rec.GetGroup()
	if rec.GetAccepted() != accepted || g.GetGroupId() != grpID || g.GetOrderReset() != reset || g.GetCompleted() != completed ||
		!slices.Equal(g.GetDoneMarkerIds(), done) {
		t.Fatalf("%s: receipt %v, want accepted %v reset %v completed %v done %v", what, rec, accepted, reset, completed, done)
	}
}

func mechRecords(t *testing.T, f *fakeQuests) []port.QuestEvent {
	t.Helper()
	_, recs := f.state()
	for _, ev := range recs {
		if ev.Kind != port.QuestMechanic || ev.Ref != grpMech || ev.RootEventID != grpRoot || ev.MapID != "test_marsh" ||
			ev.Character != 9 {
			t.Fatalf("unexpected quest record %+v", ev)
		}
	}
	return recs
}

func TestOrderedGroupRightOrderCompletes(t *testing.T) {
	r, f := groupRig(t, "RESET")
	wantStep(t, "a", r.interact("g-1", "grp_marsh_a"), true, false, false, "grp_marsh_a")
	wantStep(t, "b", r.interact("g-2", "grp_marsh_b"), true, false, false, "grp_marsh_a", "grp_marsh_b")
	if recs := mechRecords(t, f); len(recs) != 0 {
		t.Fatalf("steps before the last handed out %+v", recs)
	}
	wantStep(t, "c", r.interact("g-3", "grp_marsh_c"), true, false, true, "grp_marsh_a", "grp_marsh_b", "grp_marsh_c")
	if recs := mechRecords(t, f); len(recs) != 1 {
		t.Fatalf("completion records %+v, want one", recs)
	}
}

func TestOrderedGroupWrongOrderResets(t *testing.T) {
	r, f := groupRig(t, "RESET")
	wantStep(t, "a", r.interact("g-1", "grp_marsh_a"), true, false, false, "grp_marsh_a")
	wantStep(t, "c early", r.interact("g-2", "grp_marsh_c"), true, true, false)
	// Nothing was taken or spawned: no quest record, no new entity near.
	if recs := mechRecords(t, f); len(recs) != 0 {
		t.Fatalf("wrong order handed out %+v", recs)
	}
	wantStep(t, "b after reset", r.interact("g-3", "grp_marsh_b"), true, true, false)
	for i, m := range []string{"grp_marsh_a", "grp_marsh_b", "grp_marsh_c"} {
		r.interact(fmt.Sprintf("g-r%d", i), m)
	}
	if recs := mechRecords(t, f); len(recs) != 1 {
		t.Fatalf("retry in order: records %+v, want one", recs)
	}
}

func TestOrderedGroupRefuseModeKeepsSteps(t *testing.T) {
	r, f := groupRig(t, "REFUSE")
	r.interact("g-1", "grp_marsh_a")
	rec := r.interact("g-2", "grp_marsh_c")
	wantStep(t, "c early", rec, false, false, false, "grp_marsh_a")
	if rec.GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_WRONG_ORDER {
		t.Fatalf("refused code %v, want WORLD_INTERACT_WRONG_ORDER", rec.GetErrorCode())
	}
	r.interact("g-3", "grp_marsh_b")
	wantStep(t, "c", r.interact("g-4", "grp_marsh_c"), true, false, true, "grp_marsh_a", "grp_marsh_b", "grp_marsh_c")
	if recs := mechRecords(t, f); len(recs) != 1 {
		t.Fatalf("records %+v", recs)
	}
}

// A replayed request (the last step resent with its request ID, or any
// step after completion) answers completed again and hands out the same
// root event, which the quest book counts once.
func TestOrderedGroupReplayIsIdempotent(t *testing.T) {
	r, f := groupRig(t, "RESET")
	r.interact("g-1", "grp_marsh_a")
	wantStep(t, "a again", r.interact("g-1", "grp_marsh_a"), true, false, false, "grp_marsh_a")
	r.interact("g-2", "grp_marsh_b")
	r.interact("g-3", "grp_marsh_c")
	wantStep(t, "c replayed", r.interact("g-3", "grp_marsh_c"), true, false, true,
		"grp_marsh_a", "grp_marsh_b", "grp_marsh_c")
	recs := mechRecords(t, f) // every record carries grpRoot
	if len(recs) != 2 {
		t.Fatalf("records %+v, want the completion and its replay under one root", recs)
	}
}

// Without an objective waiting for the group's event its markers are not
// interactable (no plain INTERACT objective waits for them either).
func TestOrderedGroupNeedsTheMechanicObjective(t *testing.T) {
	r, f := groupRig(t, "RESET")
	f.set(port.QuestLog{Version: 2})
	r.s.reloadQuests(9)
	r.settle(20)
	rec := r.interact("g-1", "grp_marsh_a")
	if rec.GetAccepted() || rec.GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET || rec.GetGroup() != nil {
		t.Fatalf("receipt %v", rec)
	}
}

// The steps are the character's own: a second character's steps do not
// move or reset them; leaving the map (a disconnect) clears them, while
// the quest progress (the book's, in the database) is kept.
func TestOrderedGroupStepsPerCharacterAndClearedOnLeave(t *testing.T) {
	r, f := groupRig(t, "RESET")
	r.store.rows[10] = port.CharacterState{Character: 10, Map: marshMap, PosXMM: int32(grpStand.X), PosYMM: int32(grpStand.Y),
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(10, "c-10"); err != nil {
		t.Fatal(err)
	}
	r.placeAt(marshMap, 10, grpStand)
	r.settle(5)
	r.dl.take("c-10")
	wantStep(t, "9 a", r.interact("g-1", "grp_marsh_a"), true, false, false, "grp_marsh_a")
	other := r.interactAs(10, "c-10", "o-1", "grp_marsh_c") // out of order for 10: resets 10 only
	if !other.GetGroup().GetOrderReset() {
		t.Fatalf("character 10: %v", other)
	}
	wantStep(t, "9 b", r.interact("g-2", "grp_marsh_b"), true, false, false, "grp_marsh_a", "grp_marsh_b")

	if _, err := r.leave(9, "c-9", port.LeaveDisconnect); err != nil {
		t.Fatal(err)
	}
	if _, err := r.join(9, "c-9b"); err != nil {
		t.Fatal(err)
	}
	if !r.waitMap(9, marshMap, 100) {
		t.Fatalf("rejoined on %s", r.mapOf(9))
	}
	r.placeAt(marshMap, 9, grpStand)
	r.settle(5)
	r.dl.take("c-9b")
	// The steps are gone: c is out of order now.
	rec := r.interactAs(9, "c-9b", "g-3", "grp_marsh_c")
	if !rec.GetAccepted() || !rec.GetGroup().GetOrderReset() || len(rec.GetGroup().GetDoneMarkerIds()) != 0 {
		t.Fatalf("after rejoin: %v", rec)
	}
	for i, m := range []string{"grp_marsh_a", "grp_marsh_b", "grp_marsh_c"} {
		r.interactAs(9, "c-9b", fmt.Sprintf("g-j%d", i), m)
	}
	if recs := mechRecords(t, f); len(recs) != 1 {
		t.Fatalf("records %+v", recs)
	}
}
