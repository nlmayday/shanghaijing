package item

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

var allGrades = []build.Grade{"fan", "ling", "bao", "xian", "shen"}

// templates of one realm (huashen, item level 100 → node 20) per slot.
var slotTemplates = map[build.SlotID]build.TemplateID{
	"weapon": "eq-hs-wpn-qm", "robe": "eq-hs-robe", "crown": "eq-hs-head", "bracer": "eq-hs-wrist",
	"boots": "eq-hs-boots", "necklace": "eq-hs-neck", "ring": "eq-hs-ring", "pendant": "eq-hs-jade",
}

var slotOrder = []build.SlotID{"weapon", "robe", "crown", "bracer", "boots", "necklace", "ring", "pendant"}

func request(ev uint64, slot build.SlotID, grade build.Grade) GenerateRequest {
	return GenerateRequest{GenEventID: ev, Template: slotTemplates[slot], Slot: slot, ItemLevel: 100, Node: 20,
		Grade: grade, AptitudeScheme: "natural", Source: build.SourceInfo{Type: "DROP", Class: build.SourceClassNatural}}
}

// Five aptitude bands: weights and intervals, left-closed right-open with
// the top band's upper bound closed (02_requirements/07 §5).
func TestAptitudeBands(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		apt  num.BPS
		band string
		ok   bool
	}{
		{9000, "normal", true}, {10499, "normal", true}, {10500, "excellent", true}, {11500, "rare", true},
		{12999, "rare", true}, {13000, "superb", true}, {15999, "superb", true}, {16000, "natural_limit", true},
		{18000, "natural_limit", true}, {18001, "", false}, {8999, "", false},
	}
	for _, c := range cases {
		b, err := AptitudeBandOf(p, c.apt)
		if (err == nil) != c.ok || b != c.band {
			t.Errorf("AptitudeBandOf(%d) = %q, %v; want %q", c.apt, b, err, c.band)
		}
	}
	w := p.AptitudeSchemes["natural"]
	if !reflect.DeepEqual(w, []uint64{8000, 1500, 450, 49, 1}) {
		t.Errorf("natural weights %v", w)
	}
}

// Expected affix counts per grade match 02_requirements/07 §7.3.
func TestExpectedAffixCounts(t *testing.T) {
	p := loadParams(t)
	want := map[build.Grade]float64{"fan": 0.5, "ling": 1.4, "bao": 2.4, "xian": 2.6, "shen": 3.0}
	for g, w := range want {
		e, err := ExpectedAffixCount(p, g)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(e-w) > 1e-12 {
			t.Errorf("%s expected count %f, want %f", g, e, w)
		}
	}
}

// Legal family counts per slot (02_requirements/07 §7.3).
func TestLegalFamilyCounts(t *testing.T) {
	p := loadParams(t)
	want := map[build.SlotID]int{"weapon": 10, "robe": 7, "crown": 7, "bracer": 6, "boots": 5, "necklace": 11, "ring": 8, "pendant": 11}
	for slot, n := range want {
		if got := len(p.Roll.Pools[slot]); got != n {
			t.Errorf("slot %s pool %d, want %d", slot, got, n)
		}
	}
	normal := 0
	for _, a := range p.Affixes {
		if !a.Special {
			normal++
		}
	}
	if normal != 22 {
		t.Errorf("%d normal affixes, want 22", normal)
	}
}

