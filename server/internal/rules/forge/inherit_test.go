package forge

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

var slotTemplate20 = map[build.SlotID]string{"weapon": "wpn", "robe": "robe", "crown": "head", "bracer": "wrist",
	"boots": "boots", "necklace": "neck", "ring": "ring", "pendant": "jade"}

// piece returns an unenhanced instance of a slot at a node.
func piece(node build.Node, slot build.SlotID) build.EquipmentInstance {
	return build.EquipmentInstance{TemplateID: build.TemplateID("t-" + slotTemplate20[slot]), ItemLevel: int(node) * 5,
		Node: node, Slot: slot, Grade: "ling", Aptitude: 10000, BaseShare: 7000}
}

// enhanced enhances a piece to level with plenty of its realm material.
func enhanced(t *testing.T, p Params, inst build.EquipmentInstance, level int, bound bool) build.EquipmentInstance {
	t.Helper()
	if level == 0 {
		return inst
	}
	r, err := p.realmOfNode(inst.Node)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Enhance(p, EnhanceInput{Target: inst, Levels: level,
		Supply: []MaterialAmount{{Material: r.Material, Qty: 1 << 20, Binding: bound}}})
	if err != nil || res.RejectReason != "" {
		t.Fatalf("enhance: %v %s", err, res.RejectReason)
	}
	return res.Outputs[0]
}

func opSupply(t *testing.T, p Params, node build.Node, bound bool) []MaterialAmount {
	t.Helper()
	r, err := p.realmOfNode(node)
	if err != nil {
		t.Fatal(err)
	}
	return []MaterialAmount{{Material: r.Material, Qty: 1000, Binding: bound}}
}

// equivalents is an instance's investment in base equivalents: its batches
// (the surplus is the part of the batches not yet turned into levels).
func equivalents(t *testing.T, p Params, inst build.EquipmentInstance) int64 {
	t.Helper()
	var e int64
	for _, b := range inst.EnhanceBatches {
		r, err := p.realmOfMaterialID(b.MaterialID)
		if err != nil {
			t.Fatal(err)
		}
		e += b.Qty * r.Equivalent
	}
	return e
}

// Five material tiers fold into base equivalents; retention by realm gap.
func TestInheritRetention(t *testing.T) {
	p := loadParams(t)
	want := map[build.RealmID]int64{"lianqi": 1, "zhuji": 5, "jindan": 25, "yuanying": 125, "huashen": 625}
	for _, r := range p.Realms {
		if r.Equivalent != want[r.Realm] {
			t.Errorf("%s equivalent %d", r.Realm, r.Equivalent)
		}
	}
	cases := []struct {
		src, dst build.RealmID
		want     num.BPS
		ok       bool
	}{
		{"jindan", "jindan", 9000, true}, {"jindan", "yuanying", 8000, true}, {"jindan", "huashen", 7000, true},
		{"lianqi", "huashen", 7000, true}, {"huashen", "yuanying", 0, false}, {"zhuji", "lianqi", 0, false},
	}
	for _, c := range cases {
		got, err := Retention(p, c.src, c.dst)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("Retention(%s, %s) = %d, %v; want %d", c.src, c.dst, got, err, c.want)
		}
	}
}

// ITEM-016 formula part: a target in a lower realm is refused, nothing
// changes and nothing is charged; nodes inside one realm go either way.
func TestInheritDirection(t *testing.T) {
	p := loadParams(t)
	src := enhanced(t, p, piece(20, "weapon"), 5, false)
	res, err := Inherit(p, InheritInput{Source: src, Target: piece(16, "weapon"), Supply: opSupply(t, p, 16, false)})
	if err != nil {
		t.Fatal(err)
	}
	if res.RejectReason != RejectDownward || len(res.Outputs) != 0 || res.Costs.SpiritStone != 0 || len(res.Costs.Materials) != 0 {
		t.Errorf("downward inherit not refused: %+v", res)
	}
	for _, pair := range [][2]build.Node{{17, 20}, {20, 17}, {5, 8}, {8, 5}} {
		s := enhanced(t, p, piece(pair[0], "ring"), 4, false)
		r, err := Inherit(p, InheritInput{Source: s, Target: piece(pair[1], "ring"), Supply: opSupply(t, p, pair[1], false)})
		if err != nil || r.RejectReason != "" {
			t.Errorf("same-realm inherit %v refused: %v %s", pair, err, r.RejectReason)
		}
	}
	other, _ := Inherit(p, InheritInput{Source: src, Target: piece(20, "ring"), Supply: opSupply(t, p, 20, false)})
	if other.RejectReason == "" {
		t.Error("cross-slot inherit accepted")
	}
	empty, _ := Inherit(p, InheritInput{Source: piece(20, "weapon"), Target: piece(20, "weapon"), Supply: opSupply(t, p, 20, false)})
	if empty.RejectReason != RejectNothing {
		t.Errorf("empty source: %+v", empty.RejectReason)
	}
	short, _ := Inherit(p, InheritInput{Source: src, Target: piece(20, "weapon")})
	if short.RejectReason != RejectMaterial {
		t.Errorf("no operation materials: %q", short.RejectReason)
	}
}

