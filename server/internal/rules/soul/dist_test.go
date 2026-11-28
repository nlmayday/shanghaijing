package soul

import (
	"math"
	"os"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// SoulContractFunctional holds the ability contract fields that must never
// change with grade or aptitude.
type SoulContractFunctional struct {
	Windup, Cooldown, Duration, CommitAt, Recovery num.Millis
	Range, Radius, Length, Width                   num.Millimetres
	MaxTargets, AngleDeg, InterruptPower           int
}

func functional(c skill.Contract) SoulContractFunctional {
	return SoulContractFunctional{Windup: c.Windup, Cooldown: c.Cooldown, Duration: c.Duration, CommitAt: c.CommitAt,
		Recovery: c.Recovery, Range: c.Range, Radius: c.Radius, Length: c.Length, Width: c.Width,
		MaxTargets: c.MaxTargets, AngleDeg: c.AngleDeg, InterruptPower: c.InterruptPower}
}

// sampleCount is defaultSampleSize (1M without -race, a 100k smoke run under
// -race; see the sample_*_test.go build-tag files); the release gate sets
// SHJ_SLOW_TESTS=1 for the full 10M qualification samples of
// 02_requirements/08 §18.1.
func sampleCount() int {
	if os.Getenv("SHJ_SLOW_TESTS") == "1" {
		return 10_000_000
	}
	return defaultSampleSize
}

// rateCheck is one observed frequency to compare with its theoretical value.
type rateCheck struct {
	what    string
	hits, n int
	p       float64
}

// checkRates tests all frequencies at a family-wise 99% confidence level
// (Bonferroni: each interval two-sided at 0.01/k, normal approximation), so
// the run as a whole is a 99% test rather than k separate ones. With the
// test data TestGenerationDistribution judges k = 109 cells (aptitude bands,
// passives per species, mutation rate per grade, mutation choice per
// species), z ≈ 3.91; the count is logged on every run.
func checkRates(t *testing.T, cs []rateCheck) {
	t.Helper()
	z := math.Sqrt2 * math.Erfinv(1-0.01/float64(len(cs)))
	t.Logf("%d cells judged with Bonferroni simultaneous 99%% intervals, z=%.3f", len(cs), z)
	for _, c := range cs {
		if c.n == 0 {
			t.Errorf("%s: no samples", c.what)
			continue
		}
		obs := float64(c.hits) / float64(c.n)
		half := z * math.Sqrt(c.p*(1-c.p)/float64(c.n))
		if math.Abs(obs-c.p) > half {
			t.Errorf("%s: observed %.5f, theory %.5f ± %.5f (n=%d, z=%.3f)", c.what, obs, c.p, half, c.n, z)
		}
	}
}

type tally struct {
	n, mutated int
	byPassive  map[build.PassiveID]int
	byMutation map[build.MutationID]int
}

func newTally() *tally {
	return &tally{byPassive: map[build.PassiveID]int{}, byMutation: map[build.MutationID]int{}}
}

// One fixed-seed run over species × grade: grade is an input (rules/loot draws
// it); aptitude band, passive (per species), mutation rate (per grade) and
// mutation choice (per species) are checked against theory, and no illegal
// result may appear.
func TestGenerationDistribution(t *testing.T) {
	p := loadParams(t)
	n := sampleCount()
	bySpecies := map[build.SpeciesID]*tally{}
	byGrade := map[build.Grade]*tally{}
	bands := map[string]int{}
	for i := 0; i < n; i++ {
		sp := p.Species[i%len(p.Species)]
		g := p.Grades[(i/len(p.Species))%len(p.Grades)]
		r, err := Generate(p, genReq(uint64(i)+1, sp.Species, g.Grade, CategoryWild), contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		in := r.Instance
		checkLegal(t, p, sp, in)
		if bySpecies[sp.Species] == nil {
			bySpecies[sp.Species] = newTally()
		}
		if byGrade[g.Grade] == nil {
			byGrade[g.Grade] = newTally()
		}
		ts, tg := bySpecies[sp.Species], byGrade[g.Grade]
		band, _ := AptitudeBandOf(p, in.Aptitude)
		bands[band]++
		ts.n++
		tg.n++
		ts.byPassive[in.PassiveAffix]++
		if in.MutationID != "" {
			ts.mutated++
			tg.mutated++
			ts.byMutation[in.MutationID]++
		}
	}
	checkRates(t, distributionChecks(p, n, bands, bySpecies, byGrade))
}

func distributionChecks(p Params, n int, bands map[string]int, bySpecies map[build.SpeciesID]*tally, byGrade map[build.Grade]*tally) []rateCheck {
	var cs []rateCheck
	var wsum uint64
	for _, b := range p.Bands {
		wsum += b.Weight
	}
	for _, b := range p.Bands {
		cs = append(cs, rateCheck{"band " + b.Band, bands[b.Band], n, float64(b.Weight) / float64(wsum)})
	}
	for _, g := range p.Grades {
		tg := byGrade[g.Grade]
		cs = append(cs, rateCheck{"mutation rate " + string(g.Grade), tg.mutated, tg.n, float64(g.MutationRate) / num.BPSScale})
	}
	for _, sp := range p.Species {
		ts := bySpecies[sp.Species]
		allowedP := p.allowedPassives(sp.Species)
		for _, ps := range allowedP {
			cs = append(cs, rateCheck{string(sp.Species) + " passive " + string(ps.Passive), ts.byPassive[ps.Passive], ts.n, 1 / float64(len(allowedP))})
		}
		allowedM := p.allowedMutations(sp.Species)
		for _, m := range allowedM {
			cs = append(cs, rateCheck{string(sp.Species) + " mutation " + string(m.Mutation), ts.byMutation[m.Mutation], ts.mutated, 1 / float64(len(allowedM))})
		}
	}
	return cs
}

func checkLegal(t *testing.T, p Params, sp SpeciesRow, in build.SoulInstance) {
	t.Helper()
	if in.Aptitude < p.Bands[0].Min || in.Aptitude > p.Bands[len(p.Bands)-1].Max {
		t.Fatalf("aptitude %d out of range", in.Aptitude)
	}
	ok := false
	for _, ps := range p.allowedPassives(sp.Species) {
		ok = ok || ps.Passive == in.PassiveAffix
	}
	if !ok {
		t.Fatalf("illegal passive %s on %s", in.PassiveAffix, sp.Species)
	}
	if in.MutationID == "" {
		return
	}
	for _, m := range p.allowedMutations(sp.Species) {
		if m.Mutation == in.MutationID {
			return
		}
	}
	t.Fatalf("illegal mutation %s on %s", in.MutationID, sp.Species)
}
