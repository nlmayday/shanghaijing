package forge

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// gear is a hand-built base piece; level fixes the node (ceil(level/5)).
func gear(iid id.ID, tmpl build.TemplateID, slot build.SlotID, level int, grade build.Grade) build.EquipmentInstance {
	return build.EquipmentInstance{InstanceID: iid, TemplateID: tmpl, ItemLevel: level, Node: build.Node((level + 4) / 5),
		Slot: slot, Grade: grade, Aptitude: 10000, BaseShare: 7000, RuleVersion: "AFFIX-ROLL-V1"}
}

func plenty(t *testing.T, p Params, node build.Node, bound bool) []MaterialAmount {
	t.Helper()
	r, err := p.realmOfNode(node)
	if err != nil {
		t.Fatal(err)
	}
	return []MaterialAmount{{Material: r.Material, Qty: 1 << 20, Binding: bound}}
}

func craftIn(t *testing.T, p Params, ev uint64, grade build.Grade, levels ...int) CraftInput {
	t.Helper()
	in := CraftInput{RequestID: id.ID(ev), GenEventID: ev, Source: build.SourceInfo{Type: "CRAFT", Class: build.SourceClassCraft}}
	for i, lv := range levels {
		in.Inputs = append(in.Inputs, gear(id.ID(100+i), "eq-hs-ring", "ring", lv, grade))
	}
	in.Supply = plenty(t, p, in.Inputs[0].Node, false)
	return in
}

// Three inputs of one grade give the recipe's output grades; the product is
// at most bao.
func TestCraftGradeDistribution(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	want := map[build.Grade]map[build.Grade]float64{
		"fan": {"fan": 0.8, "ling": 0.2}, "ling": {"ling": 0.8, "bao": 0.2}, "bao": {"bao": 1},
	}
	const n = 4000
	for in, dist := range want {
		got := map[build.Grade]int{}
		for ev := uint64(1); ev <= n; ev++ {
			res, err := Craft(p, ip, craftIn(t, p, ev, in, 100, 100, 100), contract.PlatformStreams{})
			if err != nil || res.RejectReason != "" {
				t.Fatalf("craft %s: %v %s", in, err, res.RejectReason)
			}
			got[res.Outputs[0].Grade]++
		}
		for g, c := range got {
			share := float64(c) / n
			if share < dist[g]-0.03 || share > dist[g]+0.03 {
				t.Errorf("%s inputs: %s share %.3f, want %.2f", in, g, share, dist[g])
			}
		}
	}
	bad := craftIn(t, p, 1, "xian", 100, 100, 100)
	if res, _ := Craft(p, ip, bad, contract.PlatformStreams{}); res.RejectReason == "" {
		t.Error("xian inputs accepted")
	}
}

// ITEM-017 formula part: the product node is the lowest input node, the
// item level lies in that node's range, and the cost is the product node's.
func TestCraftProductNodeAndCost(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	for ev := uint64(1); ev <= 300; ev++ {
		res, err := Craft(p, ip, craftIn(t, p, ev, "ling", 95, 85, 100), contract.PlatformStreams{})
		if err != nil || res.RejectReason != "" {
			t.Fatalf("%v %s", err, res.RejectReason)
		}
		out := res.Outputs[0]
		if out.Node != 17 || out.ItemLevel < 81 || out.ItemLevel > 85 {
			t.Fatalf("product node %d level %d", out.Node, out.ItemLevel)
		}
		c, _ := CraftCost(p, 17, "ring")
		if res.Costs.SpiritStone != c.Stone || res.Costs.Materials[0].Qty != c.Materials {
			t.Fatalf("costs %+v, want %+v", res.Costs, c)
		}
		if out.Aptitude >= 16000 || out.SourceType != "CRAFT" || out.VeinTaxRightRef != 0 ||
			!slices.Equal(out.Lineage, []id.ID{100, 101, 102}) || len(res.RNGProof) == 0 || res.Recipe == "" {
			t.Fatalf("product %+v", out)
		}
	}
}

