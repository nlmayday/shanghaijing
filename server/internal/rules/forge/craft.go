package forge

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// Craft RNG_GEN steps besides item.GenStepGrade: the product item level is
// drawn on step 0 of the craft's generation event, before the grade.
const GenStepCraftLevel uint64 = 0

// Roll step names of production.
const (
	StepCraftLevel   = "CRAFT_ITEM_LEVEL"
	StepCraftGrade   = "CRAFT_GRADE"
	StepReforgeAffix = "REFORGE_AFFIX_FAMILY"
	StepReforgeTier  = "REFORGE_AFFIX_TIER"
)

// RejectLocked refuses a piece that is locked or has a pending reforge.
const RejectLocked = "INSTANCE_LOCKED"

// RejectReforgeBudget refuses a reforge whose new affix fits the budget at
// no tier (DEC-2026-079); nothing is spent.
const RejectReforgeBudget = "REFORGE_OVER_BUDGET"

func pickWeighted(st rng.Stream, name, pool string, weights []uint64, label func(int) string) (int, contract.RollStep, error) {
	var total uint64
	for _, w := range weights {
		total += w
	}
	if total == 0 {
		return 0, contract.RollStep{}, fmt.Errorf("%w: no positive weight for %s", ErrInvalidParams, name)
	}
	x := st.Uint64N(total)
	i := 0
	for r := x; r >= weights[i]; i++ {
		r -= weights[i]
	}
	return i, contract.RollStep{Step: name, Stream: st.Audit(), Value: x, PoolID: pool, Result: label(i)}, nil
}

// craftInputsOK checks the recipe inputs: Count base pieces of one template
// (same slot, realm and, for weapons, sect) and one grade with a recipe; no
// set, unique or teaching gear (02_requirements/22 §4.1).
func (p Params) craftInputsOK(inputs []build.EquipmentInstance) (Recipe, bool) {
	if len(inputs) == 0 {
		return Recipe{}, false
	}
	first := inputs[0]
	rc, ok := p.Craft.recipe(first.Grade)
	if !ok || len(inputs) != rc.Count {
		return Recipe{}, false
	}
	r0, err := p.realmOfNode(first.Node)
	if err != nil {
		return Recipe{}, false
	}
	for _, in := range inputs {
		r, err := p.realmOfNode(in.Node)
		if err != nil || r.Realm != r0.Realm || in.TemplateID != first.TemplateID || in.Slot != first.Slot ||
			in.Grade != first.Grade || in.SetID != "" || in.UniqueID != "" || in.ProgressionEntitlement != "" {
			return Recipe{}, false
		}
	}
	return rc, true
}

// Craft combines three base pieces into one: the product node is the lowest
// input node, its item level is drawn inside that node by the level weights,
// its grade by the recipe on RNG_GEN step item.GenStepGrade, then
// item.Generate finishes it with the crafted aptitude scheme. Any bound
// input or material binds it; it never carries a vein tax right
// (02_requirements/07 §14.1; 22 §4).
func Craft(p Params, ip item.Params, in CraftInput, s contract.Streams) (ProcessResult, error) {
	res := ProcessResult{FormulaVersion: p.FormulaVersion, ProcessType: ProcessCraft, RequestID: in.RequestID, Inputs: in.Inputs}
	rc, ok := p.craftInputsOK(in.Inputs)
	if !ok {
		res.RejectReason = RejectCraftInputs
		return res, nil
	}
	node := in.Inputs[0].Node
	for _, x := range in.Inputs {
		node = min(node, x.Node)
	}
	cost, err := CraftCost(p, node, in.Inputs[0].Slot)
	if err != nil {
		return ProcessResult{}, err
	}
	r, err := p.realmOfNode(node)
	if err != nil {
		return ProcessResult{}, err
	}
	batches, reason := take(append([]MaterialAmount(nil), in.Supply...), r.Material, cost.Materials)
	if reason != "" {
		res.RejectReason = reason
		return res, nil
	}
	product, steps, err := p.craftProduct(ip, in, rc, node, batches, s)
	if err != nil {
		return ProcessResult{}, err
	}
	res.Recipe = "craft." + string(rc.Input)
	res.Outputs, res.RNGProof = []build.EquipmentInstance{product}, steps
	res.Costs = Costs{Materials: amounts(batches), SpiritStone: cost.Stone}
	return res, nil
}

func amounts(bs []build.EnhanceBatch) []MaterialAmount {
	out := make([]MaterialAmount, len(bs))
	for i, b := range bs {
		out[i] = MaterialAmount{Material: b.MaterialID, Qty: b.Qty, Binding: b.Bound}
	}
	return out
}

