package forge

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Business reject reasons of production processes.
const (
	RejectLevel        = "ENHANCE_LEVEL_OUT_OF_RANGE"
	RejectMaterial     = "MATERIAL_INSUFFICIENT"
	RejectWrongRealm   = "MATERIAL_WRONG_REALM"
	RejectDownward     = "INHERIT_DOWNWARD"
	RejectNothing      = "NOTHING_TO_TRANSFER"
	RejectCraftInputs  = "CRAFT_INPUTS_INVALID"
	RejectReforge      = "REFORGE_NOT_ALLOWED"
	RejectSacrifice    = "SACRIFICE_INVALID"
	RejectEntitlement  = "PROGRESSION_ENTITLEMENT"
	RejectUpgradeInput = "UPGRADE_INPUT_INVALID"
)

// LevelCost is the cost of enhancing: materials of the equipment's realm,
// the spirit stone base 12 × materials (r = 1) and the actual spirit stone.
type LevelCost struct {
	Materials int64
	StoneBase int64
	Stone     int64
}

func (c LevelCost) add(o LevelCost) LevelCost {
	return LevelCost{Materials: c.Materials + o.Materials, StoneBase: c.StoneBase + o.StoneBase, Stone: c.Stone + o.Stone}
}

// EnhanceBonus returns the cumulative base-stat bonus of an enhance level,
// passed to item.InstanceSources (02_requirements/07 §11).
func EnhanceBonus(p Params, level int) (num.BPS, error) {
	if level == 0 {
		return 0, nil
	}
	if level < 0 || level > p.maxLevel() {
		return 0, fmt.Errorf("%w: enhance level %d", ErrBadInput, level)
	}
	return p.Levels[level-1].Bonus, nil
}

// EnhanceCost returns one piece's cost of reaching level from level−1:
// M = max(min, ceil(set base × slot weight × sqrt(A_node / ref))), stone =
// ceil(gold per material × M × r_item) (02_requirements/22 §2).
func EnhanceCost(p Params, node build.Node, slot build.SlotID, level int) (LevelCost, error) {
	if level < 1 || level > p.maxLevel() {
		return LevelCost{}, fmt.Errorf("%w: enhance level %d", ErrBadInput, level)
	}
	n, err := p.node(node)
	if err != nil {
		return LevelCost{}, err
	}
	r, err := p.realm(n.Realm)
	if err != nil {
		return LevelCost{}, err
	}
	w, err := p.slotWeight(slot)
	if err != nil {
		return LevelCost{}, err
	}
	m, err := num.MulSqrtRatio(p.Levels[level-1].SetBaseCost*int64(w), num.BPSScale, n.Attack, p.NodeRefAttack, num.Ceil)
	if err != nil {
		return LevelCost{}, fmt.Errorf("forge: enhance materials: %w", err)
	}
	m = max(m, p.MinMaterialPerLevel)
	return p.stoneFor(m, r)
}

func (p Params) stoneFor(m int64, r RealmRow) (LevelCost, error) {
	base, err := num.SafeMul(m, p.GoldPerMaterial)
	if err != nil {
		return LevelCost{}, err
	}
	stone, err := r.Radicand.Scale(base, num.Ceil)
	if err != nil {
		return LevelCost{}, fmt.Errorf("forge: enhance stone: %w", err)
	}
	return LevelCost{Materials: m, StoneBase: base, Stone: stone}, nil
}

// EnhanceRange sums one piece's costs from level from to level to.
func EnhanceRange(p Params, node build.Node, slot build.SlotID, from, to int) (LevelCost, error) {
	if from < 0 || to < from || to > p.maxLevel() {
		return LevelCost{}, fmt.Errorf("%w: enhance range +%d→+%d", ErrBadInput, from, to)
	}
	var sum LevelCost
	for lv := from + 1; lv <= to; lv++ {
		c, err := EnhanceCost(p, node, slot, lv)
		if err != nil {
			return LevelCost{}, err
		}
		sum = sum.add(c)
	}
	return sum, nil
}

// SetEnhanceCost sums the costs of every slot from level from to level to,
// each piece and level rounded separately (02_requirements/22 §2.1).
func SetEnhanceCost(p Params, node build.Node, from, to int) (LevelCost, error) {
	var sum LevelCost
	for _, s := range p.Slots {
		c, err := EnhanceRange(p, node, s.Slot, from, to)
		if err != nil {
			return LevelCost{}, err
		}
		sum = sum.add(c)
	}
	return sum, nil
}

// Enhance raises an instance's enhance level by in.Levels, consuming the
// supplied materials in order (they must be the instance's realm material)
// and recording one investment batch per consumed portion. Any bound
// material binds the target (02_requirements/07 §11; 22 §2).
func Enhance(p Params, in EnhanceInput) (ProcessResult, error) {
	res := ProcessResult{FormulaVersion: p.FormulaVersion, ProcessType: ProcessEnhance, RequestID: in.RequestID,
		Inputs: []build.EquipmentInstance{in.Target}}
	t := in.Target
	if in.Levels < 1 || t.EnhanceLevel+in.Levels > p.maxLevel() {
		res.RejectReason = RejectLevel
		return res, nil
	}
	r, err := p.realmOfNode(t.Node)
	if err != nil {
		return ProcessResult{}, err
	}
	supply := slices.Clone(in.Supply)
	out := t
	out.EnhanceBatches = slices.Clone(t.EnhanceBatches)
	var costs Costs
	for lv := t.EnhanceLevel + 1; lv <= t.EnhanceLevel+in.Levels; lv++ {
		c, err := EnhanceCost(p, t.Node, t.Slot, lv)
		if err != nil {
			return ProcessResult{}, err
		}
		batches, reason := take(supply, r.Material, c.Materials)
		if reason != "" {
			res.RejectReason = reason
			return res, nil
		}
		batches[0].SpiritStone = c.Stone
		for _, b := range batches {
			out.EnhanceBatches = append(out.EnhanceBatches, b)
			costs.Materials = append(costs.Materials, MaterialAmount{Material: b.MaterialID, Qty: b.Qty, Binding: b.Bound})
			out.Binding = PropagateBinding(out.Binding, b.Bound)
		}
		costs.SpiritStone += c.Stone
	}
	out.EnhanceLevel += in.Levels
	res.Outputs, res.Costs = []build.EquipmentInstance{out}, costs
	return res, nil
}

// take consumes need units of material from supply in order (supply is
// modified), returning the consumed portions as batches.
func take(supply []MaterialAmount, material build.MaterialID, need int64) ([]build.EnhanceBatch, string) {
	var out []build.EnhanceBatch
	for i := range supply {
		if need == 0 {
			break
		}
		s := &supply[i]
		if s.Qty <= 0 {
			continue
		}
		if s.Material != material {
			return nil, RejectWrongRealm
		}
		q := min(s.Qty, need)
		s.Qty -= q
		need -= q
		out = append(out, build.EnhanceBatch{MaterialID: material, Qty: q, Bound: s.Binding})
	}
	if need > 0 {
		return nil, RejectMaterial
	}
	return out, ""
}

// PropagateBinding returns the strictest binding of the inputs: any bound
// input binds the product (02_requirements/00 §9 item 5; 22 §9). Every
// production process uses this one function.
func PropagateBinding(inputs ...bool) bool {
	return slices.Contains(inputs, true)
}
