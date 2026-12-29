package loot

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// scripted returns chosen values per RNG_LOOT draw index; Uint64N(n) gives
// min(value, n−1). The grade stream (RNG_GEN) uses gen.
type scripted struct {
	loot map[uint64]uint64
	def  uint64
	gen  uint64
}

type valueStream struct {
	v     uint64
	audit rng.Audit
}

func (s *valueStream) Uint64() uint64 { s.audit.Draws++; return s.v }
func (s *valueStream) Uint64N(n uint64) uint64 {
	s.audit.Draws++
	return min(s.v, n-1)
}
func (s *valueStream) IntN(n int) int          { return int(s.Uint64N(uint64(n))) }
func (s *valueStream) Float64() float64        { s.audit.Draws++; return 0 }
func (s *valueStream) Chance(n, d uint64) bool { return s.Uint64N(d) < n }
func (s *valueStream) WeightedPick(w []uint64) (int, error) {
	var total uint64
	for _, x := range w {
		total += x
	}
	if total == 0 {
		return 0, rng.ErrNoWeights
	}
	x := s.Uint64N(total)
	for i, v := range w {
		if x < v {
			return i, nil
		}
		x -= v
	}
	return 0, nil
}
func (s *valueStream) Audit() rng.Audit { return s.audit }

func (s scripted) Combat(e, q uint64, tag string) rng.Stream { return &valueStream{v: s.def} }
func (s scripted) Loot(e, q uint64) rng.Stream {
	v, ok := s.loot[q]
	if !ok {
		v = s.def
	}
	return &valueStream{v: v, audit: rng.Audit{Purpose: rng.Loot, EventID: e, Seq: q}}
}
func (s scripted) Gen(e, q uint64) rng.Stream {
	return &valueStream{v: s.gen, audit: rng.Audit{Purpose: rng.Gen, EventID: e, Seq: q}}
}

// equip k's draw indices (death.go layout).
func eq(k int, step uint64) uint64 { return uint64(seqEquip+k*seqStride) + step }

// first equipment draw succeeds; slot, class, level, set and unique choices
// as given (miss = 9999 on a chance).
func script(slot, class, level, setRoll, setPick, uniqRoll, uniqPick, gen uint64) scripted {
	return scripted{def: 0, gen: gen, loot: map[uint64]uint64{
		eq(0, 0): 0, eq(0, stepSlot): slot, eq(0, stepClass): class, eq(0, stepLevel): level,
		eq(0, stepSetRoll): setRoll, eq(0, stepSetPick): setPick, eq(0, stepUniqueRoll): uniqRoll, eq(0, stepUniquePick): uniqPick,
		eq(1, 0): 9999, eq(2, 0): 9999, eq(3, 0): 9999,
	}}
}

const miss = 9999

func elite(monster string, node int) DeathEvent {
	ev := death("ELITE", node)
	ev.MonsterID = monster
	return ev
}

// 10 §10.1: each of the eight grade pools sums to 100%; weights are integers.
func TestGradePoolsSumTo100(t *testing.T) {
	p, _ := testParams(t)
	if len(p.QualityPools) != 8 {
		t.Fatalf("%d pools, want 8", len(p.QualityPools))
	}
	for _, q := range p.QualityPools {
		var sum uint64
		for _, w := range q.Weights {
			sum += w
		}
		if sum != p.PoolTotal {
			t.Errorf("%s sums to %d", q.ID, sum)
		}
	}
	bad := p
	bad.QualityPools = append([]QualityPool(nil), p.QualityPools...)
	bad.QualityPools[0] = QualityPool{ID: "FIELD", Weights: []uint64{6000, 3800, 199, 0, 0}}
	if bad.Validate() == nil {
		t.Fatal("pool not summing to 100% accepted")
	}
}

func probs(d GradeDistribution) []float64 {
	var sum uint64
	for _, w := range d.Weights {
		sum += w
	}
	out := make([]float64, len(d.Weights))
	for i, w := range d.Weights {
		out[i] = float64(w) / float64(sum)
	}
	return out
}

