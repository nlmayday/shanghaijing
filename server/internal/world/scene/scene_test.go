package scene_test

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The loaded map is the terrain movement checks against.
var _ move.Terrain = (*mapdata.Map)(nil)

type flat struct{}

func (flat) Size() geom.Pt                    { return geom.Pt{X: 1_000_000_000, Y: 1_000_000_000} }
func (flat) Standable(geom.Pt) bool           { return true }
func (flat) SegmentBlocked(_, _ geom.Pt) bool { return false }

var epoch = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

func newScene(tb testing.TB, terr move.Terrain, cfg scene.Config) *scene.Scene {
	tb.Helper()
	if cfg.Sync.BudgetBytes == 0 {
		cfg.Sync.BudgetBytes = 2048 // WORLD-RUNTIME-V1 downlink_tick_budget_bytes today
	}
	sc, err := scene.New(terr, cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return sc
}

func moveCmd(c port.CharacterID, in *pb.MoveIntent) port.Command {
	return port.Command{Character: c, Envelope: &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: in}}}
}

func dir(seq, angle uint32) *pb.MoveIntent {
	return &pb.MoveIntent{Seq: seq, Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: angle}}}
}

// A bad view geometry is refused.
func TestNewRejectsBadAOI(t *testing.T) {
	if _, err := scene.New(flat{}, scene.Config{AOI: aoi.Config{Enter: 44_000, Leave: 40_000, Size: geom.Pt{X: 1, Y: 1}}}); err == nil {
		t.Fatal("enter radius above leave radius accepted")
	}
}

// Move intents travel the command queue to the map loop and become the
// authoritative position in the movement phase (P1-A03 via P1-A01).
func TestIntentsThroughLoop(t *testing.T) {
	clk := clock.NewFake(epoch)
	sc := newScene(t, flat{}, scene.Config{})
	z, err := zone.New(zone.Config{TickHz: 20, QueueCap: 1024}, clk, sc)
	if err != nil {
		t.Fatal(err)
	}
	e := entity.Entity{Kind: entity.Player, Character: 9, Alive: true,
		Move: move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, num.Millis(epoch.UnixMilli()))}
	i, _ := attr.StatMoveSpeed.Index()
	e.Stats.Values[i] = 5000
	pl, err := sc.Entities().Add(e)
	if err != nil {
		t.Fatal(err)
	}
	tick := func(n int) {
		for k := 0; k < n; k++ {
			clk.Advance(z.Interval())
			z.Pump()
		}
	}
	post := func(c port.Command) {
		if err := z.Post(c); err != nil {
			t.Fatal(err)
		}
	}
	post(moveCmd(9, dir(1, 0)))
	post(moveCmd(404, dir(1, 0)))               // not in this map: ignored
	post(moveCmd(9, &pb.MoveIntent{Seq: 1000})) // no mode: dropped, seq not consumed
	tick(1)
	if r := sc.Reports(); len(r) != 1 || r[0].Character != 9 || r[0].Result.Outcome != move.Accepted {
		t.Fatalf("reports %+v", r)
	}
	tick(19)
	if pl.Move.Pos() != (geom.Pt{X: 15_000, Y: 10_000}) {
		t.Fatalf("after 1 s at %v", pl.Move.Pos())
	}
	if len(sc.Reports()) != 0 {
		t.Fatalf("stale reports %+v", sc.Reports())
	}
	post(port.Command{Character: 9, Envelope: &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: 1}}}})
	tick(1)
	if r := sc.Reports(); len(r) != 1 || r[0].Result.Outcome != move.Stale || !pl.Move.Moving() {
		t.Fatalf("old stop: %+v moving %v", r, pl.Move.Moving())
	}
	pl.Action = entity.ActionCasting
	post(moveCmd(9, dir(2, 90_000)))
	tick(1)
	if r := sc.Reports(); len(r) != 1 || r[0].Result.Reason != pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED {
		t.Fatalf("casting: %+v", r)
	}
	pl.Action = entity.ActionFree
	at := pl.Move.Pos()
	post(moveCmd(9, &pb.MoveIntent{Seq: 3, Mode: &pb.MoveIntent_Path{Path: &pb.MovePath{
		Waypoints: []*pb.Vec2{{XMm: int32(at.X), YMm: int32(at.Y + 1000)}}}}}))
	tick(20)
	if pl.Move.Pos() != (geom.Pt{X: at.X, Y: at.Y + 1000}) || pl.Move.Moving() {
		t.Fatalf("path end %v moving %v", pl.Move.Pos(), pl.Move.Moving())
	}
}
