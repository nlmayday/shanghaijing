package world

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Load of BenchmarkZoneTick (P1-G04 first item, DEC-2026-142④).
const (
	benchPlayers  = 200
	benchMonsters = 60
	// benchSpacing is the grid step of the monsters (mm); each monster's
	// attackers stand around it.
	benchSpacing = 4000
	// benchTurnTicks is how often a walker reverses, so it stays by its
	// monster.
	benchTurnTicks = 20
	benchSession   = "bench"
)

// discardDownlink drops every frame (the sync phase still builds them)
// and counts refusals by code.
type discardDownlink struct{ refused map[pb.ErrorCode]int }

func (d discardDownlink) Send(_ port.ConnID, out port.Outbound) error {
	if e := out.Envelope.GetError(); e != nil {
		d.refused[e.GetCode()]++
	}
	return nil
}
func (discardDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// benchPlayer is one walking attacker and its reused command envelopes.
type benchPlayer struct {
	char   port.CharacterID
	ent    *entity.Entity
	move   *pb.MoveIntent
	skill  *pb.SkillSubmit
	moveE  *pb.Envelope
	skillE *pb.Envelope
}

// benchWorld is w01 with 200 invincible players walking back and forth
// next to 60 invincible monsters and attacking them on the basic attack
// interval: the whole loop (commands, movement, casts, damage pipeline,
// AI, sync encoding) runs every tick, and nobody dies.
type benchWorld struct {
	h       *harness
	in      *instance
	players []*benchPlayer
	every   int // basic attack interval in ticks
	dl      discardDownlink
	// submitted counts basic attacks sent; most must be accepted (walkers
	// drift out of range for some of them).
	submitted int
}

func newBenchWorld(b *testing.B) *benchWorld {
	b.Helper()
	h := newHarness(b, newMemStore(), epoch)
	dl := discardDownlink{refused: map[pb.ErrorCode]int{}}
	s, err := NewService(Deps{Clock: h.clk, Downlink: dl, Store: h.store, Telemetry: telemetry.Nop{}, Runtime: h.rt})
	if err != nil {
		b.Fatal(err)
	}
	h.s = s
	w := &benchWorld{h: h, in: s.instances[h.rt.spawnMap], every: 800 / 50, dl: dl}
	monsters := w.placeMonsters(b)
	for i := range benchPlayers {
		w.players = append(w.players, w.joinNear(b, port.CharacterID(10_000+i), monsters[i%len(monsters)]))
	}
	return w
}

// field is a monster grid in w01's first spawn circle, standable and
// outside safe zones.
func (w *benchWorld) field(b *testing.B) []geom.Pt {
	b.Helper()
	pools := w.h.rt.maps[w.h.rt.spawnMap].pools
	if len(pools) == 0 || len(pools[0].Circles) == 0 {
		b.Fatal("w01 has no spawn circle")
	}
	c := pools[0].Circles[0].Center
	var out []geom.Pt
	for r := int64(0); len(out) < benchMonsters && r < 40; r++ {
		for dx := -r; dx <= r; dx++ {
			for _, dy := range []int64{-r, r} {
				p := geom.Pt{X: c.X + dx*benchSpacing, Y: c.Y + dy*benchSpacing}
				if len(out) < benchMonsters && w.in.sc.Standable(p) && !w.in.sc.InSafeZone(p) && !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
		}
	}
	if len(out) < benchMonsters {
		b.Fatalf("found %d monster places", len(out))
	}
	return out
}

// placeMonsters tops w01 up to 60 monsters (the spawner's plus GM ones on
// the grid) and makes all of them invincible.
func (w *benchWorld) placeMonsters(b *testing.B) []*entity.Entity {
	b.Helper()
	grid := w.field(b)
	w.h.steps(2) // the spawner fills its pools on the first tick
	var out []*entity.Entity
	w.h.onLoop(0, func(t zone.Tick) {
		tpl := w.h.rt.tpls[w.h.rt.maps[w.h.rt.spawnMap].pools[0].Monsters[0]]
		_, have := w.in.sc.Population()
		for i := 0; have+i < benchMonsters; i++ {
			e, err := w.h.rt.factory.Monster(tpl, grid[i])
			if err != nil {
				b.Fatal(err)
			}
			e.Home = entity.Home{Pos: grid[i], ReturnRadius: e.Mob.Leash}
			if _, err := w.in.sc.AddGM(t, e, benchSession); err != nil {
				b.Fatal(err)
			}
		}
		for _, e := range w.in.sc.All() {
			if e.Kind == entity.Monster {
				w.in.sc.SetInvincible(e, benchSession, true)
				out = append(out, e)
			}
		}
	})
	if len(out) != benchMonsters {
		b.Fatalf("%d monsters, want %d", len(out), benchMonsters)
	}
	return out
}

// joinNear joins character c and puts it, invincible, next to monster m.
func (w *benchWorld) joinNear(b *testing.B, c port.CharacterID, m *entity.Entity) *benchPlayer {
	b.Helper()
	if _, err := w.h.join(c, port.ConnID("bench")); err != nil {
		b.Fatal(err)
	}
	p := &benchPlayer{char: c, move: &pb.MoveIntent{Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{}}, ReportedPosition: &pb.Vec2{}},
		skill: &pb.SkillSubmit{SkillId: "qmj_a0", TargetEntityId: uint64(m.ID)}}
	p.moveE = &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: p.move}}
	p.skillE = &pb.Envelope{RequestId: "bench", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: p.skill}}
	w.h.onLoop(c, func(t zone.Tick) {
		e, ok := w.in.sc.Entities().ByCharacter(c)
		if !ok {
			b.Fatalf("character %d not in w01", c)
		}
		at := m.Move.Pos()
		for _, d := range []geom.Pt{{X: 1000}, {Y: 1000}, {X: -1000}, {Y: -1000}, {}} {
			if code := w.in.sc.Teleport(t, e, geom.Pt{X: at.X + d.X, Y: at.Y + d.Y}); code == 0 {
				break
			}
		}
		w.in.sc.SetInvincible(e, benchSession, true)
		p.ent = e
	})
	return p
}

