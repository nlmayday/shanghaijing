package loot

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// boss is 10 §7: damage 60%, heal 20%, tank 10%, mechanic 10%, total
// below 3% does not qualify.
var boss = ContributionParams{Weights: [PartCount]num.BPS{6000, 2000, 1000, 1000}, MinTotal: 300}

func contributions(t *testing.T, p ContributionParams, parts []Parts) []num.BPS {
	t.Helper()
	out := make([]num.BPS, len(parts))
	if err := Contributions(p, parts, out); err != nil {
		t.Fatal(err)
	}
	return out
}

// 10 §7: each part is divided by the eligible players' total of that part,
// then weighted.
func TestContributionNormalisesEachPartThenWeights(t *testing.T) {
	got := contributions(t, boss, []Parts{
		{750, 0, 100, 1}, // 75% damage, no heal, 50% tank, 50% mechanic
		{250, 40, 100, 1},
	})
	// a: 0.6×0.75 + 0.2×0 + 0.1×0.5 + 0.1×0.5 = 0.55
	// b: 0.6×0.25 + 0.2×1 + 0.1×0.5 + 0.1×0.5 = 0.45
	if got[0] != 5500 || got[1] != 4500 {
		t.Fatalf("contributions %v, want [5500 4500]", got)
	}
}

// 10 §7: a part nobody has (no healer in the fight) gives its weight to the
// other parts in proportion: damage 60/80, tank 10/80, mechanic 10/80.
func TestContributionAbsentPartWeightProrated(t *testing.T) {
	got := contributions(t, boss, []Parts{
		{500, 0, 0, 0},
		{500, 0, 100, 0},
	})
	// a: 0.6×0.5 / 0.7 = 0.42857…; b: 0.6×0.5 / 0.7 + 0.1×1 / 0.7, each
	// floored on its own (ISS-337③): 4285 + 1428
	if got[0] != 4285 || got[1] != 5713 {
		t.Fatalf("contributions %v, want [4285 5713] (each sub-score floored)", got)
	}
	solo := contributions(t, boss, []Parts{{1, 0, 0, 0}})
	if solo[0] != num.BPSScale {
		t.Fatalf("a lone damage dealer has %d, want 100%%", solo[0])
	}
}

// 10 §7: the character that only lands the last hit stays below the 3%
// threshold and does not qualify; a key mechanic mark qualifies alone.
func TestContributionLastHitBelowThreshold(t *testing.T) {
	got := contributions(t, boss, []Parts{
		{99_000, 5_000, 3_000, 2},
		{1_000, 0, 0, 0}, // the last hit: 1% of the damage
	})
	if got[1] >= boss.MinTotal || boss.Qualifies(got[1], false) {
		t.Fatalf("last hitter has %d bps, qualifies %v: want below %d", got[1], boss.Qualifies(got[1], false), boss.MinTotal)
	}
	if !boss.Qualifies(got[0], false) || !boss.Qualifies(0, true) {
		t.Fatal("the main fighter or a key mechanic mark does not qualify")
	}
}

// Nobody did anything: everyone has 0 and the call does not fail.
func TestContributionEmptyFight(t *testing.T) {
	if got := contributions(t, boss, []Parts{{}, {}}); got[0] != 0 || got[1] != 0 {
		t.Fatalf("contributions %v, want zeros", got)
	}
}

// Invalid inputs are refused: weights not summing to 100%, a threshold out
// of range, a negative part, a short output.
func TestContributionRejectsInvalid(t *testing.T) {
	bad := boss
	bad.Weights[0] = 5000
	if err := bad.Validate(); !errors.Is(err, ErrContribution) {
		t.Fatalf("weights summing to 90%%: %v", err)
	}
	bad = boss
	bad.MinTotal = num.BPSScale + 1
	if err := bad.Validate(); !errors.Is(err, ErrContribution) {
		t.Fatalf("threshold above 100%%: %v", err)
	}
	if err := Contributions(boss, []Parts{{-1, 0, 0, 0}}, make([]num.BPS, 1)); !errors.Is(err, ErrContribution) {
		t.Fatalf("negative part: %v", err)
	}
	if err := Contributions(boss, []Parts{{1, 0, 0, 0}}, nil); !errors.Is(err, ErrContribution) {
		t.Fatalf("short output: %v", err)
	}
}

// Large damage totals do not overflow (128-bit intermediate).
func TestContributionLargeTotals(t *testing.T) {
	const big = int64(1) << 50
	got := contributions(t, boss, []Parts{{big, 0, 0, 0}, {big, 0, 0, 0}})
	if got[0] != 5000 || got[1] != 5000 {
		t.Fatalf("contributions %v, want halves", got)
	}
}

// The accounting allocates nothing once the output is sized.
func TestContributionNoAllocation(t *testing.T) {
	parts := []Parts{{750, 0, 100, 1}, {250, 40, 100, 1}, {10, 0, 0, 0}}
	out := make([]num.BPS, len(parts))
	if n := testing.AllocsPerRun(100, func() { _ = Contributions(boss, parts, out) }); n != 0 {
		t.Fatalf("%v allocations per call", n)
	}
}

func BenchmarkContributions(b *testing.B) {
	parts := make([]Parts, 30) // a full open-world line (09 §6: 30 players)
	for i := range parts {
		parts[i] = Parts{int64(1000 + i*37), int64(i % 3 * 50), int64(i * 11), int64(i % 2)}
	}
	out := make([]num.BPS, len(parts))
	b.ReportAllocs()
	for b.Loop() {
		_ = Contributions(boss, parts, out)
	}
}