// 10 §10.1, §8 step 6: normal monsters in a XUAN cave or above lose the
// immortal and divine weights and renormalise without upward compensation;
// top grades need a manually fought elite or above.
func TestGradeFilterAndRenormalise(t *testing.T) {
	p, _ := testParams(t)
	ev := death("NORMAL", 9)
	ev.CaveTier = "XUAN"
	d, err := GradePool(p, ev)
	if err != nil {
		t.Fatal(err)
	}
	if d.PoolID != "CAVE_XUAN" || d.Weights[3] != 0 || d.Weights[4] != 0 || d.Weights[1] != 3000 || d.Weights[2] != 6800 {
		t.Fatalf("filtered pool %+v", d)
	}
	if pr := probs(d); math.Abs(pr[2]-6800.0/9800) > 1e-12 {
		t.Fatalf("renormalised bao %v", pr[2])
	}
	ev.Tier = "ELITE"
	if d, _ := GradePool(p, ev); d.Weights[3] != 200 {
		t.Fatalf("manual elite in a XUAN cave lost immortal weight: %+v", d)
	}
	ev.AutoBattle = true
	if d, _ := GradePool(p, ev); d.Weights[3] != 0 {
		t.Fatalf("auto-battle elite kept immortal weight: %+v", d)
	}
	raid := death("RAID_BOSS", 18)
	if d, _ := GradePool(p, raid); d.PoolID != "RAID_BOSS" || d.Weights[4] != 200 {
		t.Fatalf("raid pool %+v", d)
	}
}

// 07 §10.1 LUCK-EQUIP-V1: luck 20 and 40 on the field pool (40 → 59.8%, 38%,
// 2.2%); no further gain above the cap; elites unaffected; the published
// distribution carries both the base and the lucky probabilities.
func TestLuck(t *testing.T) {
	p, _ := testParams(t)
	cases := []struct {
		luck          int64
		fan, ling, bo float64
	}{{0, 0.60, 0.38, 0.02}, {20, 0.599, 0.38, 0.021}, {40, 0.598, 0.38, 0.022}, {80, 0.598, 0.38, 0.022}}
	for _, c := range cases {
		ev := death("NORMAL", 1)
		ev.Luck = c.luck
		d, err := GradePool(p, ev)
		if err != nil {
			t.Fatal(err)
		}
		pr := probs(d)
		if math.Abs(pr[0]-c.fan) > 1e-12 || math.Abs(pr[1]-c.ling) > 1e-12 || math.Abs(pr[2]-c.bo) > 1e-12 {
			t.Errorf("luck %d: %v", c.luck, pr)
		}
		if d.Base[2] != 200 || d.Base[0] != 6000 {
			t.Errorf("luck %d: base distribution not kept: %v", c.luck, d.Base)
		}
	}
	ev := elite("M304", 10)
	ev.Luck = 40
	if d, _ := GradePool(p, ev); d.Weights[2] != 5000 || d.Weights[0] != 0 {
		t.Fatalf("luck changed the elite pool: %v", d.Weights)
	}
}

// 07 §10.1: luck does not touch set and unique replacement, souls or materials.
func TestLuckLeavesOtherDrawsAlone(t *testing.T) {
	p, _ := testParams(t)
	s := script(3, 0, 2, 0, 0, miss, 0, 9000)
	ev := elite("M304", 10)
	a := resolve(t, p, ev, s)
	ev.Luck = 40
	b := resolve(t, p, ev, s)
	if a.Equipment[0].SetID != b.Equipment[0].SetID || len(a.Souls) != len(b.Souls) || a.Materials[0] != b.Materials[0] {
		t.Fatalf("luck changed other draws: %+v vs %+v", a, b)
	}
}

// 10 §10.3: item level in [5i−4, 5i]; eight equal slots; weapons then pick
// one of four classes; the template comes from the monster node's series.
func TestTemplateLevelAndSlot(t *testing.T) {
	p, _ := testParams(t)
	low := resolve(t, p, death("NORMAL", 3), script(0, 0, 0, miss, 0, miss, 0, 0))
	r := low.Equipment[0]
	if r.ItemLevel != 11 || r.Slot != "weapon" || r.Template != "EQ-LQ-WPN-QM" || r.Node != 3 || r.Grade != "fan" {
		t.Fatalf("low draw %+v", r)
	}
	high := resolve(t, p, death("NORMAL", 7), script(7, 0, 99, miss, 0, miss, 0, 9999))
	r = high.Equipment[0]
	if r.ItemLevel != 35 || r.Slot != "pendant" || r.Template != "EQ-ZJ-JADE" || r.Grade != "bao" {
		t.Fatalf("high draw %+v", r)
	}
	beast := resolve(t, p, death("NORMAL", 17), script(0, 3, 0, miss, 0, miss, 0, 0))
	if beast.Equipment[0].Template != "EQ-HS-WPN-WL" {
		t.Fatalf("fourth class weapon %+v", beast.Equipment[0])
	}
}