func TestCraftRejects(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	mut := []func(in *CraftInput){
		func(in *CraftInput) { in.Inputs[1].SetID = "s" },
		func(in *CraftInput) { in.Inputs[1].UniqueID = "u" },
		func(in *CraftInput) { in.Inputs[2].ProgressionEntitlement = "qr-e" },
		func(in *CraftInput) { in.Inputs[1] = gear(101, "eq-hs-neck", "necklace", 100, "ling") },
		func(in *CraftInput) { in.Inputs[1] = gear(101, "eq-yy-ring", "ring", 80, "ling") },
		func(in *CraftInput) { in.Inputs[1].Grade = "fan" },
		func(in *CraftInput) { in.Inputs = in.Inputs[:2] },
		func(in *CraftInput) { in.Supply = nil },
		func(in *CraftInput) {
			for i := range in.Inputs {
				in.Inputs[i] = gear(id.ID(100+i), "eq-hs-wpn-qm", "weapon", 100, "ling")
			}
			in.Inputs[2] = gear(102, "eq-hs-wpn-zy", "weapon", 100, "ling")
		},
	}
	for i, m := range mut {
		in := craftIn(t, p, 9, "ling", 100, 100, 100)
		m(&in)
		res, err := Craft(p, ip, in, contract.PlatformStreams{})
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if res.RejectReason == "" || len(res.Outputs) != 0 || res.Costs.SpiritStone != 0 {
			t.Errorf("case %d accepted: %+v", i, res)
		}
	}
}

// Craft, reforge and salvage costs: 20 nodes × full set (node 20 craft 108),
// and node 20 per slot and grade (02_requirements/22 §4.2, §5, §6).
func TestProductionCostTables(t *testing.T) {
	p := loadParams(t)
	grades := []build.Grade{"fan", "ling", "bao", "xian", "shen"}
	for _, r := range readRows(t, "testdata/craft_expect.txt") {
		switch r[0] {
		case "craft", "reforge":
			node := build.Node(atoi(t, r[1]))
			var sum LevelCost
			for _, s := range p.Slots {
				f := CraftCost
				if r[0] == "reforge" {
					f = ReforgeCost
				}
				c, err := f(p, node, s.Slot)
				if err != nil {
					t.Fatal(err)
				}
				sum = sum.add(c)
			}
			if sum.Materials != atoi(t, r[2]) || sum.StoneBase != atoi(t, r[3]) {
				t.Errorf("%s node %d: %+v, want %s %s", r[0], node, sum, r[2], r[3])
			}
		case "node20":
			slot := build.SlotID(r[1])
			c, _ := CraftCost(p, 20, slot)
			f, _ := ReforgeCost(p, 20, slot)
			if c.Materials != atoi(t, r[2]) || c.StoneBase != atoi(t, r[3]) || c.Stone != 4*c.StoneBase ||
				f.Materials != atoi(t, r[4]) || f.StoneBase != atoi(t, r[5]) || f.Stone != 4*f.StoneBase {
				t.Errorf("node 20 %s craft %+v reforge %+v", slot, c, f)
			}
			for i, g := range grades {
				m, err := SalvageYield(p, 20, slot, g)
				if err != nil || m != atoi(t, r[6+i]) {
					t.Errorf("node 20 %s %s salvage %d, %v; want %s", slot, g, m, err, r[6+i])
				}
			}
		}
	}
	set, _ := setCraft(p, 20)
	if set != 108 {
		t.Errorf("node 20 full-set craft %d", set)
	}
}

func setCraft(p Params, node build.Node) (int64, error) {
	var n int64
	for _, s := range p.Slots {
		c, err := CraftCost(p, node, s.Slot)
		if err != nil {
			return 0, err
		}
		n += c.Materials
	}
	return n, nil
}
