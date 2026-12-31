package sync_test

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// ISS-412: the bytes every observer receives are pinned. wire_golden.txt
// was recorded from the per-observer proto.Marshal path (oldWire) before
// shared sub-messages were encoded once per tick; every frame of the new
// path (newWire) must still match it byte for byte. Regenerate only for an intended wire change:
// go test ./internal/world/sync -run TestWireGolden -update-wire
var updateWire = flag.Bool("update-wire", false, "rewrite testdata/wire_golden.txt")

const wireGolden = "testdata/wire_golden.txt"

// outbox records every Outbound per connection, in order.
type outbox struct {
	order []port.ConnID
	out   map[port.ConnID][]port.Outbound
}

func (d *outbox) Send(c port.ConnID, out port.Outbound) error {
	if d.out == nil {
		d.out = map[port.ConnID][]port.Outbound{}
	}
	if _, ok := d.out[c]; !ok {
		d.order = append(d.order, c)
	}
	d.out[c] = append(d.out[c], out)
	return nil
}
func (d *outbox) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// wireHeader is the per-connection header the gateway stamps on frame n.
func wireHeader(n int) (version uint32, seq, ack uint64) { return 1, uint64(n + 1), uint64(n / 2) }

// oldWire is the frame as the gateway encoded it before ISS-412: the whole
// envelope with its header, one proto.Marshal per observer.
func oldWire(t *testing.T, out port.Outbound, n int) []byte {
	t.Helper()
	env := proto.CloneOf(out.Envelope)
	env.ProtocolVersion, env.Seq, env.Ack = wireHeader(n)
	b, err := proto.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// wireScene is a scripted multi-observer run: players p1..p6 and monsters
// m1..m4 all walking; p1..p4 see everyone, p5 sees part of the crowd (so
// skill hit lists and appearances are redacted for it), p6 sees nothing;
// stances differ per pair; casts, hits and damage every tick, a private
// event, a correction, view changes, a relation change, a removal and a
// tight budget that cuts moves for the crowded observers.
func wireScene(t *testing.T, dl port.Downlink, budget int) {
	t.Helper()
	tab := entity.NewTable()
	stance := func(v, o *entity.Entity) pb.GroundAreaStance {
		return pb.GroundAreaStance((uint64(v.ID) + uint64(o.ID)) % 4)
	}
	sy, err := wsync.New(wsync.Config{MapID: "w01", Instance: "w01#1", ContentHash: "h", TickHz: 20, BudgetBytes: budget,
		Downlink: dl, Stance: stance, SafeZone: func(p geom.Pt) bool { return p.X < 100_500 }})
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, tab: tab, sy: sy, v: views{}, at: 1_000_000}
	var pl, mob []*entity.Entity
	for k := 1; k <= 6; k++ {
		pl = append(pl, w.add(entity.Player, port.CharacterID(k), 100_000+int64(k)*700, 100_000+int64(k)*300))
	}
	for k := 0; k < 4; k++ {
		mob = append(mob, w.add(entity.Monster, 0, 104_000+int64(k)*900, 99_000+int64(k)*400))
	}
	all := append(append([]*entity.Entity{}, pl...), mob...)
	var chg []aoi.Event
	for _, p := range pl[:4] {
		chg = append(chg, see(w, p, others(all, p)...)...)
	}
	chg = append(chg, see(w, pl[4], pl[0], pl[1], mob[0], mob[1])...)
	sortChanges(chg)
	w.step(chg, nil, nil) // snapshots
	for i, e := range all {
		e.Move.Direction(1, uint32(i*37_000)%move.MaxFacing, move.Free)
	}
	for tick := 0; tick < 6; tick++ {
		chg = nil
		var gone []wsync.Gone
		switch tick {
		case 2: // p5 gains m3 and loses p1; p2's relations change
			chg = []aoi.Event{{Observer: aoi.ID(pl[4].ID), Target: aoi.ID(mob[2].ID), Enter: true},
				{Observer: aoi.ID(pl[4].ID), Target: aoi.ID(pl[0].ID)}}
			w.v[aoi.ID(pl[4].ID)] = ids(pl[1], mob[0], mob[1], mob[2])
			sy.RelationChanged(pl[1].ID)
		case 4: // m4 dies and leaves everyone who saw it
			for _, p := range pl[:4] {
				chg = append(chg, aoi.Event{Observer: aoi.ID(p.ID), Target: aoi.ID(mob[3].ID)})
				w.v[aoi.ID(p.ID)] = without(w.v[aoi.ID(p.ID)], aoi.ID(mob[3].ID))
			}
			gone = []wsync.Gone{{ID: mob[3].ID, Reason: pb.LeaveReason_LEAVE_REASON_DIED}}
			tab.Remove(mob[3].ID)
		}
		sortChanges(chg)
		w.seq++
		w.at += 50
		for _, e := range tab.All() {
			e.Move.Step(w.at, e.Speed(), flat{}, e.Lock())
		}
		sy.Flush(wsync.Tick{Seq: w.seq, At: w.at, Entities: tab, Views: w.v, Changes: chg, Gone: gone,
			Events: sceneEvents(pl, mob, tick), Corrections: []wsync.Correction{{Entity: pl[2].ID,
				Msg: &pb.PositionCorrection{Position: &pb.Vec2{XMm: 1, YMm: 2}, LastAcceptedSeq: uint32(tick)}}}})
	}
}

