package rng

import (
	"fmt"
	"math"
	"testing"
)

// Statistical checks of streams derived from adjacent event IDs, adjacent
// sequence numbers and adjacent lootcheck seeds (ISS-345). They measure the
// existing algorithm; they do not pin any output and must never lead to a
// change of AlgorithmVersion 1 by themselves.
//
// Thresholds, fixed before looking at the data: family-wise α = 0.001 over
// the six test functions of this file (statFamilyAlpha, statFunctions); each
// function splits its share Bonferroni-style over its statistics. z-scores
// are two-sided against zCritical(m); chi-square statistics are one-sided
// upper-tail p against pCritical(m). Run the full sizes with
// go test -tags rngstats -run Stat -v ./internal/platform/rng.
//
// The streams are derived exactly as the loot path derives them:
//   - equipment success: NewLoot(deathEventID, 1000 + k×100).Uint64N(10000)
//     compared with a bps chance (rules/loot chance, seqEquip 1000, stride 100);
//   - grade: NewGen(genEventID, 1).WeightedPick(weights), i.e. Uint64N(Σw)
//     (rules/loot equipmentRequest, item.GenStepGrade = 1); the region boss
//     pool sums to 10000, so the draw is Uint64N(10000) against bands;
//   - IDs as shj-lootcheck assigns them (cmd/shj-lootcheck/offline_plan.go):
//     death = seed<<36 | (stratum+1)<<30 | (i+1), region boss stratum 3;
//     its IDs come from id.NewSequence(death×64 + 1): three drop IDs, three
//     item IDs, then generation event k = death×64 + 7 + k;
//   - in the game server the same IDs come from platform/id, consecutive
//     within a millisecond, so consecutive IDs are tested as well.

const (
	bpsScale       = 10000
	gradeStep      = 1    // item.GenStepGrade
	seqEquip       = 1000 // rules/loot seqEquip
	seqStride      = 100  // rules/loot seqStride
	lcSeedShift    = 36
	lcStratumShift = 30
	lcBossStratum  = 3
	lcIDsPerDeath  = 64
	lcFirstGen     = 7 // 1 + three drop IDs + three item IDs
	// The bao band of the current region boss grade pool, ling 1000 /
	// bao 8500 / xian 500 (cmd/shj-lootcheck prefix test checks it against
	// the planner). Used here only as one more threshold to measure.
	baoLo, baoHi = 1000, 9500
)

func sizeOf(light, heavy int) int {
	if statsHeavy {
		return heavy
	}
	return light
}

func lcDeath(seed uint64, i int) uint64 {
	return seed<<lcSeedShift | uint64(lcBossStratum+1)<<lcStratumShift | uint64(i+1)
}

func lcBossGen(seed uint64, i, k int) uint64 {
	return lcDeath(seed, i)*lcIDsPerDeath + lcFirstGen + uint64(k)
}

func gradeDraw(genID uint64) uint64 { return NewGen(genID, gradeStep).Uint64N(bpsScale) }

func equipDraw(death uint64, k int) uint64 {
	return NewLoot(death, seqEquip+uint64(k)*seqStride).Uint64N(bpsScale)
}

// pairCase yields the first raw outputs of two related streams for index i.
type pairCase struct {
	name string
	pair func(i int) (uint64, uint64)
}

