package item

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RNG_GEN steps Generate uses after the grade (02_requirements/07 §15).
// Each step has its own stream, so the number of draws in one step never
// shifts another step.
const (
	GenStepAptitude    = GenStepFirstAfterGrade     // band, then value
	GenStepAffixCount  = GenStepFirstAfterGrade + 1 // count
	GenStepAffixFirst  = GenStepFirstAfterGrade + 2 // family of affix k = first + 2k, tier = first + 2k + 1
	GenStepRerollFirst = 100                        // over-budget reroll of affix k = 100 + k (P0-B05)
)

// Roll step names recorded in RollStep.Step.
const (
	StepAptitudeBand  = "APTITUDE_BAND"
	StepAptitudeValue = "APTITUDE_VALUE"
	StepAffixCount    = "AFFIX_COUNT"
	StepAffixFamily   = "AFFIX_FAMILY"
	StepAffixTier     = "AFFIX_TIER"
	StepAffixReroll   = "AFFIX_REROLL"
)

// generator carries one generation event.
type generator struct {
	p       Params
	req     GenerateRequest
	s       contract.Streams
	node    build.Node
	slot    build.SlotID
	blocked []build.AffixID // families the unique's cooldown group forbids
	steps   []contract.RollStep
}

// pick draws an index with probability weights[i]/Σ and records the step.
func (g *generator) pick(st rng.Stream, name, pool string, weights []uint64, label func(int) string) (int, error) {
	var total uint64
	for _, w := range weights {
		total += w
	}
	if total == 0 {
		return 0, fmt.Errorf("%w: no positive weight for %s %s", ErrInvalidParams, name, pool)
	}
	x := st.Uint64N(total)
	idx := 0
	for r := x; r >= weights[idx]; idx++ {
		r -= weights[idx]
	}
	g.steps = append(g.steps, contract.RollStep{Step: name, Stream: st.Audit(), Value: x, PoolID: pool, Result: label(idx)})
	return idx, nil
}

func (g *generator) aptitude() (num.BPS, error) {
	weights, ok := g.p.AptitudeSchemes[g.req.AptitudeScheme]
	if !ok || len(weights) != len(g.p.AptitudeBands) {
		return 0, fmt.Errorf("%w: aptitude scheme %q", ErrUnknown, g.req.AptitudeScheme)
	}
	st := g.s.Gen(g.req.GenEventID, GenStepAptitude)
	bands := g.p.AptitudeBands
	i, err := g.pick(st, StepAptitudeBand, string(g.req.AptitudeScheme), weights, func(i int) string { return bands[i].Band })
	if err != nil {
		return 0, err
	}
	b := bands[i]
	span := uint64(b.Max - b.Min)
	if i == len(bands)-1 {
		span++ // the top band's upper bound is closed
	}
	x := st.Uint64N(span)
	apt := b.Min + num.BPS(x)
	g.steps = append(g.steps, contract.RollStep{Step: StepAptitudeValue, Stream: st.Audit(), Value: x, PoolID: b.Band,
		Result: fmt.Sprint(int64(apt))})
	return apt, nil
}

func (g *generator) affixCount() (int, error) {
	w, ok := g.p.Roll.Count[g.req.Grade]
	if !ok {
		return 0, fmt.Errorf("%w: count weights for %q", ErrUnknown, g.req.Grade)
	}
	st := g.s.Gen(g.req.GenEventID, GenStepAffixCount)
	return g.pick(st, StepAffixCount, string(g.req.Grade), w, func(i int) string { return fmt.Sprint(i) })
}

// drawFamily draws one family from the legal remainder of the slot pool;
// ok is false when nothing legal is left.
func (g *generator) drawFamily(step uint64, chosen []build.AffixID) (build.AffixID, bool, error) {
	cands := legalCandidates(g.p, g.slot, chosen, g.blocked)
	if len(cands) == 0 {
		return "", false, nil
	}
	w := make([]uint64, len(cands))
	for i := range w {
		w[i] = 1
	}
	st := g.s.Gen(g.req.GenEventID, step)
	i, err := g.pick(st, StepAffixFamily, string(g.slot), w, func(i int) string { return string(cands[i]) })
	return cands[min(i, len(cands)-1)], true, err
}

