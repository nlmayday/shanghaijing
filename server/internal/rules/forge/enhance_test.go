package forge

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func TestParamsValidate(t *testing.T) {
	if err := loadParams(t).Validate(); err != nil {
		t.Fatal(err)
	}
}

// +0 to +12: thirteen cumulative base-stat bonuses (02_requirements/07 §11).
func TestEnhanceBonus(t *testing.T) {
	p := loadParams(t)
	want := []num.BPS{0, 200, 400, 600, 800, 1000, 1200, 1400, 1600, 1750, 1900, 2050, 2200}
	for lv, w := range want {
		got, err := EnhanceBonus(p, lv)
		if err != nil || got != w {
			t.Errorf("EnhanceBonus(%d) = %d, %v; want %d", lv, got, err, w)
		}
	}
	for _, bad := range []int{-1, 13} {
		if _, err := EnhanceBonus(p, bad); err == nil {
			t.Errorf("level %d accepted", bad)
		}
	}
}

// Node 20, eight slots × twelve levels match 02_requirements/22 §2.2 cell by
// cell, and the spirit stone base is 12 × materials.
func TestEnhanceCostNode20Table(t *testing.T) {
	p := loadParams(t)
	for _, r := range readRows(t, "testdata/enhance_expect.txt") {
		if r[0] != "slot20" {
			continue
		}
		slot := build.SlotID(r[1])
		var total, stoneBase int64
		for lv := 1; lv <= 12; lv++ {
			c, err := EnhanceCost(p, 20, slot, lv)
			if err != nil {
				t.Fatal(err)
			}
			if c.Materials != atoi(t, r[1+lv]) {
				t.Errorf("node 20 %s +%d: %d materials, want %s", slot, lv, c.Materials, r[1+lv])
			}
			if c.StoneBase != 12*c.Materials || c.Stone != 4*c.StoneBase {
				t.Errorf("node 20 %s +%d stone %+v", slot, lv, c)
			}
			total += c.Materials
			stoneBase += c.StoneBase
		}
		if total != atoi(t, r[14]) || stoneBase != atoi(t, r[15]) {
			t.Errorf("node 20 %s total %d / %d", slot, total, stoneBase)
		}
	}
}

// Twenty nodes, full set +0→+12: materials and stone base row by row
// (node 1 = 270, node 20 = 1147).
func TestSetEnhanceTotals(t *testing.T) {
	p := loadParams(t)
	rows := 0
	for _, r := range readRows(t, "testdata/enhance_expect.txt") {
		if r[0] == "slot20" {
			continue
		}
		node := build.Node(atoi(t, r[0]))
		c, err := SetEnhanceCost(p, node, 0, 12)
		if err != nil {
			t.Fatal(err)
		}
		if c.Materials != atoi(t, r[1]) || c.StoneBase != atoi(t, r[2]) {
			t.Errorf("node %d: %+v, want %s %s", node, c, r[1], r[2])
		}
		rows++
	}
	if rows != 20 {
		t.Fatalf("%d rows", rows)
	}
}

// BG-08: node 20 full +12 = 1147 materials, stone base 13764, huashen actual
// 55056.
func TestBG08Node20FullSet(t *testing.T) {
	p := loadParams(t)
	c, err := SetEnhanceCost(p, 20, 0, 12)
	if err != nil {
		t.Fatal(err)
	}
	if c.Materials != 1147 || c.StoneBase != 13764 || c.Stone != 55056 {
		t.Errorf("node 20 full set %+v", c)
	}
}

// Stone = ceil(materials × 12 × r_item) per single cost; at least one
// material per piece per level.
func TestEnhanceStoneRoundingAndFloor(t *testing.T) {
	p := loadParams(t)
	c, _ := EnhanceCost(p, 5, "pendant", 1) // zhuji, r = √2
	if c.Materials != 1 {
		t.Errorf("node 5 pendant +1 materials %d, want the minimum 1", c.Materials)
	}
	want, _ := num.RealmRadicand(2).Scale(12*c.Materials, num.Ceil) // ceil(12 × √2) = 17
	if c.Stone != want || want != 17 {
		t.Errorf("node 5 pendant +1 stone %d, want %d", c.Stone, want)
	}
	for _, a := range p.Nodes {
		for _, s := range p.Slots {
			for lv := 1; lv <= 12; lv++ {
				c, err := EnhanceCost(p, a.Node, s.Slot, lv)
				if err != nil || c.Materials < 1 {
					t.Fatalf("node %d %s +%d: %+v %v", a.Node, s.Slot, lv, c, err)
				}
			}
		}
	}
	if _, err := EnhanceCost(p, 20, "weapon", 13); err == nil {
		t.Error("+13 accepted")
	}
	if _, err := EnhanceCost(p, 21, "weapon", 1); err == nil {
		t.Error("node 21 accepted")
	}
}