func within99(t *testing.T, name string, hits, n int, p float64) {
	t.Helper()
	mean := float64(n) * p
	sd := math.Sqrt(mean * (1 - p))
	if math.Abs(float64(hits)-mean) > 2.576*sd+1e-9 {
		t.Errorf("%s: %d hits of %d, expected %.1f ± %.1f (99%%)", name, hits, n, mean, 2.576*sd)
	}
}

// fastStreams hands out one fixed-seed generator for every draw, so large
// samples run without per-draw derivation; the sequence is still fixed.
type fastStreams struct{ s *rng.Source }

func (f fastStreams) Combat(_, _ uint64, _ string) rng.Stream { return f.s }
func (f fastStreams) Loot(_, _ uint64) rng.Stream             { return f.s }
func (f fastStreams) Gen(_, _ uint64) rng.Stream              { return f.s }

// 10 §10.3: item level weights 15/20/25/25/15, equal slots and equal weapon
// classes, by fixed-seed sampling and a chi-square test at 99%.
func TestLevelAndSlotDistribution(t *testing.T) {
	p, _ := testParams(t)
	s := fastStreams{rng.NewLoot(42, 0)}
	const n = levelSlotDraws
	levels := map[int]int{}
	slots := map[build.SlotID]int{}
	classes := map[build.TemplateID]int{}
	ev := death("RAID_BOSS", 18)
	for i := range n / 4 {
		ev.EventID = uint64(i)
		for _, r := range resolve(t, p, ev, s).Equipment {
			levels[r.ItemLevel]++
			slots[r.Slot]++
			if r.Slot == "weapon" {
				classes[r.Template]++
			}
		}
	}
	lv := make([]int, 5)
	for i := range lv {
		lv[i] = levels[86+i]
	}
	chiSquare99(t, "item level", lv, []float64{0.15, 0.20, 0.25, 0.25, 0.15})
	var sl []int
	var sp []float64
	for _, sw := range p.Slots {
		sl = append(sl, slots[sw.Slot])
		sp = append(sp, 0.125)
	}
	chiSquare99(t, "slot", sl, sp)
	var cl []int
	for _, c := range []build.TemplateID{"EQ-HS-WPN-QM", "EQ-HS-WPN-ZY", "EQ-HS-WPN-BC", "EQ-HS-WPN-WL"} {
		cl = append(cl, classes[c])
	}
	chiSquare99(t, "weapon class", cl, []float64{0.25, 0.25, 0.25, 0.25})
}

// chi2Critical99 holds the 99% chi-square critical values by degrees of freedom.
var chi2Critical99 = map[int]float64{3: 11.345, 4: 13.277, 7: 18.475}

// chiSquare99 is a goodness-of-fit test at the 99% level.
func chiSquare99(t *testing.T, name string, obs []int, p []float64) {
	t.Helper()
	n := 0
	for _, o := range obs {
		n += o
	}
	var x2 float64
	for i, o := range obs {
		e := float64(n) * p[i]
		x2 += (float64(o) - e) * (float64(o) - e) / e
	}
	crit, ok := chi2Critical99[len(obs)-1]
	if !ok {
		t.Fatalf("no critical value for %d degrees of freedom", len(obs)-1)
	}
	if x2 > crit {
		t.Errorf("%s: chi-square %.2f above the 99%% critical value %.3f (%v)", name, x2, crit, obs)
	}
}

// 00 §4 and BG-07: 150 normal field kills per hour give 3 equipment (1.80
// common, 1.14 spirit, 0.06 treasure), 0.375 of any named slot and 0.09375
// weapons of a named class.
func TestNormalFieldTable(t *testing.T) {
	p, f := testPools(t)
	e, err := ExpectedEquipment(p, death("NORMAL", 1), f.NormalTable.Kills)
	if err != nil {
		t.Fatal(err)
	}
	nt := f.NormalTable
	checks := map[string][2]float64{
		"total": {e.Total, nt.Equipment}, "fan": {e.ByGrade["fan"], nt.Fan}, "ling": {e.ByGrade["ling"], nt.Ling},
		"bao": {e.ByGrade["bao"], nt.Bao}, "slot": {e.PerSlot["ring"], nt.AnySlot}, "class weapon": {e.PerClassWeapon, nt.ClassWeapon},
	}
	for name, c := range checks {
		if math.Abs(c[0]-c[1]) > 1e-9 {
			t.Errorf("%s: %v, want %v", name, c[0], c[1])
		}
	}
}

