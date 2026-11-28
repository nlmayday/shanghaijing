package bind

// RequiredTable is one table a package's Params are bound from, with the
// data-entry task that adds it (data/README.md §8).
type RequiredTable struct {
	Table string
	Task  string
}

const (
	taskD08 = "P0-D08"
	taskD09 = "P0-D09"
	taskD10 = "P0-D10"
)

var required = map[Package][]RequiredTable{
	Attr: {
		{"combat/combat_rules", taskD08},
		{"skill/effects", taskD08},
	},
	Combat: {
		{"combat/combat_rules", taskD08},
		{"skill/status", taskD08},
	},
	Skill: {
		{"combat/combat_rules", taskD08},
		{"class/classes", taskD08},
		{"skill/skills", taskD08},
		{"skill/manuals", taskD08},
		{"class/resource_rules", taskD08},
	},
	Realm: {
		{"realm/realm_nodes", taskD08},
		{"realm/realms", taskD08},
		{"class/classes", taskD08},
		{"class/base_stats", taskD08},
		{"realm/cultivation_sources", taskD08},
		{"realm/catchup", taskD08},
		{"realm/auto_battle_rules", taskD08},
		{"skill/manuals", taskD08},
	},
	Item: {
		{"item/equipment_templates", taskD09},
		{"item/qualities", taskD09},
		{"item/slots", taskD09},
		{"affix/aptitude_bands", taskD09},
		{"affix/affixes", taskD09},
		{"affix/affix_roll_tables", taskD09},
		{"affix/budgets", taskD09},
		{"affix/exclusions", taskD09},
		{"set/sets", taskD09},
		{"set/unique_items", taskD09},
		{"set/effects", taskD09},
		{"realm/realm_nodes", taskD08},
	},
	Forge: {
		{"realm/realm_nodes", taskD08},
		{"realm/realms", taskD08},
		{"item/slots", taskD09},
		{"item/qualities", taskD09},
		{"loot/item_level_rolls", taskD10},
		{"prod/enhance_levels", taskD09},
		{"prod/inherit_rules", taskD09},
		{"prod/craft_recipes", taskD09},
		{"prod/reforge_rules", taskD09},
		{"prod/refine_material", taskD09},
		{"prod/salvage_rules", taskD09},
	},
	Soul: {
		{"soul/soul_species", taskD10},
		{"soul/soul_quality_rules", taskD10},
		{"soul/soul_craft_rules", taskD10},
		{"soul/soul_wash_rules", taskD10},
		{"soul/soul_repair_rules", taskD10},
		{"soul/soul_affinity_rules", taskD10},
		{"soul/natal_rules", taskD10},
		{"skill/skills", taskD08},
		{"skill/effects", taskD08},
		{"realm/realms", taskD08},
	},
	Loot: {
		{"monster/monster_templates", taskD10},
		{"loot/loot_profiles", taskD10},
		{"loot/quality_pools", taskD10},
		{"loot/item_level_rolls", taskD10},
		{"soul/soul_quality_pools", taskD10},
		{"soul/soul_species", taskD10},
		{"set/sources", taskD10},
		{"item/qualities", taskD09},
		{"item/slots", taskD09},
		{"item/equipment_templates", taskD09},
		{"realm/realms", taskD08},
	},
	PK: {
		{"pk/scene_rules", taskD10},
		{"pk/sin_rules", taskD10},
		{"pk/risk_collateral_rules", taskD10},
	},
	Econ: {
		{"eco/currencies", taskD10},
		{"eco/tax_rules", taskD10},
		{"eco/valuation_rules", taskD10},
		{"realm/realms", taskD08},
	},
}

// RequiredTables lists the tables p is bound from, in check order.
func RequiredTables(p Package) []RequiredTable {
	return append([]RequiredTable(nil), required[p]...)
}
