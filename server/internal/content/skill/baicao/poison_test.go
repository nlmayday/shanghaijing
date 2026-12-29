package baicao_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// earlyHits are the early settlements (Context.SettleDot) of DoT row on
// target.
func earlyHits(f combattest.Fixture, target api.EntityID, row api.EffectID) []combattest.Hit {
	var out []combattest.Hit
	for _, h := range f.Hits() {
		if h.Ref.Effect == row && h.Report.Target == target {
			out = append(out, h)
		}
	}
	return out
}

// 腐灵毒雾 (bcd_a1, 04 §7.2): a damage area whose ticks come every
// tick_interval_ms from one interval after the commit; under 毒经炼气 (04
// §7.3) each 丹火 hit on a target standing in the fog adds a layer of 毒蚀
// up to the status's max_stacks, each layer refreshing the duration
// without adding ticks; a 丹火 hit outside the fog adds none.
func TestFogPoisonStacksWithBasicAttacks(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualDu, topNode(t, "lianqi"), "bcd_a1")
	d := dummy(f, east(3000))
	basicHit(t, f, me, d)
	if n := f.Stacks(d, statusPoison); n != 0 {
		t.Fatalf("丹火 outside the fog: %d layers", n)
	}
	castAt(t, f, me, "bcd_a1", combattest.Aim{Point: f.Position(d)})
	commit := f.Now()
	f.Advance(tick(t)) // the mark area is held from the loop tick after spawning
	if f.Stacks(d, statusField) == 0 {
		t.Fatal("target in the fog is not marked in_poison_field")
	}
	maxStacks := int(configRow(t, string(statusPoison)).i64(t, "max_stacks"))
	for k := 1; k <= maxStacks+1; k++ {
		basicHit(t, f, me, d)
		if got, want := f.Stacks(d, statusPoison), min(k, maxStacks); got != want {
			t.Fatalf("丹火 %d in the fog: %d layers, want %d", k, got, want)
		}
	}
	field := configRow(t, "bcd_a1_field")
	f.Advance(commit + field.ms(t, "duration_ms") - f.Now())
	ticks := hitsBy(f, me, "bcd_a1")
	if want := field.i64(t, "duration_ms") / field.i64(t, "tick_interval_ms"); int64(len(ticks)) != want {
		t.Fatalf("%d fog ticks, want %d", len(ticks), want)
	}
	if ticks[0].At != commit+field.ms(t, "tick_interval_ms") || coefOf(t, ticks[0]) != field.i64(t, "coefficient_fp") {
		t.Fatalf("first fog tick at %d coefficient %d", ticks[0].At, coefOf(t, ticks[0]))
	}
	// The last layer refreshed the duration: still there a full duration
	// after the first layer.
	last := f.Now()
	f.Advance(configRow(t, string(rowPoison)).ms(t, "duration_ms") - (last - commit) + 500)
	if f.Stacks(d, statusPoison) != maxStacks {
		t.Fatal("毒蚀 expired from its first layer: stacking did not refresh the duration")
	}
}

// 毒蚀 ticks at its layers (每层每秒 coefficient_fp of the node row) and
// never more ticks than its duration holds.
func TestPoisonTicksPerLayer(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualDu, topNode(t, "lianqi"))
	d := dummy(f, east(3000))
	poison(f, me, d, 3)
	row := configRow(t, string(rowPoison))
	f.Advance(row.ms(t, "duration_ms") + 1000)
	ticks := hitsBy(f, me, "")
	if want := row.i64(t, "duration_ms") / row.i64(t, "tick_interval_ms"); int64(len(ticks)) != want {
		t.Fatalf("%d ticks, want %d", len(ticks), want)
	}
	for _, h := range ticks {
		if got := coefOf(t, h); got != 3*row.i64(t, "coefficient_fp") {
			t.Fatalf("tick coefficient %d, want 3 layers × %d", got, row.i64(t, "coefficient_fp"))
		}
		f.AssertFormula(h)
	}
}

