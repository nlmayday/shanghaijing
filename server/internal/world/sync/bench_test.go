package sync_test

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
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// encoder encodes every frame the way the gateway does (port.Outbound.Wire:
// the pre-encoded body when the syncer gave one, ISS-412), and counts bytes.
type encoder struct {
	bytes, frames int
}

func (e *encoder) Send(_ port.ConnID, out port.Outbound) error {
	b, err := out.Wire(1, uint64(e.frames+1), 0)
	if err != nil {
		return err
	}
	e.bytes += len(b)
	e.frames++
	return nil
}
func (e *encoder) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// BenchmarkSync200 is P1-A07's completion benchmark: 200 players within
// 40 m of each other, all walking, one tick's per-observer assembly and
// the encoding of every frame (threshold 5 ms; engineering initial value,
// reviewed after the first P1 measurement). The timer also covers the
// movement step and the view update (about 0.1 ms), kept inside because
// pausing the timer every tick costs more than they do.
func BenchmarkSync200(b *testing.B) { benchCrowd(b, nil) }

// BenchmarkSync200Casts is BenchmarkSync200 with 20 casts started and 20
// resolved (4 hits each) per tick, every target in every observer's view:
// the steady state of ISS-366, whose per-observer ID check must not add
// an allocation (compare allocs/op with BenchmarkSync200's).
func BenchmarkSync200Casts(b *testing.B) {
	benchCrowd(b, func(tab *entity.Table) []wsync.Event {
		all := tab.All()
		evs := make([]wsync.Event, 0, 40)
		for k := 0; k < 20; k++ {
			c, t := all[k*10], all[k*10+1]
			evs = append(evs, wsync.Event{Subject: c.ID, Others: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{
				CastStarted: &pb.CastStarted{CasterEntityId: uint64(c.ID), TargetEntityId: uint64(t.ID),
					Warning: &pb.WarningShape{TargetEntityId: uint64(t.ID)}}}}})
			hits := []uint64{uint64(t.ID), uint64(all[k*10+2].ID), uint64(all[k*10+3].ID), uint64(all[k*10+4].ID)}
			evs = append(evs, wsync.Event{Subject: c.ID, Others: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{
				SkillResolved: &pb.SkillResolved{CasterEntityId: uint64(c.ID), HitEntityIds: hits}}}})
		}
		return evs
	})
}

func benchCrowd(b *testing.B, events func(*entity.Table) []wsync.Event) {
	tab := entity.NewTable()
	ms, _ := attr.StatMoveSpeed.Index()
	for k := 0; k < 200; k++ {
		// Inside a 20 m radius disc: everyone within 40 m of everyone.
		x, y := int64(k*7_919%28_000), int64(k*104_729%28_000)
		e := entity.Entity{Kind: entity.Player, Character: port.CharacterID(k + 1), Conn: port.ConnID(rune('a' + k%26)), Alive: true,
			Move: move.NewMover(geom.Pt{X: 500_000 + x, Y: 500_000 + y}, 0, 0)}
		e.Stats.Values[ms] = 5000
		p, err := tab.Add(e)
		if err != nil {
			b.Fatal(err)
		}
		p.Move.Direction(1, uint32(k*7_919)%move.MaxFacing, move.Free)
	}
	views, err := aoi.New(aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}})
	if err != nil {
		b.Fatal(err)
	}
	enc := &encoder{}
	sy, err := wsync.New(wsync.Config{MapID: "w01", TickHz: 20, BudgetBytes: testBudget, Downlink: enc})
	if err != nil {
		b.Fatal(err)
	}
	objs := make([]aoi.Object, 0, 200)
	step := func(seq uint64) wsync.Tick {
		objs = objs[:0]
		for _, e := range tab.All() {
			// 1 ms per tick keeps the crowd together for any b.N.
			e.Move.Step(num.Millis(seq), e.Speed(), flat{}, e.Lock())
			objs = append(objs, aoi.Object{ID: aoi.ID(e.ID), Pos: e.Move.Pos(), Observer: true})
		}
		return wsync.Tick{Seq: seq, At: num.Millis(seq), Entities: tab, Views: views, Changes: views.Update(objs)}
	}
	var evs []wsync.Event
	if events != nil {
		evs = events(tab)
	}
	sy.Flush(step(1)) // snapshots
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		in := step(uint64(i + 2))
		in.Events = evs
		sy.Flush(in)
	}
	b.StopTimer()
	if enc.frames > 0 {
		b.ReportMetric(float64(enc.bytes)/float64(enc.frames), "B/frame")
	}
}