// 10 §10.3, 21 §6: set replacement only at item level 41+, treasure grade or
// better, elite or above, manual combat.
func TestSetReplacementGates(t *testing.T) {
	p, _ := testParams(t)
	hit := script(3, 0, 0, 0, 0, miss, 0, 9000) // bracer, set roll hits, bao from the elite pool
	if r := resolve(t, p, elite("M304", 9), hit); r.Equipment[0].SetID != "SET-QM" {
		t.Fatalf("legal set replacement missing: %+v", r.Equipment[0])
	}
	if r := resolve(t, p, elite("M304", 8), hit); r.Equipment[0].SetID != "" {
		t.Fatal("set below item level 41")
	}
	low := script(3, 0, 0, 0, 0, miss, 0, 0) // fan
	if r := resolve(t, p, elite("M304", 9), low); r.Equipment[0].SetID != "" {
		t.Fatal("set on a common-grade item")
	}
	rare := death("RARE", 9)
	rare.MonsterID = "M304"
	if r := resolve(t, p, rare, script(3, 0, 0, 0, 0, miss, 0, 9999)); r.Equipment[0].SetID != "" {
		t.Fatal("set from a rare monster")
	}
	auto := elite("M304", 9)
	auto.AutoBattle = true
	if r := resolve(t, p, auto, hit); r.Equipment[0].SetID != "" {
		t.Fatal("set under auto battle")
	}
	if r := resolve(t, p, elite("M304", 9), script(3, 0, 0, 0, 3, miss, 0, 9000)); r.Equipment[0].SetID != "SET-RM" {
		t.Fatalf("set pick among slot-legal sets: %+v", r.Equipment[0])
	}
}

// 21 §6: a slot that belongs to no legal set falls back to the base template
// without redrawing the slot or raising the grade.
func TestSetFallbackToBase(t *testing.T) {
	p, _ := testParams(t)
	r := resolve(t, p, elite("M504", 18), script(6, 0, 0, 0, 0, miss, 0, 9000)).Equipment[0] // ring
	if r.SetID != "" || r.UniqueID != "" || r.Slot != "ring" || r.Template != "EQ-HS-RING" || r.Grade != "bao" {
		t.Fatalf("fallback %+v", r)
	}
	w := resolve(t, p, elite("M304", 10), script(0, 1, 0, 0, 0, miss, 0, 9000)).Equipment[0] // guard weapon at a sword/herb source
	if w.SetID != "" || w.Template != "EQ-JD-WPN-ZY" {
		t.Fatalf("class weapon without a matching class set: %+v", w)
	}
}

// 21 §7: unique replacement only when the set roll missed, at level 81+;
// the two unique weapons replace only sword-sect weapons.
func TestUniqueReplacement(t *testing.T) {
	p, _ := testParams(t)
	ev := elite("T03-FIELD", 19)
	sword := resolve(t, p, ev, script(0, 0, 0, miss, 0, 0, 1, 9000)).Equipment[0]
	if sword.UniqueID != "UNI-SWORD-VOID" || sword.SetID != "" {
		t.Fatalf("sword unique %+v", sword)
	}
	guard := resolve(t, p, ev, script(0, 1, 0, miss, 0, 0, 0, 9000)).Equipment[0]
	if guard.UniqueID != "" || guard.Template != "EQ-HS-WPN-ZY" {
		t.Fatalf("guard weapon became a unique: %+v", guard)
	}
	if r := resolve(t, p, elite("T03-FIELD", 16), script(0, 0, 0, miss, 0, 0, 0, 9000)); r.Equipment[0].UniqueID != "" {
		t.Fatal("unique below level 81")
	}
	if r := resolve(t, p, ev, script(0, 0, 0, 0, 0, 0, 0, 9000)); r.Equipment[0].UniqueID != "" || r.Equipment[0].SetID != "SET-QM" {
		t.Fatalf("set hit must exclude the unique roll: %+v", r.Equipment[0])
	}
}

