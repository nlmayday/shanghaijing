package baicao_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// healed casts skill from me on target wounded to a quarter of its max HP
// and returns the HP it gained.
func healed(t *testing.T, f combattest.Fixture, me, target api.EntityID, skill api.SkillID) int64 {
	t.Helper()
	f.SetHP(target, maxHP(f, target)/4)
	before := f.HP(target)
	castAt(t, f, me, skill, combattest.Aim{Target: target})
	return f.HP(target) - before
}

// 回春术 (bcd_a2, 04 §7.2) heals a friendly target or the caster (target 0)
// through the healing pipeline: 禁疗 reduces it (the cleanse comes after
// the heal), and the five-second recovery budget caps it.
func TestRejuvenationHealsWithinAntiHealAndBudget(t *testing.T) {
	plain := fixture(t, nil)
	me := caster(plain, manualHui, 0, "bcd_a2")
	friend := ally(plain, east(3000))
	h0 := healed(t, plain, me, friend, "bcd_a2")
	if h0 <= 0 {
		t.Fatal("回春术 healed nothing")
	}
	self := healed(t, plain, me, me, "bcd_a2")
	if self <= 0 {
		t.Fatal("回春术 on the caster healed nothing")
	}

	f := fixture(t, nil)
	me = caster(f, manualHui, 0, "bcd_a2")
	friend = ally(f, east(3000))
	foe := dummy(f, east(6000))
	f.ApplyEffect(foe, friend, "bcd_a3_anti_heal")
	h1 := healed(t, f, me, friend, "bcd_a2")
	anti := configRow(t, "bcd_a3_anti_heal").i64(t, "flat_value")
	if want := h0 * (10000 - anti) / 10000; h1 < want-1 || h1 > want+1 {
		t.Fatalf("heal under 禁疗 %d, want about %d (plain %d)", h1, want, h0)
	}
	if f.Stacks(friend, statusAntiHeal) != 0 {
		t.Fatal("回春术 did not cleanse the 禁疗 after healing")
	}

	b := fixture(t, nil)
	me = caster(b, manualHui, 0, "bcd_a2")
	friend = ally(b, east(3000))
	for range 50 { // spend the five-second window
		b.SetHP(friend, 1)
		b.ApplyEffect(me, friend, "bcd_a2_heal")
	}
	b.SetHP(friend, 1)
	castAt(t, b, me, "bcd_a2", combattest.Aim{Target: friend})
	if got := b.HP(friend); got != 1 {
		t.Fatalf("回春术 past the recovery budget healed to %d", got)
	}
}

// 回春术's cleanse removes exactly one normally cleansable debuff (05
// §7.0.1); a hard control is never a candidate.
func TestRejuvenationCleansesOneDebuff(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualHui, 0, "bcd_a2")
	friend := ally(f, east(3000))
	foe := dummy(f, east(6000))
	f.ApplyEffect(foe, friend, "bcd_a3_anti_heal")
	f.ApplyEffect(foe, friend, "wly_f1_slow")
	f.ApplyEffect(foe, friend, "e01_stun")
	castAt(t, f, me, "bcd_a2", combattest.Aim{Target: friend})
	left := f.Stacks(friend, statusAntiHeal) + f.Stacks(friend, statusSlow)
	if left != 1 {
		t.Fatalf("%d of 禁疗 and 减速 left, want exactly one cleansed", left)
	}
	if f.Stacks(friend, "stun") == 0 {
		t.Fatal("the cleanse removed a hard control")
	}
}

