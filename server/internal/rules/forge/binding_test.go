package forge

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// bits returns the n flags encoded in mask.
func flags(mask, n int) []bool {
	out := make([]bool, n)
	for i := range out {
		out[i] = mask&(1<<i) != 0
	}
	return out
}

func anyTrue(fs []bool) bool {
	for _, f := range fs {
		if f {
			return true
		}
	}
	return false
}

// ITEM-009 formula part, master table §11 "绑定传播": every process, every
// bound/unbound input combination; the product takes the strictest binding.
func TestBindingPropagationCraftReforgeEnhance(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	for mask := 0; mask < 16; mask++ {
		f := flags(mask, 4)
		in := craftIn(t, p, uint64(mask+1), "ling", 100, 100, 100)
		for i := range in.Inputs {
			in.Inputs[i].Binding = f[i]
		}
		in.Supply[0].Binding = f[3]
		res, err := Craft(p, ip, in, contract.PlatformStreams{})
		if err != nil || res.RejectReason != "" {
			t.Fatal(err, res.RejectReason)
		}
		if res.Outputs[0].Binding != anyTrue(f) {
			t.Errorf("craft %v: product binding %v", f, res.Outputs[0].Binding)
		}
	}
	for mask := 0; mask < 8; mask++ {
		f := flags(mask, 3)
		in := reforgeIn(t, p, shenRing(t, ip), 5, 1)
		in.Target.Binding, in.Sacrifice.Binding, in.Supply[0].Binding = f[0], f[1], f[2]
		res, err := Reforge(p, ip, in, contract.PlatformStreams{})
		if err != nil || res.RejectReason != "" {
			t.Fatal(err, res.RejectReason)
		}
		if res.Outputs[0].Binding != anyTrue(f) {
			t.Errorf("reforge %v: binding %v", f, res.Outputs[0].Binding)
		}
	}
	for mask := 0; mask < 4; mask++ {
		f := flags(mask, 2)
		target := piece(20, "boots")
		target.Binding = f[0]
		res, _ := Enhance(p, EnhanceInput{Target: target, Levels: 2, Supply: plenty(t, p, 20, f[1])})
		if res.Outputs[0].Binding != anyTrue(f) {
			t.Errorf("enhance %v: binding %v", f, res.Outputs[0].Binding)
		}
	}
}

func TestBindingPropagationUpgradeSalvageInherit(t *testing.T) {
	p := loadParams(t)
	for mask := 0; mask < 32; mask++ {
		f := flags(mask, 5)
		var in []MaterialAmount
		for _, b := range f {
			in = append(in, MaterialAmount{Material: "mat-ref-jd", Qty: 1, Binding: b})
		}
		res, _ := UpgradeMaterial(p, UpgradeInput{Inputs: in})
		if !res.MaterialOutputs[0].Binding {
			t.Errorf("upgrade %v: unbound output", f)
		}
	}
	for _, b := range []bool{false, true} {
		g := gear(1, "eq-hs-robe", "robe", 100, "ling")
		g.Binding = b
		res, _ := Salvage(p, SalvageInput{Target: g})
		if res.MaterialOutputs[0].Binding != b {
			t.Errorf("salvage of bound=%v gave bound=%v", b, res.MaterialOutputs[0].Binding)
		}
	}
	for mask := 0; mask < 8; mask++ {
		f := flags(mask, 3)
		src := enhanced(t, p, piece(20, "crown"), 5, f[0])
		dst := piece(20, "crown")
		dst.Binding = f[1]
		res, _ := Inherit(p, InheritInput{Source: src, Target: dst, Supply: opSupply(t, p, 20, f[2])})
		if res.Outputs[1].Binding != anyTrue(f) {
			t.Errorf("inherit %v: binding %v", f, res.Outputs[1].Binding)
		}
	}
}

