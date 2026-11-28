package soul

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parent is a fusion parent with its source category.
type Parent struct {
	Instance build.SoulInstance
	Category SourceCategory
}

// FuseInput fuses Parents into one soul of the next grade.
type FuseInput struct {
	GenEventID uint64
	Parents    []Parent
	Source     build.SourceInfo // source_type FUSE, owner, request event
}

// FuseCosts are what a fusion consumes besides the parents.
type FuseCosts struct {
	SpiritStone int64
	Essence     int64
}

// FuseResult is the fused soul; parents are consumed by the caller.
type FuseResult struct {
	FormulaVersion string
	Category       SourceCategory
	Instance       build.SoulInstance
	Costs          FuseCosts
	Steps          []contract.RollStep
}

// Fuse combines three same-species, same-grade wild or fused souls into one
// bound soul of the next grade: only the configured steps exist (fan→ling,
// ling→bao), so no input yields xian or shen (02_requirements/08 §12;
// FR-SOUL-005). Aptitude is the parent mean plus a uniform jitter, clamped;
// the passive and mutation are rolled again; soul_realm is the highest parent.
func Fuse(p Params, in FuseInput, s contract.Streams) (FuseResult, error) {
	rule, sp, err := p.checkFuse(in.Parents)
	if err != nil {
		return FuseResult{}, err
	}
	realm, stone, err := p.fuseRealmAndFee(in.Parents, rule.StoneBase)
	if err != nil {
		return FuseResult{}, err
	}
	to, _ := p.grade(rule.To)
	apt, aptStep, err := p.fuseAptitude(in, rule, s)
	if err != nil {
		return FuseResult{}, err
	}
	res := FuseResult{FormulaVersion: p.FormulaVersion, Category: CategoryFused,
		Costs: FuseCosts{SpiritStone: stone, Essence: rule.Essence}, Steps: []contract.RollStep{aptStep}}
	passive, ps := p.rollPassive(in.GenEventID, sp, s)
	res.Steps = append(res.Steps, ps)
	mutation, ms := p.rollMutation(in.GenEventID, sp, to, s)
	res.Steps = append(res.Steps, ms...)
	row, _ := p.species(sp)
	lineage := make([]id.ID, 0, len(in.Parents))
	for _, pr := range in.Parents {
		lineage = append(lineage, pr.Instance.InstanceID)
	}
	res.Instance = build.SoulInstance{SpeciesID: sp, ActiveSkillID: row.Skill.SkillID, Grade: to.Grade, Aptitude: apt,
		PassiveAffix: passive, MutationID: mutation, Compatibility: p.CompatibilityMax, Binding: true, SoulRealm: realm,
		SourceType: in.Source.Type, SourceRegion: in.Source.Region, SourceEvent: in.Source.Event,
		OriginalOwner: in.Source.Owner, CurrentOwner: in.Source.Owner, Lineage: lineage}
	return res, nil
}

func (p Params) checkFuse(parents []Parent) (FuseRule, build.SpeciesID, error) {
	if len(parents) == 0 {
		return FuseRule{}, "", fmt.Errorf("%w: no parents", ErrBadInput)
	}
	first := parents[0].Instance
	var rule *FuseRule
	for i := range p.Craft.Fuse {
		if p.Craft.Fuse[i].From == first.Grade {
			rule = &p.Craft.Fuse[i]
		}
	}
	if rule == nil {
		return FuseRule{}, "", fmt.Errorf("%w: %s souls cannot be fused", ErrBadInput, first.Grade)
	}
	if len(parents) != rule.ParentCount {
		return FuseRule{}, "", fmt.Errorf("%w: %d parents, need %d", ErrBadInput, len(parents), rule.ParentCount)
	}
	for _, pr := range parents {
		if pr.Instance.SpeciesID != first.SpeciesID || pr.Instance.Grade != first.Grade {
			return FuseRule{}, "", fmt.Errorf("%w: parents must share species and grade", ErrBadInput)
		}
		if !slices.Contains(rule.ParentCategories, pr.Category) {
			return FuseRule{}, "", fmt.Errorf("%w: %s souls cannot be parents", ErrBadInput, pr.Category)
		}
	}
	if _, err := p.species(first.SpeciesID); err != nil {
		return FuseRule{}, "", err
	}
	return *rule, first.SpeciesID, nil
}

func (p Params) fuseRealmAndFee(parents []Parent, base int64) (build.RealmID, int64, error) {
	realms := make([]build.RealmID, 0, len(parents))
	for _, pr := range parents {
		realms = append(realms, pr.Instance.SoulRealm)
	}
	realm, err := SoulRealmFor(p, CategoryFused, "", "", realms)
	if err != nil {
		return "", 0, err
	}
	fee, err := p.realmFee(realm, base)
	return realm, fee, err
}