// 封脉术 (bcd_a3, 04 §7.2; 05 §7.0.1 ANTI_HEAL): its hit puts 禁疗 for the
// row's duration; two casters' 禁疗 take the highest, not the sum; a
// normal cleanse removes it. Under 毒经筑基 (04 §7.3) a target carrying 毒蚀
// gets the node's raised 禁疗 for the same duration, still one cleanse.
func TestSealAntiHeal(t *testing.T) {
	row := configRow(t, "bcd_a3_anti_heal")
	f := fixture(t, nil)
	me := caster(f, manualDu, 0, "bcd_a3")
	other := caster(f, manualDu, 0, "bcd_a3")
	f.Move(other, north(1000))
	d := dummy(f, east(3000))
	castAt(t, f, me, "bcd_a3", combattest.Aim{Target: d})
	castAt(t, f, other, "bcd_a3", combattest.Aim{Target: d})
	f.Advance(tick(t))
	if got := f.Stat(d, attr.StatAntiHeal); got != row.i64(t, "flat_value") {
		t.Fatalf("禁疗 %d from two casters, want the highest %d", got, row.i64(t, "flat_value"))
	}
	if hs := hitsBy(f, me, "bcd_a3"); len(hs) != 1 || coefOf(t, hs[0]) != configRow(t, "bcd_a3").i64(t, "coefficient_fp") {
		t.Fatalf("封脉术 hits %+v", hs)
	}

	g := fixture(t, nil)
	me = caster(g, manualDu, 0, "bcd_a3")
	d = dummy(g, east(3000))
	castAt(t, g, me, "bcd_a3", combattest.Aim{Target: d})
	g.ApplyEffect(me, d, "bcd_a2_cleanse")
	g.Advance(tick(t))
	if g.Stacks(d, statusAntiHeal) != 0 || g.Stat(d, attr.StatAntiHeal) != 0 {
		t.Fatal("a normal cleanse left 封脉术's 禁疗")
	}
}

// 封脉术 under 毒经筑基 (04 §7.3): a target carrying 毒蚀 gets the node's
// raised 禁疗 for the plain row's duration (not extended), one instance;
// an unpoisoned target gets the plain one.
func TestSealDuZhuji(t *testing.T) {
	row := configRow(t, "bcd_a3_anti_heal")
	node := configRow(t, "bcd_du_zhuji").i64(t, "flat_value")
	for _, poisoned := range []bool{false, true} {
		z := fixture(t, nil)
		me := caster(z, manualDu, topNode(t, "zhuji"), "bcd_a3")
		d := dummy(z, east(3000))
		if poisoned {
			poison(z, me, d, 1)
		}
		castAt(t, z, me, "bcd_a3", combattest.Aim{Target: d})
		start := z.Now()
		z.Advance(tick(t))
		want := row.i64(t, "flat_value")
		if poisoned {
			want += node
		}
		if got := z.Stat(d, attr.StatAntiHeal); got != want {
			t.Fatalf("毒经筑基, poisoned %v: 禁疗 %d, want %d", poisoned, got, want)
		}
		z.Advance(start + row.ms(t, "duration_ms") - z.Now() + tick(t))
		if got := z.Stat(d, attr.StatAntiHeal); got != 0 {
			t.Fatalf("毒经筑基, poisoned %v: 禁疗 %d after the row's duration (the node must not extend it)", poisoned, got)
		}
		if poisoned {
			z2 := fixture(t, nil)
			me2 := caster(z2, manualDu, topNode(t, "zhuji"), "bcd_a3")
			d2 := dummy(z2, east(3000))
			poison(z2, me2, d2, 1)
			castAt(t, z2, me2, "bcd_a3", combattest.Aim{Target: d2})
			if n := z2.Stacks(d2, statusAntiHeal); n != 1 {
				t.Fatalf("%d 禁疗 instances under 毒经筑基, want one", n)
			}
			// 毒蚀 is normally cleansable too: the second cleanse takes
			// whichever the first left; the raised 禁疗 needs no more.
			z2.ApplyEffect(me2, d2, "bcd_a2_cleanse")
			z2.ApplyEffect(me2, d2, "bcd_a2_cleanse")
			z2.Advance(tick(t))
			if got := z2.Stat(d2, attr.StatAntiHeal); got != 0 || z2.Stacks(d2, statusPoison) != 0 {
				t.Fatalf("two cleanses left 禁疗 %d, 毒蚀 %d under 毒经筑基", got, z2.Stacks(d2, statusPoison))
			}
		}
	}
}

