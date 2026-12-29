package wanling_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// strikeRow is 万灵同契's strike row: flat_value strikes, tick_interval_ms
// between them (总指挥裁定 ISS-374, interval provisional).
func strikeRow(t *testing.T) (n int, every num.Millis) {
	t.Helper()
	r := configRow(t, "wly_q2_strikes")
	return int(r.i64(t, "flat_value")), r.ms(t, "tick_interval_ms")
}

// markedTarget marks d with 兽印追猎 and returns when.
func markedTarget(t *testing.T, f combattest.Fixture, me, d api.EntityID) {
	t.Helper()
	castAt(t, f, me, "wly_q1", combattest.Aim{Target: d})
	if f.Stacks(d, statusMark) == 0 {
		t.Fatal("test setup: no 兽印")
	}
}

// 万灵同契 (04 §8.2 WLY-Q2; 总指挥裁定 ISS-374): on a marked target, the
// first strike lands at the end of the windup and the others every
// interval after it; each is its own pass through the damage pipeline at
// the row's per-strike coefficient (own crit roll, own detail), all under
// the cast's root event (no strike is a root event), each with its own hit
// sequence.
func TestStrikesThreeIndependentHits(t *testing.T) {
	n, every := strikeRow(t)
	f := fixture(t, nil)
	me := caster(f, manualQi, 0, "wly_q1", "wly_q2")
	d := dummy(f, east(3000))
	markedTarget(t, f, me, d)
	castAt(t, f, me, "wly_q2", combattest.Aim{Target: d})
	commit := f.Now()
	f.Advance(num.Millis(n) * every)
	hs := hitsBy(f, me, "wly_q2")
	if len(hs) != n {
		t.Fatalf("%d strikes, want %d", len(hs), n)
	}
	coef := num.RatioFP(configRow(t, "wly_q2").i64(t, "coefficient_fp"))
	seqs := map[uint64]bool{}
	for k, h := range hs {
		if want := commit + num.Millis(k)*every; h.At != want {
			t.Errorf("strike %d at %d, want %d", k+1, h.At, want)
		}
		if h.Report.BaseCoefficient != coef {
			t.Errorf("strike %d coefficient %d, row %d", k+1, h.Report.BaseCoefficient, coef)
		}
		f.AssertFormula(h)
		root, seq := rollOf(t, h)
		if root0, _ := rollOf(t, hs[0]); root != root0 {
			t.Errorf("strike %d root event %d, first strike %d", k+1, root, root0)
		}
		seqs[seq] = true
	}
	if len(seqs) != n {
		t.Fatalf("strike hit sequences %v: not one per strike", seqs)
	}
}

// rollOf is the root event and hit sequence a hit's combat rolls ran on.
func rollOf(t *testing.T, h combattest.Hit) (root, seq uint64) {
	t.Helper()
	if len(h.Report.Hit.Rolls) == 0 {
		t.Fatalf("hit without rolls: %+v", h.Report.Hit)
	}
	s := h.Report.Hit.Rolls[0].Stream
	return s.EventID, s.Seq
}

// Without 兽印 the cast is refused (SKILL_TARGET_NOT_MARKED), nothing is
// spent and no cooldown starts.
func TestStrikesNeedMark(t *testing.T) {
	rec := &refusals{TB: t}
	f := combattest.New(rec, combattest.Options{Registry: registry(t, nil)})
	me := caster(f, manualQi, 0, "wly_q2")
	d := dummy(f, east(3000))
	mp := f.MP(me)
	f.Cast(me, "wly_q2", combattest.Aim{Target: d})
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "TARGET_NOT_MARKED") {
		t.Fatalf("万灵同契 on an unmarked target: %v", rec.msgs)
	}
	if f.MP(me) != mp || f.CooldownEnd(me, "wly_q2") != 0 {
		t.Fatalf("refused cast spent: mp %d→%d, cooldown %d", mp, f.MP(me), f.CooldownEnd(me, "wly_q2"))
	}
}

// Once cast, the mark is only the cast's condition: cleansed after the
// first strike, the remaining strikes still land.
func TestStrikesContinueAfterMarkGone(t *testing.T) {
	n, every := strikeRow(t)
	f := combattest.New(t, combattest.Options{Registry: registry(t, map[api.BehaviorID]api.SkillBehavior{"test_cleanse": targetApply{"bcd_a2_cleanse"}}),
		Behaviors: map[api.SkillID]api.BehaviorID{"wly_a1": "test_cleanse"}})
	me := caster(f, manualQi, 0, "wly_q1", "wly_q2")
	other := caster(f, manualQi, 0, "wly_a1")
	d := dummy(f, east(3000))
	markedTarget(t, f, me, d)
	castAt(t, f, me, "wly_q2", combattest.Aim{Target: d})
	f.Cast(other, "wly_a1", combattest.Aim{Target: d})
	f.Advance(max(configRow(t, "wly_a1").ms(t, "commit_at_ms"), tick(t)))
	if f.Stacks(d, statusMark) != 0 {
		t.Fatal("test setup: the mark was not cleansed")
	}
	f.Advance(num.Millis(n) * every)
	if got := len(hitsBy(f, me, "wly_q2")); got != n {
		t.Fatalf("%d strikes after the mark was cleansed, want %d", got, n)
	}
}

// The target dying cancels the remaining strikes; the strike already
// landed stays. (Leaving the map or the caster's view cancels them the same
// way; the fixture has neither a second map nor views.)
func TestStrikesStopOnTargetDeath(t *testing.T) {
	n, every := strikeRow(t)
	// 兽印追猎 itself would kill a 1-HP dummy: mark through a test module.
	f := combattest.New(t, combattest.Options{Registry: registry(t, map[api.BehaviorID]api.SkillBehavior{"test_mark": targetApply{"wly_q1_mark"}}),
		Behaviors: map[api.SkillID]api.BehaviorID{"wly_q1": "test_mark"}})
	me := caster(f, manualQi, 0, "wly_q1", "wly_q2")
	d := f.Dummy(combattest.DummySpec{HPMax: 1, At: east(3000)})
	markedTarget(t, f, me, d)
	castAt(t, f, me, "wly_q2", combattest.Aim{Target: d})
	f.Advance(num.Millis(n) * every)
	if got := len(hitsBy(f, me, "wly_q2")); got != 1 {
		t.Fatalf("%d strikes on a target the first strike killed, want 1", got)
	}
}
