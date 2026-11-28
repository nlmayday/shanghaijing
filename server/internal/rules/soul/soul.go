// Package soul holds soul grades, aptitude, ability values, passives,
// mutations and soul crafting (02_requirements/08).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the cross-line
// signatures; P0-B10/B11 implement them.
//
// # Generation handoff
//
// rules/loot decides whether a soul drops, its species and its grade (grade
// on RNG_GEN step GenStepGrade) and fills a GenerateRequest; Generate does
// aptitude, passive and mutation from GenStepFirstAfterGrade on the same
// generation event. soul does not import loot.
package soul

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RNG_GEN steps of one soul generation event.
const (
	GenStepGrade           uint64 = 1 // used by the caller (loot) for the grade
	GenStepFirstAfterGrade uint64 = 2 // first step Generate may use
)

// Generation steps after the grade, each on its own RNG_GEN stream.
const (
	genStepBand     = GenStepFirstAfterGrade
	genStepAptitude = GenStepFirstAfterGrade + 1
	genStepPassive  = GenStepFirstAfterGrade + 2
	genStepMutate   = GenStepFirstAfterGrade + 3
	genStepMutation = GenStepFirstAfterGrade + 4
)

// Roll step names recorded in GenerateResult.Steps.
const (
	StepAptitudeBand = "SOUL_APTITUDE_BAND"
	StepAptitude     = "SOUL_APTITUDE"
	StepPassive      = "SOUL_PASSIVE"
	StepMutationRoll = "SOUL_MUTATION_ROLL"
	StepMutation     = "SOUL_MUTATION"
)

// GenerateRequest is everything decided before aptitude. Category is the
// soul source_category (DEC-2026-052); when empty it is looked up from
// Source.Type in Params.CategoryByType.
type GenerateRequest struct {
	GenEventID uint64
	Species    build.SpeciesID
	Grade      build.Grade
	SoulRealm  build.RealmID // 02_requirements/08 §3 rules, see SoulRealmFor
	Category   SourceCategory
	Source     build.SourceInfo
	Prior      []contract.RollStep
}

// GenerateResult is a generated soul and its audit trail; InstanceID, owners
// and CreatedAt are left for the caller.
type GenerateResult struct {
	FormulaVersion string
	Category       SourceCategory
	Instance       build.SoulInstance
	Steps          []contract.RollStep
}

// Generate finishes a soul: aptitude band and value, one passive from the
// species' legal pool, and at most one mutation by the grade's rate, unless
// the category never mutates (02_requirements/08 §2, §6, §8, §9).
func Generate(p Params, req GenerateRequest, s contract.Streams) (GenerateResult, error) {
	sp, g, cat, err := p.checkRequest(req)
	if err != nil {
		return GenerateResult{}, err
	}
	res := GenerateResult{FormulaVersion: p.FormulaVersion, Category: cat.Category,
		Steps: append([]contract.RollStep(nil), req.Prior...)}
	apt, steps, err := p.rollAptitude(req.GenEventID, s)
	if err != nil {
		return GenerateResult{}, err
	}
	res.Steps = append(res.Steps, steps...)
	passive, step := p.rollPassive(req.GenEventID, sp.Species, s)
	res.Steps = append(res.Steps, step)
	var mutation build.MutationID
	if cat.MutationAllowed {
		var ms []contract.RollStep
		mutation, ms = p.rollMutation(req.GenEventID, sp.Species, g, s)
		res.Steps = append(res.Steps, ms...)
	}
	res.Instance = build.SoulInstance{
		SpeciesID: sp.Species, ActiveSkillID: sp.Skill.SkillID, Grade: g.Grade, Aptitude: apt,
		PassiveAffix: passive, MutationID: mutation, Compatibility: p.CompatibilityMax,
		Binding: cat.Bound || req.Source.Binding, SoulRealm: req.SoulRealm, SourceType: req.Source.Type,
		SourceCategory: build.SoulCategory(cat.Category),
		SourceRegion:   req.Source.Region, SourceEvent: req.Source.Event, OriginalOwner: req.Source.Owner,
		CurrentOwner: req.Source.Owner, Lineage: append([]id.ID(nil), req.Source.Lineage...),
	}
	return res, nil
}