// BG-11: the source loses all transferred investment and drops to +0; the
// target receives floor(equivalents × retention / target equivalent),
// fills levels with its own cost sequence and keeps the remainder as surplus.
func TestInheritMovesInvestment(t *testing.T) {
	p := loadParams(t)
	src := enhanced(t, p, piece(16, "weapon"), 10, false)
	res, err := Inherit(p, InheritInput{RequestID: 3, Source: src, Target: piece(20, "weapon"), Supply: opSupply(t, p, 20, false)})
	if err != nil || res.RejectReason != "" {
		t.Fatalf("%v %s", err, res.RejectReason)
	}
	newSrc, newDst := res.Outputs[0], res.Outputs[1]
	if newSrc.EnhanceLevel != 0 || len(newSrc.EnhanceBatches) != 0 || newSrc.EnhanceSurplus != 0 {
		t.Errorf("source keeps investment: %+v", newSrc)
	}
	srcEq := equivalents(t, p, src)
	moved := srcEq * 8000 / 10000 / 625 // floor
	if got := equivalents(t, p, newDst); got != moved*625 {
		t.Errorf("target equivalents %d, want %d", got, moved*625)
	}
	spent, _ := EnhanceRange(p, 20, "weapon", 0, newDst.EnhanceLevel)
	next, _ := EnhanceCost(p, 20, "weapon", newDst.EnhanceLevel+1)
	left := moved - spent.Materials
	if left < 0 || left >= next.Materials || newDst.EnhanceSurplus != left*625 {
		t.Errorf("target level %d surplus %d (moved %d, spent %d, next %d)", newDst.EnhanceLevel, newDst.EnhanceSurplus, moved, spent.Materials, next.Materials)
	}
	if res.ProcessType != ProcessInherit || res.RequestID != 3 || len(res.Inputs) != 2 {
		t.Errorf("audit fields %+v", res)
	}
}

// Graduation offset: yuanying +10 investment of a full set (408 熔心髓)
// becomes 65 昆仑玉砂 across realms (02_requirements/22 §2.1.1).
func TestInheritGraduationOffset(t *testing.T) {
	p := loadParams(t)
	set, _ := SetEnhanceCost(p, 16, 0, 10)
	got, err := InheritTransfer(p, "yuanying", "huashen", set.Materials*125)
	if err != nil || set.Materials != 408 || got != 65 {
		t.Errorf("transfer of %d → %d, %v; want 65", set.Materials, got, err)
	}
	if _, err := InheritTransfer(p, "huashen", "yuanying", 625); err == nil {
		t.Error("downward transfer accepted")
	}
}

// Node 20 single inherit operation cost per slot (weapon 8 materials, 1600).
func TestInheritOperationCostNode20(t *testing.T) {
	p := loadParams(t)
	for _, r := range readRows(t, "testdata/inherit_expect.txt") {
		c, err := InheritCost(p, 20, build.SlotID(r[0]))
		if err != nil {
			t.Fatal(err)
		}
		if c.Materials != atoi(t, r[1]) || c.Stone != atoi(t, r[2]) {
			t.Errorf("%s: %+v, want %s %s", r[0], c, r[1], r[2])
		}
	}
}

// Any bound transferred batch or bound operation material binds the target.
func TestInheritBinding(t *testing.T) {
	p := loadParams(t)
	cases := []struct {
		srcBound, opBound, want bool
	}{{false, false, false}, {true, false, true}, {false, true, true}, {true, true, true}}
	for _, c := range cases {
		src := enhanced(t, p, piece(20, "robe"), 6, c.srcBound)
		res, err := Inherit(p, InheritInput{Source: src, Target: piece(20, "robe"), Supply: opSupply(t, p, 20, c.opBound)})
		if err != nil || res.RejectReason != "" {
			t.Fatal(err, res.RejectReason)
		}
		if res.Outputs[1].Binding != c.want {
			t.Errorf("source bound %v, op bound %v: target binding %v", c.srcBound, c.opBound, res.Outputs[1].Binding)
		}
	}
}

// Property: after any chain of inherits the total equivalents of all pieces
// never exceed the initial investment, and no chain moves investment to a
// lower realm.
func TestInheritChainProperty(t *testing.T) {
	p := loadParams(t)
	for trial := uint64(1); trial <= 40; trial++ {
		st := rng.NewGen(trial, 0)
		nodes := []build.Node{3, 6, 10, 15, 20, 18, 7, 12}
		pieces := make([]build.EquipmentInstance, len(nodes))
		var initial int64
		for i, n := range nodes {
			pieces[i] = enhanced(t, p, piece(n, "necklace"), st.IntN(9), false)
			initial += equivalents(t, p, pieces[i])
		}
		for step := 0; step < 30; step++ {
			a, b := st.IntN(len(pieces)), st.IntN(len(pieces))
			if a == b {
				continue
			}
			res, err := Inherit(p, InheritInput{Source: pieces[a], Target: pieces[b], Supply: opSupply(t, p, pieces[b].Node, false)})
			if err != nil {
				t.Fatal(err)
			}
			ra, _ := p.realmOfNode(pieces[a].Node)
			rb, _ := p.realmOfNode(pieces[b].Node)
			if rb.Order < ra.Order && res.RejectReason == "" {
				t.Fatalf("downward inherit %d → %d accepted", pieces[a].Node, pieces[b].Node)
			}
			if res.RejectReason == "" {
				pieces[a], pieces[b] = res.Outputs[0], res.Outputs[1]
			}
			var total int64
			for _, pc := range pieces {
				total += equivalents(t, p, pc)
			}
			if total > initial {
				t.Fatalf("trial %d step %d: total %d exceeds initial %d", trial, step, total, initial)
			}
		}
	}
}