// Affix values and budget costs for the 22 affixes and five tiers
// (02_requirements/07 §7): attack T5 costs 55, lifesteal T5 costs 40.
func TestAffixNominalCosts(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		affix build.AffixID
		tier  int
		want  EPU
	}{
		{"aff_atk", 1, NewEPU(11, 1)}, {"aff_atk", 2, NewEPU(176, 10)}, {"aff_atk", 5, NewEPU(55, 1)},
		{"aff_hp", 5, NewEPU(4375, 100)}, {"aff_hp", 4, NewEPU(3125, 100)}, {"aff_def", 5, NewEPU(25, 1)},
		{"aff_flat_pen", 1, NewEPU(55, 10)}, {"aff_flat_pen", 5, NewEPU(275, 10)},
		{"aff_lifesteal", 5, NewEPU(40, 1)}, {"aff_percent_pen", 5, NewEPU(375, 10)},
		{"aff_atk_speed", 5, NewEPU(325, 10)}, {"aff_crit", 5, NewEPU(30, 1)}, {"aff_mp", 3, NewEPU(96, 10)},
		{"aff_potion", 3, NewEPU(96, 10)}, {"aff_move", 3, NewEPU(18, 1)}, {"aff_low_hp_reduce", 3, NewEPU(18, 1)},
	}
	for _, c := range cases {
		got, err := AffixNominalCost(p, c.affix, c.tier)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(c.want) {
			t.Errorf("%s T%d nominal %v, want %v", c.affix, c.tier, got, c.want)
		}
	}
	for _, a := range p.Affixes {
		if a.Special {
			continue
		}
		for tier := 1; tier <= 5; tier++ {
			c, err := AffixNominalCost(p, a.Affix, tier)
			if err != nil || c.Sign() <= 0 {
				t.Errorf("%s T%d: %v %v", a.Affix, tier, c, err)
			}
		}
	}
	// Actual value at node 20: attack T5 = round(1615 × 2.5%) = 40; its actual
	// cost is 40 × 2200/1615, not the nominal 55.
	v, err := AffixValue(p, "aff_atk", 5, 20)
	if err != nil || v != 40 {
		t.Errorf("node 20 attack T5 value %d, %v", v, err)
	}
	cost, _ := AffixCost(p, build.Affix{AffixID: "aff_atk", Tier: 5, Value: 40}, 20)
	if !cost.Equal(NewEPU(40*2200, 1615)) {
		t.Errorf("actual cost %v", cost)
	}
	crit, _ := AffixValue(p, "aff_crit", 5, 20)
	ccost, _ := AffixCost(p, build.Affix{AffixID: "aff_crit", Tier: 5, Value: crit}, 20)
	if crit != 300 || !ccost.Equal(NewEPU(30, 1)) {
		t.Errorf("crit T5 value %d cost %v", crit, ccost)
	}
	if _, err := AffixNominalCost(p, "aff_atk", 6); err == nil {
		t.Error("tier 6 accepted")
	}
}

func checkLegal(t *testing.T, p Params, inst build.EquipmentInstance) {
	t.Helper()
	seen := map[build.AffixID]bool{}
	pool := map[build.AffixID]bool{}
	for _, a := range p.Roll.Pools[inst.Slot] {
		pool[a] = true
	}
	for _, a := range inst.Affixes {
		if seen[a.AffixID] {
			t.Fatalf("duplicate family %s in %+v", a.AffixID, inst.Affixes)
		}
		seen[a.AffixID] = true
		if !pool[a.AffixID] {
			t.Fatalf("affix %s illegal on %s", a.AffixID, inst.Slot)
		}
		if w := p.Roll.Tier[inst.Grade]; a.Tier < 1 || a.Tier > len(w) || w[a.Tier-1] == 0 {
			t.Fatalf("tier %d not allowed for %s", a.Tier, inst.Grade)
		}
	}
	count := func(ids ...build.AffixID) int {
		n := 0
		for _, id := range ids {
			if seen[id] {
				n++
			}
		}
		return n
	}
	if count("aff_atk", "aff_crit", "aff_crit_dmg") > 2 {
		t.Fatalf("three output families: %+v", inst.Affixes)
	}
	if count("aff_heal", "aff_shield") == 2 && inst.Slot != "pendant" {
		t.Fatalf("heal and shield on %s", inst.Slot)
	}
	if count("aff_normal_dmg", "aff_elite_dmg", "aff_boss_dmg") > 1 {
		t.Fatalf("two scene damage affixes: %+v", inst.Affixes)
	}
}

type tally struct {
	counts map[build.Grade][]int
	tiers  map[build.Grade][]int
	fams   map[build.SlotID]map[build.AffixID]int
	slotN  map[build.SlotID]int
	bands  map[string]int
	byCnt  map[build.SlotID]map[int]int
}

