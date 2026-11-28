package forge

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// GradeRow is the part of qualities production needs: order (for the
// sacrifice rule) and Q (for salvage).
type GradeRow struct {
	Grade build.Grade
	Order int
	Q     num.RatioFP
}

// GradeWeight is one output grade of a craft recipe.
type GradeWeight struct {
	Grade  build.Grade
	Weight uint64
}

// Recipe is one craft_recipes row: Count inputs of grade Input.
type Recipe struct {
	Input  build.Grade
	Count  int
	Output []GradeWeight
}

// CraftParams are craft_recipes, reforge_rules, salvage_rules and the
// refine_material upgrade recipe (02_requirements/22 §1, §4, §5, §7).
type CraftParams struct {
	Grades         []GradeRow
	Recipes        []Recipe
	LevelWeights   []uint64            // item_level_rolls: weights of the node's item levels
	AptitudeScheme item.AptitudeScheme // crafted scheme, no natural-limit band
	QRefAttack     int64               // q_node = sqrt(A_node / QRefAttack)
	CraftBase      int64
	CraftGold      int64
	ReforgeBase    int64
	ReforgeGold    int64
	ReforgeMax     int
	SalvageBase    int64
	MinMaterial    int64
	UpgradeInputs  int64 // lower-tier units per higher-tier unit
	UpgradeGold    int64 // upgrade stone = ceil(UpgradeGold × r_target)
}
