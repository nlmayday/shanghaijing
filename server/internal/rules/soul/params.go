package soul

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// ErrInvalidParams marks a parameter set that fails Validate.
var ErrInvalidParams = errors.New("soul: invalid params")

// ErrUnknown marks a species, grade, passive, mutation or realm missing from Params.
var ErrUnknown = errors.New("soul: unknown id")

// ErrBadInput marks an input a formula refuses.
var ErrBadInput = errors.New("soul: bad input")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParams, fmt.Sprintf(format, a...))
}

// SourceCategory is the soul source_category (02_requirements/08 §3; DEC-2026-052, 059).
type SourceCategory string

// The five source categories.
const (
	CategoryNatal  SourceCategory = "NATAL"
	CategoryWild   SourceCategory = "WILD"
	CategoryGuild  SourceCategory = "GUILD"
	CategoryRanger SourceCategory = "RANGER"
	CategoryFused  SourceCategory = "FUSED"
)

// ScalingTarget is soul_species.scaling_target.
type ScalingTarget string

// Scaling targets.
const (
	ScaleDamage ScalingTarget = "DAMAGE"
	ScaleShield ScalingTarget = "SHIELD"
	ScaleNone   ScalingTarget = "NONE"
)

// ScaleBasis is passive_affixes.scale_basis.
type ScaleBasis string

// Passive scale bases.
const (
	BasisNodeAttack  ScaleBasis = "NODE_ATK"
	BasisNodeHP      ScaleBasis = "NODE_HP"
	BasisNodeDefense ScaleBasis = "NODE_DEF"
	BasisFlat        ScaleBasis = "FLAT"
)

// GradeRow is one soul_quality_rules.grades entry plus its mutation rate.
type GradeRow struct {
	Grade        build.Grade
	Order        int
	Coefficient  num.RatioFP // grade_coefficient_fp, G
	BudgetIndex  int64       // passive_budget_index
	MutationRate num.BPS     // mutation_rate_bps
}

// BandRow is one aptitude band; the top band's upper bound is inclusive.
type BandRow struct {
	Band     string
	Min, Max num.BPS
	Weight   uint64
}

// CategoryRule is what a source category allows (max_quality_by_source_category,
// no_mutation_source_categories, binding of non-wild souls).
type CategoryRule struct {
	Category        SourceCategory
	MaxGrade        build.Grade
	MutationAllowed bool
	Bound           bool
}

// RealmRow gives soul_realm its order and economy multiplier r_soul.
type RealmRow struct {
	Realm    build.RealmID
	Order    int
	Radicand num.RealmRadicand
}

// ValueKind names what an ability value component measures.
type ValueKind string

// ValueComponent is one numeric component of an ability (02_requirements/08 §7).
type ValueComponent struct {
	ID     string
	Kind   ValueKind
	Base   int64
	Scales bool // grows with grade and aptitude
}

// SpeciesRow is one soul_species row with its ability's base contract.
type SpeciesRow struct {
	Species         build.SpeciesID
	Skill           skill.Contract // functional fields of the ability (skills row with soul_owner)
	NatalSelectable bool
	Scaling         ScalingTarget
	Values          []ValueComponent
}

// PassiveRow is one passive_affixes entry.
type PassiveRow struct {
	Passive   build.PassiveID
	Basis     ScaleBasis
	PerPoint  num.RatioFP // value_per_point_fp: FLAT = stat units per point, NODE_* = anchor share per point
	Condition attr.ConditionTag
	Stats     []attr.StatID
	Species   []build.SpeciesID // empty = all species
}

// MutationRow is one mutations entry.
type MutationRow struct {
	Mutation      build.MutationID
	EffectID      string
	ICD           num.Millis
	Species       []build.SpeciesID // empty = all species
	ExclusiveWith []build.MutationID
}

// Params are the soul parameters bound from soul_quality_rules, soul_species
// and the realm table; P0-B11 adds the crafting and affinity rules.
type Params struct {
	FormulaVersion   string
	Grades           []GradeRow
	Bands            []BandRow
	Categories       []CategoryRule
	CategoryByType   map[build.SourceType]SourceCategory // fallback when a request has no category
	Realms           []RealmRow
	Species          []SpeciesRow
	Passives         []PassiveRow
	Mutations        []MutationRow
	CompatibilityMax int // initial and maximum compatibility
	AbilityRounding  num.Rounding
	PassiveRounding  num.Rounding

	Craft CraftParams
}