// genSampleSize instances (one million without -race, a 100k smoke run
// under -race; see sample_*_test.go) with a fixed seed: count, tier, family
// and aptitude distributions fall in the theory's confidence intervals; no
// illegal slot or duplicate family (02_requirements/07 §16.1).
//
// Confidence intervals: 115 cells are judged together — affix count 5
// grades × 4 counts = 20, tier 5 × 5 = 25, families Σ pool sizes 65,
// aptitude bands 5 — with Bonferroni-corrected simultaneous 99% intervals:
// each cell two-sided at 0.01/115 (z ≈ 3.92), normal approximation to the
// binomial; a theoretical zero must be observed zero.
func TestGenerateMillionSample(t *testing.T) {
	p := loadParams(t)
	total := genSampleSize
	tl := tally{counts: map[build.Grade][]int{}, tiers: map[build.Grade][]int{}, fams: map[build.SlotID]map[build.AffixID]int{},
		slotN: map[build.SlotID]int{}, bands: map[string]int{}, byCnt: map[build.SlotID]map[int]int{}}
	for _, g := range allGrades {
		tl.counts[g] = make([]int, 4)
		tl.tiers[g] = make([]int, 5)
	}
	for i := 0; i < total; i++ {
		slot := slotOrder[i%8]
		grade := allGrades[(i/8)%5]
		res, err := Generate(p, request(uint64(i)+1, slot, grade), contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		inst := res.Instance
		checkLegal(t, p, inst)
		// Distributions are judged on the draws (seed branch), before the
		// budget recheck may lower tiers or drop affixes (P0-B05).
		drawn := tallyDraws(t, tl, slot, grade, res.Steps)
		tl.slotN[slot]++
		if tl.byCnt[slot] == nil {
			tl.byCnt[slot] = map[int]int{}
		}
		tl.byCnt[slot][drawn]++
		b, err := AptitudeBandOf(p, inst.Aptitude)
		if err != nil {
			t.Fatal(err)
		}
		tl.bands[b]++
	}
	ci := &ciCheck{t: t}
	checkCountsAndTiers(ci, p, tl)
	checkFamilies(ci, p, tl)
	checkBands(ci, p, tl, total)
	ci.judge()
}

// tallyDraws counts the count, tier and family draws of one seed branch
// and returns the number of families drawn.
func tallyDraws(t *testing.T, tl tally, slot build.SlotID, grade build.Grade, steps []contract.RollStep) int {
	t.Helper()
	drawn := 0
	if tl.fams[slot] == nil {
		tl.fams[slot] = map[build.AffixID]int{}
	}
	for _, st := range steps {
		switch st.Step {
		case StepAffixCount:
			tl.counts[grade][int(atoi(t, st.Result))]++
		case StepAffixTier:
			tl.tiers[grade][int(atoi(t, st.Result[1:]))-1]++
		case StepAffixFamily:
			tl.fams[slot][build.AffixID(st.Result)]++
			drawn++
		}
	}
	return drawn
}

// ciCheck collects binomial checks and judges them together with
// simultaneous 99% confidence intervals (Bonferroni over all checks): with
// ~150 categories a plain per-category 99% interval would be expected to
// reject about one correct category per run.
type ciCheck struct {
	t     *testing.T
	items []ciItem
}

type ciItem struct {
	label       string
	observed, n int
	prob        float64
}

func (c *ciCheck) add(label string, observed, n int, prob float64) {
	c.items = append(c.items, ciItem{label, observed, n, prob})
}

func (c *ciCheck) judge() {
	c.t.Helper()
	z := math.Sqrt2 * math.Erfinv(1-0.01/float64(len(c.items)))
	c.t.Logf("%d cells judged with Bonferroni simultaneous 99%% intervals, z=%.3f", len(c.items), z)
	for _, it := range c.items {
		if it.prob == 0 {
			if it.observed != 0 {
				c.t.Errorf("%s: observed %d, theory 0", it.label, it.observed)
			}
			continue
		}
		mean := float64(it.n) * it.prob
		sd := math.Sqrt(float64(it.n) * it.prob * (1 - it.prob))
		if math.Abs(float64(it.observed)-mean) > z*sd {
			c.t.Errorf("%s: observed %d of %d, p=%.5f, outside the simultaneous 99%% interval (z=%.2f)", it.label, it.observed, it.n, it.prob, z)
		}
	}
}

func weightProbs(w []uint64) []float64 {
	var s uint64
	for _, x := range w {
		s += x
	}
	out := make([]float64, len(w))
	for i, x := range w {
		out[i] = float64(x) / float64(s)
	}
	return out
}

func checkCountsAndTiers(ci *ciCheck, p Params, tl tally) {
	for _, g := range allGrades {
		n := 0
		for _, c := range tl.counts[g] {
			n += c
		}
		for k, prob := range weightProbs(p.Roll.Count[g]) {
			ci.add(fmt.Sprintf("%s count %d", g, k), tl.counts[g][k], n, prob)
		}
		m := 0
		for _, c := range tl.tiers[g] {
			m += c
		}
		for k, prob := range weightProbs(p.Roll.Tier[g]) {
			ci.add(fmt.Sprintf("%s tier T%d", g, k+1), tl.tiers[g][k], m, prob)
		}
	}
}

// familyTheory returns P(family appears) for a slot given an affix count,
// by enumerating the equal-weight draw without replacement with exclusions.
func familyTheory(p Params, slot build.SlotID, count int) map[build.AffixID]float64 {
	out := map[build.AffixID]float64{}
	var walk func(chosen []build.AffixID, prob float64)
	walk = func(chosen []build.AffixID, prob float64) {
		if len(chosen) == count {
			for _, c := range chosen {
				out[c] += prob
			}
			return
		}
		cands := legalCandidates(p, slot, chosen, nil)
		if len(cands) == 0 {
			for _, c := range chosen {
				out[c] += prob
			}
			return
		}
		for _, c := range cands {
			walk(append(append([]build.AffixID(nil), chosen...), c), prob/float64(len(cands)))
		}
	}
	walk(nil, 1)
	return out
}

func checkFamilies(ci *ciCheck, p Params, tl tally) {
	for _, slot := range slotOrder {
		n := tl.slotN[slot]
		theory := map[build.AffixID]float64{}
		for c, k := range tl.byCnt[slot] {
			for f, pr := range familyTheory(p, slot, c) {
				theory[f] += pr * float64(k) / float64(n)
			}
		}
		for _, f := range p.Roll.Pools[slot] {
			ci.add(fmt.Sprintf("slot %s family %s", slot, f), tl.fams[slot][f], n, theory[f])
		}
	}
}

func checkBands(ci *ciCheck, p Params, tl tally, n int) {
	for i, prob := range weightProbs(p.AptitudeSchemes["natural"]) {
		b := p.AptitudeBands[i].Band
		ci.add("band "+b, tl.bands[b], n, prob)
	}
}

// noisyStreams draws extra numbers from the combat and loot streams before
// handing out a generation stream (TC-RNG-001 generation side).
type noisyStreams struct{ contract.PlatformStreams }

func (n noisyStreams) Gen(ev, step uint64) rng.Stream {
	c := n.Combat(ev, step, "noise")
	l := n.Loot(ev, step)
	for i := 0; i < 10; i++ {
		c.Uint64()
		l.Uint64()
	}
	return n.PlatformStreams.Gen(ev, step)
}

func TestGenerateReplayAndStreamIsolation(t *testing.T) {
	p := loadParams(t)
	for ev := uint64(1); ev <= 200; ev++ {
		req := request(ev*7919, slotOrder[ev%8], allGrades[ev%5])
		a, err := Generate(p, req, contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Generate(p, req, contract.PlatformStreams{})
		c, _ := Generate(p, req, noisyStreams{})
		if !reflect.DeepEqual(a.Instance, b.Instance) || !reflect.DeepEqual(a.Instance, c.Instance) {
			t.Fatalf("event %d: replay differs", ev)
		}
		if a.FormulaVersion == "" || a.Instance.RuleVersion != "AFFIX-ROLL-V1" || len(a.Steps) == 0 {
			t.Fatalf("missing audit: %+v", a)
		}
	}
}

// Appending an affix to the end of the library leaves instances generated
// from old seeds, and their stats, unchanged.
func TestAppendedAffixKeepsOldSeeds(t *testing.T) {
	p := loadParams(t)
	q := cloneParams(p)
	q.Affixes = append(append([]AffixRow(nil), p.Affixes...), AffixRow{Affix: "aff_new", Stat: attr.StatCritChance,
		Tiers: []int64{1, 2, 3, 4, 5}, CostCoef: num.RatioOne, Slots: []build.SlotID{"weapon"}})
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	for ev := uint64(1); ev <= 500; ev++ {
		req := request(ev, slotOrder[ev%8], allGrades[ev%5])
		a, _ := Generate(p, req, contract.PlatformStreams{})
		b, _ := Generate(q, req, contract.PlatformStreams{})
		if !reflect.DeepEqual(a.Instance, b.Instance) {
			t.Fatalf("event %d changed after appending an affix", ev)
		}
		sa, err := InstanceSources(p, a.Instance, 0)
		if err != nil {
			t.Fatal(err)
		}
		sb, _ := InstanceSources(q, a.Instance, 0)
		if !reflect.DeepEqual(sa, sb) {
			t.Fatalf("event %d stats changed", ev)
		}
	}
}

func TestGenerateRejectsBadRequests(t *testing.T) {
	p := loadParams(t)
	bad := []GenerateRequest{
		{GenEventID: 1, Template: "nope", ItemLevel: 100, Grade: "ling", AptitudeScheme: "natural"},
		{GenEventID: 1, Template: "eq-hs-ring", ItemLevel: 100, Grade: "nope", AptitudeScheme: "natural"},
		{GenEventID: 1, Template: "eq-hs-ring", ItemLevel: 100, Grade: "ling", AptitudeScheme: "nope"},
		{GenEventID: 1, Template: "eq-hs-ring", Slot: "weapon", ItemLevel: 100, Grade: "ling", AptitudeScheme: "natural"},
		{GenEventID: 1, Template: "eq-hs-ring", Node: 3, ItemLevel: 100, Grade: "ling", AptitudeScheme: "natural"},
	}
	for i, req := range bad {
		if _, err := Generate(p, req, contract.PlatformStreams{}); err == nil {
			t.Errorf("request %d accepted", i)
		}
	}
	crafted := request(5, "ring", "bao")
	crafted.AptitudeScheme = "crafted"
	for ev := uint64(1); ev < 3000; ev++ {
		crafted.GenEventID = ev
		r, err := Generate(p, crafted, contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Instance.Aptitude >= 16000 {
			t.Fatalf("crafted output with natural-limit aptitude %d", r.Instance.Aptitude)
		}
	}
}

// AffixSources is exactly the affix part of InstanceSources.
func TestAffixSourcesMatchInstanceSources(t *testing.T) {
	p := loadParams(t)
	inst := build.EquipmentInstance{TemplateID: "eq-hs-ring", ItemLevel: 100, Node: 20, Slot: "ring", Grade: "shen",
		Aptitude: 10000, BaseShare: 7000, Affixes: []build.Affix{
			{AffixID: "aff_atk", Tier: 5, Value: 40}, {AffixID: "aff_elite_dmg", Tier: 3, Value: 400}}}
	all, err := InstanceSources(p, inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	var want []attr.Source
	for _, s := range all {
		if s.Group == SourceGroupAffix {
			want = append(want, s)
		}
	}
	got, err := AffixSources(p, inst.Slot, inst.Affixes)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("AffixSources = %+v %v, want %+v", got, err, want)
	}
	if _, err := AffixSources(p, "ring", []build.Affix{{AffixID: "nope", Tier: 1}}); err == nil {
		t.Error("unknown affix accepted")
	}
}

// Affix stat sources go through InstanceSources with their condition tags.
func TestInstanceSourcesIncludeAffixes(t *testing.T) {
	p := loadParams(t)
	inst := build.EquipmentInstance{TemplateID: "eq-hs-ring", ItemLevel: 100, Node: 20, Slot: "ring", Grade: "shen",
		Aptitude: 10000, BaseShare: 7000, Affixes: []build.Affix{
			{AffixID: "aff_atk", Tier: 5, Value: 40}, {AffixID: "aff_elite_dmg", Tier: 3, Value: 400}}}
	srcs, err := InstanceSources(p, inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	var atk, elite int64
	for _, s := range srcs {
		if s.Group == SourceGroupAffix && (s.Stat == attr.StatAtkMin || s.Stat == attr.StatAtkMax) {
			t.Errorf("affix attack emitted on %s, want ATK_AVG only", s.Stat)
		}
		if s.Group == SourceGroupAffix && s.Stat == attr.StatAtkAverage {
			atk += s.Raw
		}
		if s.Group == SourceGroupAffix && s.Stat == attr.StatDamageBonus {
			elite += s.Raw
			if len(s.Conditions) != 1 || s.Conditions[0] != "target_elite" {
				t.Errorf("elite damage conditions %v", s.Conditions)
			}
		}
	}
	if atk != 40 || elite != 400 {
		t.Errorf("affix sources atk %d elite %d", atk, elite)
	}
	inst.Affixes = []build.Affix{{AffixID: "nope", Tier: 1, Value: 1}}
	if _, err := InstanceSources(p, inst, 0); err == nil {
		t.Error("unknown affix accepted")
	}
}
