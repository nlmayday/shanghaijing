package main

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// ISS-345: reproduces the region boss bao-grade prefix of the P2-D10 offline
// run (seed 1) from the planner's own records and checks that the grade of
// every equipment drop is exactly the first RNG_GEN draw of its generation
// event, death×64 + 7 + k (three drop and three item IDs come first, see
// Freeze), picked over the stratum's GradePool weights. The prefix z-scores
// are only logged: the statistical judgement lives in
// internal/platform/rng/adjacent_stats_test.go, which runs the same
// derivation at full size.
func TestBossGradePrefixReproducesD10(t *testing.T) {
	env := repoEnv(t)
	s := stratumOf(t, env, "REGION_BOSS")
	weights := bossGradeWeights(t, env, s)
	ds := bossRecords(t, env)
	baoIdx := gradeIndex(t, env, "bao")
	p := float64(weights[baoIdx]) / float64(sum(weights))
	marks := map[int]bool{500: true, 1000: true, 2500: true, 5000: true, 10_000: true, 20_000: true}
	draws, bao := 0, 0
	for i, d := range ds {
		k := 0
		for _, r := range d.Rolls {
			if r.Equipment == nil {
				continue
			}
			gen := uint64(deathID(1, s, int64(i)))*idsPerDeath + 7 + uint64(k)
			gi, err := rng.NewGen(gen, item.GenStepGrade).WeightedPick(weights)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(env.Rules.Loot.Grades[gi]); got != r.Equipment.Grade {
				t.Fatalf("death %d draw %d: raw grade %s, planner %s", i, k, got, r.Equipment.Grade)
			}
			if gi == baoIdx {
				bao++
			}
			k++
			draws++
		}
		if marks[i+1] {
			z := (float64(bao) - float64(draws)*p) / math.Sqrt(float64(draws)*p*(1-p))
			t.Logf("first %5d deaths: %5d equipment draws, bao %5d (%.4f, expected %.4f) z=%+.2f",
				i+1, draws, bao, float64(bao)/float64(draws), p, z)
		}
	}
}

func bossGradeWeights(tb testing.TB, env Env, s Stratum) []uint64 {
	tb.Helper()
	ev := rloot.DeathEvent{EventID: 1, MonsterID: s.Monster, Tier: s.Tier, Node: build.Node(s.Node),
		Region: s.Region, MapID: s.MapID, Eligible: 1}
	dist, err := rloot.GradePool(env.Rules.Loot, ev)
	if err != nil {
		tb.Fatal(err)
	}
	return dist.Weights
}

func gradeIndex(tb testing.TB, env Env, id string) int {
	tb.Helper()
	for i, g := range env.Rules.Loot.Grades {
		if string(g) == id {
			return i
		}
	}
	tb.Fatalf("no grade %s", id)
	return -1
}

func sum(w []uint64) uint64 {
	var t uint64
	for _, x := range w {
		t += x
	}
	return t
}
