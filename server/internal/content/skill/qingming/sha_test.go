package qingming_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 杀伐炼气（04 §5.3）：three effective sword hits on the same target form
// 破绽 on it, which lasts the node's duration; the count is per target.
func TestShaFlawFormsAfterNodeHits(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualSha)
	d, other := dummy(f, east(2000)), dummy(f, north(2000))
	node := configRow(t, "qmj_sha_lianqi")
	need, dur := int(node.i64(t, "flat_value")), node.ms(t, "duration_ms")

	basicHit(t, f, me, other) // a hit on another target does not count for d
	for i := 1; i <= need; i++ {
		basicHit(t, f, me, d)
		want := 0
		if i == need {
			want = 1
		}
		if got := f.Stacks(d, statusFlaw); got != want {
			t.Fatalf("after %d hits on the dummy: 破绽 %d, want %d", i, got, want)
		}
	}
	if f.Stacks(other, statusFlaw) != 0 {
		t.Fatal("one hit on the other dummy formed 破绽")
	}
	ev := applied(f, d, "qmj_sha_lianqi")
	if len(ev) != 1 || ev[0].Event.Status != statusFlaw || ev[0].Event.Stacks != 1 {
		t.Fatalf("combat.effect.applied for 破绽: %+v", ev)
	}
	f.Advance(dur - tick(t))
	if f.Stacks(d, statusFlaw) != 1 {
		t.Fatal("破绽 ended before its duration")
	}
	f.Advance(tick(t))
	if f.Stacks(d, statusFlaw) != 0 {
		t.Fatal("破绽 outlived its duration")
	}
}

// 断岳 on a target carrying 破绽 consumes it and settles with the burst row
// as a damage bonus (consume_target_status_bonus); without 破绽 it settles
// plainly. The hit still equals the formula library's result.
func TestDuanyueConsumesFlaw(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualSha, "qmj_s1")
	d := dummy(f, east(2000))
	castAt(t, f, me, "qmj_s1", combattest.Aim{Target: d})
	plain := hitsBy(f, me, "qmj_s1")
	if len(plain) != 1 || len(plain[0].Report.Mods) != 0 {
		t.Fatalf("断岳 without 破绽: %+v", plain)
	}
	f.Advance(f.CooldownEnd(me, "qmj_s1") - f.Now())
	formFlaw(t, f, me, d)
	castAt(t, f, me, "qmj_s1", combattest.Aim{Target: d})
	hs := hitsBy(f, me, "qmj_s1")
	last := hs[len(hs)-1]
	if got := modsOf(last, api.ModDamageBonus); !slices.Equal(got, []api.EffectID{"qmj_s1_flaw_burst"}) {
		t.Fatalf("断岳 on 破绽: damage bonus rows %v", got)
	}
	if want := configRow(t, "qmj_s1_flaw_burst").i64(t, "coefficient_fp"); int64(last.Report.Mods[0].Coefficient) != want {
		t.Fatalf("burst step %d, row %d", last.Report.Mods[0].Coefficient, want)
	}
	if f.Stacks(d, statusFlaw) != 0 {
		t.Fatal("断岳 left 破绽 on the target")
	}
	f.AssertFormula(last)
}

// 追魂剑 needs 破绽 on its target (require_target_status): refused without
// it (SKILL_CONDITION_UNMET), cast with it, and it keeps the 破绽.
func TestZhuihunNeedsFlaw(t *testing.T) {
	rec := &refusals{TB: t}
	f := combattest.New(rec, combattest.Options{Registry: registry(t)})
	me := caster(f, manualSha, "qmj_s2")
	d := dummy(f, east(5000))
	f.Cast(me, "qmj_s2", combattest.Aim{Target: d})
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "CONDITION_UNMET") {
		t.Fatalf("追魂剑 without 破绽: %v", rec.msgs)
	}
	f.Move(d, east(2000))
	formFlaw(t, f, me, d)
	f.Move(d, east(5000))
	castAt(t, f, me, "qmj_s2", combattest.Aim{Target: d})
	if len(rec.msgs) != 1 {
		t.Fatalf("追魂剑 on 破绽 refused: %v", rec.msgs)
	}
	if len(hitsBy(f, me, "qmj_s2")) != 1 || f.Stacks(d, statusFlaw) != 1 {
		t.Fatalf("追魂剑 hits %d, 破绽 %d", len(hitsBy(f, me, "qmj_s2")), f.Stacks(d, statusFlaw))
	}
}

// The manual picks the node passive: a 青元 swordsman's hits never form
// 破绽, a 杀伐 swordsman's basic attacks never give 剑气.
func TestManualSelectsPassive(t *testing.T) {
	f := fixture(t, nil)
	qing, sha := caster(f, manualQing), caster(f, manualSha)
	d := dummy(f, east(2000))
	need := int(configRow(t, "qmj_sha_lianqi").i64(t, "flat_value"))
	for range need + 1 {
		basicHit(t, f, qing, d)
	}
	if f.Stacks(d, statusFlaw) != 0 {
		t.Fatal("青元 hits formed 破绽")
	}
	basicHit(t, f, sha, d)
	if f.Stacks(sha, statusQi) != 0 {
		t.Fatal("杀伐 basic attack gave 剑气")
	}
	if f.Stacks(qing, statusQi) == 0 {
		t.Fatal("青元 basic attacks gave no 剑气")
	}
}
