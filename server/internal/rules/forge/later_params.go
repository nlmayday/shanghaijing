package forge

// CraftParams are craft_recipes, reforge_rules, salvage_rules and the
// material upgrade recipe (P0-B09).
type CraftParams struct{}

func (CraftParams) validate(Params) error { return nil }
