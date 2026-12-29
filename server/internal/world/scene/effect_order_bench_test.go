package scene

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// tickNoop is a handler whose tick does nothing: the effect phase's own
// cost (queue, order, dispatch) is what is measured.
type tickNoop struct{ api.BaseEffect }

// phaseScene is a scene of 200 monsters, each with a handler instance
// ticking every loop tick.
func phaseScene(tb testing.TB) *Scene {
	tb.Helper()
	reg := api.NewRegistry()
	if err := reg.RegisterEffect("bench_tick", tickNoop{}); err != nil {
		tb.Fatal(err)
	}
	s, err := New(benchFlat{}, Config{Behaviors: reg})
	if err != nil {
		tb.Fatal(err)
	}
	for i := range 200 {
		e, err := s.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true,
			Move: move.NewMover(geom.Pt{X: 1000 + int64(i%20)*3000, Y: 1000 + int64(i/20)*3000}, 0, 0)})
		if err != nil {
			tb.Fatal(err)
		}
		e.Combat.Effects = append(e.Combat.Effects, entity.Effect{Effect: "bench_tick", Handler: "bench_tick", Source: entity.ID(200 - i),
			Interval: 50, Created: uint64(i + 1), Root: uint64(i + 1)})
	}
	return s
}

// The effect phase on a crowded map (P2-A05): 200 handler ticks a loop
// tick queued across entities, put in the fixed order and dispatched.
func BenchmarkEffectPhaseOrder200(b *testing.B) {
	s := phaseScene(b)
	n := uint64(0)
	b.ReportAllocs()
	for b.Loop() {
		n++
		s.effectTicks(zone.Tick{Seq: n, At: num.Millis(n * 50)})
	}
}

func TestEffectPhaseOrderAllocs(t *testing.T) {
	s := phaseScene(t)
	n := uint64(0)
	step := func() {
		n++
		s.effectTicks(zone.Tick{Seq: n, At: num.Millis(n * 50)})
	}
	step()
	if a := testing.AllocsPerRun(50, step); a != 0 {
		t.Fatalf("effect phase allocates %v times a tick", a)
	}
}
