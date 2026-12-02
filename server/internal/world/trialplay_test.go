package world

import (
	"context"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Trial-play reproductions on the formally wired w01 (build a3ae9dbe).

// trialField is an open field point of w01 outside the camp's safe zone.
var trialField = geom.Pt{X: 110_000, Y: 95_000}

// fieldPlayer teleports the harness player to trialField and returns its
// position and effective speed.
func fieldPlayer(t *testing.T, h *harness) (geom.Pt, int64) {
	t.Helper()
	if _, err := await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char),
			Position: &pb.Vec2{XMm: int32(trialField.X), YMm: int32(trialField.Y)}})
	}); err != nil {
		t.Fatal(err)
	}
	h.steps(4)
	h.dl.take("c1")
	var pos geom.Pt
	var speed int64
	h.onLoop(char, func(zone.Tick) { pos, speed = h.player().Move.Pos(), h.player().Speed() })
	return pos, speed
}

func spawnAt(t *testing.T, h *harness, template string, p geom.Pt) entity.ID {
	t.Helper()
	res, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: "w01#1", TemplateId: template, Count: 1,
			Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}})
	})
	if err != nil || len(res.GetEntityIds()) != 1 {
		t.Fatalf("spawn %v %v", res, err)
	}
	return entity.ID(res.GetEntityIds()[0])
}

// Trial play: walking with WASD while a monster chases and bites brings a
// 5.4 m DRIFT pull-back. On the formal wiring, an honest client walking a
// small square for 10 s with a fox biting it (also right after fighting it
// with auto attack) gets no correction and no move lock. It re-sends its
// direction every 200 ms like the C-line predictor, over a 100–200 ms
// uplink.
func TestFormalWalkingPlayerBittenNoDriftTrialPlay(t *testing.T) {
	for _, tc := range []struct {
		name string
		auto bool // fighting with auto attack first, then walking off
		side int
	}{{"square", false, 10}, {"auto attack then walk", true, 10}, {"auto attack then long legs", true, 30}} {
		t.Run(tc.name, func(t *testing.T) { walkBitten(t, tc.auto, tc.side) })
	}
}

func walkBitten(t *testing.T, auto bool, trialSide int) {
	h := newGMHarness(t)
	pos, speed := fieldPlayer(t, h)
	mob := spawnAt(t, h, "m101", geom.Pt{X: pos.X + 3000, Y: pos.Y})
	h.steps(2)
	if auto {
		if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: &pb.Envelope{RequestId: "auto",
			Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{On: true, TargetEntityId: uint64(mob)}}}}); err != nil {
			t.Fatal(err)
		}
		h.steps(40)
		h.onLoop(char, func(zone.Tick) { pos = h.player().Move.Pos() })
	}
	h.dl.take("c1")
	mv := move.NewMover(pos, 0, 0)
	var clock num.Millis
	var seq, local uint32
	var facing uint32
	type sent struct {
		due int
		env *pb.Envelope
	}
	var ups []sent
	_, terr := formalWorld(t)
	bitten := 0
	for i := range 200 {
		turned := i%trialSide == 0
		if turned {
			facing = uint32((i/trialSide)%4) * 90_000
			local++
			mv.Direction(local, facing, move.Free)
		}
		if turned || i%4 == 0 { // the C-line predictor re-sends every 200 ms
			seq++
			at := mv.Pos()
			ups = append(ups, sent{due: i + 2 + i%3, env: &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: seq,
				Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: facing}},
				ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}})
		}
		for len(ups) > 0 && ups[0].due <= i {
			if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: ups[0].env}); err != nil {
				t.Fatal(err)
			}
			ups = ups[1:]
		}
		for k := 1; k <= 5; k++ {
			mv.Step(clock+num.Millis(10*k), speed, terr, move.Free)
		}
		clock += 50
		h.step()
		for _, f := range h.dl.take("c1") {
			u := f.GetWorldTickUpdate()
			if c := u.GetCorrection(); c != nil {
				t.Fatalf("tick %d: correction %v to %v, client at %v", i, c.GetReason(), c.GetPosition(), mv.Pos())
			}
			for _, e := range u.GetEvents() {
				if l := e.GetMoveLockSync(); l != nil && len(l.GetReasons()) > 0 {
					t.Fatalf("tick %d: move locked %v while walking and bitten", i, l.GetReasons())
				}
				if d := e.GetDamageDealt(); d != nil && d.GetSourceEntityId() == uint64(mob) {
					bitten++
				}
			}
		}
	}
	if bitten == 0 {
		t.Fatal("the fox never bit the walking player: not the reported scene")
	}
}
