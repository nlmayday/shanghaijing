package inventory

import (
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// EquipmentTemplatesTable holds the equipment templates (P0-D09).
const EquipmentTemplatesTable = "item/equipment_templates"

// Catalog fills the view fields derived from configuration (P2-S07b,
// P2-S07c): name keys, stack categories, item classes, the reasons an
// instance cannot go into a warehouse, and the capacity breakdown. The
// client only displays them. It runs where views are assembled (the
// commit pool), never on a map loop.
type Catalog struct {
	stacks map[string]stackTemplate
	equips map[string]string // template ID -> display_name_key
	icons  map[string]string // template ID -> icon_asset_id (item and equipment tables); absent when unset
	rules  Rules
}

type stackTemplate struct {
	nameKey   string
	category  pb.StackCategory
	realmTier int32  // item_templates.realm_tier; 0 when the template has none
	cooldown  string // item_templates.cooldown_group; "" when the template has none
}

// BindCatalog reads item/item_templates and item/equipment_templates.
func BindCatalog(src bind.Source, r Rules) Catalog {
	c := Catalog{stacks: map[string]stackTemplate{}, equips: map[string]string{}, icons: map[string]string{}, rules: r}
	for _, row := range src.ActiveRows(TemplatesTable) {
		id, _ := row["template_id"].(string)
		key, _ := row["display_name_key"].(string)
		cat, _ := row["category"].(string)
		tier, _ := row["realm_tier"].(int64)
		group, _ := row["cooldown_group"].(string)
		c.stacks[id] = stackTemplate{nameKey: key, realmTier: int32(tier), cooldown: group,
			category: pb.StackCategory(pb.StackCategory_value["STACK_CATEGORY_"+cat])}
		c.addIcon(id, row)
	}
	for _, row := range src.ActiveRows(EquipmentTemplatesTable) {
		id, _ := row["template_id"].(string)
		key, _ := row["display_name_key"].(string)
		c.equips[id] = key
		c.addIcon(id, row)
	}
	return c
}

func (c Catalog) addIcon(id string, row map[string]any) {
	if icon, _ := row["icon_asset_id"].(string); icon != "" {
		c.icons[id] = icon
	}
}

// Icon returns the template's configured icon_asset_id, or "" when the
// template has none or is unknown.
func (c Catalog) Icon(templateID string) string { return c.icons[templateID] }

// Decorate fills the derived fields of v in place. A template the
// configuration does not know gets no derived fields (the client falls
// back to the template ID); its ID is returned, sorted and once, for the
// caller to log. The view is never refused for it.
func (c Catalog) Decorate(v *pb.AssetViewSync) []string {
	unknown := map[string]bool{}
	for _, s := range v.GetStacks() {
		t, ok := c.stacks[s.GetTemplateId()]
		if !ok {
			unknown[s.GetTemplateId()] = true
		}
		s.NameKey, s.Category, s.RealmTier, s.CooldownGroup = t.nameKey, t.category, t.realmTier, t.cooldown
		s.IconAssetId = c.icons[s.GetTemplateId()]
		s.StoreBlocks = storeBlocks(s.GetLocation(), s.GetBinding(), t.category == pb.StackCategory_STACK_CATEGORY_QUEST_ITEM)
	}
	for _, it := range v.GetItems() {
		if key, ok := c.equips[it.GetTemplateId()]; ok {
			it.NameKey, it.ItemClass = key, pb.ItemClass_ITEM_CLASS_EQUIPMENT
		} else {
			unknown[it.GetTemplateId()] = true
		}
		it.IconAssetId = c.icons[it.GetTemplateId()]
		it.StoreBlocks = storeBlocks(it.GetLocation(), it.GetBinding(), false)
	}
	for _, cv := range v.GetContainers() {
		c.capacity(cv)
	}
	out := make([]string, 0, len(unknown))
	for id := range unknown {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// capacity fills the capacity breakdown from the stored capacity: the
// breakthroughs it already holds (Rules.NodeOf, P2-B09).
func (c Catalog) capacity(cv *pb.ContainerView) {
	kind := strings.TrimPrefix(cv.GetKind().String(), "CONTAINER_KIND_")
	node := c.rules.NodeOf(kind, int(cv.GetCapacity()))
	cv.CapacitySources = c.rules.Sources(kind, node)
	cv.NextExpansion = c.rules.Next(kind, node)
	cv.CapacityLimit = uint32(c.rules.Limit(kind))
}

// storeBlocks lists, per warehouse, the first reason (smallest
// StoreBlockReason) an instance cannot be deposited there (15 §7).
func storeBlocks(loc pb.ItemLocation, b pb.Binding, quest bool) []*pb.StoreBlock {
	var out []*pb.StoreBlock
	for _, target := range []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE,
		pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE} {
		if r := blockReason(loc, b, quest, target); r != pb.StoreBlockReason_STORE_BLOCK_REASON_UNSPECIFIED {
			out = append(out, &pb.StoreBlock{Target: target, Reason: r})
		}
	}
	return out
}

func blockReason(loc pb.ItemLocation, b pb.Binding, quest bool, target pb.ContainerKind) pb.StoreBlockReason {
	switch {
	case loc == pb.ItemLocation_ITEM_LOCATION_EQUIPPED:
		return pb.StoreBlockReason_STORE_BLOCK_REASON_EQUIPPED
	case escrow(loc):
		return pb.StoreBlockReason_STORE_BLOCK_REASON_ESCROW
	case quest:
		return pb.StoreBlockReason_STORE_BLOCK_REASON_QUEST_OCCUPIED
	case loc == pb.ItemLocation_ITEM_LOCATION_RISK_ESCROW:
		return pb.StoreBlockReason_STORE_BLOCK_REASON_RISK_LOCKED
	case loc == pb.ItemLocation_ITEM_LOCATION_GM_ISOLATION:
		return pb.StoreBlockReason_STORE_BLOCK_REASON_FROZEN
	case b == pb.Binding_BINDING_CHARACTER && target == pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE:
		return pb.StoreBlockReason_STORE_BLOCK_REASON_CHARACTER_BOUND
	}
	return pb.StoreBlockReason_STORE_BLOCK_REASON_UNSPECIFIED
}

func escrow(loc pb.ItemLocation) bool {
	switch loc {
	case pb.ItemLocation_ITEM_LOCATION_MAIL_ESCROW, pb.ItemLocation_ITEM_LOCATION_MARKET_ESCROW,
		pb.ItemLocation_ITEM_LOCATION_DIRECT_TRADE_ESCROW, pb.ItemLocation_ITEM_LOCATION_PARTY_LOOT_ESCROW,
		pb.ItemLocation_ITEM_LOCATION_NPC_BUYBACK_ESCROW, pb.ItemLocation_ITEM_LOCATION_CRAFT_ESCROW,
		pb.ItemLocation_ITEM_LOCATION_BREAKTHROUGH_ESCROW:
		return true
	}
	return false
}
