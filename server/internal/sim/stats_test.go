package sim

import (
	"fmt"
	"math"
	"testing"
)

// P0-D12 测试先行 1: the interval is judged on the hit count against the
// theoretical probability, never on rounded percentages. 2,004,000 hits in
// 10⁸ trials print as 2.00% yet lie outside the 99% interval of 2%.
func TestBinomialCI(t *testing.T) {
	cases := []struct {
		trials, hits int64
		p            float64
		within       bool
	}{
		{1_000_000, 20_000, 0.02, true},
		{1_000_000, 20_300, 0.02, true},
		{1_000_000, 19_700, 0.02, true},
		{1_000_000, 20_500, 0.02, false},
		{1_000_000, 19_400, 0.02, false},
		{100_000_000, 2_004_000, 0.02, false},
		{100_000_000, 2_002_000, 0.02, true},
		{1000, 0, 0, true},
		{1000, 1, 0, false},
		{1000, 1000, 1, true},
	}
	for _, c := range cases {
		e := BinomialCI(c.trials, c.hits, c.p)
		if e.Within != c.within {
			t.Errorf("%d/%d at p=%v: within %v [%v, %v], want %v", c.hits, c.trials, c.p, e.Within, e.Low, e.High, c.within)
		}
		if fmt.Sprintf("%.2f%%", 100*float64(c.hits)/float64(c.trials)) == "2.00%" && c.hits == 2_004_000 && e.Within {
			t.Error("rounded percentage comparison would pass; the interval must not")
		}
	}
}

// DEC-2026-088: the Bonferroni z of m simultaneous two-sided tests at
// family level α is Φ⁻¹(1 − α/(2m)); one test is the plain 99% z.
func TestBonferroniZ(t *testing.T) {
	cases := []struct {
		m    int64
		want float64
	}{{1, Z99}, {157, 3.9987}, {100, 3.8906}}
	for _, c := range cases {
		if got := BonferroniZ(0.01, c.m); math.Abs(got-c.want) > 5e-4 {
			t.Errorf("BonferroniZ(0.01, %d) = %v, want %v", c.m, got, c.want)
		}
	}
	// A count inside the corrected interval but outside the plain one.
	if e := BinomialCIZ(1_000_000, 20_500, 0.02, BonferroniZ(0.01, 157)); !e.Within {
		t.Errorf("20500/1e6 at p=0.02 outside the corrected interval: %+v", e)
	}
	if e := BinomialCIZ(1_000_000, 20_500, 0.02, Z99); e.Within {
		t.Errorf("20500/1e6 at p=0.02 inside the plain 99%% interval: %+v", e)
	}
}

// P0-D12 测试先行 2: a tail pool's samples grow until the expected hits
// reach 1000.
func TestTailSamples(t *testing.T) {
	cases := []struct {
		base int64
		p    float64
		want int64
	}{
		{1_000_000, 0.02, 1_000_000},
		{1_000_000, 0.0001, 10_000_000},
		{1_000_000, 0.00001, 100_000_000},
		{1_000_000, 0.0003, 3_333_334},
		{1_000_000, 0, 1_000_000},
	}
	for _, c := range cases {
		got := TailSamples(c.base, c.p)
		if got != c.want {
			t.Errorf("TailSamples(%d, %v) = %d, want %d", c.base, c.p, got, c.want)
		}
		if c.p > 0 && float64(got)*c.p < MinTailHits-1e-6 {
			t.Errorf("TailSamples(%d, %v) = %d: expected hits %v < %d", c.base, c.p, got, float64(got)*c.p, MinTailHits)
		}
	}
}
