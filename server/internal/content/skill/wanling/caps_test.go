package wanling_test

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/wanling"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// P2-A05 extra acceptance (总指挥 2026-12-29): the beast tamer's derived
// triggers are bound by the kernel's trigger caps (02_requirements/05
// §8.1): each is a registered trigger source with its interval (declared,
// or trigger.default_icd_ms), fires only when it produces its effect, at
// most once per target and root event, and carries the root.

const combatRules = "combat/params/COMBAT-COMBAT-RULES-V1.yaml"

func firesOf(f combattest.Fixture, holder api.EntityID, effect api.EffectID) []combattest.Fire {
	var out []combattest.Fire
	for _, x := range f.Fires(holder) {
		if x.Effect == effect {
			out = append(out, x)
		}
	}
	return out
}

// 契兽诀炼气's hit counter is a registered trigger source with the default
// interval: the counting hits are not fires; the hit that forms the mark
// is the one fire, on its target, under that hit's root event.
func TestQiLianqiTriggerCapped(t *testing.T) {
	f := fixture(t, nil)
	src, ok := f.TriggerSource("wly_qi_lianqi")
	if def := num.Millis(param(t, combatRules, "trigger.default_icd_ms")); !ok || src.Event != "HIT" || src.Declared || src.Interval != def {
		t.Fatalf("trigger source %+v (%v), want HIT with the default interval %d", src, ok, def)
	}
	need := int(configRow(t, "wly_qi_lianqi").i64(t, "flat_value"))
	me := caster(f, manualQi, topNode(t, "lianqi"))
	d := dummy(f, east(3000))
	for range need {
		basicHit(t, f, me, d)
	}
	if f.Stacks(d, statusMark) == 0 {
		t.Fatal("no mark after the counted hits")
	}
	hs := hitsBy(f, me, "wly_a0")
	root, _ := rollOf(t, hs[len(hs)-1])
	fires := firesOf(f, me, "wly_qi_lianqi")
	if len(fires) != 1 || fires[0].Target != d || fires[0].Root != root {
		t.Fatalf("fires %+v, want one on %d under root %d", fires, d, root)
	}
}

// 御风诀筑基's cooldown cut is a registered trigger source with its
// declared interval: a 灵弹 hit is no fire, a 缚灵术 hit fires once under
// its root and the cut lands after that hit settled.
func TestFengZhujiTriggerCapped(t *testing.T) {
	f := fixture(t, nil)
	m := regexp.MustCompile(`icd_ms: (\d+)`).FindStringSubmatch(configRow(t, "wly_feng_zhuji")["trigger"])
	if m == nil {
		t.Fatal("wly_feng_zhuji declares no icd_ms")
	}
	icd, _ := strconv.ParseInt(m[1], 10, 64)
	src, ok := f.TriggerSource("wly_feng_zhuji")
	if !ok || src.Event != "HIT" || !src.Declared || src.Interval != num.Millis(icd) {
		t.Fatalf("trigger source %+v (%v), want HIT with its declared %d ms", src, ok, icd)
	}
	me := caster(f, manualFeng, topNode(t, "zhuji"), "wly_a2", "wly_a3")
	d := dummy(f, east(4000))
	f.Move(me, north(10_000))
	castAt(t, f, me, "wly_a3", combattest.Aim{Facing: 0})
	f.Move(me, origin)
	basicHit(t, f, me, d)
	if n := len(firesOf(f, me, "wly_feng_zhuji")); n != 0 {
		t.Fatalf("%d fires after a 灵弹 hit", n)
	}
	castAt(t, f, me, "wly_a2", combattest.Aim{Point: east(4000)})
	hs := hitsBy(f, me, "wly_a2")
	if len(hs) == 0 {
		t.Fatal("缚灵术 did not hit")
	}
	root, _ := rollOf(t, hs[0])
	fires := firesOf(f, me, "wly_feng_zhuji")
	if len(fires) != 1 || fires[0].Root != root || fires[0].At < hs[0].At {
		t.Fatalf("fires %+v, want one under 缚灵术's root %d at or after %d", fires, root, hs[0].At)
	}
}

