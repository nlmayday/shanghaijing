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
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// RNG_GEN steps of one soul generation event.
const (
	GenStepGrade           uint64 = 1 // used by the caller (loot) for the grade
	GenStepFirstAfterGrade uint64 = 2 // first step Generate may use
)

// GenerateRequest is everything decided before aptitude. Source.Type tells
// natal, sect and ranger souls (no mutation, 02_requirements/08 §2) from
// wild ones; the mapping is in Params.
type GenerateRequest struct {
	GenEventID uint64
	Species    build.SpeciesID
	Grade      build.Grade
	SoulRealm  build.RealmID // 02_requirements/08 §3 rules
	Source     build.SourceInfo
	Prior      []contract.RollStep
}

// GenerateResult is a generated soul and its audit trail; InstanceID, owners
// and CreatedAt are left for the caller.
type GenerateResult struct {
	FormulaVersion string
	Instance       build.SoulInstance
	Steps          []contract.RollStep
}

// Params are the soul parameters (species, abilities, passives, mutations,
// quality rules); P0-B10/B11 add the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters.
func (p Params) Validate() error { return contract.NotImplemented("soul.Params.Validate") }

// Generate finishes a soul: aptitude, passive and mutation (P0-B10).
func Generate(p Params, req GenerateRequest, s contract.Streams) (GenerateResult, error) {
	return GenerateResult{}, contract.NotImplemented("soul.Generate")
}

// PassiveSources returns a soul's passive stat sources, computed from the
// wearer's current node anchors, not soul_realm (02_requirements/08 §3, §8).
func PassiveSources(p Params, inst build.SoulInstance, wearer attr.NodeAnchors) ([]attr.Source, error) {
	return nil, contract.NotImplemented("soul.PassiveSources")
}

// AbilityContract returns the soul's active ability as a skill contract with
// grade and aptitude scaling applied (P0-B10).
func AbilityContract(p Params, inst build.SoulInstance) (skill.Contract, error) {
	return skill.Contract{}, contract.NotImplemented("soul.AbilityContract")
}

// Triggers returns the soul's conditional effects (mutations) as triggers.
func Triggers(p Params, inst build.SoulInstance) ([]combat.Trigger, error) {
	return nil, contract.NotImplemented("soul.Triggers")
}
