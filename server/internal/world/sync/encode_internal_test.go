package sync

import (
	"bytes"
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
)

type recorder struct{ out []port.Outbound }

func (r *recorder) Send(_ port.ConnID, o port.Outbound) error {
	r.out = append(r.out, o)
	return nil
}
func (r *recorder) Disconnect(port.ConnID, pb.ErrorCode, string) {}

type fixedViews map[aoi.ID][]aoi.ID

func (v fixedViews) Visible(id aoi.ID) []aoi.ID { return v[id] }

type openGround struct{}

func (openGround) Size() geom.Pt                    { return geom.Pt{X: 1_000_000_000, Y: 1_000_000_000} }
func (openGround) Standable(geom.Pt) bool           { return true }
func (openGround) SegmentBlocked(_, _ geom.Pt) bool { return false }

// ISS-412: 10 players and 10 monsters, all walking and all in everyone's
// view, one hit per monster. Each of the 20 moves and 10 events is encoded
// once for the tick, not once per observer, and every tick update goes out
// with its pre-encoded body: exactly proto.Marshal of its envelope (whose
// header the gateway has not stamped yet).
func TestSharedEncodedOncePerTick(t *testing.T) {
	tab := entity.NewTable()
	ms, _ := attr.StatMoveSpeed.Index()
	for k := 0; k < 20; k++ {
		e := entity.Entity{Kind: entity.Monster, Alive: true, Move: move.NewMover(geom.Pt{X: 100_000 + int64(k)*500, Y: 100_000}, 0, 0)}
		if k < 10 {
			e.Kind, e.Character, e.Conn = entity.Player, port.CharacterID(k+1), port.ConnID(rune('a'+k))
		}
		e.Stats.Values[ms] = 5000
		p, err := tab.Add(e)
		if err != nil {
			t.Fatal(err)
		}
		p.Move.Direction(1, uint32(k)*9_000, move.Free)
	}
	views := fixedViews{}
	var evs []Event
	for _, e := range tab.All() {
		for _, o := range tab.All() {
			if o != e {
				views[aoi.ID(e.ID)] = append(views[aoi.ID(e.ID)], aoi.ID(o.ID))
			}
		}
		if e.Kind == entity.Monster {
			evs = append(evs, Event{Subject: e.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
				SourceEntityId: uint64(e.ID), TargetEntityId: 1, SkillId: "sk_m"}}}})
		}
	}
	rec := &recorder{}
	s, err := New(Config{MapID: "w01", TickHz: 20, BudgetBytes: 4096, Downlink: rec})
	if err != nil {
		t.Fatal(err)
	}
	for seq := uint64(1); seq <= 2; seq++ {
		for _, e := range tab.All() {
			e.Move.Step(num.Millis(seq*50), e.Speed(), openGround{}, e.Lock())
		}
		rec.out = rec.out[:0]
		s.Flush(Tick{Seq: seq, At: num.Millis(1_000_000 + seq), Entities: tab, Views: views, Events: evs})
	}
	if len(rec.out) != 10 {
		t.Fatalf("%d frames, want 10", len(rec.out))
	}
	for i, o := range rec.out {
		want, err := proto.Marshal(o.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		if len(o.Body) < port.HeaderRoom || !bytes.Equal(o.Body[port.HeaderRoom:], want) {
			t.Fatalf("frame %d body %x, want %x after the header room", i, o.Body, want)
		}
	}
	if s.enc.encodes != 30 {
		t.Fatalf("%d shared encodings this tick, want 30 (20 moves, 10 events)", s.enc.encodes)
	}
}
