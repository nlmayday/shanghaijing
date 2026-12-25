package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// ISS-337 (总指挥 2026-12-26).
//
// ② The key mechanic, for now, is interrupting the boss's heavy-cast
// windup with a control: it sets the interrupter's mechanic mark (which
// qualifies alone) and counts once in the mechanic part. Any other
// interrupt only keeps an ownership (P2-A10); it neither marks nor counts.
//
// ④ A participant's hint goes out when its value (share or eligibility)
// changed, at most once per interval; the first hint, an eligibility flip
// and the death freeze go out at once.

const hintEvery = 1000 // the interval as configured (ISS-336 key)

func participant(t *testing.T, f *Fights, char int64) lootplan.Participant {
	t.Helper()
	_, parts := f.Freeze(bossID, 0, 0)
	for _, p := range parts {
		if p.CharacterID == char {
			return p
		}
	}
	t.Fatalf("character %d is no participant: %+v", char, parts)
	return lootplan.Participant{}
}

// A heavy-cast interrupt marks the interrupter and counts in the mechanic
// part: with a share far below the threshold it still qualifies (the main
// fighter interrupted a hundred heavy casts, so one is a sliver of the
// mechanic part).
func TestHeavyInterruptMarksAndQualifies(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1_000_000, 1000, 0)
	f.Damaged(bossID, 300, 0, 1, 1100, 0)
	for range 100 {
		f.Acted(bossID, 100, 1150, true)
	}
	f.Acted(bossID, 300, 1200, true)
	q := participant(t, f, 300)
	if !q.MechanicMark || q.Mechanic != 1 {
		t.Fatalf("interrupter %+v, want marked with one mechanic action", q)
	}
	frozen := FreezeContribution(p, []lootplan.Participant{participant(t, f, 100), q})
	if frozen[1].ContributionBPS >= int64(p.MinTotal) || !frozen[1].Qualified {
		t.Fatalf("interrupter frozen %+v, want below the threshold yet qualified by the mark", frozen[1])
	}
}

// A non-heavy interrupt neither marks nor counts: the interrupter stays
// below the threshold and does not qualify; nobody new joins the fight.
func TestPlainInterruptNoMark(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1_000_000, 1000, 0)
	f.Damaged(bossID, 300, 0, 1, 1100, 0)
	f.Acted(bossID, 300, 1200, false)
	f.Acted(bossID, 400, 1300, false) // never hit: does not join
	q := participant(t, f, 300)
	if q.MechanicMark || q.Mechanic != 0 {
		t.Fatalf("plain interrupter %+v, want no mark, no mechanic action", q)
	}
	if got := f.Participants(bossID, nil); len(got) != 2 {
		t.Fatalf("participants %v, want the two hitters only", got)
	}
	frozen := FreezeContribution(p, []lootplan.Participant{participant(t, f, 100), q})
	if frozen[1].Qualified {
		t.Fatalf("plain interrupter frozen %+v qualifies", frozen[1])
	}
}

// A heavy interrupt by someone who never hit joins the fight marked; the
// mark is an eligibility flip, told at once.
func TestHeavyInterruptJoinsAndHintsAtOnce(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1000, 1000, 0)
	_ = f.Hints(bossID, p, HintCadence{Now: 1000, Interval: hintEvery}, nil)
	f.Acted(bossID, 400, 1100, true)
	hs := f.Hints(bossID, p, HintCadence{Now: 1100, Interval: hintEvery}, nil)
	var got *Share
	for i := range hs {
		if hs[i].Character == 400 {
			got = &hs[i]
		}
	}
	if got == nil || !got.Eligible {
		t.Fatalf("hints %+v, want the marked interrupter told eligible at once", hs)
	}
}

// Rapid changes inside the interval give one hint; the last value goes out
// once the interval is over, without a further change; no change gives
// none.
func TestContributionHintThrottle(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 5000, 0, 0)
	f.Damaged(bossID, 200, 0, 5000, 0, 0)
	f.TakeDirty(nil)
	if hs := f.Hints(bossID, p, HintCadence{Now: 0, Interval: hintEvery}, nil); len(hs) != 2 {
		t.Fatalf("first hints %+v, want both", hs)
	}
	told := 0
	var last Share
	for now := int64(50); now < hintEvery; now += 50 { // 100's share rises every tick
		f.Damaged(bossID, 100, 0, 100, now, 0)
		f.TakeDirty(nil)
		for _, h := range f.Hints(bossID, p, HintCadence{Now: now, Interval: hintEvery}, nil) {
			if h.Character == 100 {
				told++
			}
		}
	}
	if told != 0 {
		t.Fatalf("%d hints inside the interval after the first, want 0", told)
	}
	// The interval is over: the fight is still listed (pending), the
	// latest share goes out once.
	if d := f.TakeDirty(nil); len(d) != 1 {
		t.Fatalf("dirty %v: a throttled change must stay pending", d)
	}
	for _, h := range f.Hints(bossID, p, HintCadence{Now: hintEvery, Interval: hintEvery}, nil) {
		if h.Character == 100 {
			told++
			last = h
		}
	}
	if told != 1 || last.BPS <= 5000 {
		t.Fatalf("%d hints after the interval (last %+v), want one with the risen share", told, last)
	}
	// No change: nothing, and nothing stays pending.
	f.TakeDirty(nil)
	if hs := f.Hints(bossID, p, HintCadence{Now: 5 * hintEvery, Interval: hintEvery}, nil); len(hs) != 0 {
		t.Fatalf("hints without a change %+v", hs)
	}
	if d := f.TakeDirty(nil); len(d) != 0 {
		t.Fatalf("dirty %v without a pending change", d)
	}
}

// An eligibility flip goes out at once, inside the interval.
func TestContributionHintEligibilityFlipBypassesThrottle(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1000, 0, 0)
	f.Damaged(bossID, 200, 0, 1000, 0, 0)
	_ = f.Hints(bossID, p, HintCadence{Now: 0, Interval: hintEvery}, nil)
	f.Damaged(bossID, 100, 0, 1_000_000, 100, 0) // 200 falls below the threshold
	hs := f.Hints(bossID, p, HintCadence{Now: 100, Interval: hintEvery}, nil)
	var flipped bool
	for _, h := range hs {
		if h.Character == 200 && !h.Eligible {
			flipped = true
		}
		if h.Character == 100 {
			t.Fatalf("100 told inside the interval without a flip: %+v", h)
		}
	}
	if !flipped {
		t.Fatalf("hints %+v, want 200 told ineligible at once", hs)
	}
}

// The death freeze tells everyone at once, inside the interval.
func TestContributionHintForcedInsideInterval(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1000, 0, 0)
	_ = f.Hints(bossID, p, HintCadence{Now: 0, Interval: hintEvery}, nil)
	if hs := f.Hints(bossID, p, HintCadence{Now: 10, Interval: hintEvery, Force: true}, nil); len(hs) != 1 {
		t.Fatalf("forced hints %+v, want one", hs)
	}
}

// The interval is bound from data/config for every boss template.
func TestContributionHintIntervalBound(t *testing.T) {
	_, r := repoConfig(t)
	for _, m := range []string{"m108", "m208"} {
		if got := r.ContributionHintInterval(m); got != hintEvery {
			t.Errorf("%s hint interval %d, want %d", m, got, hintEvery)
		}
	}
}