func sceneEvents(pl, mob []*entity.Entity, tick int) []wsync.Event {
	m1, p1, p2 := uint64(mob[0].ID), uint64(pl[0].ID), uint64(pl[1].ID)
	hits := []uint64{m1, uint64(mob[1].ID), uint64(mob[2].ID), p2}
	return []wsync.Event{
		{Subject: mob[0].ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_CastStarted{CastStarted: &pb.CastStarted{
			RootEventId: uint64(tick + 1), CasterEntityId: m1, TargetEntityId: p2, SkillId: "sk_m",
			Warning: &pb.WarningShape{TargetEntityId: p2}}}}},
		{Subject: pl[0].ID, Others: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{SkillResolved: &pb.SkillResolved{
			RootEventId: uint64(tick + 100), CasterEntityId: p1, SkillId: "sk_p", HitEntityIds: hits}}}},
		{Subject: pl[0].ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_SkillResolved{SkillResolved: &pb.SkillResolved{
			RootEventId: uint64(tick + 100), CasterEntityId: p1, SkillId: "sk_p", CastSeq: 7, HitEntityIds: hits}}}},
		{Subject: pl[1].ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
			EventId: uint64(tick + 200), SourceEntityId: m1, TargetEntityId: p2, SkillId: "sk_m", DamageType: "DIRECT"}}}},
		{Subject: mob[2].ID, SeenOnly: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
			EventId: uint64(tick + 300), SourceEntityId: p1, TargetEntityId: uint64(mob[2].ID), Critical: true}}}},
		{Subject: pl[1].ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{
			EventId: uint64(tick + 400), TargetEntityId: p2, EffectId: "private"}}}},
	}
}

func others(all []*entity.Entity, self *entity.Entity) []*entity.Entity {
	out := make([]*entity.Entity, 0, len(all))
	for _, e := range all {
		if e != self {
			out = append(out, e)
		}
	}
	return out
}

func without(list []aoi.ID, id aoi.ID) []aoi.ID {
	out := make([]aoi.ID, 0, len(list))
	for _, x := range list {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}

// sortChanges orders view changes by observer, as the AOI emits them.
func sortChanges(chg []aoi.Event) {
	for i := 1; i < len(chg); i++ {
		for j := i; j > 0 && chg[j].Observer < chg[j-1].Observer; j-- {
			chg[j], chg[j-1] = chg[j-1], chg[j]
		}
	}
}

// goldenLines is one line per frame: budget, connection, frame index,
// length and SHA-256 of the bytes the observer receives.
func goldenLines(t *testing.T, wire func(port.Outbound, int) []byte) []string {
	t.Helper()
	var lines []string
	for _, budget := range []int{testBudget, 400} {
		dl := &outbox{}
		wireScene(t, dl, budget)
		for _, c := range dl.order {
			for n, out := range dl.out[c] {
				b := wire(out, n)
				lines = append(lines, fmt.Sprintf("%d %s %d %d %x", budget, c, n, len(b), sha256.Sum256(b)))
			}
		}
	}
	return lines
}

// newWire is the frame as the gateway encodes it now: the header stamped
// before the body the map loop pre-encoded (port.Outbound.Wire). Every
// tick update must come with a body, and each frame must equal oldWire.
func newWire(t *testing.T, out port.Outbound, n int) []byte {
	t.Helper()
	old := oldWire(t, out, n)
	if out.Envelope.GetWorldTickUpdate() != nil && out.Body == nil {
		t.Fatalf("frame %d: tick update without a pre-encoded body", n)
	}
	b, err := out.Wire(wireHeader(n))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, old) {
		t.Fatalf("frame %d: spliced %x, per-observer encoding %x", n, b, old)
	}
	return b
}

func TestWireGolden(t *testing.T) {
	got := goldenLines(t, func(out port.Outbound, n int) []byte { return newWire(t, out, n) })
	if *updateWire {
		if err := os.MkdirAll(filepath.Dir(wireGolden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wireGolden, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(wireGolden)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(got) != len(want) {
		t.Fatalf("%d frames, golden has %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("frame %d: got %s, golden %s", i, got[i], want[i])
		}
	}
}
