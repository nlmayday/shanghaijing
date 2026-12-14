package item

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// TutorialRequest is one QR-E tutorial gear piece (02_requirements/25 §3):
// the grant's template, the node whose first item level it takes, and the
// fixed generation the reward bundle configures.
type TutorialRequest struct {
	GenEventID uint64 // instance-generation event; seeds RNG_GEN
	Template   build.TemplateID
	Node       build.Node
	Grade      build.Grade
	Aptitude   num.BPS
	AffixCount int
	AffixTier  int
	// Qualified are the qualified affix families of the wearer's class at
	// the template's slot (23 qualified_affix_rule); the affixes are drawn
	// from those the slot pool allows.
	Qualified []build.AffixID
	// Entitlement is the progression_entitlement ID (non-empty = tutorial
	// gear, DEC-2026-066).
	Entitlement string
}

// GenerateTutorial builds a QR-E tutorial piece (25 §3): the template at the
// first item level of req.Node, req.Grade, req.Aptitude, +0, AffixCount
// affixes of tier AffixTier drawn (RNG_GEN, uniform, without replacement,
// under the exclusion rules) from the qualified families the slot pool
// allows, character-bound, carrying the entitlement; no set, no unique.
// Then the budget recheck, like any generation. Only generation input is
// returned (rule I1).
func GenerateTutorial(p Params, req TutorialRequest, s contract.Streams) (GenerateResult, error) {
	if req.Node < 1 || req.AffixCount < 0 || req.AffixTier < 1 || req.Entitlement == "" || p.LevelsPerNode < 1 {
		return GenerateResult{}, fmt.Errorf("%w: tutorial request %+v", ErrBadInput, req)
	}
	level := int(req.Node-1)*p.LevelsPerNode + 1
	t, node, err := p.templateAt(req.Template, level)
	if err != nil {
		return GenerateResult{}, err
	}
	if node != req.Node {
		return GenerateResult{}, fmt.Errorf("%w: template %s has no node %d", ErrBadInput, req.Template, req.Node)
	}
	if _, err := p.quality(req.Grade); err != nil {
		return GenerateResult{}, err
	}
	if tiers := len(p.Roll.Tier[req.Grade]); req.AffixTier > tiers {
		return GenerateResult{}, fmt.Errorf("%w: tier %d, grade %s has %d", ErrBadInput, req.AffixTier, req.Grade, tiers)
	}
	if _, err := AptitudeBandOf(p, req.Aptitude); err != nil {
		return GenerateResult{}, err
	}
	g := &generator{p: p, req: GenerateRequest{GenEventID: req.GenEventID, Template: req.Template, Grade: req.Grade},
		s: s, node: node, slot: t.Slot}
	affixes, err := g.tutorialAffixes(req)
	if err != nil {
		return GenerateResult{}, err
	}
	share, err := p.initialShare(t.Slot, GenerateRequest{})
	if err != nil {
		return GenerateResult{}, err
	}
	inst := g.instance(req.Aptitude, affixes, share)
	inst.ItemLevel, inst.Binding, inst.ProgressionEntitlement = level, true, req.Entitlement
	return finish(g, inst)
}

// tutorialAffixes draws the tutorial piece's affixes from the qualified
// families of the slot pool.
func (g *generator) tutorialAffixes(req TutorialRequest) ([]build.Affix, error) {
	var out []build.Affix
	var chosen []build.AffixID
	for k := range req.AffixCount {
		var cands []build.AffixID
		for _, id := range legalCandidates(g.p, g.slot, chosen, nil) {
			if slices.Contains(req.Qualified, id) {
				cands = append(cands, id)
			}
		}
		if len(cands) == 0 {
			return nil, fmt.Errorf("%w: no qualified %s family left of %v", ErrBadInput, g.slot, req.Qualified)
		}
		w := make([]uint64, len(cands))
		for i := range w {
			w[i] = 1
		}
		st := g.s.Gen(req.GenEventID, GenStepAffixFirst+uint64(2*k))
		i, err := g.pick(st, StepAffixFamily, string(g.slot), w, func(i int) string { return string(cands[i]) })
		if err != nil {
			return nil, err
		}
		v, err := AffixValue(g.p, cands[i], req.AffixTier, g.node)
		if err != nil {
			return nil, err
		}
		chosen = append(chosen, cands[i])
		out = append(out, build.Affix{AffixID: cands[i], Tier: req.AffixTier, Value: v})
	}
	return out, nil
}
