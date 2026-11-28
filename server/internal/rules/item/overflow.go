package item

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// FitResult is an instance after the over-budget handling.
type FitResult struct {
	Instance build.EquipmentInstance
	Budget   BudgetRecheck
	Steps    []contract.RollStep // reroll draws, to append to the seed branch
}

// fitter carries one over-budget handling run.
type fitter struct {
	p      Params
	s      contract.Streams
	ev     uint64
	node   build.Node
	slot   build.SlotID
	inst   build.EquipmentInstance
	rc     BudgetRecheck
	acts   []string
	steps  []contract.RollStep
	minTop int // lowest tier the grade allows
}

func (f *fitter) recheck() error {
	rc, err := Recheck(f.p, f.inst)
	f.rc = rc
	return err
}

// FitBudget applies the over-budget handling of 02_requirements/07 §7.2 when
// the recheck fails: lower the base share to the type minimum; lower tiers
// one at a time in reverse draw order, cycling, down to the grade minimum;
// from the last affix, reroll to cheaper legal families; drop affixes from
// the last. Grade and aptitude never change. Rerolls draw RNG_GEN step
// GenStepRerollFirst + position, so a replay gives the same result.
func FitBudget(p Params, inst build.EquipmentInstance, s contract.Streams, genEventID uint64) (FitResult, error) {
	t, node, err := p.templateAt(inst.TemplateID, inst.ItemLevel)
	if err != nil {
		return FitResult{}, err
	}
	inst.Affixes = slices.Clone(inst.Affixes)
	f := &fitter{p: p, s: s, ev: genEventID, node: node, slot: t.Slot, inst: inst}
	if f.minTop, err = p.minTier(inst.Grade); err != nil {
		return FitResult{}, err
	}
	if err := f.recheck(); err != nil {
		return FitResult{}, err
	}
	for _, phase := range []func() error{f.lowerBase, f.downgrade, f.reroll, f.drop} {
		if f.rc.Fits {
			break
		}
		if err := phase(); err != nil {
			return FitResult{}, err
		}
	}
	f.rc.Actions = f.acts
	if !f.rc.Fits {
		return FitResult{}, fmt.Errorf("%w: %s still over budget with no affix left", ErrBadInput, inst.TemplateID)
	}
	return FitResult{Instance: f.inst, Budget: f.rc, Steps: f.steps}, nil
}

func (p Params) minTier(g build.Grade) (int, error) {
	for i, w := range p.Roll.Tier[g] {
		if w > 0 {
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("%w: no tier allowed for %q", ErrInvalidParams, g)
}

func (f *fitter) lowerBase() error {
	f.acts = append(f.acts, ActionLowerBaseShare)
	s, err := f.p.share(equipType(f.inst))
	if err != nil {
		return err
	}
	if f.inst.BaseShare == 0 || f.inst.BaseShare > s.BaseMin {
		f.inst.BaseShare = s.BaseMin
	}
	return f.recheck()
}

func (f *fitter) setAffix(k int, id build.AffixID, tier int) error {
	v, err := AffixValue(f.p, id, tier, f.node)
	if err != nil {
		return err
	}
	f.inst.Affixes[k] = build.Affix{AffixID: id, Tier: tier, Value: v}
	return f.recheck()
}

func (f *fitter) downgrade() error {
	f.acts = append(f.acts, ActionDowngradeTier)
	for changed := true; changed && !f.rc.Fits; {
		changed = false
		for k := len(f.inst.Affixes) - 1; k >= 0 && !f.rc.Fits; k-- {
			a := f.inst.Affixes[k]
			if a.Tier <= f.minTop {
				continue
			}
			if err := f.setAffix(k, a.AffixID, a.Tier-1); err != nil {
				return err
			}
			f.acts = append(f.acts, fmt.Sprintf("%s %d:T%d", ActionDowngradeTier, k+1, a.Tier-1))
			changed = true
		}
	}
	return nil
}

func (f *fitter) reroll() error {
	f.acts = append(f.acts, ActionRerollCheaper)
	for k := len(f.inst.Affixes) - 1; k >= 0 && !f.rc.Fits; k-- {
		st := f.s.Gen(f.ev, GenStepRerollFirst+uint64(k))
		for !f.rc.Fits {
			cands, err := f.cheaper(k)
			if err != nil {
				return err
			}
			if len(cands) == 0 {
				break
			}
			x := st.Uint64N(uint64(len(cands)))
			old := f.inst.Affixes[k].AffixID
			f.steps = append(f.steps, contract.RollStep{Step: StepAffixReroll, Stream: st.Audit(), Value: x,
				PoolID: string(f.slot), Result: string(cands[x])})
			if err := f.setAffix(k, cands[x], f.minTop); err != nil {
				return err
			}
			f.acts = append(f.acts, fmt.Sprintf("%s %d:%s->%s", ActionRerollCheaper, k+1, old, cands[x]))
		}
	}
	return nil
}

// cheaper lists the legal families for position k whose cost at the grade's
// minimum tier is below the current affix's cost.
func (f *fitter) cheaper(k int) ([]build.AffixID, error) {
	cur, err := AffixCost(f.p, f.inst.Affixes[k], f.node)
	if err != nil {
		return nil, err
	}
	var others []build.AffixID
	for i, a := range f.inst.Affixes {
		if i != k {
			others = append(others, a.AffixID)
		}
	}
	var out []build.AffixID
	blocked, err := f.p.blockedFamilies(f.inst.UniqueID)
	if err != nil {
		return nil, err
	}
	for _, id := range legalCandidates(f.p, f.slot, others, blocked) {
		v, err := AffixValue(f.p, id, f.minTop, f.node)
		if err != nil {
			return nil, err
		}
		c, err := AffixCost(f.p, build.Affix{AffixID: id, Tier: f.minTop, Value: v}, f.node)
		if err != nil {
			return nil, err
		}
		if c.Cmp(cur) < 0 {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f *fitter) drop() error {
	f.acts = append(f.acts, ActionDropLast)
	for len(f.inst.Affixes) > 0 && !f.rc.Fits {
		n := len(f.inst.Affixes)
		f.inst.Affixes = f.inst.Affixes[:n-1]
		f.acts = append(f.acts, fmt.Sprintf("%s %d", ActionDropLast, n))
		if err := f.recheck(); err != nil {
			return err
		}
	}
	return nil
}
