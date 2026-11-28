package rng

import "testing"

// Golden outputs for AlgorithmVersion 1. They were produced by an independent
// reference implementation (SHA-256 seed + xoshiro256**), not by this package.
// If this test fails, the algorithm changed: bump AlgorithmVersion and update
// the expectations deliberately, because recorded replays depend on them.
const goldenEvent = 1000001

func TestGoldenFirstFivePerStream(t *testing.T) {
	cases := []struct {
		name string
		s    Stream
		want [5]uint64
	}{
		{"RNG_COMBAT(ev,3,crit)", NewCombat(goldenEvent, 3, "crit"), [5]uint64{
			0xcfac14ff12962c0f, 0x3b9dd59f9f97d547, 0x3d6bbaee64e5f8f0, 0x0bd7201016410b6a, 0x21b0af4916f5a6b7}},
		{"RNG_LOOT(ev,0)", NewLoot(goldenEvent, 0), [5]uint64{
			0xaf472dbce855f116, 0x88bf6884dfd0988f, 0xcb707ed2a186135a, 0x8f18234c20631a8d, 0x60f9ef7b2c2fba96}},
		{"RNG_GEN(ev,2)", NewGen(goldenEvent, 2), [5]uint64{
			0x4f8f9cbd2599918c, 0x335a6362bf841064, 0x037c85030f14dd3b, 0xd4198449a6be6a86, 0x3c51d1cbd4d20f39}},
	}
	for _, tc := range cases {
		for i, w := range tc.want {
			if got := tc.s.Uint64(); got != w {
				t.Fatalf("%s draw %d = %#016x, want %#016x", tc.name, i, got, w)
			}
		}
	}
}

func TestGoldenHelpers(t *testing.T) {
	c := NewCombat(goldenEvent, 3, "crit")
	for i, w := range []int{81, 23, 23, 4, 13} {
		if got := c.IntN(100); got != w {
			t.Fatalf("IntN(100) draw %d = %d, want %d", i, got, w)
		}
	}
	l := NewLoot(goldenEvent, 0)
	for i, w := range []int{3, 2, 3, 2, 2} {
		got, err := l.WeightedPick([]uint64{1, 2, 3, 4})
		if err != nil || got != w {
			t.Fatalf("WeightedPick draw %d = (%d,%v), want %d", i, got, err, w)
		}
	}
	g := NewGen(goldenEvent, 2)
	for i, w := range []float64{0.310785099199711, 0.2005979648670435, 0.01361876797371353} {
		if got := g.Float64(); got != w {
			t.Fatalf("Float64 draw %d = %v, want %v", i, got, w)
		}
	}
}
