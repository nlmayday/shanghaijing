package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ISS-337③ (总指挥 2026-12-26): every sub-score (a part's weighted share)
// is an integer in basis points, floored on its own; the total is their
// sum and the threshold compares that floored total. No fraction of a
// basis point carries from one part into another.

// A damage share of 1/21 (285.71 bps) and a tank share of 29/2000
// (14.5 bps): exactly 300.21 bps, but the floored sub-scores are 285 + 14
// = 299, one below the 3% threshold: not qualified.
func TestContributionSubScoresFlooredBelowThreshold(t *testing.T) {
	got := contributions(t, boss, []Parts{
		{1, 0, 29, 0},
		{20, 1, 1971, 1},
	})
	if got[0] != 299 {
		t.Fatalf("total %d bps, want 299 (285 damage + 14 tank, each floored)", got[0])
	}
	if boss.Qualifies(got[0], false) {
		t.Fatal("a floored total one below the threshold qualifies")
	}
}

// Exactly at the threshold qualifies: 1/20 of the damage is 300 bps.
func TestContributionExactlyAtThreshold(t *testing.T) {
	got := contributions(t, boss, []Parts{
		{1, 0, 0, 0},
		{19, 1, 1, 1},
	})
	if got[0] != 300 || !boss.Qualifies(got[0], false) {
		t.Fatalf("total %d bps, want exactly 300 and qualified", got[0])
	}
}

// A prorated part (no healer: the others share its weight) is floored on
// its own too: damage 3000×10000/7000 = 4285.7 → 4285, tank
// 1000×10000/7000 = 1428.6 → 1428; 4285 + 1428 = 5713, not 5714.
func TestContributionProratedSubScoresFloored(t *testing.T) {
	got := contributions(t, boss, []Parts{
		{500, 0, 0, 0},
		{500, 0, 100, 0},
	})
	if got[0] != 4285 || got[1] != 5713 {
		t.Fatalf("contributions %v, want [4285 5713]", got)
	}
	var sum num.BPS
	for _, v := range got {
		sum += v
	}
	if sum > num.BPSScale {
		t.Fatalf("totals sum to %d bps, above 100%%", sum)
	}
}
