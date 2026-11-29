package soul

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func parent(sp build.SpeciesID, g build.Grade, apt num.BPS, realm build.RealmID, cat SourceCategory) Parent {
	return Parent{Category: cat, Instance: build.SoulInstance{SpeciesID: sp, Grade: g, Aptitude: apt, SoulRealm: realm,
		PassiveAffix: "soul_hp", Compatibility: 100}}
}

func fuseIn(id uint64, ps ...Parent) FuseInput {
	return FuseInput{GenEventID: id, Parents: ps, Source: build.SourceInfo{Type: "FUSE", Class: build.SourceClassCraft}}
}

// Only fan→ling and ling→bao exist; no input combination yields xian or shen (FR-SOUL-005).
func TestFuseOnlyLowGrades(t *testing.T) {
	p := loadParams(t)
	for _, g := range allGrades {
		for _, cat := range []SourceCategory{CategoryWild, CategoryFused, CategoryNatal, CategoryGuild, CategoryRanger} {
			r, err := Fuse(p, fuseIn(9, parent("qiongqi", g, 10000, "zhuji", cat), parent("qiongqi", g, 10000, "zhuji", cat),
				parent("qiongqi", g, 10000, "zhuji", cat)), contract.PlatformStreams{})
			legal := (g == "fan" || g == "ling") && (cat == CategoryWild || cat == CategoryFused)
			if legal != (err == nil) {
				t.Errorf("fuse %s %s: err %v, legal %v", g, cat, err, legal)
			}
			if err == nil {
				if r.Instance.Grade == "xian" || r.Instance.Grade == "shen" {
					t.Fatalf("fusion produced %s", r.Instance.Grade)
				}
				if !r.Instance.Binding || r.Category != CategoryFused {
					t.Errorf("fusion product not bound/fused: %+v", r)
				}
			}
		}
	}
	mixed := fuseIn(9, parent("qiongqi", "fan", 10000, "zhuji", CategoryWild), parent("xuanwu", "fan", 10000, "zhuji", CategoryWild),
		parent("qiongqi", "fan", 10000, "zhuji", CategoryWild))
	if _, err := Fuse(p, mixed, contract.PlatformStreams{}); err == nil {
		t.Error("mixed species accepted")
	}
	two := fuseIn(9, parent("qiongqi", "fan", 10000, "zhuji", CategoryWild), parent("qiongqi", "fan", 10000, "zhuji", CategoryWild))
	if _, err := Fuse(p, two, contract.PlatformStreams{}); err == nil {
		t.Error("two parents accepted")
	}
	mixedGrade := fuseIn(9, parent("qiongqi", "fan", 10000, "zhuji", CategoryWild), parent("qiongqi", "ling", 10000, "zhuji", CategoryWild),
		parent("qiongqi", "fan", 10000, "zhuji", CategoryWild))
	if _, err := Fuse(p, mixedGrade, contract.PlatformStreams{}); err == nil {
		t.Error("mixed grades accepted")
	}
}

// Fee: ceil(base × r_soul) of the highest parent soul_realm; essence per rule.
func TestFuseCosts(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		g              build.Grade
		realms         [3]build.RealmID
		stone, essence int64
		realm          build.RealmID
	}{
		{"fan", [3]build.RealmID{"lianqi", "lianqi", "lianqi"}, 100, 5, "lianqi"},
		{"ling", [3]build.RealmID{"lianqi", "lianqi", "lianqi"}, 300, 15, "lianqi"},
		{"fan", [3]build.RealmID{"lianqi", "zhuji", "lianqi"}, 142, 5, "zhuji"},
		{"ling", [3]build.RealmID{"zhuji", "zhuji", "lianqi"}, 425, 15, "zhuji"},
		{"fan", [3]build.RealmID{"huashen", "jindan", "zhuji"}, 400, 5, "huashen"},
		{"ling", [3]build.RealmID{"huashen", "huashen", "huashen"}, 1200, 15, "huashen"},
	}
	for _, c := range cases {
		r, err := Fuse(p, fuseIn(5, parent("xuanwu", c.g, 10000, c.realms[0], CategoryWild),
			parent("xuanwu", c.g, 10000, c.realms[1], CategoryFused), parent("xuanwu", c.g, 10000, c.realms[2], CategoryWild)),
			contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Costs.SpiritStone != c.stone || r.Costs.Essence != c.essence || r.Instance.SoulRealm != c.realm {
			t.Errorf("%s %v: stone %d essence %d realm %s", c.g, c.realms, r.Costs.SpiritStone, r.Costs.Essence, r.Instance.SoulRealm)
		}
	}
}

