package sync_test

import (
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"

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

// wireDownlink encodes every frame to its wire bytes the way the gateway
// does (header stamped per connection), and counts bytes.
type wireDownlink struct {
	seq          uint64
	bytes, frame int
}

func (d *wireDownlink) Send(_ port.ConnID, out port.Outbound) error {
	d.seq++
	out.Envelope.ProtocolVersion, out.Envelope.Seq, out.Envelope.Ack = 1, d.seq, d.seq-1
	b, err := proto.Marshal(out.Envelope)
	if err != nil {
		return err
	}
	d.bytes += len(b)
	d.frame++
	return nil
}
func (d *wireDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// BenchmarkFlushObservers is ISS-412's measure: n players and 20 monsters
// all within view of each other and all walking, 10 casts and 10 hits a
// tick; one op is one Flush including the wire encoding of every frame
// (the world-loop cost of scene.sync in the P2-D11 profile). The dev
// downlink budget (4096 B) keeps every move in the frame up to n = 100.
func BenchmarkFlushObservers(b *testing.B) {
	for _, n := range []int{10, 50, 100} {
		b.Run(fmt.Sprint(n), func(b *testing.B) { benchObservers(b, n) })
	}
}

func benchObservers(b *testing.B, n int) {
	tab := entity.NewTable()
	ms, _ := attr.StatMoveSpeed.Index()
	for k := 0; k < n+20; k++ {
		x, y := int64(k*7_919%20_000), int64(k*104_729%20_000)
		e := entity.Entity{Kind: entity.Monster, Alive: true, Template: "mob_a",
			Move: move.NewMover(geom.Pt{X: 500_000 + x, Y: 500_000 + y}, 0, 0)}
		if k < n {
			e.Kind, e.Character, e.Conn, e.Template = entity.Player, port.CharacterID(k+1), port.ConnID(fmt.Sprint("c", k)), ""
		}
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
	dl := &wireDownlink{}
	sy, err := wsync.New(wsync.Config{MapID: "w01", TickHz: 20, BudgetBytes: 4096, Downlink: dl})
	if err != nil {
		b.Fatal(err)
	}
	all := tab.All()
	evs := make([]wsync.Event, 0, 20)
	for k := 0; k < 10; k++ {
		c, t := all[n+k], all[k%n]
		evs = append(evs, wsync.Event{Subject: c.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: &pb.CastStarted{
			CasterEntityId: uint64(c.ID), TargetEntityId: uint64(t.ID), SkillId: "sk_m", Warning: &pb.WarningShape{TargetEntityId: uint64(t.ID)}}}}},
			wsync.Event{Subject: t.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
				SourceEntityId: uint64(c.ID), TargetEntityId: uint64(t.ID), SkillId: "sk_m", DamageType: "DIRECT"}}}})
	}
	objs := make([]aoi.Object, 0, len(all))
	step := func(seq uint64) wsync.Tick {
		objs = objs[:0]
		for _, e := range tab.All() {
			e.Move.Step(num.Millis(seq), e.Speed(), flat{}, e.Lock())
			objs = append(objs, aoi.Object{ID: aoi.ID(e.ID), Pos: e.Move.Pos(), Observer: e.Kind == entity.Player})
		}
		return wsync.Tick{Seq: seq, At: num.Millis(seq), Entities: tab, Views: views, Changes: views.Update(objs)}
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
	if dl.frame > 0 {
		b.ReportMetric(float64(dl.bytes)/float64(dl.frame), "B/frame")
	}
}