// capProbe is a trigger source on HIT that marks each fire with a no-op
// row (so the call counts as a fire) and counts its calls.
type capProbe struct {
	api.BaseEffect
	calls *int
}

func (p capProbe) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	*p.calls++
	return ctx.ApplyEffect(api.EffectSpec{Target: ev.Target, Effect: "cap_note"})
}

// 万灵同契's strikes all settle under the cast's root event: a trigger
// source on the tamer fires once on the target for the three strikes, and
// the strikes are not derived settlements (none is dropped by the rate
// cap).
func TestStrikesShareOneRootForTriggers(t *testing.T) {
	calls := 0
	reg := api.NewRegistry()
	if err := wanling.Register(reg); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterEffect("cap_probe", capProbe{calls: &calls}); err != nil {
		t.Fatal(err)
	}
	f := combattest.New(t, combattest.Options{Registry: reg, Effects: []map[string]any{
		{"id": "cap_probe", "effect_id": "cap_probe", "effect_kind": "TAG", "handler_id": "cap_probe", "duration_ms": int64(600_000),
			"trigger": map[string]any{"event": "HIT"}},
		{"id": "cap_note", "effect_id": "cap_note", "effect_kind": "TAG"},
	}})
	n, every := strikeRow(t)
	me := caster(f, manualQi, 0, "wly_q1", "wly_q2")
	d := dummy(f, east(3000))
	markedTarget(t, f, me, d)
	f.ApplyEffect(me, me, "cap_probe")
	calls = 0
	castAt(t, f, me, "wly_q2", combattest.Aim{Target: d})
	f.Advance(num.Millis(n) * every)
	hs := hitsBy(f, me, "wly_q2")
	if len(hs) != n {
		t.Fatalf("%d strikes, want %d", len(hs), n)
	}
	root, _ := rollOf(t, hs[0])
	fires := firesOf(f, me, "cap_probe")
	if calls != 1 || len(fires) != 1 || fires[0].Root != root || fires[0].Target != d {
		t.Fatalf("probe called %d times, fires %+v; want one fire on %d under root %d", calls, fires, d, root)
	}
	if f.DerivedDropped() != 0 {
		t.Fatalf("%d strikes dropped as derived settlements", f.DerivedDropped())
	}
}

// ISS-379 (总指挥 2026-12-29): 御风诀筑基's cut acts on the tamer itself
// (trigger.acts_on SELF), so a 缚灵术 hitting two targets takes
// flat_value off 御风步's cooldown once, not once per target.
func TestFengZhujiSelfOncePerRoot(t *testing.T) {
	f := fixture(t, nil)
	if src, ok := f.TriggerSource("wly_feng_zhuji"); !ok || !src.Self {
		t.Fatalf("trigger source %+v (%v), want acts_on SELF", src, ok)
	}
	cut := num.Millis(configRow(t, "wly_feng_zhuji").i64(t, "flat_value"))
	me := caster(f, manualFeng, topNode(t, "zhuji"), "wly_a2", "wly_a3")
	d1 := dummy(f, east(4000))
	d2 := dummy(f, api.Vec2{X: east(4000).X, Y: origin.Y + 500})
	f.Move(me, north(10_000))
	castAt(t, f, me, "wly_a3", combattest.Aim{Facing: 0})
	f.Move(me, origin)
	before := f.CooldownEnd(me, "wly_a3")
	castAt(t, f, me, "wly_a2", combattest.Aim{Point: east(4000)})
	hs := hitsBy(f, me, "wly_a2")
	if len(hs) != 2 || hs[0].Report.Target == hs[1].Report.Target || (hs[0].Report.Target != d1 && hs[0].Report.Target != d2) {
		t.Fatalf("缚灵术 hits %d, want one on each of 2 dummies", len(hs))
	}
	if got := before - f.CooldownEnd(me, "wly_a3"); got != cut {
		t.Fatalf("御风步 cooldown cut by %d ms, want %d once", got, cut)
	}
	if n := len(firesOf(f, me, "wly_feng_zhuji")); n != 1 {
		t.Fatalf("%d fires, want 1", n)
	}
}
