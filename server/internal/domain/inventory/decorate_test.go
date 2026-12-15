package inventory_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func catalog() inventory.Catalog {
	src := rowsSource{
		"item/item_templates": {
			{"template_id": "item_qingshi_sand", "display_name_key": "loc.item.qingshi_sand.name", "category": "MATERIAL"},
			{"template_id": "item_hp_potion", "display_name_key": "loc.item.hp_potion.name", "category": "CONSUMABLE", "realm_tier": int64(3), "cooldown_group": "CONSUMABLE", "icon_asset_id": "ICON_POTION"},
			{"template_id": "item_fox_fire_trace", "display_name_key": "loc.item.fox_fire_trace.name", "category": "QUEST_ITEM"},
		},
		"item/equipment_templates": {
			{"template_id": "eq_lq_wpn_qm", "display_name_key": "loc.item.eq_lq_wpn_qm.name", "icon_asset_id": "ICON_WPN"},
		},
	}
	r := inventory.Rules{Bag: inventory.Growing{Base: 60, Bonus: 10, FreeMax: 90, Paid: 30, Nodes: []int{5, 9, 13}},
		Warehouse:   inventory.Growing{Base: 120, Bonus: 20, FreeMax: 180, Paid: 60, Nodes: []int{5, 9, 13}},
		AccountBase: 40, AccountPaid: 40, QuestBag: 40, EquipSlots: []string{"weapon"}}
	c, err := inventory.BindCatalog(src, r)
	if err != nil {
		panic(err)
	}
	return c
}

