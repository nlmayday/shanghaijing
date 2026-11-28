package item

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func TestParamsValidate(t *testing.T) {
	if err := loadParams(t).Validate(); err != nil {
		t.Fatal(err)
	}
}

// Eight slot weights add to 100%; item level → node is ceil(level/5).
func TestSlotWeightsAndItemLevels(t *testing.T) {
	p := loadParams(t)
	var sum num.BPS
	for _, s := range p.Slots {
		sum += s.Weight
	}
	if len(p.Slots) != 8 || sum != num.BPSScale {
		t.Errorf("%d slots, weights %d", len(p.Slots), sum)
	}
	for level, want := range map[int]build.Node{1: 1, 5: 1, 6: 2, 20: 4, 21: 5, 81: 17, 100: 20} {
		got, err := NodeOfLevel(p, level)
		if err != nil || got != want {
			t.Errorf("NodeOfLevel(%d) = %d, %v; want %d", level, got, err, want)
		}
	}
	for _, bad := range []int{0, -1, 101} {
		if _, err := NodeOfLevel(p, bad); err == nil {
			t.Errorf("NodeOfLevel(%d) accepted", bad)
		}
	}
}

// Unit costs vary inversely with the node anchors: node 1 ≈ 36.667, 1.0417,
// 33.333 EPU (02_requirements/07 §6).
func TestUnitCostInverseToAnchors(t *testing.T) {
	p := loadParams(t)
	u, err := UnitCost(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Attack.Equal(NewEPU(110, 3)) || !u.HP.Equal(NewEPU(25, 24)) || !u.Defense.Equal(NewEPU(100, 3)) {
		t.Errorf("node 1 unit costs %v %v %v", u.Attack, u.HP, u.Defense)
	}
	if f := u.Attack.Float64(); f < 36.666 || f > 36.667 {
		t.Errorf("attack cost %f", f)
	}
	u5, _ := UnitCost(p, 5)
	if !u5.Attack.Equal(NewEPU(55, 3)) || !u5.HP.Equal(NewEPU(25, 48)) || !u5.Defense.Equal(NewEPU(50, 3)) {
		t.Errorf("node 5 unit costs %v %v %v", u5.Attack, u5.HP, u5.Defense)
	}
	for _, a := range p.Anchors {
		u, err := UnitCost(p, a.Node)
		if err != nil {
			t.Fatal(err)
		}
		if !u.Attack.MulInt(a.Attack).Equal(NewEPU(2200, 1)) || !u.HP.MulInt(a.HP).Equal(NewEPU(1250, 1)) ||
			!u.Defense.MulInt(a.Defense).Equal(NewEPU(1000, 1)) {
			t.Errorf("node %d: unit cost × anchor not constant", a.Node)
		}
	}
	if _, err := UnitCost(p, 21); err == nil {
		t.Error("node 21 accepted")
	}
}

// Base budget table: axes 1100/500/500, natural standard budget 3000.
func TestBaseBudgetTable(t *testing.T) {
	p := loadParams(t)
	var axes AxisValues
	total := NewEPU(0, 1)
	for _, s := range p.Slots {
		axes = AxisValues{Attack: axes.Attack + s.BaseEPU.Attack, HP: axes.HP + s.BaseEPU.HP, Defense: axes.Defense + s.BaseEPU.Defense}
		n, err := NaturalBudget(p, s.Slot, "ling", num.BPSScale)
		if err != nil {
			t.Fatal(err)
		}
		total = total.Add(n)
		if base := NewEPU(s.BaseEPU.Attack+s.BaseEPU.HP+s.BaseEPU.Defense, 1); base.Cmp(n) > 0 {
			t.Errorf("slot %s base %v over natural %v", s.Slot, base, n)
		}
	}
	if axes != (AxisValues{Attack: 1100, HP: 500, Defense: 500}) || !total.Equal(NewEPU(3000, 1)) {
		t.Errorf("axes %+v natural total %v", axes, total)
	}
	w, _ := NaturalBudget(p, "weapon", "ling", num.BPSScale)
	if !w.Equal(NewEPU(750, 1)) {
		t.Errorf("weapon natural %v", w)
	}
	// 02_requirements/07 §7.2 example 1: 270 × 1.65 × 0.95 = 423.225.
	r, _ := NaturalBudget(p, "ring", "shen", 9500)
	if !r.Equal(NewEPU(423225, 1000)) {
		t.Errorf("shen ring natural %v", r)
	}
}

// Base values come from the configuration table (DEC-2026-045): node 20
// weapon attack 386.
func TestBaseStatsFromTable(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		template build.TemplateID
		level    int
		want     AxisValues
	}{
		{"eq-hs-wpn-qm", 100, AxisValues{Attack: 386}},
		{"eq-hs-wpn-zy", 96, AxisValues{Attack: 386}},
		{"eq-hs-wpn-bc", 81, AxisValues{Attack: 229}},
		{"eq-lq-robe", 1, AxisValues{HP: 240, Defense: 5}},
		{"eq-zj-wrist", 40, AxisValues{Attack: 18, Defense: 1}},
		{"eq-hs-jade", 100, AxisValues{HP: 1938, Defense: 58}},
	}
	for _, c := range cases {
		got, err := BaseStats(p, c.template, c.level, "ling", num.BPSScale)
		if err != nil {
			t.Fatalf("%s: %v", c.template, err)
		}
		if got != c.want {
			t.Errorf("%s level %d = %+v, want %+v", c.template, c.level, got, c.want)
		}
	}
	if _, err := BaseStats(p, "eq-hs-wpn-qm", 80, "ling", num.BPSScale); err == nil {
		t.Error("huashen template at a yuanying item level accepted")
	}
	if _, err := BaseStats(p, "nope", 1, "ling", num.BPSScale); err == nil {
		t.Error("unknown template accepted")
	}
	if _, err := BaseStats(p, "eq-lq-ring", 1, "nope", num.BPSScale); err == nil {
		t.Error("unknown grade accepted")
	}
}

