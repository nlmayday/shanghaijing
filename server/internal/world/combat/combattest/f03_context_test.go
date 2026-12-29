package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// P2-F03 contract change (总指挥 2026-12-30; combat-and-items.md 合同变更):
// two context capabilities, no second pipeline.

const (
	f03Poison = api.StatusID("poison_dot")
	f03Dot    = api.EffectID("bcd_du_lianqi") // 毒蚀: 6 s, a tick a second, 10% a layer
	f03Ratio  = api.EffectID("bcd_d2_settle") // 百毒归炉's share, coefficient_fp 5000
	f03Layers = api.EffectID("bcd_d1_detonate")
)

// stacked settles each hit with a ModStacks modifier of row.
type stacked struct {
	api.BaseSkill
	row api.EffectID
}

func (s stacked) OnHit(ctx api.Context, _ api.Cast, tgt api.EntityID) error {
	_, err := ctx.SettleDefault(tgt, api.HitMod{Effect: s.row, Use: api.ModStacks})
	return err
}

// settler settles the remaining poison on each target instead of hitting.
type settler struct {
	api.BaseSkill
	n *int
}

func (s settler) OnHit(ctx api.Context, _ api.Cast, tgt api.EntityID) error {
	n, err := ctx.SettleDot(api.DotSettleSpec{Target: tgt, Dot: f03Dot, Ratio: f03Ratio})
	*s.n += n
	return err
}

func f03Fixture(t *testing.T, b api.SkillBehavior, extra ...map[string]any) *fixture {
	t.Helper()
	reg := api.NewRegistry()
	if err := reg.RegisterSkill("f03_test", b); err != nil {
		t.Fatal(err)
	}
	return New(t, Options{Registry: reg, Behaviors: map[api.SkillID]api.BehaviorID{"qmj_a0": "f03_test"}, Effects: extra}).(*fixture)
}

func poisonOnce(f *fixture, src, tgt api.EntityID, layers int) {
	for range layers {
		f.ApplyEffect(src, tgt, f03Dot)
	}
}

// A layered damage over time ticks at its layers (04 §7.3: 每层每秒10%).
func TestF03LayeredDotTicksAtLayers(t *testing.T) {
	f := New(t, Options{}).(*fixture)
	me := f.Caster(CasterSpec{Class: "bcd", Node: 5})
	d := f.Dummy(DummySpec{HPMax: 1 << 40, At: api.Vec2{X: 1500}})
	poisonOnce(f, me, d, 3)
	f.AssertStacks(d, f03Poison, 3)
	f.Advance(1000)
	var ticks []Hit
	for _, h := range f.Hits() {
		if f.details[h.idx].Periodic {
			ticks = append(ticks, h)
		}
	}
	if len(ticks) != 1 {
		t.Fatalf("ticks %d after 1 s, want 1", len(ticks))
	}
	if got := f.details[ticks[0].idx].Dot.HitInput(f.details[ticks[0].idx].Tick).Coefficient; got != 3000 {
		t.Fatalf("tick coefficient %d, want 3 layers × 1000", got)
	}
	f.AssertFormula(ticks[0])
}

// Capability 1: a ModStacks modifier multiplies this hit's skill
// coefficient by the target's layers of the row's status (read only),
// capped at the row's flat_value; the step records the layers; no layer,
// factor 0. The layers are not touched.
func TestF03ModStacksScalesByLayers(t *testing.T) {
	cap2 := map[string]any{"id": "t_two_layers", "effect_id": "t_two_layers", "effect_kind": "TAG", "status_id": "poison_dot",
		"flat_value": int64(2), "can_crit": false}
	for _, tc := range []struct {
		name   string
		row    api.EffectID
		layers int
		factor int64
	}{{"three of cap three", f03Layers, 3, 3}, {"two of cap three", f03Layers, 2, 2}, {"three of cap two", "t_two_layers", 3, 2},
		{"none", f03Layers, 0, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			f := f03Fixture(t, stacked{row: tc.row}, cap2)
			me := f.Caster(CasterSpec{Class: "qmj", Node: 5})
			d := f.Dummy(DummySpec{HPMax: 1 << 40, At: api.Vec2{X: 1500}})
			poisonOnce(f, me, d, tc.layers)
			f.Cast(me, "qmj_a0", Aim{Target: d})
			f.Advance(300)
			hs := f.hitsBy(me, "qmj_a0")[d]
			if len(hs) != 1 || len(hs[0].Report.Mods) != 1 {
				t.Fatalf("hits %+v all %+v", hs, f.Hits())
			}
			m := hs[0].Report.Mods[0]
			in := f.details[hs[0].idx].In
			if m.Use != api.ModStacks || m.Stacks != int(tc.factor) || m.Coefficient != num.RatioFP(tc.factor)*num.RatioOne ||
				in.Coefficient != hs[0].Report.BaseCoefficient*num.RatioFP(tc.factor) {
				t.Fatalf("step %+v, coefficient %d from %d, want × %d", m, in.Coefficient, hs[0].Report.BaseCoefficient, tc.factor)
			}
			f.AssertFormula(hs[0])
			f.AssertStacks(d, f03Poison, tc.layers)
		})
	}
}

// Capability 2: the remaining ticks of a damage over time settle now as one
// hit through the same pipeline (its detail marks the DoT row, the ticks
// left and the ratio), at the DoT's locked snapshot, credited to its
// source; the instance is removed and ticks no more.
func TestF03SettleDotEarly(t *testing.T) {
	n := 0
	f := f03Fixture(t, settler{n: &n})
	me := f.Caster(CasterSpec{Class: "qmj", Node: 5})
	healer := f.Caster(CasterSpec{Class: "bcd", Node: 5, At: api.Vec2{Y: 3000}})
	d := f.Dummy(DummySpec{HPMax: 1 << 40, At: api.Vec2{X: 1500}})
	poisonOnce(f, healer, d, 3)
	f.Advance(2500) // two ticks landed, four left
	f.Cast(me, "qmj_a0", Aim{Target: d})
	f.Advance(300)
	if n != 1 {
		t.Fatalf("settled %d instances, want 1", n)
	}
	var early []Hit
	for _, h := range f.Hits() {
		if f.details[h.idx].Effect == string(f03Dot) {
			early = append(early, h)
		}
	}
	if len(early) != 1 {
		t.Fatalf("early hits %d, want 1", len(early))
	}
	h, det := early[0], f.details[early[0].idx]
	if h.Ref.Effect != f03Dot || h.Source != healer || det.Early.Remaining != 4 || det.Early.Ratio != 5000 ||
		det.Dot.HitInput(det.Tick).Coefficient != 3*1000*4/2 || h.Report.Hit.Final <= 0 {
		t.Fatalf("early hit %+v detail early %+v", h, det.Early)
	}
	f.AssertFormula(h)
	f.AssertStacks(d, f03Poison, 0)
	before := len(f.Hits())
	f.Advance(5000)
	if len(f.Hits()) != before {
		t.Fatal("the settled damage over time kept ticking")
	}
	// Nothing to settle: no hit, no error.
	f.Advance(max(f.CooldownEnd(me, "qmj_a0")-f.Now(), 300))
	f.Cast(me, "qmj_a0", Aim{Target: d})
	f.Advance(300)
	if n != 1 || len(f.Hits()) != before {
		t.Fatalf("settled %d, hits %d after a cast on a clean target", n, len(f.Hits())-before)
	}
}
