package soul

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

var allGrades = []build.Grade{"fan", "ling", "bao", "xian", "shen"}

func TestParamsValidate(t *testing.T) {
	if err := loadParams(t).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsBrokenTables(t *testing.T) {
	cases := map[string]func(p *Params){
		"band gap":              func(p *Params) { p.Bands[1].Min = 9900 },
		"zero band weight":      func(p *Params) { p.Bands[0].Weight = 0 },
		"grade order":           func(p *Params) { p.Grades[1].Order = 5 },
		"passive bad species":   func(p *Params) { p.Passives[3].Species = []build.SpeciesID{"nope"} },
		"mutation one-way excl": func(p *Params) { p.Mutations[10].ExclusiveWith = nil },
		"unknown category max":  func(p *Params) { p.Categories[0].MaxGrade = "nope" },
		"bad rounding":          func(p *Params) { p.AbilityRounding = 0 },
		"duplicate species":     func(p *Params) { p.Species[1].Species = p.Species[0].Species },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := cloneParams(loadParams(t))
			mutate(&p)
			if err := p.Validate(); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func cloneParams(p Params) Params {
	p.Grades = append([]GradeRow(nil), p.Grades...)
	p.Bands = append([]BandRow(nil), p.Bands...)
	p.Categories = append([]CategoryRule(nil), p.Categories...)
	p.Species = append([]SpeciesRow(nil), p.Species...)
	p.Passives = append([]PassiveRow(nil), p.Passives...)
	p.Mutations = append([]MutationRow(nil), p.Mutations...)
	return p
}

// Four aptitude bands: left-closed, right-open, the top band's upper bound
// closed (02_requirements/08 §6).
func TestAptitudeBands(t *testing.T) {
	p := loadParams(t)
	cases := map[num.BPS]string{9000: "normal", 9799: "normal", 9800: "good", 10299: "good", 10300: "rare",
		10699: "rare", 10700: "top", 10999: "top", 11000: "top"}
	for a, want := range cases {
		got, err := AptitudeBandOf(p, a)
		if err != nil || got != want {
			t.Errorf("AptitudeBandOf(%d) = %q, %v; want %q", a, got, err, want)
		}
	}
	for _, a := range []num.BPS{8999, 11001} {
		if _, err := AptitudeBandOf(p, a); err == nil {
			t.Errorf("aptitude %d accepted", a)
		}
	}
}

// Ability value = base × G × A; the shen top-aptitude maximum multiplier is 1.452.
func TestAbilityValue(t *testing.T) {
	p := loadParams(t)
	v, err := AbilityValue(p, "qiongqi", "shen", 11000, "coefficient")
	if err != nil {
		t.Fatal(err)
	}
	if v != 18876 {
		t.Errorf("qiongqi shen 1.10 coefficient %d, want 18876", v)
	}
	if m := MaxValueMultiplier(p); m != 14520 {
		t.Errorf("max multiplier %d, want 14520", m)
	}
	v, _ = AbilityValue(p, "xuanwu", "fan", 9000, "shield")
	if v != 1080 { // 1200 × 1.00 × 0.90
		t.Errorf("xuanwu fan 0.90 shield %d", v)
	}
	if _, err := AbilityValue(p, "xuanwu", "fan", 9000, "nope"); err == nil {
		t.Error("unknown value accepted")
	}
}

// Functional parity (FR-SOUL-004): the five grades of one species share every
// control, displacement, range, windup, cooldown and phantom count.
func TestFunctionalParity(t *testing.T) {
	p := loadParams(t)
	for _, sp := range p.Species {
		var first map[string]int64
		var firstContract SoulContractFunctional
		for i, g := range allGrades {
			inst := build.SoulInstance{SpeciesID: sp.Species, Grade: g, Aptitude: 11000}
			c, err := AbilityContract(p, inst)
			if err != nil {
				t.Fatal(err)
			}
			fn := functional(c)
			vals := map[string]int64{}
			for _, v := range sp.Values {
				if !v.Scales {
					x, _ := AbilityValue(p, sp.Species, g, 11000, v.ID)
					vals[v.ID] = x
				}
			}
			if i == 0 {
				first, firstContract = vals, fn
				continue
			}
			if !reflect.DeepEqual(vals, first) || fn != firstContract {
				t.Errorf("%s %s: functional values changed with grade", sp.Species, g)
			}
		}
	}
}

func TestScalingTargets(t *testing.T) {
	p := loadParams(t)
	for _, sp := range []build.SpeciesID{"jiuwei", "yinglong"} {
		row, _ := p.species(sp)
		for _, v := range row.Values {
			lo, _ := AbilityValue(p, sp, "fan", 9000, v.ID)
			hi, _ := AbilityValue(p, sp, "shen", 11000, v.ID)
			if lo != hi {
				t.Errorf("%s %s scales with grade", sp, v.ID)
			}
		}
	}
	for sp, scaled := range map[build.SpeciesID]map[string]bool{
		"taotie": {"shield_buff": true, "shield_plain": true, "dispel": false},
		"xuanwu": {"shield": true, "reduction": false},
	} {
		for id, want := range scaled {
			lo, _ := AbilityValue(p, sp, "fan", 9000, id)
			hi, _ := AbilityValue(p, sp, "shen", 11000, id)
			if (lo != hi) != want {
				t.Errorf("%s %s scaling = %v, want %v", sp, id, lo != hi, want)
			}
		}
	}
	c, _ := AbilityContract(p, build.SoulInstance{SpeciesID: "kuiniu", Grade: "bao", Aptitude: 10000})
	if c.Coefficient != 6780 || c.FormulaVersion == "" {
		t.Errorf("kuiniu bao contract coefficient %d", c.Coefficient)
	}
}

func sum(srcs []attr.Source, stat attr.StatID) int64 {
	var s int64
	for _, x := range srcs {
		if x.Stat == stat {
			s += x.Raw
		}
	}
	return s
}

// Passive: shen 1.10 crit ≈ 2.464 pp (246 bps after the settlement floor);
// sources follow the wearer's node, not soul_realm.
func TestPassiveSources(t *testing.T) {
	p := loadParams(t)
	if b, _ := PassiveBudget(p, "shen", 11000); b != 308000 {
		t.Errorf("passive budget %d, want 308000 (30.8)", b)
	}
	inst := build.SoulInstance{SpeciesID: "qiongqi", Grade: "shen", Aptitude: 11000, PassiveAffix: "soul_crit", SoulRealm: "lianqi"}
	n20 := attr.NodeAnchors{Node: 20, Attack: 1615, HP: 32290, Defense: 807, K: 1345}
	srcs, err := PassiveSources(p, inst, n20)
	if err != nil {
		t.Fatal(err)
	}
	if sum(srcs, attr.StatCritChance) != 246 || len(srcs) != 1 || srcs[0].Kind != attr.KindFixed || srcs[0].Layer != attr.LayerPermanent {
		t.Errorf("crit sources %+v", srcs)
	}
	atk := inst
	atk.PassiveAffix = "soul_atk"
	s20, _ := PassiveSources(p, atk, n20)
	s1, _ := PassiveSources(p, atk, attr.NodeAnchors{Node: 1, Attack: 60, HP: 1200, Defense: 30, K: 50})
	if sum(s20, attr.StatAtkAverage) != 39 || sum(s20, attr.StatAtkMin) != 0 || sum(s20, attr.StatAtkMax) != 0 || sum(s1, attr.StatAtkAverage) != 1 {
		t.Errorf("attack passive node20 %d node1 %d", sum(s20, attr.StatAtkAverage), sum(s1, attr.StatAtkAverage))
	}
	atk.SoulRealm = "huashen"
	if s, _ := PassiveSources(p, atk, n20); !reflect.DeepEqual(s, s20) {
		t.Error("soul_realm changed passive sources")
	}
	pve := inst
	pve.PassiveAffix = "soul_pve"
	sp, _ := PassiveSources(p, pve, n20)
	if len(sp) != 1 || len(sp[0].Conditions) != 1 || sp[0].Raw != 369 {
		t.Errorf("pve passive %+v", sp)
	}
	bad := inst
	bad.PassiveAffix = "soul_tenacity" // not allowed on qiongqi
	if _, err := PassiveSources(p, bad, n20); err == nil {
		t.Error("illegal passive accepted")
	}
}

// soul_realm rules of 02_requirements/08 §3.
func TestSoulRealmFor(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		cat     SourceCategory
		region  build.RealmID
		char    build.RealmID
		parents []build.RealmID
		want    build.RealmID
	}{
		{CategoryWild, "jindan", "huashen", nil, "jindan"},
		{CategoryNatal, "lianqi", "yuanying", nil, "yuanying"},
		{CategoryGuild, "", "zhuji", nil, "zhuji"},
		{CategoryRanger, "", "jindan", nil, "jindan"},
		{CategoryFused, "", "huashen", []build.RealmID{"zhuji", "jindan", "lianqi"}, "jindan"},
	}
	for _, c := range cases {
		got, err := SoulRealmFor(p, c.cat, c.region, c.char, c.parents)
		if err != nil || got != c.want {
			t.Errorf("%s: %s, %v; want %s", c.cat, got, err, c.want)
		}
	}
	if _, err := SoulRealmFor(p, CategoryFused, "", "", nil); err == nil {
		t.Error("fused without parents accepted")
	}
}

func genReq(id uint64, sp build.SpeciesID, g build.Grade, cat SourceCategory) GenerateRequest {
	return GenerateRequest{GenEventID: id, Species: sp, Grade: g, SoulRealm: "huashen", Category: cat,
		Source: build.SourceInfo{Type: "DROP", Class: build.SourceClassNatural}}
}

func TestGenerateReplayAndFields(t *testing.T) {
	p := loadParams(t)
	a, err := Generate(p, genReq(42, "kuiniu", "shen", CategoryWild), contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(p, genReq(42, "kuiniu", "shen", CategoryWild), contract.PlatformStreams{})
	if !reflect.DeepEqual(a, b) {
		t.Error("same generation event gave different souls")
	}
	in := a.Instance
	if in.SpeciesID != "kuiniu" || in.ActiveSkillID != "skill_soul_kuiniu" || in.Grade != "shen" ||
		in.Compatibility != 100 || in.SoulRealm != "huashen" || in.Binding || len(a.Steps) < 3 || a.FormulaVersion == "" {
		t.Errorf("instance %+v steps %d", in, len(a.Steps))
	}
	if _, err := Generate(p, genReq(1, "kuiniu", "shen", CategoryNatal), contract.PlatformStreams{}); err == nil {
		t.Error("shen natal soul accepted (natal max is bao)")
	}
	if _, err := Generate(p, genReq(1, "nope", "fan", CategoryWild), contract.PlatformStreams{}); err == nil {
		t.Error("unknown species accepted")
	}
	r, err := Generate(p, GenerateRequest{GenEventID: 3, Species: "taotie", Grade: "ling", SoulRealm: "zhuji",
		Source: build.SourceInfo{Type: "FUSE"}}, contract.PlatformStreams{})
	if err != nil || !r.Instance.Binding || r.Instance.SourceCategory != build.SoulCategoryFused {
		t.Errorf("fused soul via source-type mapping: %+v %v", r.Instance, err)
	}
	if in.SourceCategory != build.SoulCategoryWild {
		t.Errorf("instance source category %q, want WILD", in.SourceCategory)
	}
}

// Natal, guild and ranger souls never mutate; fan souls never mutate.
func TestNoMutationCategories(t *testing.T) {
	p := loadParams(t)
	for id := uint64(1); id <= 3000; id++ {
		for _, cat := range []SourceCategory{CategoryNatal, CategoryGuild, CategoryRanger} {
			r, err := Generate(p, genReq(id, "qiongqi", "bao", cat), contract.PlatformStreams{})
			if err != nil {
				t.Fatal(err)
			}
			if r.Instance.MutationID != "" || !r.Instance.Binding {
				t.Fatalf("%s soul mutated or unbound: %+v", cat, r.Instance)
			}
		}
		r, _ := Generate(p, genReq(id, "qiongqi", "fan", CategoryWild), contract.PlatformStreams{})
		if r.Instance.MutationID != "" {
			t.Fatal("fan soul mutated")
		}
	}
}

func TestTriggers(t *testing.T) {
	p := loadParams(t)
	tr, err := Triggers(p, build.SoulInstance{SpeciesID: "xuanwu", MutationID: "mut_resolve"})
	if err != nil || len(tr) != 1 || tr[0].EffectID != "eff_mut_resolve" || tr[0].MinInterval != 15000 || tr[0].Source != "mut_resolve" {
		t.Errorf("triggers %+v %v", tr, err)
	}
	if tr, _ := Triggers(p, build.SoulInstance{SpeciesID: "xuanwu"}); len(tr) != 0 {
		t.Error("no mutation should give no triggers")
	}
	if _, err := Triggers(p, build.SoulInstance{SpeciesID: "xuanwu", MutationID: "mut_blood"}); err == nil {
		t.Error("illegal mutation for species accepted")
	}
}
