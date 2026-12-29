package scene

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-F03 合同变更: settling a damage over time early, the kernel's own
// part on the hot path.

// f03Poisoned puts three layers of 毒蚀 (bcd_du_lianqi's damage over time)
// on tgt from src, reusing the container's capacity.
func f03Poisoned(src, tgt *entity.Entity) {
	tgt.Combat.Effects = append(tgt.Combat.Effects[:0], entity.Effect{Effect: "bcd_du_lianqi", Status: "poison_dot", Source: src.ID,
		Stacks: 3, Periodic: true, Created: 1, Root: 1, Seq: 1,
		Dot: combat.DotInstance{Source: "9", StatusID: "poison_dot", Attacker: src.Stats, Coefficient: 1000, Stacks: 3,
			ExpiresAt: 6000, Interval: 1000}})
}

// settleScene is a scene without a resolver: the kernel's own part of an
// early settlement (finding, removing and reporting the instance) is
// measured; the pipeline pass is the resolver's (BenchmarkSettleDotPipeline).
func settleScene(tb testing.TB) (*Scene, *entity.Entity, *entity.Entity) {
	tb.Helper()
	s, err := New(benchFlat{}, Config{})
	if err != nil {
		tb.Fatal(err)
	}
	add := func(k entity.Kind, x int64) *entity.Entity {
		var c port.CharacterID
		if k == entity.Player {
			c = 9
		}
		e, err := s.ents.Add(entity.Entity{Kind: k, Character: c, Alive: true, Move: move.NewMover(geom.Pt{X: x, Y: 1000}, 0, 0)})
		if err != nil {
			tb.Fatal(err)
		}
		return e
	}
	return s, add(entity.Player, 1000), add(entity.Monster, 3000)
}

var f03DotRow = &cast.EffectDef{ID: "bcd_du_lianqi", Kind: kindDamage, Interval: 1000}

func BenchmarkSettleDotKernel(b *testing.B) {
	s, src, tgt := settleScene(b)
	b.ReportAllocs()
	for b.Loop() {
		f03Poisoned(src, tgt)
		if _, err := s.settleDots(zone.Tick{}, src.ID, tgt, f03DotRow, 5000, false); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSettleDotKernelAllocs(t *testing.T) {
	s, src, tgt := settleScene(t)
	n := 0
	step := func() {
		f03Poisoned(src, tgt)
		k, _ := s.settleDots(zone.Tick{}, src.ID, tgt, f03DotRow, 5000, false)
		n += k
	}
	step()
	if a := testing.AllocsPerRun(200, step); a != 0 {
		t.Fatalf("early settlement allocates %v times", a)
	}
	if n < 200 || len(tgt.Combat.Effects) != 0 {
		t.Fatalf("settled %d, left %d", n, len(tgt.Combat.Effects))
	}
}