// Conservation identity: the set sums of every node equal round(A×50%),
// round(HP×40%), round(DEF×50%); Validate checks the configuration table.
func TestSetConservation(t *testing.T) {
	p := loadParams(t)
	for _, a := range p.Anchors {
		var sum AxisValues
		for _, s := range p.Slots {
			v, err := tableStats(p, a.Node, s.Slot)
			if err != nil {
				t.Fatal(err)
			}
			sum = AxisValues{Attack: sum.Attack + v.Attack, HP: sum.HP + v.HP, Defense: sum.Defense + v.Defense}
		}
		want := AxisValues{Attack: (a.Attack*5 + 5) / 10, HP: (a.HP*4 + 5) / 10, Defense: (a.Defense*5 + 5) / 10}
		if sum != want {
			t.Errorf("node %d set %+v, want %+v", a.Node, sum, want)
		}
	}
	broken := cloneParams(p)
	broken.BaseStats[len(broken.BaseStats)-8].Stats.Attack++ // node 20 weapon
	if err := broken.Validate(); err == nil {
		t.Error("Validate accepted a table off the conservation identity")
	}
}

// Every piece's actual base EPU stays within its natural budget.
func TestActualBaseWithinNaturalBudget(t *testing.T) {
	p := loadParams(t)
	for _, a := range p.Anchors {
		for _, s := range p.Slots {
			v, _ := tableStats(p, a.Node, s.Slot)
			base, err := BaseEPU(p, a.Node, v)
			if err != nil {
				t.Fatal(err)
			}
			nat, _ := NaturalBudget(p, s.Slot, "ling", num.BPSScale)
			if base.Cmp(nat) > 0 {
				t.Errorf("node %d %s base %v over natural %v", a.Node, s.Slot, base, nat)
			}
		}
	}
}

