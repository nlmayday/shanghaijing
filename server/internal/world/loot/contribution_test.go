package loot

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-A11 contribution ledger (02_requirements/10 §7): per fight, each
// character's damage, healing, tanking and mechanic parts; frozen at the
// boss's death into the qualification snapshot P2-A12b reads.

const bossID = 70

// bossParams is the formal boss rule as data/config binds it.
func bossParams(t *testing.T) rloot.ContributionParams {
	t.Helper()
	_, r := repoConfig(t)
	p, ok := r.ContributionOf("m108")
	if !ok {
		t.Fatal("m108 has no contribution rule")
	}
	return p
}

// The formal configuration binds 10 §7: 60/20/10/10, threshold 3%, for
// both region bosses; first-hit monsters have no contribution rule.
func TestContributionRulesBound(t *testing.T) {
	_, r := repoConfig(t)
	want := rloot.ContributionParams{Weights: [rloot.PartCount]num.BPS{6000, 2000, 1000, 1000}, MinTotal: 300}
	for _, m := range []string{"m108", "m208"} {
		if got, ok := r.ContributionOf(m); !ok || got != want {
			t.Errorf("%s contribution %+v (%v), want %+v", m, got, ok, want)
		}
	}
	if _, ok := r.ContributionOf("m104"); ok {
		t.Error("the elite m104 has a contribution rule")
	}
}

// The four parts are recorded per character: damage on the boss, healing
// of a fight participant, damage taken from the boss and mechanic actions
// (any character's key mechanic, a heavy-cast interrupt, ISS-337②;
// not only an owner's).
func TestLedgerRecordsFourParts(t *testing.T) {
	f := NewFights()
	f.Damaged(bossID, 100, 0, 500, 1000, 0)
	f.Tanked(bossID, 100, 80, 1100)
	f.Healed(200, 100, 60, 1200)     // 200 heals 100, who fights the boss
	f.Acted(bossID, 300, 1300, true) // 300 interrupts a heavy cast without having hit (ISS-337②)
	_, parts := f.Freeze(bossID, 2000, 0)
	got := map[int64]lootplan.Participant{}
	for _, p := range parts {
		got[p.CharacterID] = p
	}
	if p := got[100]; p.Damage != 500 || p.Tanking != 80 {
		t.Errorf("fighter %+v", p)
	}
	if p := got[200]; p.Healing != 60 {
		t.Errorf("healer %+v", p)
	}
	if p := got[300]; p.Mechanic != 1 {
		t.Errorf("interrupter %+v", p)
	}
}

// 10 §7: invalid healing (nothing effective) and healing someone outside
// the fight do not count; neither does damage a non-player took (a
// summon's tanking is not its owner's: only characters are recorded).
func TestLedgerIgnoresInvalidHealAndNonPlayerTanking(t *testing.T) {
	f := NewFights()
	f.Damaged(bossID, 100, 0, 500, 1000, 0)
	f.Healed(200, 100, 0, 1100)   // overheal only
	f.Healed(200, 999, 50, 1200)  // 999 is not in the fight
	f.Tanked(bossID, 0, 70, 1300) // a non-player target has no character
	_, parts := f.Freeze(bossID, 2000, 0)
	if len(parts) != 1 || parts[0].CharacterID != 100 || parts[0].Tanking != 0 {
		t.Fatalf("participants %+v, want only the fighter, no tanking", parts)
	}
}

// 10 §7: bosses are not monopolised by the first hit: two characters join
// one after the other, both above the threshold, both qualify; a pure last
// hit does not.
func TestContributionNoFirstHitMonopoly(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 6000, 1000, 0) // first hit
	f.Damaged(bossID, 200, 0, 3940, 9000, 0) // joins later
	f.Damaged(bossID, 300, 0, 60, 20000, 0)  // only the last hit (0.6%)
	own, parts := f.Freeze(bossID, 20000, 0)
	parts = FreezeContribution(p, parts)
	got, err := ContributionAttributor{}.Attribute(Engagement{FirstHit: own, Participants: parts})
	if err != nil {
		t.Fatal(err)
	}
	if got.Rule != lootplan.RuleContribution || got.Owner.Kind != lootplan.OwnerNone {
		t.Fatalf("attribution rule %s owner %+v", got.Rule, got.Owner)
	}
	if !slices.Equal(got.Eligible, []int64{100, 200}) {
		t.Fatalf("eligible %v, want [100 200] (last hitter %d bps)", got.Eligible, got.Participants[2].ContributionBPS)
	}
	if got.Participants[2].ContributionBPS >= int64(p.MinTotal) || got.Participants[2].Qualified {
		t.Fatalf("last hitter %+v qualifies", got.Participants[2])
	}
}

