package inventory_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// P2-B07: a standard ling, aptitude 1.00 full set read from stored inputs
// gives at nodes 1–8 the node's attack 50%, HP 40% and defense 50%
// (07 §6; 21 §3: round(anchor × share)), through rules/item.
func TestStandardSetGivesNodeShare(t *testing.T) {
	b := bind.Bind(formalSnapshot(t))
	if err := b.Err(bind.Item); err != nil {
		t.Fatal(err)
	}
	p := b.Item.Params
	parts := []string{"wpn_qm", "robe", "head", "wrist", "boots", "neck", "ring", "jade"}
	for node := 1; node <= 8; node++ {
		series := "lq"
		if node > 4 {
			series = "zj"
		}
		sum := map[attr.StatID]int64{}
		for i, part := range parts {
			tpl := fmt.Sprintf("eq_%s_%s", series, part)
			eq := instance.Equipment{ItemLevel: node * 5, Node: node, QualityID: "ling", AptitudeMicro: 1000000}
			src, err := item.InstanceSources(p, inventory.PieceInput(tpl, int64(i+1), eq), 0)
			if err != nil {
				t.Fatalf("node %d %s: %v", node, tpl, err)
			}
			for _, s := range src {
				sum[s.Stat] += s.Raw
			}
		}
		a := p.Anchors[node-1]
		want := map[attr.StatID]int64{attr.StatAtkAverage: half(a.Attack * 5000), attr.StatHPMax: half(a.HP * 4000),
			attr.StatDef: half(a.Defense * 5000)}
		for st, w := range want {
			if sum[st] != w {
				t.Errorf("node %d %s = %d, want %d", node, st, sum[st], w)
			}
		}
	}
}

// half rounds v / 10000 half up (the 21 §3 identity's round).
func half(v int64) int64 { return (v + 5000) / 10000 }

// PieceInput keeps every generation input rules/item reads.
func TestPieceInput(t *testing.T) {
	in := inventory.PieceInput("eq_lq_ring", 9, instance.Equipment{ItemLevel: 7, Node: 2, SlotID: "ring", QualityID: "bao",
		AptitudeMicro: 1234500, BaseShare: 6800, EnhanceLevel: 0, Affixes: []instance.Affix{{AffixID: "a", Tier: 2, Value: 30}}})
	if in.TemplateID != "eq_lq_ring" || in.ItemLevel != 7 || in.Node != 2 || in.Slot != "ring" || in.Grade != "bao" ||
		in.Aptitude != 12345 || in.BaseShare != 6800 || in.InstanceID != 9 || len(in.Affixes) != 1 ||
		in.Affixes[0].AffixID != "a" || in.Affixes[0].Tier != 2 || in.Affixes[0].Value != 30 {
		t.Fatalf("input %+v", in)
	}
}