// 02_requirements/22 §9 item 1: salvaging a craft product yields less than
// salvaging the three inputs plus the craft materials, for every node, slot
// and input grade at the best possible output grade.
func TestArbCraftThenSalvage(t *testing.T) {
	p := loadParams(t)
	for _, n := range p.Nodes {
		for _, s := range p.Slots {
			cost, _ := CraftCost(p, n.Node, s.Slot)
			for _, rc := range p.Craft.Recipes {
				in, _ := SalvageYield(p, n.Node, s.Slot, rc.Input)
				for _, o := range rc.Output {
					out, _ := SalvageYield(p, n.Node, s.Slot, o.Grade)
					if out >= int64(rc.Count)*in+cost.Materials {
						t.Errorf("node %d %s %s→%s: salvage %d ≥ %d", n.Node, s.Slot, rc.Input, o.Grade, out, int64(rc.Count)*in+cost.Materials)
					}
				}
			}
		}
	}
}

// Item 2: upgrading never creates base equivalents and nothing splits a
// higher tier downward.
func TestArbUpgradeConservesEquivalents(t *testing.T) {
	p := loadParams(t)
	for i := 0; i+1 < len(p.Realms); i++ {
		lo, hi := p.Realms[i], p.Realms[i+1]
		if p.Craft.UpgradeInputs*lo.Equivalent < hi.Equivalent {
			t.Errorf("%s→%s creates equivalents", lo.Realm, hi.Realm)
		}
		res, _ := UpgradeMaterial(p, UpgradeInput{Inputs: []MaterialAmount{{Material: hi.Material, Qty: 1}}})
		if res.RejectReason == "" {
			t.Errorf("one %s accepted as an upgrade input", hi.Material)
		}
	}
}

// Item 3: enhance → inherit → salvage never returns more than invested;
// salvage ignores enhancement entirely.
func TestArbEnhanceInheritSalvage(t *testing.T) {
	p := loadParams(t)
	for _, s := range p.Slots {
		raw := piece(20, s.Slot)
		up := enhanced(t, p, raw, 12, false)
		a, _ := Salvage(p, SalvageInput{Target: raw})
		b, _ := Salvage(p, SalvageInput{Target: up})
		if a.MaterialOutputs[0].Qty != b.MaterialOutputs[0].Qty {
			t.Errorf("%s: enhancement changes salvage", s.Slot)
		}
		res, _ := Inherit(p, InheritInput{Source: up, Target: piece(20, s.Slot), Supply: opSupply(t, p, 20, false)})
		c, _ := Salvage(p, SalvageInput{Target: res.Outputs[1]})
		if c.MaterialOutputs[0].Qty > a.MaterialOutputs[0].Qty {
			t.Errorf("%s: inherited target salvages for more", s.Slot)
		}
	}
}

// Item 5: a reforge always consumes a sacrifice and materials and returns
// no materials.
func TestArbReforgeConsumes(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	res, err := Reforge(p, ip, reforgeIn(t, p, shenRing(t, ip), 11, 1), contract.PlatformStreams{})
	if err != nil || res.RejectReason != "" {
		t.Fatal(err, res.RejectReason)
	}
	if len(res.MaterialOutputs) != 0 || len(res.Costs.Materials) == 0 || res.Costs.SpiritStone <= 0 || len(res.Inputs) != 2 {
		t.Errorf("reforge result %+v", res)
	}
}

// Item 10 (and ITEM-017): the craft product node is never above any input
// node, over random node triples inside one realm.
func TestArbCraftNodeNeverRises(t *testing.T) {
	p, ip := loadParams(t), loadItemParams(t)
	st := rng.NewGen(42, 0)
	for i := 0; i < 200; i++ {
		levels := []int{81 + st.IntN(20), 81 + st.IntN(20), 81 + st.IntN(20)}
		in := craftIn(t, p, uint64(i+1), "fan", levels...)
		res, err := Craft(p, ip, in, contract.PlatformStreams{})
		if err != nil || res.RejectReason != "" {
			t.Fatal(err, res.RejectReason)
		}
		for _, g := range in.Inputs {
			if res.Outputs[0].Node > g.Node {
				t.Fatalf("product node %d above input node %d", res.Outputs[0].Node, g.Node)
			}
		}
	}
}