// 蚀骨引 (bcd_d1, 04 §7.2, §7.3; 总指挥 2026-12-30): refused without the
// caster's own 毒蚀 (nothing spent; another alchemist's layers do not make
// it castable); from one own layer it settles coefficient_fp per own layer
// (at most the detonate row's flat_value) and clears the caster's layers
// only: another alchemist's layers neither count nor go.
func TestDetonateByLayers(t *testing.T) {
	for _, others := range []int{0, 3} {
		rec := &refusals{TB: t}
		f0 := combattest.New(rec, combattest.Options{Registry: registry(t, nil)})
		me0 := caster(f0, manualDu, 0, "bcd_d1")
		d0 := dummy(f0, east(3000))
		poison(f0, caster(f0, manualDu, 0), d0, others)
		mp := f0.MP(me0)
		f0.Cast(me0, "bcd_d1", combattest.Aim{Target: d0})
		f0.Advance(500)
		if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "CONDITION") || f0.MP(me0) != mp {
			t.Fatalf("蚀骨引 without own 毒蚀 (%d others'): refusals %v, mana %d→%d", others, rec.msgs, mp, f0.MP(me0))
		}
	}
	coef := configRow(t, "bcd_d1").i64(t, "coefficient_fp")
	limit := int(configRow(t, "bcd_d1_detonate").i64(t, "flat_value"))
	for layers := 1; layers <= limit; layers++ {
		for _, others := range []int{0, 2} {
			f := fixture(t, nil)
			me := caster(f, manualDu, 0, "bcd_d1")
			d := dummy(f, east(3000))
			poison(f, me, d, layers)
			poison(f, caster(f, manualDu, 0), d, others)
			castAt(t, f, me, "bcd_d1", combattest.Aim{Target: d})
			hs := hitsBy(f, me, "bcd_d1")
			if len(hs) != 1 || coefOf(t, hs[0]) != coef*int64(layers) || hs[0].Report.Mods[0].Stacks != layers {
				t.Fatalf("%d own layers, %d others': hits %+v", layers, others, hs)
			}
			f.AssertFormula(hs[0])
			if got := f.Stacks(d, statusPoison); got != others {
				t.Fatalf("%d own layers, %d others': %d left after 蚀骨引, want the others'", layers, others, got)
			}
		}
	}
}

// 百毒归炉 (bcd_d2, 04 §7.2; 总指挥 2026-12-30): every enemy within its
// radius settles the remaining damage of the caster's own 毒蚀 now at the
// settle row's ratio and loses those layers; another alchemist's 毒蚀 on
// the same enemy is not settled and stays; an enemy outside keeps its
// poison.
func TestFurnaceSettlesRemainingPoison(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualDu, 0, "bcd_d2")
	in1, in2 := dummy(f, east(1500)), dummy(f, north(2000))
	radius := configRow(t, "bcd_d2").mm(t, "radius")
	out := dummy(f, east(radius+1500))
	for _, d := range []api.EntityID{in1, in2, out} {
		poison(f, me, d, 3)
	}
	other := caster(f, manualDu, 0)
	poison(f, other, in1, 2)
	row := configRow(t, string(rowPoison))
	f.Advance(row.ms(t, "tick_interval_ms")*2 + 200) // two ticks landed
	castAt(t, f, me, "bcd_d2", combattest.Aim{})
	ratio := num.RatioFP(configRow(t, "bcd_d2_settle").i64(t, "coefficient_fp"))
	total := row.i64(t, "duration_ms") / row.i64(t, "tick_interval_ms")
	for _, d := range []api.EntityID{in1, in2} {
		hs := earlyHits(f, d, rowPoison)
		if len(hs) != 1 {
			t.Fatalf("target %d: %d early hits", d, len(hs))
		}
		want, _ := (num.RatioFP(row.i64(t, "coefficient_fp")) * num.RatioFP(total-2)).Mul(ratio, num.Floor)
		if got := coefOf(t, hs[0]); got != 3*int64(want) {
			t.Fatalf("target %d: early coefficient %d, want 3 layers × %d", d, got, want)
		}
		if hs[0].Source != me {
			t.Fatalf("target %d: early hit from %d, want the caster", d, hs[0].Source)
		}
		f.AssertFormula(hs[0])
		want0 := 0
		if d == in1 {
			want0 = 2 // the other alchemist's layers stay
		}
		if f.Stacks(d, statusPoison) != want0 {
			t.Fatalf("target %d keeps %d layers, want %d", d, f.Stacks(d, statusPoison), want0)
		}
	}
	if len(earlyHits(f, out, rowPoison)) != 0 || f.Stacks(out, statusPoison) != 3 {
		t.Fatal("the target outside the radius was settled")
	}
}