// Aptitude = parent mean + uniform [−0.02, +0.02], clamped to the soul range;
// passive rerolled; mutation not inherited.
func TestFuseAptitudeAndRerolls(t *testing.T) {
	p := loadParams(t)
	seenLow, seenHigh := false, false
	for id := uint64(1); id <= 4000; id++ {
		ps := []Parent{parent("kuiniu", "ling", 10000, "jindan", CategoryWild), parent("kuiniu", "ling", 10300, "jindan", CategoryWild),
			parent("kuiniu", "ling", 9700, "jindan", CategoryWild)}
		ps[0].Instance.MutationID = "mut_blood"
		r, err := Fuse(p, fuseIn(id, ps...), contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		a := r.Instance.Aptitude
		if a < 9800 || a > 10200 {
			t.Fatalf("aptitude %d outside mean 10000 ± 200", a)
		}
		seenLow = seenLow || a == 9800
		seenHigh = seenHigh || a == 10200
		top := []Parent{parent("kuiniu", "ling", 11000, "jindan", CategoryWild), parent("kuiniu", "ling", 11000, "jindan", CategoryWild),
			parent("kuiniu", "ling", 11000, "jindan", CategoryWild)}
		r2, _ := Fuse(p, fuseIn(id, top...), contract.PlatformStreams{})
		if r2.Instance.Aptitude > 11000 || r2.Instance.Aptitude < 10800 {
			t.Fatalf("clamp failed: %d", r2.Instance.Aptitude)
		}
	}
	if !seenLow || !seenHigh {
		t.Error("jitter endpoints never reached")
	}
	a, _ := Fuse(p, fuseIn(77, parent("kuiniu", "ling", 10000, "jindan", CategoryWild), parent("kuiniu", "ling", 10000, "jindan", CategoryWild),
		parent("kuiniu", "ling", 10000, "jindan", CategoryWild)), contract.PlatformStreams{})
	b, _ := Fuse(p, fuseIn(77, parent("kuiniu", "ling", 10000, "jindan", CategoryWild), parent("kuiniu", "ling", 10000, "jindan", CategoryWild),
		parent("kuiniu", "ling", 10000, "jindan", CategoryWild)), contract.PlatformStreams{})
	if a.Instance.Aptitude != b.Instance.Aptitude || a.Instance.PassiveAffix != b.Instance.PassiveAffix {
		t.Error("fusion not replayable")
	}
}

func TestWash(t *testing.T) {
	p := loadParams(t)
	target := build.SoulInstance{SpeciesID: "xuanwu", Grade: "xian", Aptitude: 10000, SoulRealm: "jindan", MutationID: "mut_ward", PassiveAffix: "soul_hp"}
	sac := build.SoulInstance{SpeciesID: "xuanwu", Grade: "xian", Aptitude: 9500, SoulRealm: "lianqi", PassiveAffix: "soul_def"}
	r, err := Wash(p, WashInput{GenEventID: 3, Target: target, Sacrifice: sac}, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Costs.Fragments != 8 || r.Costs.SpiritStone != 2000 || r.WashCountAfter != 1 {
		t.Errorf("wash costs %+v count %d", r.Costs, r.WashCountAfter)
	}
	kept := ApplyWash(target, r, true)
	if kept.MutationID != "mut_ward" || kept.WashCount != 1 {
		t.Errorf("keeping the old result must still use a wash: %+v", kept)
	}
	taken := ApplyWash(target, r, false)
	if taken.MutationID != r.Candidate || taken.WashCount != 1 || taken.Grade != target.Grade || taken.Aptitude != target.Aptitude ||
		taken.PassiveAffix != target.PassiveAffix {
		t.Errorf("taking the new result changed more than the mutation: %+v", taken)
	}
	if target.WashCount != 0 {
		t.Error("ApplyWash mutated its input")
	}
	shen := target
	shen.Grade, shen.SoulRealm = "shen", "huashen"
	shenSac := sac
	shenSac.Grade = "shen"
	r, _ = Wash(p, WashInput{GenEventID: 4, Target: shen, Sacrifice: shenSac}, contract.PlatformStreams{})
	if r.Costs.Fragments != 12 || r.Costs.SpiritStone != 4000 {
		t.Errorf("shen wash costs %+v", r.Costs)
	}
	bad := []WashInput{
		{GenEventID: 1, Target: withGrade(target, "bao"), Sacrifice: withGrade(sac, "bao")},
		{GenEventID: 1, Target: withCount(target, 3), Sacrifice: sac},
		{GenEventID: 1, Target: target, Sacrifice: withGrade(sac, "shen")},
		{GenEventID: 1, Target: target, Sacrifice: build.SoulInstance{SpeciesID: "qiongqi", Grade: "xian"}},
	}
	for i, in := range bad {
		if _, err := Wash(p, in, contract.PlatformStreams{}); err == nil {
			t.Errorf("bad wash %d accepted", i)
		}
	}
}

func withGrade(s build.SoulInstance, g build.Grade) build.SoulInstance { s.Grade = g; return s }
func withCount(s build.SoulInstance, n int) build.SoulInstance         { s.WashCount = n; return s }

func TestSalvage(t *testing.T) {
	p := loadParams(t)
	want := map[build.Grade]int64{"fan": 1, "ling": 2, "bao": 4, "xian": 8, "shen": 12}
	for g, n := range want {
		r, err := Salvage(p, build.SoulInstance{SpeciesID: "jiuwei", Grade: g})
		if err != nil || r.Fragments != n || r.Bound {
			t.Errorf("%s: %+v %v", g, r, err)
		}
	}
	r, _ := Salvage(p, build.SoulInstance{SpeciesID: "jiuwei", Grade: "ling", Binding: true})
	if !r.Bound {
		t.Error("bound soul gave tradable fragments")
	}
}

func TestAffinityState(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		compat int
		mut    build.MutationID
		cat    SourceCategory
		state  string
		scale  num.BPS
		active bool
	}{
		{100, "", CategoryWild, "NORMAL", 10000, true},
		{61, "", CategoryWild, "NORMAL", 10000, true},
		{60, "", CategoryGuild, "REMIND", 10000, true},
		{31, "", CategoryWild, "REMIND", 10000, true},
		{30, "", CategoryWild, "DANGER", 8000, true},
		{1, "", CategoryFused, "DANGER", 8000, true},
		{0, "", CategoryWild, "SILENT", 0, false},
		{0, "mut_stable", CategoryWild, "SILENT", 5000, false},
		{15, "mut_stable", CategoryWild, "DANGER", 8000, true},
		{0, "", CategoryNatal, "NORMAL", 10000, true},
	}
	for _, c := range cases {
		r, err := AffinityState(p, c.compat, c.mut, c.cat)
		if err != nil {
			t.Fatal(err)
		}
		if r.State != c.state || r.PassiveScale != c.scale || r.ActiveEnabled != c.active {
			t.Errorf("compat %d %s %s: %+v", c.compat, c.mut, c.cat, r)
		}
	}
	if _, err := AffinityState(p, 101, "", CategoryWild); err == nil {
		t.Error("compatibility 101 accepted")
	}
}

func TestScaledPassiveSources(t *testing.T) {
	p := loadParams(t)
	inst := build.SoulInstance{SpeciesID: "xuanwu", Grade: "shen", Aptitude: 11000, PassiveAffix: "soul_hp", Compatibility: 20}
	n20 := attr.NodeAnchors{Node: 20, Attack: 1615, HP: 32290, Defense: 807, K: 1345}
	full, _ := PassiveSources(p, inst, n20)
	low, err := ScaledPassiveSources(p, inst, CategoryWild, n20)
	if err != nil {
		t.Fatal(err)
	}
	if sum(full, attr.StatHPMax) != 994 || sum(low, attr.StatHPMax) != 795 {
		t.Errorf("full %d danger %d", sum(full, attr.StatHPMax), sum(low, attr.StatHPMax))
	}
	inst.Compatibility = 0
	silent, _ := ScaledPassiveSources(p, inst, CategoryWild, n20)
	if len(silent) != 0 {
		t.Errorf("silent soul gave sources %+v", silent)
	}
	inst.MutationID = "mut_stable"
	stable, _ := ScaledPassiveSources(p, inst, CategoryWild, n20)
	if sum(stable, attr.StatHPMax) != 497 {
		t.Errorf("stable silent %d", sum(stable, attr.StatHPMax))
	}
}

func TestDeathAffinityLoss(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		in   DeathLossInput
		want int
	}{
		{DeathLossInput{Category: CategoryWild, Compatibility: 100, RiskTier: "HUANG"}, 5},
		{DeathLossInput{Category: CategoryGuild, Compatibility: 100, RiskTier: "XUAN"}, 8},
		{DeathLossInput{Category: CategoryRanger, Compatibility: 100, RiskTier: "DI"}, 12},
		{DeathLossInput{Category: CategoryFused, Compatibility: 100, RiskTier: "TIAN"}, 15},
		{DeathLossInput{Category: CategoryWild, Compatibility: 4, RiskTier: "TIAN"}, 4},
		{DeathLossInput{Category: CategoryNatal, Compatibility: 100, RiskTier: "TIAN"}, 0},
		{DeathLossInput{Category: CategoryWild, Compatibility: 100, RiskTier: ""}, 0},                   // ordinary field
		{DeathLossInput{Category: CategoryWild, Compatibility: 100, RiskTier: "TIAN", Formal: true}, 0}, // formal battle
		{DeathLossInput{Category: CategoryWild, Compatibility: 100, RiskTier: "TIAN", Dropped: true}, 0},
	}
	for _, c := range cases {
		got, err := DeathAffinityLoss(p, c.in)
		if err != nil || got != c.want {
			t.Errorf("%+v: %d, %v; want %d", c.in, got, err, c.want)
		}
	}
	if _, err := DeathAffinityLoss(p, DeathLossInput{Category: CategoryWild, Compatibility: 100, RiskTier: "NOPE"}); err == nil {
		t.Error("unknown tier accepted")
	}
}

