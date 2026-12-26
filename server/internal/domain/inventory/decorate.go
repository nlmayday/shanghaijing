package inventory

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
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
	// classes: equipment template ID -> allowed_classes; absent or empty = any class.
	classes map[string][]string
	// tiers: equipment template ID -> realm_order of its realm_band (P2-C12).
	tiers map[string]int32
	rules Rules
	items *item.Params // display stats (WithItems); nil: none
}

type stackTemplate struct {
	nameKey    string
	category   pb.StackCategory
	realmTier  int32  // item_templates.realm_tier; 0 when the template has none
	cooldown   string // item_templates.cooldown_group; "" when the template has none
	cooldownMs int64  // item_templates.cooldown_ms_ref resolved; 0 when the template has none
	stackMax   int64  // item_templates.stack_limit_count
	sellable   bool   // item_templates.sellable_to_npc
	use        *useEffect
}

// BindCatalog reads item/item_templates, item/equipment_templates and the
// skill/effects rows the consumables use. A cooldown_ms_ref that does not
// resolve, or a use_effect_id with no effects row, is an error.
func BindCatalog(src bind.Source, r Rules) (Catalog, error) {
	c := Catalog{stacks: map[string]stackTemplate{}, equips: map[string]string{}, icons: map[string]string{},
		classes: map[string][]string{}, tiers: map[string]int32{}, rules: r}
	orders := realmOrders(src)
	res := bind.Resolver{Src: src}
	effects := bindUseEffects(src)
	for _, row := range src.ActiveRows(TemplatesTable) {
		id, _ := row["template_id"].(string)
		t, err := stackTemplateOf(res, effects, row)
		if err != nil {
			return Catalog{}, fmt.Errorf("inventory catalog: %s: %w", id, err)
		}
		c.stacks[id] = t
		c.addIcon(id, row)
	}
	for _, row := range src.ActiveRows(EquipmentTemplatesTable) {
		id, _ := row["template_id"].(string)
		key, _ := row["display_name_key"].(string)
		c.equips[id] = key
		c.addIcon(id, row)
		c.classes[id] = allowedClasses(row)
		band, _ := row["realm_band"].(string)
		c.tiers[id] = orders[band]
	}
	return c, nil
}

// stackTemplateOf reads one item_templates row.
func stackTemplateOf(res bind.Resolver, effects map[string]map[string]any, row map[string]any) (stackTemplate, error) {
	key, _ := row["display_name_key"].(string)
	cat, _ := row["category"].(string)
	tier, _ := row["realm_tier"].(int64)
	group, _ := row["cooldown_group"].(string)
	limit, _ := row["stack_limit_count"].(int64)
	sellable, _ := row["sellable_to_npc"].(bool)
	t := stackTemplate{nameKey: key, realmTier: int32(tier), cooldown: group, stackMax: limit, sellable: sellable,
		category: pb.StackCategory(pb.StackCategory_value["STACK_CATEGORY_"+cat])}
	if ref, _ := row["cooldown_ms_ref"].(string); ref != "" {
		ms, err := res.Millis(ref)
		if err != nil {
			return stackTemplate{}, fmt.Errorf("cooldown_ms_ref: %w", err)
		}
		t.cooldownMs = ms
	}
	use, err := useEffectOf(effects, row)
	if err != nil {
		return stackTemplate{}, err
	}
	t.use = use
	return t, nil
}

// descriptionKey is the text key of a stack template's description.
func descriptionKey(templateID string) string { return "loc.item." + templateID + ".desc" }

// decorateStack fills one stack's template-derived fields; t is the zero
// template when the configuration does not know it.
func (c Catalog) decorateStack(s *pb.StackView, t stackTemplate, known bool) {
	s.NameKey, s.Category, s.RealmTier, s.CooldownGroup = t.nameKey, t.category, t.realmTier, t.cooldown
	s.IconAssetId = c.icons[s.GetTemplateId()]
	s.StoreBlocks = storeBlocks(s.GetLocation(), s.GetBinding(), t.category == pb.StackCategory_STACK_CATEGORY_QUEST_ITEM)
	s.StackMax, s.CooldownMs, s.UseEffect = t.stackMax, t.cooldownMs, t.use.view()
	// Stacks carry no sale price: the shop never pays spirit stone for a
	// stack (24 §7.2; shop.sellBlock), so the price is 0 even when sellable.
	s.Sellable, s.SellPrice = t.sellable, 0
	s.DescriptionKey = ""
	if known {
		s.DescriptionKey = descriptionKey(s.GetTemplateId())
	}
}

// RealmsTable holds the major realms and their order (炼气 1 … 化神 5).
const RealmsTable = "realm/realms"

// realmOrders maps each realm ID to its realm_order.
func realmOrders(src bind.Source) map[string]int32 {
	out := map[string]int32{}
	for _, row := range src.ActiveRows(RealmsTable) {
		id, _ := row["realm_id"].(string)
		order, _ := row["realm_order"].(int64)
		out[id] = int32(order)
	}
	return out
}

// tierOf fills an equipment instance's realm tier (its template's realm
// band) and the realm node wearing it requires: its item level's growth
// node (rules/item.NodeOfLevel, the wear check's reading; the stored node
// without the item parameters). Unknown templates get neither (P2-C12).
func (c Catalog) tierOf(it *pb.ItemInstanceView) {
	tier, ok := c.tiers[it.GetTemplateId()]
	if !ok {
		it.RealmTier, it.RequiredRealmNode = 0, 0
		return
	}
	it.RealmTier, it.RequiredRealmNode = tier, it.GetNode()
	if c.items == nil {
		return
	}
	if n, err := item.NodeOfLevel(*c.items, int(it.GetItemLevel())); err == nil {
		it.RequiredRealmNode = uint32(n)
	}
}

// allowedClasses reads an equipment template's allowed_classes.
func allowedClasses(row map[string]any) []string {
	list, _ := row["allowed_classes"].([]any)
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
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
		c.decorateStack(s, t, ok)
	}
	for _, it := range v.GetItems() {
		if key, ok := c.equips[it.GetTemplateId()]; ok {
			it.NameKey, it.ItemClass = key, pb.ItemClass_ITEM_CLASS_EQUIPMENT
		} else {
			unknown[it.GetTemplateId()] = true
		}
		it.IconAssetId = c.icons[it.GetTemplateId()]
		it.AllowedClassIds = slices.Clone(c.classes[it.GetTemplateId()])
		it.StoreBlocks = storeBlocks(it.GetLocation(), it.GetBinding(), false)
		c.tierOf(it)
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