// The boss leaves combat (everyone out of reach): its fight is forgotten,
// every contribution back to zero.
func TestLeashResetClearsContribution(t *testing.T) {
	f := NewFights()
	f.Damaged(bossID, 100, 0, 500, 1000, 0)
	f.Healed(200, 100, 60, 1200)
	f.Forget(bossID)
	if _, parts := f.Freeze(bossID, 2000, 0); len(parts) != 0 {
		t.Fatalf("participants after the reset %+v", parts)
	}
}

// Hints (ContributionHint): the first evaluation tells every participant;
// later ones those whose eligibility flipped at once, a changed share
// at most once per interval (ISS-337④, contribution_iss337_test.go); a
// dirty fight is listed once.
func TestContributionHints(t *testing.T) {
	p := bossParams(t)
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1000, 1000, 0)
	if d := f.TakeDirty(nil); !slices.Equal(d, []uint64{bossID}) {
		t.Fatalf("dirty %v", d)
	}
	hs := f.Hints(bossID, p, HintCadence{Now: 1000, Interval: 1000}, nil)
	if len(hs) != 1 || hs[0].Character != 100 || !hs[0].Eligible || hs[0].BPS != num.BPSScale {
		t.Fatalf("first hints %+v", hs)
	}
	f.Damaged(bossID, 100, 0, 1, 1100, 0) // nothing moves
	if hs := f.Hints(bossID, p, HintCadence{Now: 1000, Interval: 1000}, nil); len(hs) != 0 {
		t.Fatalf("hints without change %+v", hs)
	}
	f.Damaged(bossID, 200, 0, 1, 1200, 0) // a newcomer below the threshold
	hs = f.Hints(bossID, p, HintCadence{Now: 1200, Interval: 1000}, nil)
	if len(hs) != 1 || hs[0].Character != 200 || hs[0].Eligible {
		t.Fatalf("newcomer hints %+v", hs)
	}
	if hs := f.Hints(bossID, p, HintCadence{Now: 1300, Interval: 1000, Force: true}, nil); len(hs) != 2 {
		t.Fatalf("forced hints %+v, want both", hs)
	}
	if d := f.TakeDirty(nil); !slices.Equal(d, []uint64{bossID}) {
		t.Fatalf("dirty after more hits %v", d)
	}
	if d := f.TakeDirty(nil); len(d) != 0 {
		t.Fatalf("dirty twice %v", d)
	}
}

// Recording a hit of a known participant allocates nothing (world hot path).
func TestLedgerHitNoAllocation(t *testing.T) {
	f := NewFights()
	f.Damaged(bossID, 100, 0, 1, 0, 0)
	dirty := f.TakeDirty(nil)
	now := int64(0)
	n := testing.AllocsPerRun(200, func() {
		now++
		f.Damaged(bossID, 100, 0, 5, now, 0)
		f.Tanked(bossID, 100, 3, now)
		dirty = f.TakeDirty(dirty[:0])
	})
	if n != 0 {
		t.Fatalf("%v allocations per recorded hit", n)
	}
}

// The boss's death freezes the contribution snapshot at the death tick
// into the engagement handed to the planner (P2-A12b reads it through
// ContributionAttributor): totals and qualification of every participant.
func TestBookFreezesContributionAtDeath(t *testing.T) {
	_, r := repoConfig(t)
	b := NewBook(NewPlanner(r), id.NewSequence(1), 1000)
	b.Fights().Damaged(bossID, 100, 0, 9950, 1000, 0)
	b.Fights().Damaged(bossID, 200, 0, 50, 2000, 0) // last hit only
	if !b.Died(Corpse{MonsterEntityID: bossID, Template: "m108", MapID: "w01", Node: 1, KilledAtUnixMs: 2000}) {
		t.Fatal("boss death not booked")
	}
	parts := b.waiting[0].eng.Participants
	if len(parts) != 2 || !parts[0].Qualified || parts[1].Qualified || parts[0].ContributionBPS != 9950 {
		t.Fatalf("frozen participants %+v", parts)
	}
}

// BenchmarkContributionLedger30 is one tick of a 30-player boss fight:
// every player hits and is hit once, then the hints are evaluated.
func BenchmarkContributionLedger30(b *testing.B) {
	p := rloot.ContributionParams{Weights: [rloot.PartCount]num.BPS{6000, 2000, 1000, 1000}, MinTotal: 300}
	f := NewFights()
	for c := int64(1); c <= 30; c++ {
		f.Damaged(bossID, c, 0, 100*c, 0, 0)
	}
	var hs []Share
	var dirty []uint64
	now := int64(0)
	b.ReportAllocs()
	for b.Loop() {
		now += 50
		for c := int64(1); c <= 30; c++ {
			f.Damaged(bossID, c, 0, c, now, 0)
			f.Tanked(bossID, c, 2, now)
		}
		dirty = f.TakeDirty(dirty[:0])
		hs = f.Hints(bossID, p, HintCadence{Now: now, Interval: 1000}, hs[:0])
	}
}