func formalCatalog(t *testing.T) inventory.Catalog {
	t.Helper()
	snap := formalSnapshot(t)
	r, err := inventory.BindRules(snap)
	if err != nil {
		t.Fatal(err)
	}
	c, err := inventory.BindCatalog(snap, r)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// P2-B09：容量来源按容器实际容量拆分（突破已加的格数），下一次扩容是下一个尚未加过的突破节点。
// 视图不知道角色节点，拆分只看容量本身（突破加格与角色节点在同一事务里变化）。
func TestDecorateCapacityAfterBreakthrough(t *testing.T) {
	v := &pb.AssetViewSync{Containers: []*pb.ContainerView{
		{Kind: pb.ContainerKind_CONTAINER_KIND_BAG, ContainerId: "101", Capacity: 70},
		{Kind: pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, ContainerId: "104", Capacity: 160},
		{Kind: pb.ContainerKind_CONTAINER_KIND_BAG, ContainerId: "105", Capacity: 90},
	}}
	catalog().Decorate(v)
	bag := v.GetContainers()[0]
	src := bag.GetCapacitySources()
	if len(src) != 2 || src[0].GetSlots() != 60 || src[1].GetSlots() != 10 ||
		src[1].GetKind() != pb.CapacitySourceKind_CAPACITY_SOURCE_KIND_REALM_BREAKTHROUGH {
		t.Errorf("bag sources %v", src)
	}
	if n := bag.GetNextExpansion(); n.GetNode() != 9 || n.GetBonusSlots() != 10 {
		t.Errorf("bag next expansion %v", n)
	}
	wh := v.GetContainers()[1]
	if s := wh.GetCapacitySources(); len(s) != 2 || s[1].GetSlots() != 40 || wh.GetNextExpansion().GetNode() != 13 {
		t.Errorf("warehouse %v %v", s, wh.GetNextExpansion())
	}
	full := v.GetContainers()[2]
	if n := full.GetNextExpansion(); n.GetKind() != pb.ExpansionKind_EXPANSION_KIND_PAID_CONVENIENCE || n.GetBonusSlots() != 30 {
		t.Errorf("full free bag next expansion %v", n)
	}
}

// 正式配置的分阶药品：三阶归血散的 StackView.realm_tier 为 3（item_templates.realm_tier）。
func TestDecorateRealmTierFromFormalConfig(t *testing.T) {
	v := &pb.AssetViewSync{Stacks: []*pb.StackView{{StackId: "1", TemplateId: "item_hp_potion_t3"}}}
	formalCatalog(t).Decorate(v)
	if got := v.GetStacks()[0].GetRealmTier(); got != 3 {
		t.Errorf("realm tier %d, want 3", got)
	}
	if got := v.GetStacks()[0].GetCooldownGroup(); got != "CONSUMABLE" {
		t.Errorf("cooldown group %q, want CONSUMABLE", got)
	}
}

// 图标资源 ID 取模板配置的 icon_asset_id 原值（不随模板 ID 走）；模板没填或查不到时为空，不报错。
func TestDecorateFillsIconAssetID(t *testing.T) {
	v := &pb.AssetViewSync{
		Stacks: []*pb.StackView{
			{StackId: "1", TemplateId: "item_hp_potion"},
			{StackId: "2", TemplateId: "item_qingshi_sand"},
			{StackId: "3", TemplateId: "nope"},
		},
		Items: []*pb.ItemInstanceView{
			{InstanceId: "9", TemplateId: "eq_lq_wpn_qm"},
			{InstanceId: "8", TemplateId: "nope"},
		},
	}
	catalog().Decorate(v)
	s, it := v.GetStacks(), v.GetItems()
	if s[0].GetIconAssetId() != "ICON_POTION" || s[1].GetIconAssetId() != "" || s[2].GetIconAssetId() != "" {
		t.Errorf("stack icons %q %q %q", s[0].GetIconAssetId(), s[1].GetIconAssetId(), s[2].GetIconAssetId())
	}
	if it[0].GetIconAssetId() != "ICON_WPN" || it[1].GetIconAssetId() != "" {
		t.Errorf("item icons %q %q", it[0].GetIconAssetId(), it[1].GetIconAssetId())
	}
}

// 正式配置：药水共用一个图标，图标不能从模板 ID 推出。
func TestDecorateIconsFromFormalConfig(t *testing.T) {
	v := &pb.AssetViewSync{Stacks: []*pb.StackView{{StackId: "1", TemplateId: "item_hp_potion_t1"}},
		Items: []*pb.ItemInstanceView{{InstanceId: "2", TemplateId: "eq_lq_wpn_qm"}}}
	formalCatalog(t).Decorate(v)
	if got := v.GetStacks()[0].GetIconAssetId(); got != "EQP_SHOPHP01_DEFAULT_ICON_V001" {
		t.Errorf("potion icon %q", got)
	}
	if got := v.GetItems()[0].GetIconAssetId(); got != "EQP_EQLQWPNQM_DEFAULT_ICON_V001" {
		t.Errorf("weapon icon %q", got)
	}
}

func blocks(bs []*pb.StoreBlock) map[pb.ContainerKind]pb.StoreBlockReason {
	out := map[pb.ContainerKind]pb.StoreBlockReason{}
	for _, b := range bs {
		out[b.GetTarget()] = b.GetReason()
	}
	return out
}

const (
	toChar = pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE
	toAcct = pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE
)

// P2-B05 视图派生字段：名称键、品类、大类、不可存入原因与容量来源由服务端按配置填，客户端只显示。
// 查不到的模板不填派生字段并报出模板 ID（调用方记日志），视图照常下发。
func TestDecorateFillsTemplateFields(t *testing.T) {
	v := &pb.AssetViewSync{
		Stacks: []*pb.StackView{
			{StackId: "1", TemplateId: "item_qingshi_sand", Binding: pb.Binding_BINDING_UNBOUND, Location: pb.ItemLocation_ITEM_LOCATION_BAG},
			{StackId: "2", TemplateId: "item_hp_potion", Binding: pb.Binding_BINDING_CHARACTER, Location: pb.ItemLocation_ITEM_LOCATION_BAG},
			{StackId: "3", TemplateId: "item_fox_fire_trace", Binding: pb.Binding_BINDING_CHARACTER, Location: pb.ItemLocation_ITEM_LOCATION_BAG},
			{StackId: "4", TemplateId: "nope", Location: pb.ItemLocation_ITEM_LOCATION_BAG},
		},
		Items: []*pb.ItemInstanceView{
			{InstanceId: "9", TemplateId: "eq_lq_wpn_qm", Binding: pb.Binding_BINDING_UNBOUND, Location: pb.ItemLocation_ITEM_LOCATION_EQUIPPED},
			{InstanceId: "8", TemplateId: "eq_lq_wpn_qm", Binding: pb.Binding_BINDING_UNBOUND, Location: pb.ItemLocation_ITEM_LOCATION_NPC_BUYBACK_ESCROW},
		},
		Containers: []*pb.ContainerView{
			{Kind: pb.ContainerKind_CONTAINER_KIND_BAG, ContainerId: "101", Capacity: 60},
			{Kind: pb.ContainerKind_CONTAINER_KIND_EQUIPPED, ContainerId: "103", Capacity: 1},
		},
	}
	unknown := catalog().Decorate(v)
	if !slices.Equal(unknown, []string{"nope"}) {
		t.Errorf("unknown templates %v", unknown)
	}
	s := v.GetStacks()
	if s[0].GetNameKey() != "loc.item.qingshi_sand.name" || s[0].GetCategory() != pb.StackCategory_STACK_CATEGORY_MATERIAL ||
		s[1].GetCategory() != pb.StackCategory_STACK_CATEGORY_CONSUMABLE || s[2].GetCategory() != pb.StackCategory_STACK_CATEGORY_QUEST_ITEM ||
		s[0].GetQualityId() != "" {
		t.Errorf("stack fields %v", s)
	}
	// 分阶药品带阶数角标（item_templates.realm_tier），不分阶的材料为 0。
	if s[1].GetRealmTier() != 3 || s[0].GetRealmTier() != 0 {
		t.Errorf("realm tiers %d %d, want 3 and 0", s[1].GetRealmTier(), s[0].GetRealmTier())
	}
	// 冷却组原值（item_templates.cooldown_group），客户端拼 "group:" 前缀取冷却；没有冷却组为空串。
	if s[1].GetCooldownGroup() != "CONSUMABLE" || s[0].GetCooldownGroup() != "" || s[3].GetCooldownGroup() != "" {
		t.Errorf("cooldown groups %q %q %q, want CONSUMABLE, empty, empty",
			s[1].GetCooldownGroup(), s[0].GetCooldownGroup(), s[3].GetCooldownGroup())
	}
	if s[3].GetNameKey() != "" || s[3].GetCategory() != pb.StackCategory_STACK_CATEGORY_UNSPECIFIED {
		t.Errorf("unknown template filled %v", s[3])
	}
	if b := blocks(s[0].GetStoreBlocks()); len(b) != 0 {
		t.Errorf("unbound material blocked %v", b)
	}
	if b := blocks(s[1].GetStoreBlocks()); len(b) != 1 || b[toAcct] != pb.StoreBlockReason_STORE_BLOCK_REASON_CHARACTER_BOUND {
		t.Errorf("character-bound potion %v", b)
	}
	// Quest items are occupied by their quest (15 §7); the smaller reason wins.
	if b := blocks(s[2].GetStoreBlocks()); b[toChar] != pb.StoreBlockReason_STORE_BLOCK_REASON_QUEST_OCCUPIED ||
		b[toAcct] != pb.StoreBlockReason_STORE_BLOCK_REASON_QUEST_OCCUPIED {
		t.Errorf("quest item %v", b)
	}
	it := v.GetItems()
	if it[0].GetNameKey() != "loc.item.eq_lq_wpn_qm.name" || it[0].GetItemClass() != pb.ItemClass_ITEM_CLASS_EQUIPMENT {
		t.Errorf("item fields %v", it[0])
	}
	if b := blocks(it[0].GetStoreBlocks()); b[toChar] != pb.StoreBlockReason_STORE_BLOCK_REASON_EQUIPPED ||
		b[toAcct] != pb.StoreBlockReason_STORE_BLOCK_REASON_EQUIPPED {
		t.Errorf("equipped item %v", b)
	}
	if b := blocks(it[1].GetStoreBlocks()); b[toChar] != pb.StoreBlockReason_STORE_BLOCK_REASON_ESCROW {
		t.Errorf("escrowed item %v", b)
	}
	bag := v.GetContainers()[0]
	if bag.GetCapacityLimit() != 120 || len(bag.GetCapacitySources()) != 1 || bag.GetCapacitySources()[0].GetSlots() != 60 ||
		bag.GetNextExpansion().GetNode() != 5 || bag.GetNextExpansion().GetBonusSlots() != 10 {
		t.Errorf("bag capacity fields %v", bag)
	}
	if eq := v.GetContainers()[1]; len(eq.GetCapacitySources()) != 0 || eq.GetNextExpansion() != nil || eq.GetCapacityLimit() != 0 {
		t.Errorf("equipped capacity fields %v", eq)
	}
}
