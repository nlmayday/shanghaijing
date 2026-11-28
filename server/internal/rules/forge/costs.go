package forge

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func (c CraftParams) validate(p Params) error {
	if c.QRefAttack <= 0 || c.CraftBase <= 0 || c.CraftGold <= 0 || c.ReforgeBase <= 0 || c.ReforgeGold <= 0 ||
		c.ReforgeMax <= 0 || c.SalvageBase <= 0 || c.MinMaterial < 0 || c.UpgradeInputs <= 0 || c.UpgradeGold <= 0 {
		return invalid("craft, reforge, salvage or upgrade parameters incomplete")
	}
	if len(c.LevelWeights) == 0 || c.AptitudeScheme == "" || len(c.Grades) == 0 || len(c.Recipes) == 0 {
		return invalid("level weights, aptitude scheme, grades or recipes missing")
	}
	for i, g := range c.Grades {
		if g.Order != i+1 || g.Q <= 0 {
			return invalid("grade %s order %d q %d", g.Grade, g.Order, g.Q)
		}
	}
	for _, r := range c.Recipes {
		if _, err := c.grade(r.Input); err != nil || r.Count <= 0 || len(r.Output) == 0 {
			return invalid("recipe for %s", r.Input)
		}
		for _, o := range r.Output {
			if _, err := c.grade(o.Grade); err != nil {
				return invalid("recipe %s output %s", r.Input, o.Grade)
			}
		}
	}
	return nil
}

func (c CraftParams) grade(g build.Grade) (GradeRow, error) {
	for _, r := range c.Grades {
		if r.Grade == g {
			return r, nil
		}
	}
	return GradeRow{}, fmt.Errorf("%w: grade %q", ErrUnknown, g)
}

func (c CraftParams) recipe(g build.Grade) (Recipe, bool) {
	for _, r := range c.Recipes {
		if r.Input == g {
			return r, true
		}
	}
	return Recipe{}, false
}

// qCost returns max(min, mode(base × slot weight × extra × sqrt(A_node /
// QRefAttack))) for the node and slot, with extra a fixed-point factor.
func (p Params) qCost(node build.Node, slot build.SlotID, base int64, extra num.RatioFP, mode num.Rounding) (int64, RealmRow, error) {
	n, err := p.node(node)
	if err != nil {
		return 0, RealmRow{}, err
	}
	r, err := p.realm(n.Realm)
	if err != nil {
		return 0, RealmRow{}, err
	}
	w, err := p.slotWeight(slot)
	if err != nil {
		return 0, RealmRow{}, err
	}
	m, err := num.MulSqrtRatio(base*int64(w)*int64(extra), num.BPSScale*num.RatioScale, n.Attack, p.Craft.QRefAttack, mode)
	if err != nil {
		return 0, RealmRow{}, fmt.Errorf("forge: material curve: %w", err)
	}
	return max(m, p.Craft.MinMaterial), r, nil
}

func (p Params) qProcessCost(node build.Node, slot build.SlotID, base, gold int64) (LevelCost, error) {
	m, r, err := p.qCost(node, slot, base, num.RatioOne, num.Ceil)
	if err != nil {
		return LevelCost{}, err
	}
	stoneBase, err := num.SafeMul(m, gold)
	if err != nil {
		return LevelCost{}, err
	}
	stone, err := r.Radicand.Scale(stoneBase, num.Ceil)
	return LevelCost{Materials: m, StoneBase: stoneBase, Stone: stone}, err
}

// CraftCost is one craft at the product node: M = max(1, ceil(20 × slot
// weight × q_node)), stone = ceil(30 × M × r_item) (02_requirements/22 §4.2).
func CraftCost(p Params, node build.Node, slot build.SlotID) (LevelCost, error) {
	return p.qProcessCost(node, slot, p.Craft.CraftBase, p.Craft.CraftGold)
}

// ReforgeCost is one reforge: M = max(1, ceil(8 × slot weight × q_node)),
// stone = ceil(100 × M × r_item) (02_requirements/22 §5).
func ReforgeCost(p Params, node build.Node, slot build.SlotID) (LevelCost, error) {
	return p.qProcessCost(node, slot, p.Craft.ReforgeBase, p.Craft.ReforgeGold)
}

// SalvageYield is max(1, floor(5 × slot weight × Q × q_node)) materials of
// the piece's realm (02_requirements/22 §7); teaching gear is handled by
// Salvage.
func SalvageYield(p Params, node build.Node, slot build.SlotID, grade build.Grade) (int64, error) {
	g, err := p.Craft.grade(grade)
	if err != nil {
		return 0, err
	}
	m, _, err := p.qCost(node, slot, p.Craft.SalvageBase, g.Q, num.Floor)
	return m, err
}

// UpgradeCost is the spirit stone of upgrading into a realm's material:
// ceil(upgrade gold × r_target) (02_requirements/22 §1).
func UpgradeCost(p Params, target build.RealmID) (int64, error) {
	r, err := p.realm(target)
	if err != nil {
		return 0, err
	}
	return r.Radicand.Scale(p.Craft.UpgradeGold, num.Ceil)
}