func TestRepairCost(t *testing.T) {
	p := loadParams(t)
	inst := build.SoulInstance{SpeciesID: "taotie", Grade: "shen", SoulRealm: "jindan", Compatibility: 45}
	r, err := RepairCost(p, inst, CategoryWild, 100)
	if err != nil {
		t.Fatal(err)
	}
	// 55 points → 6 units; 6 × 4 fragments; 6 × ceil(100 × 2).
	if r.Units != 6 || r.Fragments != 24 || r.SpiritStone != 1200 || r.CompatibilityAfter != 100 {
		t.Errorf("repair %+v", r)
	}
	// 凡品: no fragment and ceil(24 × 1.415) = 34 stone (DEC-2026-112);
	// 灵品 keeps 1 fragment and ceil(100 × 1.415) = 142.
	inst.Grade, inst.SoulRealm, inst.Compatibility = "fan", "zhuji", 95
	r, _ = RepairCost(p, inst, CategoryWild, 3)
	if r.Units != 1 || r.Fragments != 0 || r.SpiritStone != 34 || r.CompatibilityAfter != 98 {
		t.Errorf("partial repair %+v", r)
	}
	inst.Grade = "ling"
	r, _ = RepairCost(p, inst, CategoryWild, 3)
	if r.Units != 1 || r.Fragments != 1 || r.SpiritStone != 142 || r.CompatibilityAfter != 98 {
		t.Errorf("partial ling repair %+v", r)
	}
	inst.Grade = "fan"
	inst.Compatibility = 100
	r, _ = RepairCost(p, inst, CategoryWild, 10)
	if r.Units != 0 || r.SpiritStone != 0 {
		t.Errorf("full soul repair %+v", r)
	}
	if _, err := RepairCost(p, inst, CategoryNatal, 10); err == nil {
		t.Error("natal repair accepted")
	}
}