// fullCoverage adds a test-only source whose sets and uniques cover every
// slot and class, so actual replacements equal the pre-slot-filter bounds
// quoted in 10 §10.1.
func fullCoverage(p Params) Params {
	q := p
	q.Uniques = append([]UniqueDef(nil), p.Uniques...)
	var uniq []build.UniqueID
	for _, sw := range p.Slots {
		if sw.Slot == p.WeaponSlot {
			for _, c := range p.Classes {
				id := build.UniqueID("UNI-TEST-" + string(c))
				q.Uniques = append(q.Uniques, UniqueDef{ID: id, Slot: sw.Slot, Class: c})
				uniq = append(uniq, id)
			}
			continue
		}
		id := build.UniqueID("UNI-TEST-" + string(sw.Slot))
		q.Uniques = append(q.Uniques, UniqueDef{ID: id, Slot: sw.Slot})
		uniq = append(uniq, id)
	}
	var sets []build.SetID
	for _, s := range p.Sets {
		sets = append(sets, s.ID)
	}
	q.SetSources = append(append([]SetSource(nil), p.SetSources...), SetSource{Source: "TEST-FULL", Sets: sets})
	q.UniqueSources = append(append([]UniqueSource(nil), p.UniqueSources...), UniqueSource{Source: "TEST-FULL", Uniques: uniq})
	return q
}

// 10 §10.1 checks by fixed-seed sampling at the DEC-2026-097 set rate 30%:
// raid boss 1.20 sets and 0.14 uniques per kill (4×30%, 4×70%×5%), region
// boss 0.54 and 0.063, field elite 5.25% and 0.6125% (elite and region boss
// grade weights per DEC-2026-112); raid draws are all treasure or better.
func TestReplacementRatesByFixedSeed(t *testing.T) {
	p, _ := testParams(t)
	p = fullCoverage(p)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		tier      string
		kills     int
		draws     int
		pTreasure float64
	}{{"RAID_BOSS", replacementKillsRaid, 4, 1}, {"REGION_BOSS", replacementKillsRegion, 2, 0.90}, {"ELITE", replacementKillsElite, 1, 0.35 * 0.50}}
	for i, c := range cases {
		t.Run(c.tier, func(t *testing.T) {
			t.Parallel()
			replacementRates(t, p, uint64(1000+i), c.tier, c.kills, c.draws, c.pTreasure)
		})
	}
}

func replacementRates(t *testing.T, p Params, seed uint64, tier string, kills, draws int, pTreasure float64) {
	s := fastStreams{rng.NewLoot(seed, 0)}
	ev := death(tier, 19)
	ev.MonsterID = "TEST-FULL"
	sets, uniques, low := 0, 0, 0
	for k := range kills {
		ev.EventID = uint64(k)
		for _, r := range resolve(t, p, ev, s).Equipment {
			switch {
			case r.SetID != "":
				sets++
			case r.UniqueID != "":
				uniques++
			}
			if tier == "RAID_BOSS" && (r.Grade == "fan" || r.Grade == "ling") {
				low++
			}
		}
	}
	n := kills * draws
	within99(t, tier+" sets", sets, n, pTreasure*0.30)
	within99(t, tier+" uniques", uniques, n, pTreasure*0.70*0.05)
	if low != 0 {
		t.Errorf("raid boss produced %d items below treasure grade", low)
	}
}

func TestReplaceParamsValidate(t *testing.T) {
	good, _ := testParams(t)
	muts := map[string]func(*Params){
		"set unknown in source": func(p *Params) { p.SetSources = []SetSource{{Source: "X", Sets: []build.SetID{"NOPE"}}} },
		"unique unknown slot":   func(p *Params) { p.Uniques = []UniqueDef{{ID: "U", Slot: "tail"}} },
		"level weights":         func(p *Params) { p.LevelWeights = []uint64{1, 2} },
		"luck cap":              func(p *Params) { p.Luck.Cap = 20000 },
		"pool select unknown":   func(p *Params) { p.PoolSelect = []PoolRule{{Pool: "NOPE"}} },
		"template unknown slot": func(p *Params) {
			p.Templates = append(p.Templates, TemplateDef{ID: "T", Realm: "lianqi", Slot: "tail"})
		},
		"set chance": func(p *Params) { p.Replace.SetChance = num.BPS(20000) },
	}
	for name, m := range muts {
		p := good
		m(&p)
		if p.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