// 生息阵 (bcd_h1, 04 §7.2): a heal area ticking every tick_interval_ms
// from one interval after the commit; each tick heals at most the
// skill's max_targets friendly targets.
func TestLifeArrayTargetCap(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualHui, 0, "bcd_h1")
	center := east(5000)
	var allies []api.EntityID
	for i := range 7 {
		a := ally(f, api.Vec2{X: center.X + num.Millimetres(i%3-1)*600, Y: center.Y + num.Millimetres(i/3-1)*600})
		f.SetHP(a, maxHP(f, a)/4)
		allies = append(allies, a)
	}
	before := map[api.EntityID]int64{}
	for _, a := range allies {
		before[a] = f.HP(a)
	}
	castAt(t, f, me, "bcd_h1", combattest.Aim{Point: center})
	field := configRow(t, "bcd_h1_field")
	f.Advance(field.ms(t, "tick_interval_ms"))
	healedN := 0
	for _, a := range allies {
		if f.HP(a) > before[a] {
			healedN++
		}
	}
	if want := int(configRow(t, "bcd_h1").i64(t, "max_targets")); healedN != want {
		t.Fatalf("first tick healed %d allies, want the cap %d", healedN, want)
	}
}

// 还阳印 (bcd_h2, 04 §7.2): the friendly target gets the shield row's share
// of its max HP and the heal-received row for its duration; a heal on it
// meanwhile is raised by that share.
func TestRevivalSealShieldAndHealBoost(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualHui, 0, "bcd_h2")
	friend := ally(f, east(3000))
	base := f.Stat(friend, attr.StatHealReceived)
	instant := func() int64 {
		f.SetHP(friend, maxHP(f, friend)/4)
		before := f.HP(friend)
		f.ApplyEffect(me, friend, "bcd_a2_heal")
		return f.HP(friend) - before
	}
	plain := instant()
	castAt(t, f, me, "bcd_h2", combattest.Aim{Target: friend})
	f.Advance(tick(t))
	share := configRow(t, "bcd_h2_shield").i64(t, "max_hp_ratio_bps")
	if got, want := f.Shield(friend), maxHP(f, friend)*share/10000; got != want {
		t.Fatalf("shield %d, want %d", got, want)
	}
	boost := configRow(t, "bcd_h2_heal_received").i64(t, "flat_value")
	if got := f.Stat(friend, attr.StatHealReceived); got != base+boost {
		t.Fatalf("heal received %d, want %d + %d", got, base, boost)
	}
	raised := instant()
	if want := plain * (10000 + boost) / 10000; raised < want-1 || raised > want+1 {
		t.Fatalf("heal under 还阳印 %d, want about %d (plain %d)", raised, want, plain)
	}
	f.Advance(configRow(t, "bcd_h2_heal_received").ms(t, "duration_ms"))
	if got := f.Stat(friend, attr.StatHealReceived); got != base {
		t.Fatalf("heal received %d after the buff, want %d", got, base)
	}
}

// 还阳印's shield lasts the shield row's duration_ms (placeholder, 总指挥
// 2026-12-30) and is gone after it.
func TestRevivalSealShieldExpires(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualHui, 0, "bcd_h2")
	friend := ally(f, east(3000))
	dur := configRow(t, "bcd_h2_shield").ms(t, "duration_ms")
	castAt(t, f, me, "bcd_h2", combattest.Aim{Target: friend})
	if f.Shield(friend) <= 0 {
		t.Fatal("还阳印 gave no shield")
	}
	f.Advance(dur - tick(t))
	if f.Shield(friend) <= 0 {
		t.Fatalf("shield gone before its %d ms", dur)
	}
	f.Advance(2 * tick(t))
	if got := f.Shield(friend); got != 0 {
		t.Fatalf("shield %d after its %d ms", got, dur)
	}
}