// RepairCapCheck lists every grade × tier × realm; bound ling and bao souls
// at their minimum-qualifying cave tier stay within the cap.
func TestRepairCapCheck(t *testing.T) {
	p := loadParams(t)
	in, bound := capInputs(t)
	rows, err := RepairCapCheck(p, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(p.Grades)*len(in.DropRate)*len(p.Realms) {
		t.Fatalf("%d rows", len(rows))
	}
	checked := 0
	for _, r := range rows {
		if tier, ok := bound[r.Grade]; ok && r.RiskTier == tier {
			checked++
			if r.Over || r.RatioBPS > num.BPSScale {
				t.Errorf("bound %s at %s in %s exceeds the cap: %+v", r.Grade, r.RiskTier, r.Realm, r)
			}
		}
		if r.Grade == "ling" && r.RiskTier == "XUAN" && r.Realm == "lianqi" && (r.Cost != 140 || r.HalfLoss.Float64() != 150) {
			t.Errorf("ling xuan lianqi row %+v", r)
		}
	}
	if checked != 2*len(p.Realms) {
		t.Errorf("checked %d bound rows", checked)
	}
}

func TestNatal(t *testing.T) {
	p := loadParams(t)
	want := map[build.RealmID]build.Grade{"lianqi": "fan", "zhuji": "ling", "jindan": "bao", "yuanying": "bao", "huashen": "bao"}
	for r, g := range want {
		if got, err := NatalGrade(p, r); err != nil || got != g {
			t.Errorf("NatalGrade(%s) = %s, %v", r, got, err)
		}
	}
	fees := map[build.RealmID]int64{"lianqi": 300, "zhuji": 425, "jindan": 600, "yuanying": 849, "huashen": 1200}
	for r, fee := range fees {
		res, err := NatalReselectCost(p, r, NatalState{FreeUsedRealm: r})
		if err != nil || res.Free || res.Cost != fee {
			t.Errorf("%s reselect %+v %v, want %d", r, res, err, fee)
		}
	}
	res, _ := NatalReselectCost(p, "jindan", NatalState{FreeUsedRealm: "zhuji"})
	if !res.Free || res.Cost != 0 || res.State.FreeUsedRealm != "jindan" {
		t.Errorf("first reselect after breakthrough %+v", res)
	}
	again, _ := NatalReselectCost(p, "jindan", res.State)
	if again.Free || again.Cost != 600 {
		t.Errorf("second reselect %+v", again)
	}
}