func (p Params) checkRequest(req GenerateRequest) (SpeciesRow, GradeRow, CategoryRule, error) {
	sp, err := p.species(req.Species)
	if err != nil {
		return SpeciesRow{}, GradeRow{}, CategoryRule{}, err
	}
	g, err := p.grade(req.Grade)
	if err != nil {
		return SpeciesRow{}, GradeRow{}, CategoryRule{}, err
	}
	catID := req.Category
	if catID == "" {
		catID = p.CategoryByType[req.Source.Type]
	}
	cat, err := p.category(catID)
	if err != nil {
		return SpeciesRow{}, GradeRow{}, CategoryRule{}, err
	}
	maxG, err := p.grade(cat.MaxGrade)
	if err != nil {
		return SpeciesRow{}, GradeRow{}, CategoryRule{}, err
	}
	if g.Order > maxG.Order {
		return SpeciesRow{}, GradeRow{}, CategoryRule{}, fmt.Errorf("%w: %s soul cannot be %s (max %s)", ErrBadInput, cat.Category, g.Grade, maxG.Grade)
	}
	if _, err := p.realm(req.SoulRealm); err != nil {
		return SpeciesRow{}, GradeRow{}, CategoryRule{}, err
	}
	return sp, g, cat, nil
}

// rollAptitude draws the band, then a uniform value inside it: left-closed,
// right-open, the top band's upper bound closed.
func (p Params) rollAptitude(id uint64, s contract.Streams) (num.BPS, []contract.RollStep, error) {
	weights := make([]uint64, len(p.Bands))
	for i, b := range p.Bands {
		weights[i] = b.Weight
	}
	bs := s.Gen(id, genStepBand)
	bi, err := bs.WeightedPick(weights)
	if err != nil {
		return 0, nil, fmt.Errorf("soul: aptitude band: %w", err)
	}
	b := p.Bands[bi]
	span := uint64(b.Max - b.Min)
	if bi == len(p.Bands)-1 {
		span++
	}
	as := s.Gen(id, genStepAptitude)
	off := as.Uint64N(span)
	apt := b.Min + num.BPS(off)
	return apt, []contract.RollStep{
		{Step: StepAptitudeBand, Stream: bs.Audit(), Value: uint64(bi), PoolID: "aptitude_bands", Result: b.Band},
		{Step: StepAptitude, Stream: as.Audit(), Value: off, Result: fmt.Sprint(int64(apt))},
	}, nil
}

func (p Params) rollPassive(id uint64, sp build.SpeciesID, s contract.Streams) (build.PassiveID, contract.RollStep) {
	pool := p.allowedPassives(sp)
	st := s.Gen(id, genStepPassive)
	i := st.IntN(len(pool))
	return pool[i].Passive, contract.RollStep{Step: StepPassive, Stream: st.Audit(), Value: uint64(i),
		PoolID: "passive_affixes", Result: string(pool[i].Passive)}
}

func (p Params) rollMutation(id uint64, sp build.SpeciesID, g GradeRow, s contract.Streams) (build.MutationID, []contract.RollStep) {
	if g.MutationRate <= 0 {
		return "", nil
	}
	rs := s.Gen(id, genStepMutate)
	hit := rs.Chance(uint64(g.MutationRate), num.BPSScale)
	steps := []contract.RollStep{{Step: StepMutationRoll, Stream: rs.Audit(), Value: boolValue(hit)}}
	pool := p.allowedMutations(sp)
	if !hit || len(pool) == 0 {
		return "", steps
	}
	ms := s.Gen(id, genStepMutation)
	i := ms.IntN(len(pool))
	return pool[i].Mutation, append(steps, contract.RollStep{Step: StepMutation, Stream: ms.Audit(), Value: uint64(i),
		PoolID: "mutations", Result: string(pool[i].Mutation)})
}

func boolValue(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}