func adjacentPairs() []pairCase {
	const start = 1<<40 + 12345
	return []pairCase{
		{"gen grade, consecutive IDs id/id+1", func(i int) (uint64, uint64) {
			return NewGen(start+uint64(i), gradeStep).Uint64(), NewGen(start+uint64(i)+1, gradeStep).Uint64()
		}},
		{"gen grade, boss draw k=0/k=1 same death", func(i int) (uint64, uint64) {
			return NewGen(lcBossGen(1, i, 0), gradeStep).Uint64(), NewGen(lcBossGen(1, i, 1), gradeStep).Uint64()
		}},
		{"gen grade, boss death i/i+1 (stride 64)", func(i int) (uint64, uint64) {
			return NewGen(lcBossGen(1, i, 0), gradeStep).Uint64(), NewGen(lcBossGen(1, i+1, 0), gradeStep).Uint64()
		}},
		{"gen grade, lootcheck seed 1/2", func(i int) (uint64, uint64) {
			return NewGen(lcBossGen(1, i, 0), gradeStep).Uint64(), NewGen(lcBossGen(2, i, 0), gradeStep).Uint64()
		}},
		{"loot equip, death i/i+1", func(i int) (uint64, uint64) {
			return NewLoot(lcDeath(1, i), seqEquip).Uint64(), NewLoot(lcDeath(1, i+1), seqEquip).Uint64()
		}},
		{"loot equip, draw k=0/k=1 same death", func(i int) (uint64, uint64) {
			return NewLoot(lcDeath(1, i), seqEquip).Uint64(), NewLoot(lcDeath(1, i), seqEquip+seqStride).Uint64()
		}},
		{"loot, seq 1000/1001 same death", func(i int) (uint64, uint64) {
			return NewLoot(lcDeath(1, i), seqEquip).Uint64(), NewLoot(lcDeath(1, i), seqEquip+1).Uint64()
		}},
		{"loot equip, lootcheck seed 1/2", func(i int) (uint64, uint64) {
			return NewLoot(lcDeath(1, i), seqEquip).Uint64(), NewLoot(lcDeath(2, i), seqEquip).Uint64()
		}},
		{"purpose loot/gen same (id, seq)", func(i int) (uint64, uint64) {
			return NewLoot(start+uint64(i), 1).Uint64(), NewGen(start+uint64(i), 1).Uint64()
		}},
		{"combat crit, event id/id+1", func(i int) (uint64, uint64) {
			return NewCombat(start+uint64(i), 0, "crit").Uint64(), NewCombat(start+uint64(i)+1, 0, "crit").Uint64()
		}},
	}
}

// (a) Correlation between the first outputs of streams whose inputs differ
// by one: z = r·√n.
func TestStatAdjacentStreamCorrelation(t *testing.T) {
	n := sizeOf(20_000, 1_000_000)
	cases := adjacentPairs()
	crit := zCritical(len(cases))
	xs, ys := make([]float64, n), make([]float64, n)
	for _, c := range cases {
		for i := range n {
			x, y := c.pair(i)
			xs[i], ys[i] = unit(x), unit(y)
		}
		r := pearson(xs, ys)
		z := r * math.Sqrt(float64(n))
		t.Logf("%-42s n=%d r=%+.5f z=%+.2f (|z| < %.2f)", c.name, n, r, z, crit)
		if math.Abs(z) >= crit {
			t.Errorf("%s: correlation z=%.2f exceeds %.2f", c.name, z, crit)
		}
	}
}

// streamCase derives stream i of a family.
type streamCase struct {
	name   string
	stream func(i int) *Source
}

func streamFamilies() []streamCase {
	return []streamCase{
		{"gen grade, boss seed 1", func(i int) *Source { return NewGen(lcBossGen(1, i/2, i%2), gradeStep) }},
		{"loot equip, boss seed 1", func(i int) *Source { return NewLoot(lcDeath(1, i), seqEquip) }},
		{"gen, consecutive IDs", func(i int) *Source { return NewGen(1<<40+uint64(i), gradeStep) }},
	}
}

// (a) Lag-1 correlation inside streams: outputs j and j+1 pooled over the
// first 16 outputs of many streams, and outputs 0 and 1 alone (the grade
// pick reads output 0, a Lemire rejection reads output 1).
func TestStatWithinStreamLag1(t *testing.T) {
	const depth = 16
	streams := sizeOf(4_000, 200_000)
	fams := streamFamilies()
	crit := zCritical(2 * len(fams))
	for _, f := range fams {
		var pooledX, pooledY, firstX, firstY []float64
		for i := range streams {
			s := f.stream(i)
			prev := unit(s.Uint64())
			for j := 1; j < depth; j++ {
				cur := unit(s.Uint64())
				pooledX, pooledY = append(pooledX, prev), append(pooledY, cur)
				if j == 1 {
					firstX, firstY = append(firstX, prev), append(firstY, cur)
				}
				prev = cur
			}
		}
		for _, st := range []struct {
			label  string
			xs, ys []float64
		}{{"pooled lag-1", pooledX, pooledY}, {"outputs 0/1", firstX, firstY}} {
			z := pearson(st.xs, st.ys) * math.Sqrt(float64(len(st.xs)))
			t.Logf("%-26s %-13s n=%d z=%+.2f (|z| < %.2f)", f.name, st.label, len(st.xs), z, crit)
			if math.Abs(z) >= crit {
				t.Errorf("%s %s: lag-1 z=%.2f exceeds %.2f", f.name, st.label, z, crit)
			}
		}
	}
}