func (g *generator) drawTier(step uint64) (int, error) {
	w, ok := g.p.Roll.Tier[g.req.Grade]
	if !ok {
		return 0, fmt.Errorf("%w: tier weights for %q", ErrUnknown, g.req.Grade)
	}
	st := g.s.Gen(g.req.GenEventID, step)
	i, err := g.pick(st, StepAffixTier, string(g.req.Grade), w, func(i int) string { return fmt.Sprintf("T%d", i+1) })
	return i + 1, err
}

func (g *generator) affixes(count int) ([]build.Affix, error) {
	var out []build.Affix
	var chosen []build.AffixID
	for k := 0; k < count; k++ {
		step := GenStepAffixFirst + uint64(2*k)
		id, ok, err := g.drawFamily(step, chosen)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		tier, err := g.drawTier(step + 1)
		if err != nil {
			return nil, err
		}
		v, err := AffixValue(g.p, id, tier, g.node)
		if err != nil {
			return nil, err
		}
		chosen = append(chosen, id)
		out = append(out, build.Affix{AffixID: id, Tier: tier, Value: v})
	}
	return out, nil
}

// Generate finishes an instance: aptitude, affix count, families without
// replacement under the exclusion rules, tiers and values, using RNG_GEN
// steps from GenStepFirstAfterGrade (P0-B04), then the budget recheck
// (P0-B05). Business-state fields are left empty.
func Generate(p Params, req GenerateRequest, s contract.Streams) (GenerateResult, error) {
	t, node, err := p.templateAt(req.Template, req.ItemLevel)
	if err != nil {
		return GenerateResult{}, err
	}
	if (req.Slot != "" && req.Slot != t.Slot) || (req.Node != 0 && req.Node != node) {
		return GenerateResult{}, fmt.Errorf("%w: request slot %q node %d, template gives %q node %d", ErrBadInput, req.Slot, req.Node, t.Slot, node)
	}
	if _, err := p.quality(req.Grade); err != nil {
		return GenerateResult{}, err
	}
	blocked, err := p.blockedFamilies(req.UniqueID)
	if err != nil {
		return GenerateResult{}, err
	}
	g := &generator{p: p, req: req, s: s, node: node, slot: t.Slot, blocked: blocked, steps: append([]contract.RollStep(nil), req.Prior...)}
	apt, err := g.aptitude()
	if err != nil {
		return GenerateResult{}, err
	}
	count, err := g.affixCount()
	if err != nil {
		return GenerateResult{}, err
	}
	affixes, err := g.affixes(count)
	if err != nil {
		return GenerateResult{}, err
	}
	share, err := p.initialShare(t.Slot, req)
	if err != nil {
		return GenerateResult{}, err
	}
	inst := g.instance(apt, affixes, share)
	return finish(g, inst)
}

// initialShare is the nominal base share, capped by the type's maximum.
func (p Params) initialShare(slot build.SlotID, req GenerateRequest) (num.BPS, error) {
	n, err := NominalBaseShare(p, slot)
	if err != nil {
		return 0, err
	}
	v, err := n.MulInt(num.BPSScale).Round(num.HalfUp)
	if err != nil {
		return 0, err
	}
	s, err := p.share(equipType(build.EquipmentInstance{SetID: req.SetID, UniqueID: req.UniqueID}))
	if err != nil {
		return 0, err
	}
	return min(num.BPS(v), s.BaseMax), nil
}

func (g *generator) instance(apt num.BPS, affixes []build.Affix, share num.BPS) build.EquipmentInstance {
	src := g.req.Source
	return build.EquipmentInstance{
		TemplateID: g.req.Template, ItemLevel: g.req.ItemLevel, Node: g.node, Slot: g.slot, Grade: g.req.Grade,
		Aptitude: apt, Affixes: affixes, BaseShare: share, SetID: g.req.SetID, UniqueID: g.req.UniqueID,
		Binding: src.Binding, SourceType: src.Type, SourceRegion: src.Region, SourceEvent: src.Event,
		OriginalOwner: src.Owner, Lineage: slices.Clone(src.Lineage),
		RuleVersion: g.p.Roll.Version,
	}
}

// finish runs the budget recheck and stamps the audit trail on the instance.
func finish(g *generator, inst build.EquipmentInstance) (GenerateResult, error) {
	fit, err := FitBudget(g.p, inst, g.s, g.req.GenEventID)
	if err != nil {
		return GenerateResult{}, err
	}
	steps := append(g.steps, fit.Steps...)
	out := fit.Instance
	out.SeedBranch = slices.Clone(steps)
	return GenerateResult{FormulaVersion: g.p.FormulaVersion, Instance: out, Budget: fit.Budget, Steps: steps}, nil
}