// Audit anchors of 02_requirements/22 §2.1.1: full set +0→+3 at nodes 1, 8,
// 20 = 24, 25, 39; jindan layer +3→+10 at node 12 = 275.
func TestEnhanceAuditAnchors(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		node     build.Node
		from, to int
		want     int64
	}{{1, 0, 3, 24}, {8, 0, 3, 25}, {20, 0, 3, 39}, {12, 3, 10, 275}, {16, 0, 10, 408}, {20, 6, 10, 434}}
	for _, c := range cases {
		got, err := SetEnhanceCost(p, c.node, c.from, c.to)
		if err != nil {
			t.Fatal(err)
		}
		if got.Materials != c.want {
			t.Errorf("node %d +%d→+%d: %d, want %d", c.node, c.from, c.to, got.Materials, c.want)
		}
	}
}

func weapon20() build.EquipmentInstance {
	return build.EquipmentInstance{TemplateID: "eq-hs-wpn-qm", ItemLevel: 100, Node: 20, Slot: "weapon", Grade: "ling",
		Aptitude: 10000, BaseShare: 7000, Affixes: []build.Affix{{AffixID: "aff_atk", Tier: 2, Value: 13}},
		SetID: "set", RuleVersion: "AFFIX-ROLL-V1"}
}

// Enhance raises only the enhance level and records investment batches; it
// never touches affixes, set or unique (the bonus applies to base stats only).
func TestEnhanceProcess(t *testing.T) {
	p := loadParams(t)
	in := weapon20()
	res, err := Enhance(p, EnhanceInput{RequestID: 9, Target: in, Levels: 3,
		Supply: []MaterialAmount{{Material: "mat-ref-hs", Qty: 100}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.RejectReason != "" || len(res.Outputs) != 1 {
		t.Fatalf("result %+v", res)
	}
	out := res.Outputs[0]
	if out.EnhanceLevel != 3 || out.Binding || !reflect.DeepEqual(out.Affixes, in.Affixes) || out.SetID != in.SetID {
		t.Errorf("output %+v", out)
	}
	var qty, stone int64
	for _, b := range out.EnhanceBatches {
		qty += b.Qty
		stone += b.SpiritStone
	}
	if qty != 9 || res.Costs.SpiritStone != 9*12*4 || stone != res.Costs.SpiritStone { // weapon +1..+3 = 2+3+4
		t.Errorf("batches %+v costs %+v", out.EnhanceBatches, res.Costs)
	}
	if res.ProcessType != ProcessEnhance || res.RequestID != 9 || res.FormulaVersion == "" || len(res.Inputs) != 1 {
		t.Errorf("audit fields %+v", res)
	}
	if in.EnhanceLevel != 0 || len(in.EnhanceBatches) != 0 {
		t.Error("input mutated")
	}
}

func TestEnhanceRejectsAndBinds(t *testing.T) {
	p := loadParams(t)
	in := weapon20()
	cases := []EnhanceInput{
		{Target: in, Levels: 3, Supply: []MaterialAmount{{Material: "mat-ref-hs", Qty: 8}}},  // short by one
		{Target: in, Levels: 1, Supply: []MaterialAmount{{Material: "mat-ref-yy", Qty: 99}}}, // wrong realm
		{Target: in, Levels: 13, Supply: []MaterialAmount{{Material: "mat-ref-hs", Qty: 9999}}},
		{Target: in, Levels: 0, Supply: []MaterialAmount{{Material: "mat-ref-hs", Qty: 9}}},
	}
	for i, c := range cases {
		res, err := Enhance(p, c)
		if err != nil {
			t.Fatal(err)
		}
		if res.RejectReason == "" || len(res.Outputs) != 0 || res.Costs.SpiritStone != 0 {
			t.Errorf("case %d not refused: %+v", i, res)
		}
	}
	res, _ := Enhance(p, EnhanceInput{Target: in, Levels: 2, Supply: []MaterialAmount{
		{Material: "mat-ref-hs", Qty: 3}, {Material: "mat-ref-hs", Qty: 5, Binding: true}}})
	if res.RejectReason != "" || !res.Outputs[0].Binding {
		t.Errorf("bound material must bind the target: %+v", res)
	}
}