// drawSeq is a sequence of first draws in [0, 10000).
type drawSeq struct {
	name string
	draw func(n int) uint64
}

func prefixSequences() []drawSeq {
	boss := func(seed uint64) func(int) uint64 {
		return func(n int) uint64 { return gradeDraw(lcBossGen(seed, n/2, n%2)) }
	}
	consecutive := func(start uint64) func(int) uint64 {
		return func(n int) uint64 { return gradeDraw(start + uint64(n)) }
	}
	return []drawSeq{
		{"boss grade seed 1 (D10 run)", boss(1)},
		{"boss grade seed 2", boss(2)},
		{"boss grade seed 3", boss(3)},
		{"boss equip success seed 1", func(n int) uint64 { return equipDraw(lcDeath(1, n/2), n%2) }},
		{"gen consecutive from 1", consecutive(1)},
		{"gen consecutive from 2^40", consecutive(1 << 40)},
		{"gen consecutive from 2^62", consecutive(1 << 62)},
	}
}

// threshold is one draw→probability mapping: success iff lo ≤ v < hi.
type threshold struct {
	name   string
	lo, hi uint64
}

func (th threshold) p() float64 { return float64(th.hi-th.lo) / bpsScale }

var prefixThresholds = []threshold{
	{"v<1000", 0, 1000}, {"v<5000", 0, 5000}, {"v<9000", 0, 9000}, {"v<9500", 0, 9500},
	{"bao band", baoLo, baoHi},
}

// (b) Prefix bias of the first N draws (N counts draws; the boss makes two
// per death, so N = 10000 is the first 5000 deaths).
func TestStatFirstDrawPrefixBias(t *testing.T) {
	prefixes := []int{1000, 5000, 10_000, 20_000}
	seqs := prefixSequences()
	crit := zCritical(len(seqs) * len(prefixes) * len(prefixThresholds))
	for _, s := range seqs {
		hits := make([]int, len(prefixThresholds))
		next := 0
		for _, n := range prefixes {
			for ; next < n; next++ {
				v := s.draw(next)
				for k, th := range prefixThresholds {
					if v >= th.lo && v < th.hi {
						hits[k]++
					}
				}
			}
			line := fmt.Sprintf("%-30s N=%-6d", s.name, n)
			for k, th := range prefixThresholds {
				z := binomZ(hits[k], n, th.p())
				line += fmt.Sprintf(" %s z=%+.2f", th.name, z)
				if math.Abs(z) >= crit {
					t.Errorf("%s N=%d %s: z=%.2f exceeds %.2f", s.name, n, th.name, z, crit)
				}
			}
			t.Log(line)
		}
	}
	t.Logf("critical |z| = %.2f over %d statistics", crit, len(seqs)*len(prefixes)*len(prefixThresholds))
}

// (b) Seed sweep: the bao-band z of the first 5000 boss deaths for many
// lootcheck seeds must look like N(0,1): Σz² against χ²_S (dispersion),
// Σz/√S against N(0,1) (shift). Also counts |z| ≥ 3.92, the D10 excursion.
func TestStatFirstDrawSeedSweep(t *testing.T) {
	const draws = 10_000
	seeds := sizeOf(40, 2_000)
	th := threshold{"bao band", baoLo, baoHi}
	var sumZ, sumZ2 float64
	extreme := 0
	for seed := 1; seed <= seeds; seed++ {
		hits := 0
		for n := range draws {
			if v := gradeDraw(lcBossGen(uint64(seed), n/2, n%2)); v >= th.lo && v < th.hi {
				hits++
			}
		}
		z := binomZ(hits, draws, th.p())
		sumZ += z
		sumZ2 += z * z
		if math.Abs(z) >= 3.92 {
			extreme++
		}
	}
	shift := sumZ / math.Sqrt(float64(seeds))
	pDisp := chiSquareSF(sumZ2, seeds)
	pLow := 1 - chiSquareSF(sumZ2, seeds)
	t.Logf("seeds=%d mean z=%+.3f shift z=%+.2f Σz²=%.1f (df %d, upper p=%.3g, lower p=%.3g) |z|≥3.92: %d (expected %.2f)",
		seeds, sumZ/float64(seeds), shift, sumZ2, seeds, pDisp, pLow, extreme, float64(seeds)*8.86e-5)
	if crit := zCritical(3); math.Abs(shift) >= crit {
		t.Errorf("seed sweep shift z=%.2f exceeds %.2f", shift, crit)
	}
	if pc := pCritical(3) / 2; pDisp < pc || pLow < pc {
		t.Errorf("seed sweep dispersion Σz²=%.1f outside χ²_%d two-sided %.3g", sumZ2, seeds, 2*pc)
	}
}

