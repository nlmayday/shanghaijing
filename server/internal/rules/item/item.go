// Package item holds equipment templates, base stats, aptitude and affix
// generation, budget recheck, sets and uniques (02_requirements/07, 21).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the cross-line
// signatures; P0-B03–B06 implement them.
//
// # Generation handoff (DEC-2026-040)
//
// Step order: eligibility → count and success → slot, base template and item
// level → grade → set or unique replacement → aptitude → budget → affixes →
// recheck. rules/loot (or rules/forge for crafting) performs everything up to
// the replacement, drawing the grade on RNG_GEN step GenStepGrade, and fills
// a GenerateRequest. Generate continues from GenStepFirstAfterGrade on the
// same generation event. item does not import loot or forge.
package item

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// RNG_GEN steps of one equipment generation event.
const (
	GenStepGrade           uint64 = 1 // used by the caller (loot, forge) for the grade
	GenStepFirstAfterGrade uint64 = 2 // first step Generate may use
)

// AptitudeScheme names an aptitude weight scheme: natural drops versus
// crafted output without the natural-limit band (02_requirements/07 §5,
// §14.1). Values come from configuration.
type AptitudeScheme string

// GenerateRequest is everything decided before aptitude.
type GenerateRequest struct {
	GenEventID     uint64 // instance-generation event; seeds RNG_GEN
	Template       build.TemplateID
	Slot           build.SlotID
	ItemLevel      int
	Node           build.Node
	Grade          build.Grade
	SetID          build.SetID    // set replacement; empty if none
	UniqueID       build.UniqueID // unique replacement; empty if none
	AptitudeScheme AptitudeScheme
	Source         build.SourceInfo
	Prior          []contract.RollStep // earlier draws (RNG_LOOT steps and the grade)
}

// BudgetRecheck records the recheck of 02_requirements/07 §7.2.
type BudgetRecheck struct {
	Natural  int64    // natural total budget
	Base     int64    // actual base cost
	Affix    int64    // actual affix cost
	Reserved int64    // set or unique reservation
	Actions  []string // over-budget handling steps applied, in order
}

// GenerateResult is a generated instance and its audit trail. Instance has
// InstanceID, owners and CreatedAt unset; the caller assigns them. Together
// with the request it fills asset.instance.created (06_data/03 §5).
type GenerateResult struct {
	FormulaVersion string // generation rule version (instance rule_version)
	Instance       build.EquipmentInstance
	Budget         BudgetRecheck
	Steps          []contract.RollStep // full seed branch including Prior
}

// ActiveSet is one set with its counted pieces and reached threshold.
type ActiveSet struct {
	SetID     build.SetID
	Pieces    int
	Threshold int
}

// SetEffectResult is what equipped sets and uniques contribute to combat.
type SetEffectResult struct {
	Active   []ActiveSet
	Sources  []attr.Source
	Triggers []combat.Trigger
}

// Params are the item parameters (templates, qualities, aptitude bands,
// AFFIX-ROLL-V1 tables, sets, uniques); P0-B03–B06 add the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters.
func (p Params) Validate() error { return contract.NotImplemented("item.Params.Validate") }

// Generate finishes an instance: aptitude, budget, affixes and recheck, using
// RNG_GEN steps from GenStepFirstAfterGrade (P0-B04/B05).
func Generate(p Params, req GenerateRequest, s contract.Streams) (GenerateResult, error) {
	return GenerateResult{}, contract.NotImplemented("item.Generate")
}

// InstanceSources returns an instance's stat sources: base stats with the
// enhancement bonus (from forge.EnhanceBonus) and affixes (P0-B03).
func InstanceSources(p Params, inst build.EquipmentInstance, enhanceBonus num.BPS) ([]attr.Source, error) {
	return nil, contract.NotImplemented("item.InstanceSources")
}

// SetEffects counts set pieces over the equipped instances and returns the
// active set and unique effects (P0-B06).
func SetEffects(p Params, equipped []build.EquipmentInstance) (SetEffectResult, error) {
	return SetEffectResult{}, contract.NotImplemented("item.SetEffects")
}
