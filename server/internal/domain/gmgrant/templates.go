package gmgrant

import "github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"

// Configuration tables the grant reads.
const (
	itemTemplatesTable      = "item/item_templates"
	equipmentTemplatesTable = "item/equipment_templates"
	bagContainer            = "BAG"
	boundOnAcquire          = "CHARACTER_ON_ACQUIRE"
	qualitiesTable          = "item/qualities"
	naturalDropOnly         = "DROP_ONLY" // natural_source_rule: natural drops only
	soulSpeciesTable        = "soul/soul_species"
)

// StackTemplate is the part of an item_templates row the grant needs.
type StackTemplate struct {
	Limit     int64  // stack_limit_count: one slot's limit
	Container string // container: BAG or QUEST
	Bound     bool   // bound_policy CHARACTER_ON_ACQUIRE
	NameKey   string // display_name_key
	// IconAssetID is icon_asset_id; "" when the template has none.
	IconAssetID string
}

// Templates are the stack templates, the equipment name keys and the
// qualities a grant may never create.
type Templates struct {
	stacks map[string]StackTemplate
	equips map[string]string
	// equipIcons are the equipment templates' icon_asset_id; absent when unset.
	equipIcons map[string]string
	dropOnly   map[string]bool
	// souls are the soul species IDs (soul/soul_species): a grant never
	// names one (P2-D09 red line ②: souls come only from wild drops).
	souls map[string]bool
}

// WithEquipmentIcons returns a copy of t with the equipment templates' icon
// asset IDs (tests, tools).
func (t Templates) WithEquipmentIcons(icons map[string]string) Templates {
	t.equipIcons = icons
	return t
}

// EquipmentIcon returns an equipment template's icon_asset_id ("" when unset).
func (t Templates) EquipmentIcon(id string) string { return t.equipIcons[id] }

// NewTemplates builds Templates from values (tests, tools).
func NewTemplates(stacks map[string]StackTemplate, equipNames map[string]string) Templates {
	return Templates{stacks: stacks, equips: equipNames}
}

// BindTemplates reads item/item_templates and item/equipment_templates.
func BindTemplates(src bind.Source) Templates {
	t := Templates{stacks: map[string]StackTemplate{}, equips: map[string]string{}, equipIcons: map[string]string{},
		dropOnly: bindDropOnly(src), souls: bindIDs(src, soulSpeciesTable)}
	for _, r := range src.ActiveRows(itemTemplatesTable) {
		id, _ := r["template_id"].(string)
		limit, ok := r["stack_limit_count"].(int64)
		if id == "" || !ok {
			continue
		}
		container, _ := r["container"].(string)
		policy, _ := r["bound_policy"].(string)
		key, _ := r["display_name_key"].(string)
		icon, _ := r["icon_asset_id"].(string)
		t.stacks[id] = StackTemplate{Limit: limit, Container: container, Bound: policy == boundOnAcquire, NameKey: key,
			IconAssetID: icon}
	}
	for _, r := range src.ActiveRows(equipmentTemplatesTable) {
		id, _ := r["template_id"].(string)
		key, _ := r["display_name_key"].(string)
		if id != "" {
			t.equips[id] = key
			if icon, _ := r["icon_asset_id"].(string); icon != "" {
				t.equipIcons[id] = icon
			}
		}
	}
	return t
}

// Stack returns a stack template; false when the configuration has none.
func (t Templates) Stack(id string) (StackTemplate, bool) {
	s, ok := t.stacks[id]
	return s, ok
}

// EquipmentNameKey returns an equipment template's display name key.
func (t Templates) EquipmentNameKey(id string) string { return t.equips[id] }

// WithDropOnly returns a copy of t that treats the given qualities as
// natural-drop-only (tests, tools).
func (t Templates) WithDropOnly(qualities ...string) Templates {
	m := make(map[string]bool, len(t.dropOnly)+len(qualities))
	for q := range t.dropOnly {
		m[q] = true
	}
	for _, q := range qualities {
		m[q] = true
	}
	t.dropOnly = m
	return t
}

// DropOnly reports whether a quality comes only from natural drops
// (item/qualities natural_source_rule DROP_ONLY): a grant never creates it.
func (t Templates) DropOnly(quality string) bool { return t.dropOnly[quality] }

// WithSouls returns a copy of t that treats the given IDs as soul species
// (tests, tools).
func (t Templates) WithSouls(ids ...string) Templates {
	m := make(map[string]bool, len(t.souls)+len(ids))
	for s := range t.souls {
		m[s] = true
	}
	for _, s := range ids {
		m[s] = true
	}
	t.souls = m
	return t
}

// Soul reports whether a template ID names a soul species: souls come only
// from wild drops (AGENTS.md §4), so a grant refuses it before souls exist
// as assets (P2-D09, 总指挥 2026-12-30 ②).
func (t Templates) Soul(templateID string) bool { return t.souls[templateID] }

// bindIDs reads the id column of a table's active rows.
func bindIDs(src bind.Source, table string) map[string]bool {
	out := map[string]bool{}
	for _, r := range src.ActiveRows(table) {
		if v, _ := r["id"].(string); v != "" {
			out[v] = true
		}
	}
	return out
}

// bindDropOnly reads the natural-drop-only qualities from item/qualities.
func bindDropOnly(src bind.Source) map[string]bool {
	out := map[string]bool{}
	for _, r := range src.ActiveRows(qualitiesTable) {
		id, _ := r["id"].(string)
		rule, _ := r["natural_source_rule"].(string)
		if id != "" && rule == naturalDropOnly {
			out[id] = true
		}
	}
	return out
}