// (b) Block dispersion along the D10 sequence (boss grade, seed 1): block
// z-scores of 100, 1000 and 5000 deaths must scatter like N(0,1) (Σz² against
// χ²_B); also reports how many blocks reach |z| ≥ 3.92 by chance.
func TestStatBlockDispersion(t *testing.T) {
	deaths := sizeOf(100_000, 5_000_000)
	blocks := []int{100, 1000, 5000}
	th := threshold{"bao band", baoLo, baoHi}
	hit := make([]bool, 2*deaths)
	for n := range hit {
		v := gradeDraw(lcBossGen(1, n/2, n%2))
		hit[n] = v >= th.lo && v < th.hi
	}
	pc := pCritical(len(blocks)) / 2
	for _, size := range blocks {
		b, sumZ2, extreme, minZ := blockStats(hit, 2*size, th.p())
		pUp, pLow := chiSquareSF(sumZ2, b), 1-chiSquareSF(sumZ2, b)
		t.Logf("block %5d deaths: B=%d Σz²=%.1f (upper p=%.3g, lower p=%.3g) min z=%+.2f |z|≥3.92: %d",
			size, b, sumZ2, pUp, pLow, minZ, extreme)
		if pUp < pc || pLow < pc {
			t.Errorf("block %d: Σz²=%.1f outside χ²_%d two-sided %.3g", size, sumZ2, b, 2*pc)
		}
	}
}

func blockStats(hit []bool, size int, p float64) (blocks int, sumZ2 float64, extreme int, minZ float64) {
	for lo := 0; lo+size <= len(hit); lo += size {
		c := 0
		for _, h := range hit[lo : lo+size] {
			if h {
				c++
			}
		}
		z := binomZ(c, size, p)
		blocks++
		sumZ2 += z * z
		minZ = math.Min(minZ, z)
		if math.Abs(z) >= 3.92 {
			extreme++
		}
	}
	return blocks, sumZ2, extreme, minZ
}

// keyedSeq is a sequence of (bucket key, first draw).
type keyedSeq struct {
	name string
	next func(n int) (key, v uint64)
}

// (c) Chi-square of first draws by the ID's low 1–8 bits × draw decile, plus
// the decile marginal (b = 0, df 9). The keys are consecutive, so every
// low-bit row holds exactly n/2^b draws and the test is one of independence
// with fixed row totals: df = 2^b × 9. Two-sided (too uniform also fails).
func TestStatLowBitDecileChiSquare(t *testing.T) {
	n := sizeOf(1<<16, 1<<22)
	seqs := []keyedSeq{
		{"gen consecutive from 2^40", func(i int) (uint64, uint64) {
			id := 1<<40 + uint64(i)
			return id, gradeDraw(id)
		}},
		{"boss grade seed 1, by death", func(i int) (uint64, uint64) {
			return lcDeath(1, i), gradeDraw(lcBossGen(1, i, 0))
		}},
		{"boss equip success seed 1", func(i int) (uint64, uint64) {
			d := lcDeath(1, i)
			return d, equipDraw(d, 0)
		}},
	}
	const maxBits = 8
	pc := pCritical(len(seqs) * (maxBits + 1))
	for _, s := range seqs {
		tables := make([][]int, maxBits+1) // tables[0]: decile marginal
		for b := range tables {
			tables[b] = make([]int, 10<<b)
		}
		for i := range n {
			key, v := s.next(i)
			dec := int(v * 10 / bpsScale)
			for b := range tables {
				tables[b][int(key&(1<<b-1))*10+dec]++
			}
		}
		for b, tab := range tables {
			x := chiSquareUniform(tab)
			df := len(tab) - 1<<b // rows are exactly balanced (consecutive keys, n a multiple of 2^b)
			p := chiSquareSF(x, df)
			t.Logf("%-28s bits=%d df=%-4d χ²=%.1f p=%.3g (z≈%+.2f)", s.name, b, df, x, p, pToZ(p))
			if p < pc/2 || 1-p < pc/2 {
				t.Errorf("%s low %d bits: χ²=%.1f p=%.3g outside two-sided %.3g", s.name, b, x, p, pc)
			}
		}
	}
}