// Grade and aptitude multiply the table value once, then round once:
// 21 × 1.65 × 1.30 = 45.045 → 45 (rounding after × Q would give 46).
func TestGradeAndAptitudeMultiplyOnce(t *testing.T) {
	p := loadParams(t)
	got, err := BaseStats(p, "eq-lq-wpn-qm", 15, "shen", 13000)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attack != 45 {
		t.Errorf("attack %d, want 45", got.Attack)
	}
	got, _ = BaseStats(p, "eq-hs-wpn-qm", 100, "fan", 9000)
	if got.Attack != 278 { // 386 × 0.8 × 0.9 = 277.92
		t.Errorf("attack %d, want 278", got.Attack)
	}
}

// Low-node rounding moves the actual base share outside the nominal range
// without error (02_requirements/07 §6.1: node 1 ring attack 6 → 220 EPU,
// 81.5% of 270).
func TestLowNodeRoundingDeviationAllowed(t *testing.T) {
	p := loadParams(t)
	v, err := BaseStats(p, "eq-lq-ring", 1, "ling", num.BPSScale)
	if err != nil {
		t.Fatal(err)
	}
	base, err := BaseEPU(p, 1, v)
	if err != nil {
		t.Fatal(err)
	}
	if !base.Equal(NewEPU(220, 1)) {
		t.Errorf("node 1 ring base EPU %v, want 220", base)
	}
	nat, _ := NaturalBudget(p, "ring", "ling", num.BPSScale)
	if share := base.Div(nat).Float64(); share < 0.81 || share > 0.82 {
		t.Errorf("share %f", share)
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

// InstanceSources outputs base sources plus an enhancement entry whose bonus
// is passed in.
func TestInstanceSourcesWithEnhancement(t *testing.T) {
	p := loadParams(t)
	inst := build.EquipmentInstance{TemplateID: "eq-hs-wpn-qm", ItemLevel: 100, Node: 20, Slot: "weapon",
		Grade: "ling", Aptitude: num.BPSScale, BaseShare: 7000}
	srcs, err := InstanceSources(p, inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sum(srcs, attr.StatAtkAverage) != 386 || sum(srcs, attr.StatAtkMin) != 0 || sum(srcs, attr.StatAtkMax) != 0 {
		t.Errorf("+0 attack avg %d min %d max %d", sum(srcs, attr.StatAtkAverage), sum(srcs, attr.StatAtkMin), sum(srcs, attr.StatAtkMax))
	}
	srcs, _ = InstanceSources(p, inst, 2200)
	if sum(srcs, attr.StatAtkAverage) != 471 { // round(386 × 1.22) = 471
		t.Errorf("+12 attack %d", sum(srcs, attr.StatAtkAverage))
	}
	var enhance int64
	for _, s := range srcs {
		if s.Stat == attr.StatAtkAverage && s.Group == SourceGroupEnhance {
			enhance += s.Raw
		}
		if s.Kind != attr.KindFixed || s.Layer != attr.LayerPermanent || s.ID == "" {
			t.Errorf("bad source %+v", s)
		}
	}
	if enhance != 85 {
		t.Errorf("enhancement entry %d, want 85", enhance)
	}
	robe := build.EquipmentInstance{TemplateID: "eq-lq-robe", ItemLevel: 3, Node: 1, Slot: "robe",
		Grade: "ling", Aptitude: num.BPSScale, BaseShare: 7000}
	srcs, _ = InstanceSources(p, robe, 0)
	if sum(srcs, attr.StatHPMax) != 240 || sum(srcs, attr.StatDef) != 5 || sum(srcs, attr.StatAtkAverage) != 0 {
		t.Errorf("robe sources %+v", srcs)
	}
	// A lowered base share scales the base value: 138 × 65/70 = 128.14.
	ring := build.EquipmentInstance{TemplateID: "eq-hs-ring", ItemLevel: 100, Node: 20, Slot: "ring",
		Grade: "ling", Aptitude: num.BPSScale, BaseShare: 6500}
	srcs, _ = InstanceSources(p, ring, 0)
	if sum(srcs, attr.StatAtkAverage) != 128 {
		t.Errorf("ring at 65%% share attack %d", sum(srcs, attr.StatAtkAverage))
	}
	if _, err := InstanceSources(p, ring, -1); err == nil {
		t.Error("negative enhancement accepted")
	}
}