func (p Params) craftProduct(ip item.Params, in CraftInput, rc Recipe, node build.Node, batches []build.EnhanceBatch, s contract.Streams) (build.EquipmentInstance, []contract.RollStep, error) {
	lw := p.Craft.LevelWeights
	li, lstep, err := pickWeighted(s.Gen(in.GenEventID, GenStepCraftLevel), StepCraftLevel, "item_level", lw,
		func(i int) string { return fmt.Sprint((int(node)-1)*len(lw) + i + 1) })
	if err != nil {
		return build.EquipmentInstance{}, nil, err
	}
	gw := make([]uint64, len(rc.Output))
	for i, o := range rc.Output {
		gw[i] = o.Weight
	}
	gi, gstep, err := pickWeighted(s.Gen(in.GenEventID, item.GenStepGrade), StepCraftGrade, string(rc.Input), gw,
		func(i int) string { return string(rc.Output[i].Grade) })
	if err != nil {
		return build.EquipmentInstance{}, nil, err
	}
	bound := false
	var lineage []id.ID
	for _, x := range in.Inputs {
		bound = PropagateBinding(bound, x.Binding)
		lineage = append(lineage, x.InstanceID)
	}
	for _, b := range batches {
		bound = PropagateBinding(bound, b.Bound)
	}
	src := in.Source
	src.Lineage, src.Binding, src.VeinTaxRight = lineage, PropagateBinding(src.Binding, bound), false
	if src.Class == "" {
		src.Class = build.SourceClassCraft
	}
	gen, err := item.Generate(ip, item.GenerateRequest{GenEventID: in.GenEventID, Template: in.Inputs[0].TemplateID,
		Slot: in.Inputs[0].Slot, ItemLevel: (int(node)-1)*len(lw) + li + 1, Node: node, Grade: rc.Output[gi].Grade,
		AptitudeScheme: p.Craft.AptitudeScheme, Source: src, Prior: []contract.RollStep{lstep, gstep}}, s)
	if err != nil {
		return build.EquipmentInstance{}, nil, fmt.Errorf("forge: craft product: %w", err)
	}
	return gen.Instance, gen.Steps, nil
}

// Salvage breaks a piece into materials of its realm: SalvageYield, not
// raised by enhancement, affixes, sets or uniques; teaching gear yields
// nothing; bound gear yields bound material (02_requirements/22 §7).
func Salvage(p Params, in SalvageInput) (ProcessResult, error) {
	t := in.Target
	res := ProcessResult{FormulaVersion: p.FormulaVersion, ProcessType: ProcessSalvage, RequestID: in.RequestID,
		Inputs: []build.EquipmentInstance{t}}
	if t.Locked || t.ReforgePending != nil {
		res.RejectReason = RejectLocked
		return res, nil
	}
	if t.ProgressionEntitlement != "" {
		return res, nil
	}
	m, err := SalvageYield(p, t.Node, t.Slot, t.Grade)
	if err != nil {
		return ProcessResult{}, err
	}
	r, err := p.realmOfNode(t.Node)
	if err != nil {
		return ProcessResult{}, err
	}
	res.MaterialOutputs = []MaterialAmount{{Material: r.Material, Qty: m, Binding: PropagateBinding(t.Binding)}}
	return res, nil
}

// UpgradeInput turns lower-tier material into one unit of the next tier.
type UpgradeInput struct {
	RequestID id.ID
	Inputs    []MaterialAmount // exactly UpgradeInputs units of one material
}

// UpgradeMaterial turns five units of a tier into one bound unit of the
// next tier for ceil(10 × r_target) spirit stone; nothing splits downward
// (02_requirements/22 §1).
func UpgradeMaterial(p Params, in UpgradeInput) (ProcessResult, error) {
	res := ProcessResult{FormulaVersion: p.FormulaVersion, ProcessType: ProcessUpgrade, RequestID: in.RequestID}
	var qty int64
	var from build.MaterialID
	for _, m := range in.Inputs {
		if from != "" && m.Material != from {
			res.RejectReason = RejectUpgradeInput
			return res, nil
		}
		from, qty = m.Material, qty+m.Qty
	}
	src, err := p.realmOfMaterialID(from)
	if err != nil || qty != p.Craft.UpgradeInputs || src.Order >= len(p.Realms) {
		res.RejectReason = RejectUpgradeInput
		return res, nil
	}
	dst := p.Realms[src.Order] // orders are 1-based and contiguous
	fee, err := UpgradeCost(p, dst.Realm)
	if err != nil {
		return ProcessResult{}, err
	}
	res.Costs = Costs{Materials: append([]MaterialAmount(nil), in.Inputs...), SpiritStone: fee}
	res.MaterialOutputs = []MaterialAmount{{Material: dst.Material, Qty: 1, Binding: true}}
	return res, nil
}
