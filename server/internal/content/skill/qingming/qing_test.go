package qingming_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 青元炼气（04 §5.3）：each basic attack hit gives one layer of 剑气, up to
// the status's max layers; the layers last the node's duration from the
// latest gain. A skill hit gives none.
func TestQingSwordQiFromBasicAttacks(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualQing, "qmj_a1")
	d := dummy(f, east(2000))
	maxLayers := int(configRow(t, string(statusQi)).i64(t, "max_stacks"))
	dur := configRow(t, "qmj_qing_lianqi").ms(t, "duration_ms")

	castAt(t, f, me, "qmj_a1", combattest.Aim{Facing: 0})
	if f.Stacks(me, statusQi) != 0 {
		t.Fatal("斩风 hit gave 剑气")
	}
	for i := 1; i <= maxLayers+1; i++ {
		basicHit(t, f, me, d)
		if got, want := f.Stacks(me, statusQi), min(i, maxLayers); got != want {
			t.Fatalf("after %d basic hits: 剑气 %d, want %d", i, got, want)
		}
	}
	if ev := applied(f, me, "qmj_qing_lianqi"); len(ev) == 0 || ev[len(ev)-1].Event.Status != statusQi {
		t.Fatalf("combat.effect.applied for 剑气: %+v", ev)
	}
	// Out of combat clears 剑气 before its own duration would end it
	// (end_rules OUT_OF_COMBAT; the PVE window is shorter than the layers).
	if pveWindow(t)+tick(t) >= dur {
		t.Fatalf("the PVE combat window %d no longer ends before 剑气 (%d): rewrite this check", pveWindow(t), dur)
	}
	f.Advance(pveWindow(t) + tick(t))
	if f.Stacks(me, statusQi) != 0 {
		t.Fatal("剑气 survived leaving combat")
	}
}

// 剑气 layers expire at the node duration after the latest gain while the
// swordsman stays in combat (a skill keeps the combat going but gives no
// layer).
func TestQingSwordQiDuration(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualQing, "qmj_a1", "qmj_a3")
	d := dummy(f, east(2000))
	dur := configRow(t, "qmj_qing_lianqi").ms(t, "duration_ms")
	basicHit(t, f, me, d)
	gained := f.Now()
	// Skill hits keep the combat going past the layers' end: one at once,
	// one before the PVE window from it closes.
	castAt(t, f, me, "qmj_a1", combattest.Aim{Facing: 0})
	f.Advance(pveWindow(t) / 2)
	castAt(t, f, me, "qmj_a3", combattest.Aim{Facing: 0})
	if f.Now()+pveWindow(t) <= gained+dur {
		t.Fatalf("combat ends at %d, before the 剑气 expiry %d: rewrite this check", f.Now()+pveWindow(t), gained+dur)
	}
	f.Advance(gained + dur - tick(t) - f.Now())
	if f.Stacks(me, statusQi) != 1 {
		t.Fatal("剑气 ended before its duration")
	}
	f.Advance(tick(t))
	if f.Stacks(me, statusQi) != 0 {
		t.Fatal("剑气 outlived its duration")
	}
}

// 剑气回环 without 剑气 settles with the low-coefficient row
// (without_status_factor); with 剑气 it settles at its own coefficient and
// consumes every layer.
func TestHuihuanSwordQi(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualQing, "qmj_q1")
	d, d2 := dummy(f, east(2000)), dummy(f, west(2000)) // two targets: no single-target factor
	castAt(t, f, me, "qmj_q1", combattest.Aim{})
	for _, h := range hitsBy(f, me, "qmj_q1") {
		if got := modsOf(h, api.ModFactor); !slices.Equal(got, []api.EffectID{"qmj_q1_sword_qi"}) {
			t.Fatalf("剑气回环 without 剑气: factor rows %v", got)
		}
		f.AssertFormula(h)
	}
	f.Advance(f.CooldownEnd(me, "qmj_q1") - f.Now())
	basicHit(t, f, me, d)
	basicHit(t, f, me, d2)
	before := len(hitsBy(f, me, "qmj_q1"))
	castAt(t, f, me, "qmj_q1", combattest.Aim{})
	hs := hitsBy(f, me, "qmj_q1")[before:]
	if len(hs) != 2 {
		t.Fatalf("剑气回环 hit %d targets, want 2", len(hs))
	}
	for _, h := range hs {
		if len(h.Report.Mods) != 0 {
			t.Fatalf("剑气回环 with 剑气: modifiers %+v", h.Report.Mods)
		}
	}
	if f.Stacks(me, statusQi) != 0 {
		t.Fatal("剑气回环 left 剑气")
	}
}