// realmFee is base × r_soul of the realm, rounded by FeeRounding.
func (p Params) realmFee(realm build.RealmID, base int64) (int64, error) {
	r, err := p.realm(realm)
	if err != nil {
		return 0, err
	}
	return r.Radicand.Scale(base, p.Craft.FeeRounding)
}

func (p Params) fuseAptitude(in FuseInput, rule FuseRule, s contract.Streams) (num.BPS, contract.RollStep, error) {
	var sum int64
	for _, pr := range in.Parents {
		sum += int64(pr.Instance.Aptitude)
	}
	mean, err := num.Div(sum, int64(len(in.Parents)), p.Craft.FuseMeanRounding)
	if err != nil {
		return 0, contract.RollStep{}, err
	}
	st := s.Gen(in.GenEventID, genStepAptitude)
	off := st.Uint64N(uint64(rule.JitterMax-rule.JitterMin) + 1)
	apt := num.BPS(mean) + rule.JitterMin + num.BPS(off)
	lo, hi := p.Bands[0].Min, p.Bands[len(p.Bands)-1].Max
	apt = min(max(apt, lo), hi)
	return apt, contract.RollStep{Step: StepAptitude, Stream: st.Audit(), Value: off, Result: fmt.Sprint(int64(apt))}, nil
}

// WashInput rerolls Target's mutation, consuming Sacrifice.
type WashInput struct {
	GenEventID uint64
	Target     build.SoulInstance
	Sacrifice  build.SoulInstance
}

// WashCosts are what a wash consumes besides the sacrifice.
type WashCosts struct {
	Fragments   int64
	SpiritStone int64
}

// WashResult is a wash's candidate mutation; ApplyWash commits the choice.
type WashResult struct {
	FormulaVersion string
	Candidate      build.MutationID // empty = no mutation
	Costs          WashCosts
	WashCountAfter int
	Steps          []contract.RollStep
}

// Wash rerolls "no mutation or one legal mutation" for a xian or shen soul,
// up to the wash limit, consuming a same-species same-grade sacrifice,
// fragments and ceil(base × r_soul) spirit stone (02_requirements/08 §13).
// The candidate uses the grade's mutation rate (ISS-069).
func Wash(p Params, in WashInput, s contract.Streams) (WashResult, error) {
	t := in.Target
	if !slices.Contains(p.Craft.WashGrades, t.Grade) {
		return WashResult{}, fmt.Errorf("%w: %s souls cannot be washed", ErrBadInput, t.Grade)
	}
	if t.WashCount >= p.Craft.WashMaxCount {
		return WashResult{}, fmt.Errorf("%w: wash limit %d reached", ErrBadInput, p.Craft.WashMaxCount)
	}
	if in.Sacrifice.SpeciesID != t.SpeciesID || in.Sacrifice.Grade != t.Grade {
		return WashResult{}, fmt.Errorf("%w: sacrifice must share species and grade", ErrBadInput)
	}
	g, err := p.grade(t.Grade)
	if err != nil {
		return WashResult{}, err
	}
	stone, err := p.realmFee(t.SoulRealm, p.Craft.WashStoneBase)
	if err != nil {
		return WashResult{}, err
	}
	cand, steps := p.rollMutation(in.GenEventID, t.SpeciesID, g, s)
	return WashResult{FormulaVersion: p.FormulaVersion, Candidate: cand, WashCountAfter: t.WashCount + 1, Steps: steps,
		Costs: WashCosts{Fragments: p.Craft.WashFragments[t.Grade], SpiritStone: stone}}, nil
}

// ApplyWash returns the target after the player's choice: keeping the old
// mutation still uses the wash.
func ApplyWash(target build.SoulInstance, r WashResult, keepOld bool) build.SoulInstance {
	out := target
	out.Lineage = slices.Clone(target.Lineage)
	out.WashCount = r.WashCountAfter
	if !keepOld {
		out.MutationID = r.Candidate
	}
	return out
}

// SalvageResult is the fragment yield of a salvaged soul.
type SalvageResult struct {
	FormulaVersion string
	Fragments      int64
	Bound          bool // bound souls give bound fragments
}

// Salvage breaks a soul into generic fragments by grade (02_requirements/08 §14).
func Salvage(p Params, inst build.SoulInstance) (SalvageResult, error) {
	n, ok := p.Craft.SalvageFragments[inst.Grade]
	if !ok {
		return SalvageResult{}, fmt.Errorf("%w: grade %q", ErrUnknown, inst.Grade)
	}
	return SalvageResult{FormulaVersion: p.FormulaVersion, Fragments: n, Bound: inst.Binding}, nil
}
