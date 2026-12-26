package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-S07e (ISS-333①): interaction points come from the map's INTERACT
// markers; the loop judges the point, the distance (its radius) and the
// condition (an unfinished objective waits for it), hands an accepted
// interaction out of the loop, and answers InteractReceipt with the
// request ID once the world reports the commit.

type interactRig struct {
	*gearRig
	got []scene.InteractRequest
}

var interactAt = geom.Pt{X: 30_000, Y: 25_000}

func newInteractRig(t *testing.T) *interactRig {
	t.Helper()
	q := &interactRig{gearRig: &gearRig{t: t, fr: &frames{}, k: &useKernel{}}}
	r := q.gearRig
	r.sc = newScene(t, flat{}, scene.Config{MapID: "w01", Downlink: r.fr,
		Interacts: []scene.Interact{
			{ID: "int_on", Center: interactAt, RadiusMM: 2500, Enabled: true},
			{ID: "int_off", Center: geom.Pt{X: 24_000, Y: 26_000}, RadiusMM: 2500},
		},
		Quests: &scene.QuestConfig{Reload: func(port.CharacterID) {},
			Interact: func(q2 scene.InteractRequest) { q.got = append(q.got, q2) }}})
	var err error
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: 24_000, Y: 25_000}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	r.tick()
	r.fr.take()
	return q
}

func interactEnv(req, marker string) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{MarkerId: marker}}}
}

func receipts(envs []*pb.Envelope) []*pb.Envelope {
	var out []*pb.Envelope
	for _, env := range envs {
		if env.GetInteractReceipt() != nil {
			out = append(out, env)
		}
	}
	return out
}

func (q *interactRig) watch(markers ...string) {
	l := port.QuestLog{Version: q.pl.Skills.Quests.Version + 1}
	for _, m := range markers {
		l.Watches = append(l.Watches, port.QuestWatch{Kind: port.QuestInteract, Ref: m})
	}
	q.sc.QuestsLoaded(q.now(), 9, l, nil)
	q.tick()
}

func (q *interactRig) refusal(t *testing.T, req, marker string, want pb.ErrorCode) {
	t.Helper()
	rs := receipts(q.tick(interactEnv(req, marker)))
	if len(rs) != 1 || rs[0].GetRequestId() != req || rs[0].GetInteractReceipt().GetAccepted() ||
		rs[0].GetInteractReceipt().GetErrorCode() != want || rs[0].GetInteractReceipt().GetMarkerId() != marker {
		t.Fatalf("%s: receipts %v, want refusal %s", req, rs, want)
	}
}

func TestInteractRefusals(t *testing.T) {
	q := newInteractRig(t)
	q.watch("int_on", "int_off")
	q.refusal(t, "r1", "int_nowhere", pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND)
	q.refusal(t, "r2", "int_off", pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_DISABLED)
	q.refusal(t, "r3", "int_on", pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_OUT_OF_RANGE) // 6 m away
	q.sc.Place(q.pl, geom.Pt{X: interactAt.X - 2600, Y: interactAt.Y})                // just outside the 2.5 m circle
	q.refusal(t, "r4", "int_on", pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_OUT_OF_RANGE)
	q.sc.Place(q.pl, geom.Pt{X: interactAt.X - 2500, Y: interactAt.Y}) // on the edge: inside
	q.watch("int_off")                                                 // nothing waits for int_on any more
	q.refusal(t, "r5", "int_on", pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET)
	q.watch("int_on")
	q.pl.Alive = false
	q.refusal(t, "r6", "int_on", pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD)
	if len(q.got) != 0 {
		t.Fatalf("refused interactions handed out: %+v", q.got)
	}
}

// An accepted interaction is handed out once, answered only when the world
// reports the commit: accepted, or refused with the world's code.
func TestInteractHandedOutAndAnswered(t *testing.T) {
	q := newInteractRig(t)
	q.watch("int_on")
	q.sc.Place(q.pl, geom.Pt{X: interactAt.X - 1000, Y: interactAt.Y})
	if rs := receipts(q.tick(interactEnv("i1", "int_on"))); len(rs) != 0 {
		t.Fatalf("answered before the commit: %v", rs)
	}
	if len(q.got) != 1 || q.got[0].Character != 9 || q.got[0].Marker != "int_on" || q.got[0].RequestID != "i1" ||
		q.got[0].Map != "w01" {
		t.Fatalf("handed out %+v", q.got)
	}
	q.sc.Interacted(q.now(), q.got[0], pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	rs := receipts(q.tick())
	if len(rs) != 1 || rs[0].GetRequestId() != "i1" || !rs[0].GetInteractReceipt().GetAccepted() ||
		rs[0].GetInteractReceipt().GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("receipt %v", rs)
	}
	q.sc.Interacted(q.now(), q.got[0], pb.ErrorCode_ERROR_CODE_UNAVAILABLE)
	rs = receipts(q.tick())
	if len(rs) != 1 || rs[0].GetInteractReceipt().GetAccepted() ||
		rs[0].GetInteractReceipt().GetErrorCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("failed commit receipt %v", rs)
	}
}

// P2-B21: an INTERACT objective locked behind its prerequisites is in the
// tracker (locked, marker shown) but not watched: its point answers
// WORLD_INTERACT_CONDITION_UNMET and nothing is handed out; once the log
// releases it (watched), the same point is accepted.
func TestInteractLockedObjectiveConditionUnmet(t *testing.T) {
	q := newInteractRig(t)
	q.sc.Place(q.pl, geom.Pt{X: interactAt.X - 1000, Y: interactAt.Y})
	locked := &pb.QuestObjective{ObjectiveId: "o_stele", InteractMarkerId: "int_on", Required: 1, Locked: true,
		PrerequisiteObjectiveIds: []string{"o_letter"}}
	l := port.QuestLog{Version: q.pl.Skills.Quests.Version + 1, Tracks: []*pb.QuestTrack{{QuestId: "q",
		Objectives: []*pb.QuestObjective{locked}}}}
	q.sc.QuestsLoaded(q.now(), 9, l, nil)
	q.tick()
	q.refusal(t, "l1", "int_on", pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET)
	if len(q.got) != 0 {
		t.Fatalf("locked interaction handed out: %+v", q.got)
	}
	q.watch("int_on")
	q.tick(interactEnv("l2", "int_on"))
	if len(q.got) != 1 || q.got[0].RequestID != "l2" {
		t.Fatalf("released interaction handed out %+v", q.got)
	}
}
