package loot

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// Configuration of the ground drop classification (P2-A13).
const (
	highValueTable     = "loot/high_value_rules"
	qualitiesTable     = "item/qualities"
	itemTemplatesTable = "item/item_templates"
	equipTemplateTable = "item/equipment_templates"
	ttlConsumable      = "CONSUMABLE"
	ttlQuestItem       = "QUEST_ITEM"
)

// Drop kinds of the ground drop classification: high_value_rules.drop_kind,
// item_templates.category and the protocol's DropKind share these codes.
const (
	KindEquipment  = "EQUIPMENT"
	KindSoul       = "SOUL"
	KindMaterial   = "MATERIAL"
	KindConsumable = "CONSUMABLE"
	KindQuestItem  = "QUEST_ITEM"
)

// HighValueRule is one loot/high_value_rules row (ISS-286): a drop of Kind
// meeting every condition the row sets is high value.
type HighValueRule struct {
	ID   string
	Kind string
	// MinQualityOrder: the equipment quality's item/qualities.order is at
	// least this; 0 sets no quality condition.
	MinQualityOrder int64
	SetPiece        bool
	UniquePiece     bool
}

// Of is the ground lifetime of a drop by its kind and, for stacks, the
// template category (15 §6.4; ISS-294).
func (g GroundTTL) Of(kind lootplan.RollKind, category string) int64 {
	switch {
	case kind == lootplan.RollEquipment || kind == lootplan.RollSoul:
		return g.EquipmentMs
	case category == KindConsumable:
		return g.ConsumableMs
	case category == KindQuestItem:
		return g.QuestItemMs
	}
	return g.MaterialMs
}

// DropKind is a drop's classification code: equipment and souls by their
// draw kind, stacks by their template category (MATERIAL when unknown).
func (r Rules) DropKind(kind lootplan.RollKind, template string) string {
	switch kind {
	case lootplan.RollEquipment:
		return KindEquipment
	case lootplan.RollSoul:
		return KindSoul
	}
	if c := r.Categories[template]; c == KindConsumable || c == KindQuestItem {
		return c
	}
	return KindMaterial
}

// HighValue reports whether a drop meets any high value rule.
func (r Rules) HighValue(d lootplan.Drop) bool {
	kind := r.DropKind(d.Kind, d.Item.TemplateID)
	return slices.ContainsFunc(r.HighValueRules, func(h HighValueRule) bool { return r.matches(h, kind, d) })
}

func (r Rules) matches(h HighValueRule, kind string, d lootplan.Drop) bool {
	if h.Kind != kind {
		return false
	}
	eq := d.Equipment
	needsEquip := h.MinQualityOrder > 0 || h.SetPiece || h.UniquePiece
	if needsEquip && eq == nil {
		return false
	}
	if h.MinQualityOrder > 0 && r.QualityOrder[eq.QualityID] < h.MinQualityOrder {
		return false
	}
	if h.SetPiece && eq.SetID == "" {
		return false
	}
	return !h.UniquePiece || eq.UniqueID != ""
}

// highValueFrom binds loot/high_value_rules against item/qualities.
func highValueFrom(src bind.Source, orders map[string]int64) ([]HighValueRule, error) {
	if !slices.Contains(src.Tables(), highValueTable) {
		return nil, fmt.Errorf("%w: %s missing", ErrConfig, highValueTable)
	}
	var out []HighValueRule
	for _, row := range src.ActiveRows(highValueTable) {
		h := HighValueRule{}
		h.ID, _ = row["id"].(string)
		h.Kind, _ = row["drop_kind"].(string)
		h.SetPiece, _ = row["set_piece"].(bool)
		h.UniquePiece, _ = row["unique_piece"].(bool)
		if q, ok := row["min_quality_id"].(string); ok && q != "" {
			if h.MinQualityOrder = orders[q]; h.MinQualityOrder <= 0 {
				return nil, fmt.Errorf("%w: %s %s: quality %s not in %s", ErrConfig, highValueTable, h.ID, q, qualitiesTable)
			}
		}
		out = append(out, h)
	}
	return out, nil
}

// qualityOrders maps each quality to its item/qualities.order.
func qualityOrders(src bind.Source) map[string]int64 {
	out := map[string]int64{}
	for _, row := range src.ActiveRows(qualitiesTable) {
		id, _ := row["id"].(string)
		if o, ok := row["order"].(int64); ok && id != "" {
			out[id] = o
		}
	}
	return out
}

// templateFacts maps every item and equipment template to its display name
// key and every item template to its category.
func templateFacts(src bind.Source) (names, categories, icons map[string]string) {
	names, categories, icons = map[string]string{}, map[string]string{}, map[string]string{}
	for _, table := range []string{itemTemplatesTable, equipTemplateTable} {
		for _, row := range src.ActiveRows(table) {
			id, _ := row["id"].(string)
			if id == "" {
				continue
			}
			names[id], _ = row["display_name_key"].(string)
			if icon, _ := row["icon_asset_id"].(string); icon != "" {
				icons[id] = icon
			}
			if c, ok := row["category"].(string); ok && table == itemTemplatesTable {
				categories[id] = c
			}
		}
	}
	return names, categories, icons
}