// post queues tick k's commands: every player walks (turning around every
// benchTurnTicks) and attacks on its basic attack interval.
func (w *benchWorld) post(b *testing.B, k uint64) {
	for i, p := range w.players {
		pos := p.ent.Move.Pos()
		p.move.Seq++
		p.move.ReportedPosition.XMm, p.move.ReportedPosition.YMm = int32(pos.X), int32(pos.Y)
		p.move.GetDirection().AngleMdeg = uint32((k/benchTurnTicks)%2) * 180_000
		if err := w.h.s.Deliver(port.Command{Character: p.char, Conn: "bench", Envelope: p.moveE}); err != nil {
			b.Fatal(err)
		}
		if (k+uint64(i))%uint64(w.every) == 0 {
			p.skill.CastSeq++
			w.submitted++
			if err := w.h.s.Deliver(port.Command{Character: p.char, Conn: "bench", Envelope: p.skillE}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkZoneTick is one loop tick of w01 with 200 walking, attacking
// players and 60 monsters (P1-G04: P99 at most 15 ms, engineering initial
// value reviewed after the first P1 measurement, ISS-046). It reports the
// tick time P50 and P99 over the run.
func BenchmarkZoneTick(b *testing.B) {
	runZoneTick(b, newBenchWorld(b))
}

// BenchmarkZoneTickDetail is BenchmarkZoneTick with the settlement detail
// on (P1-A20 完成标准: at most 10% slower than BenchmarkZoneTick,
// engineering initial value): a GM session subscribed to the whole map's
// combat log, and every settlement also kept as a SettlementDetail with
// its terms, as a test range keeps them.
func BenchmarkZoneTickDetail(b *testing.B) {
	w := newBenchWorld(b)
	w.in.logs.details = newDetailRing(w.h.rt.bundle.Combat.Params)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	entries := 0
	go func() {
		defer close(done)
		_ = w.h.s.SubscribeCombatLog(ctx, port.GMCaller{SessionID: benchSession}, &pb.SubscribeCombatLogRequest{MapInstanceId: string(w.in.id)},
			func(r *pb.SubscribeCombatLogResponse) error { entries += len(r.GetEntries()); return nil })
	}()
	for w.in.logs.n.Load() == 0 {
		runtime.Gosched()
	}
	runZoneTick(b, w)
	cancel()
	<-done
	if entries == 0 || len(w.in.logs.details.all()) == 0 {
		b.Fatalf("detail path idle: %d log entries", entries)
	}
}

// zoneTickP99Max is the P1-G04 limit on one loop tick's P99 with 200
// players and 60 monsters. It is an engineering initial value (ISS-046,
// P1-G04, DEC-2026-142 item 4), not a number from the design documents.
const zoneTickP99Max = 15 * time.Millisecond

// checkTickP99 fails when the P99 of sorted tick durations exceeds
// zoneTickP99Max.
func checkTickP99(sorted []time.Duration) error {
	if len(sorted) == 0 {
		return errors.New("no tick samples")
	}
	if p99 := sorted[(len(sorted)*99)/100]; p99 > zoneTickP99Max {
		return fmt.Errorf("zone tick P99 %v exceeds %v", p99, zoneTickP99Max)
	}
	return nil
}

// runZoneTick measures w's ticks.
func runZoneTick(b *testing.B, w *benchWorld) {
	for k := uint64(1); k <= 40; k++ { // warm up: everyone moving and casting
		w.post(b, k)
		w.h.step()
	}
	durs := make([]time.Duration, 0, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := uint64(41 + i)
		w.post(b, k)
		w.h.clk.Advance(w.in.z.Interval())
		start := time.Now()
		if w.in.z.Pump() != 1 {
			b.Fatal("tick did not run")
		}
		durs = append(durs, time.Since(start))
	}
	b.StopTimer()
	slices.Sort(durs)
	b.ReportMetric(float64(durs[len(durs)/2].Microseconds())/1000, "p50-ms")
	b.ReportMetric(float64(durs[(len(durs)*99)/100].Microseconds())/1000, "p99-ms")
	if err := checkTickP99(durs); err != nil {
		b.Error(err)
	}
	m := w.in.z.Metrics()
	if m.Players != benchPlayers || m.Monsters != benchMonsters {
		b.Fatalf("population %d players %d monsters", m.Players, m.Monsters)
	}
	refused := 0
	for _, n := range w.dl.refused {
		refused += n
	}
	if refused*2 > w.submitted {
		b.Fatalf("%d of %d basic attacks refused: %v", refused, w.submitted, w.dl.refused)
	}
}
