package baicao_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 回春经 nodes (04 §7.3; P2-F03b post-heal timing, 总指挥 2026-12-30).

const (
	rowHuiLianqi   = api.EffectID("bcd_hui_lianqi")
	rowHuiZhuji    = api.EffectID("bcd_hui_zhuji")
	statusVitality = api.StatusID("vitality")
)

// applied counts combat.effect.applied events of row on subject.
func applied(f combattest.Fixture, row api.EffectID, subject api.EntityID) int {
	n := 0
	for _, e := range f.Events() {
		if e.Event.Name == "combat.effect.applied" && e.Event.Ref.Effect == row && e.Event.Subject == subject {
			n++
		}
	}
	return n
}

// waitReady advances until me's skill is off cooldown.
func waitReady(f combattest.Fixture, me api.EntityID, skill api.SkillID) {
	if end := f.CooldownEnd(me, skill); end > f.Now() {
		f.Advance(end - f.Now())
	}
}

// 回春经炼气: 回春术's effective heal gives the caster 1 layer of 生息 for
// the row's duration; a heal that restores nothing (full target) gives
// none; a heal from another source (the heal row applied outside 回春术)
// gives none. The node acts on 回春术 as its node parameter lists.
func TestHuiLianqiVitalityAfterEffectiveHeal(t *testing.T) {
	if got := nodeSkills(t, string(rowHuiLianqi)); len(got) != 1 || got[0] != "bcd_a2" {
		t.Fatalf("node.bcd_hui_lianqi.skill_ids %v; the module acts on bcd_a2", got)
	}
	f := fixture(t, nil)
	me := caster(f, manualHui, topNode(t, "lianqi"), "bcd_a2")
	friend := ally(f, east(3000))
	f.SetHP(friend, maxHP(f, friend)/4)
	castAt(t, f, me, "bcd_a2", combattest.Aim{Target: friend})
	if n := f.Stacks(me, statusVitality); n != 1 {
		t.Fatalf("生息 %d after an effective 回春术, want 1", n)
	}
	dur := configRow(t, string(rowHuiLianqi)).ms(t, "duration_ms")
	f.Advance(dur)
	if n := f.Stacks(me, statusVitality); n != 0 {
		t.Fatalf("生息 %d after its %d ms", n, dur)
	}

	full := fixture(t, nil)
	me = caster(full, manualHui, topNode(t, "lianqi"), "bcd_a2")
	friend = ally(full, east(3000))
	castAt(t, full, me, "bcd_a2", combattest.Aim{Target: friend})
	if n := full.Stacks(me, statusVitality); n != 0 {
		t.Fatalf("生息 %d after healing a full target", n)
	}
	full.SetHP(friend, maxHP(full, friend)/4)
	full.ApplyEffect(me, friend, "bcd_a2_heal")
	if n := full.Stacks(me, statusVitality); n != 0 {
		t.Fatalf("生息 %d after a heal outside 回春术", n)
	}
}

// hpBelowBPS is the threshold of 回春经筑基's trigger condition
// TARGET_HP_BELOW_<percent>, in basis points.
func hpBelowBPS(t *testing.T, cond string) int64 {
	t.Helper()
	pct, err := strconv.ParseInt(strings.TrimPrefix(cond, "TARGET_HP_BELOW_"), 10, 64)
	if err != nil {
		t.Fatalf("condition %q: %v", cond, err)
	}
	return pct * 100
}

// 回春经筑基: healing a target below the condition's share of its max HP
// (before the heal) adds the row's shield (max_hp_ratio_bps of the
// target's max HP) on that target, once per trigger interval; a heal on a
// target at or above the threshold adds nothing and does not spend the
// window.
func TestHuiZhujiShieldOnLowTarget(t *testing.T) {
	f := fixture(t, nil)
	src, ok := f.TriggerSource(rowHuiZhuji)
	if !ok || src.Event != "HEAL" || !src.Declared {
		t.Fatalf("trigger source %+v %v", src, ok)
	}
	below := hpBelowBPS(t, src.Condition)
	me := caster(f, manualHui, topNode(t, "zhuji"), "bcd_a2")
	friend := ally(f, east(3000))
	m := maxHP(f, friend)
	at := func(bps int64) { f.SetHP(friend, m*bps/num.BPSScale) }

	at(below) // exactly at the threshold: not below
	castAt(t, f, me, "bcd_a2", combattest.Aim{Target: friend})
	if n := applied(f, rowHuiZhuji, friend); n != 0 || f.Shield(friend) != 0 {
		t.Fatalf("shield at the threshold: %d applied, %d shield", n, f.Shield(friend))
	}
	waitReady(f, me, "bcd_a2")
	start := f.Now()
	at(below - 100)
	castAt(t, f, me, "bcd_a2", combattest.Aim{Target: friend})
	want := m * configRow(t, string(rowHuiZhuji)).i64(t, "max_hp_ratio_bps") / num.BPSScale
	if n := applied(f, rowHuiZhuji, friend); n != 1 || f.Shield(friend) != want {
		t.Fatalf("below the threshold: %d applied, shield %d, want %d", n, f.Shield(friend), want)
	}
	dur := configRow(t, string(rowHuiZhuji)).ms(t, "duration_ms") // placeholder, 总指挥 2026-12-30
	f.Advance(dur - tick(t))
	if f.Shield(friend) != want {
		t.Fatalf("shield %d before its %d ms, want %d", f.Shield(friend), dur, want)
	}
	f.Advance(2 * tick(t))
	if got := f.Shield(friend); got != 0 {
		t.Fatalf("shield %d after its %d ms", got, dur)
	}
	waitReady(f, me, "bcd_a2")
	if f.Now() >= start+src.Interval {
		t.Fatalf("回春术 cooldown %d not shorter than the interval %d: the window case is untestable", f.Now()-start, src.Interval)
	}
	at(below - 100)
	castAt(t, f, me, "bcd_a2", combattest.Aim{Target: friend})
	if n := applied(f, rowHuiZhuji, friend); n != 1 {
		t.Fatalf("within the interval: %d applied", n)
	}
	f.Advance(start + src.Interval - f.Now())
	waitReady(f, me, "bcd_a2")
	at(below - 100)
	castAt(t, f, me, "bcd_a2", combattest.Aim{Target: friend})
	if n := applied(f, rowHuiZhuji, friend); n != 2 {
		t.Fatalf("after the interval: %d applied", n)
	}
}
