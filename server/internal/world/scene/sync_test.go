package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// frames records every frame sent.
type frames struct {
	list  []*pb.Envelope
	conns []port.ConnID // the connection of each frame in list
}

func (f *frames) Send(c port.ConnID, out port.Outbound) error {
	f.list = append(f.list, out.Envelope)
	f.conns = append(f.conns, c)
	return nil
}
func (f *frames) Disconnect(port.ConnID, pb.ErrorCode, string) {}

func (f *frames) take() []*pb.Envelope {
	l := f.list
	f.list, f.conns = nil, nil
	return l
}

// takeFor returns the frames sent to connection c and drops them all.
func (f *frames) takeFor(c port.ConnID) []*pb.Envelope {
	var out []*pb.Envelope
	for i, env := range f.list {
		if f.conns[i] == c {
			out = append(out, env)
		}
	}
	f.list, f.conns = nil, nil
	return out
}

// The sync phase sends the snapshot first, then tick updates carrying the
// player's position correction and the moves it sees (P1-A07 in the loop).
func TestSceneSyncPhase(t *testing.T) {
	fr := &frames{}
	sc := newScene(t, flat{}, scene.Config{MapID: "w01", Guard: guardRules(t), Downlink: fr,
		AOI:  aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}},
		Sync: wsync.Config{MapID: "w01", TickHz: 20, BudgetBytes: 2048}})
	i, _ := attr.StatMoveSpeed.Index()
	add := func(e entity.Entity) *entity.Entity {
		e.Alive = true
		e.Stats.Values[i] = 5000
		p, err := sc.Entities().Add(e)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	pl := add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	mob := add(entity.Entity{Kind: entity.Monster, Move: move.NewMover(geom.Pt{X: start + 10_000, Y: start}, 0, 0)})
	n := uint64(0)
	tick := func(cmds ...*pb.Envelope) []*pb.Envelope {
		n++
		tk := zone.Tick{Seq: n, At: num.Millis(50 * n)}
		for _, env := range cmds {
			sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: env})
		}
		sc.Phase(tk, zone.PhaseMovement)
		sc.Phase(tk, zone.PhaseSync)
		return fr.take()
	}
	got := tick()
	if len(got) != 1 || got[0].GetWorldSnapshot() == nil || len(got[0].GetWorldSnapshot().GetVisible()) != 1 {
		t.Fatalf("first frames %v", got)
	}
	if got := tick(); len(got) != 0 {
		t.Fatalf("idle tick frames %v", got)
	}
	mob.Move.Direction(1, 0, move.Free)
	jump := &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: 1,
		ReportedPosition: &pb.Vec2{XMm: start + 20_000, YMm: start}}}}
	got = tick(jump)
	if len(got) != 1 || got[0].GetServerTick() != n {
		t.Fatalf("jump frames %v", got)
	}
	u := got[0].GetWorldTickUpdate()
	if u.GetCorrection().GetReason() != pb.CorrectionReason_CORRECTION_REASON_JUMP || len(u.GetMoves()) != 1 ||
		u.GetMoves()[0].GetEntityId() != uint64(mob.ID) || u.GetCorrection().GetPosition().GetXMm() != int32(pl.Move.Pos().X) {
		t.Fatalf("jump update %v", u)
	}
}
