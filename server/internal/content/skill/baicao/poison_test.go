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
	var ticks []combattest.Hit
	for _, h := range hitsBy(f, me, "") {
		ticks = append(ticks, h)
	}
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

// 蚀骨引 (bcd_d1, 04 §7.2, §7.3): refused without 毒蚀 (nothing spent);
// with layers it settles coefficient_fp per layer (at most the detonate
// row's flat_value) and clears the layers. The kernel's ready check still
// holds the cast until the layers are full (the timeline binding's
// MinStacks = flat_value, P0-A.md "毒蚀叠满后才能使用蚀骨引"; reported as a
// gap against 04 §7.2 "无毒蚀不能使用"), so the full layers are cast here;
// the per-layer scaling below the cap is the ModStacks capability's test
// (combattest TestF03ModStacksScalesByLayers).
func TestDetonateByLayers(t *testing.T) {
	rec := &refusals{TB: t}
	f0 := combattest.New(rec, combattest.Options{Registry: registry(t, nil)})
	me0 := caster(f0, manualDu, 0, "bcd_d1")
	d0 := dummy(f0, east(3000))
	mp := f0.MP(me0)
	f0.Cast(me0, "bcd_d1", combattest.Aim{Target: d0})
	f0.Advance(500)
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "CONDITION") || f0.MP(me0) != mp {
		t.Fatalf("蚀骨引 without 毒蚀: refusals %v, mana %d→%d", rec.msgs, mp, f0.MP(me0))
	}
	coef := configRow(t, "bcd_d1").i64(t, "coefficient_fp")
	limit := int(configRow(t, "bcd_d1_detonate").i64(t, "flat_value"))
	for layers := limit; layers <= limit+1; layers++ {
		f := fixture(t, nil)
		me := caster(f, manualDu, 0, "bcd_d1")
		d := dummy(f, east(3000))
		poison(f, me, d, min(layers, limit))
		if layers > limit { // another alchemist's layer: every source counts, the row caps
			poison(f, caster(f, manualDu, 0), d, layers-limit)
		}
		castAt(t, f, me, "bcd_d1", combattest.Aim{Target: d})
		hs := hitsBy(f, me, "bcd_d1")
		if len(hs) != 1 || coefOf(t, hs[0]) != coef*int64(min(layers, limit)) || hs[0].Report.Mods[0].Stacks != min(layers, limit) {
			t.Fatalf("%d layers: hits %+v", layers, hs)
		}
		f.AssertFormula(hs[0])
		if f.Stacks(d, statusPoison) != 0 {
			t.Fatalf("%d layers: %d left after 蚀骨引", layers, f.Stacks(d, statusPoison))
		}
	}
}

// 百毒归炉 (bcd_d2, 04 §7.2): every enemy within its radius settles the
// remaining 毒蚀 damage now at the settle row's ratio, one hit per
// instance, and loses those layers; an enemy outside keeps its poison.
func TestFurnaceSettlesRemainingPoison(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualDu, 0, "bcd_d2")
	in1, in2 := dummy(f, east(1500)), dummy(f, north(2000))
	radius := configRow(t, "bcd_d2").mm(t, "radius")
	out := dummy(f, east(radius+1500))
	for _, d := range []api.EntityID{in1, in2, out} {
		poison(f, me, d, 3)
	}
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
		f.AssertFormula(hs[0])
		if f.Stacks(d, statusPoison) != 0 {
			t.Fatalf("target %d keeps %d layers", d, f.Stacks(d, statusPoison))
		}
	}
	if len(earlyHits(f, out, rowPoison)) != 0 || f.Stacks(out, statusPoison) != 3 {
		t.Fatal("the target outside the radius was settled")
	}
}
