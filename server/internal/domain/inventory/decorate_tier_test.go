package inventory_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-C12 (总指挥 2026-12-26, frontend bag filter “等级”): an equipment
// instance carries the realm tier of its template's realm_band (realm_order)
// and the realm node wearing it requires (its item level's growth node, the
// wear check's reading), both from configuration; stacks and unknown
// templates get neither.
func TestDecorateEquipmentTierAndRequiredNode(t *testing.T) {
	snap := formalSnapshot(t)
	b := bind.Bind(snap)
	if !b.Item.OK() {
		t.Fatal(b.Item.Err)
	}
	c := formalCatalog(t).WithItems(b.Item.Params)
	v := &pb.AssetViewSync{
		Items: []*pb.ItemInstanceView{
			{InstanceId: "1", TemplateId: "eq_lq_wpn_qm", ItemLevel: 7, Node: 2},
			{InstanceId: "2", TemplateId: "eq_zj_wpn_qm", ItemLevel: 23, Node: 5},
			{InstanceId: "3", TemplateId: "eq_no_such", ItemLevel: 23, Node: 5},
		},
		Stacks: []*pb.StackView{{StackId: "4", TemplateId: "item_hp_potion_t3"}},
	}
	c.Decorate(v)
	for i, want := range []struct {
		tier int32
		node uint32
	}{{1, 2}, {2, 5}, {0, 0}} {
		it := v.GetItems()[i]
		if it.GetRealmTier() != want.tier || it.GetRequiredRealmNode() != want.node {
			t.Errorf("%s: tier %d node %d, want %d %d", it.GetTemplateId(), it.GetRealmTier(), it.GetRequiredRealmNode(), want.tier, want.node)
		}
	}
}
