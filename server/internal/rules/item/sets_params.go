package item

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// PricingRule is set/effects.pricing_rule (02_requirements/07 §9.3).
type PricingRule string

// The three pricing rules.
const (
	PricePermanentStat PricingRule = "PERMANENT_STAT"
	PriceConditional   PricingRule = "CONDITIONAL"
	PriceFunctional    PricingRule = "FUNCTIONAL"
)

// ComponentKind is one priced part of an effect.
type ComponentKind string

// Component kinds of 02_requirements/07 §9.3.
const (
	CompAxisPercent ComponentKind = "AXIS_PCT"     // base axis percentage, rule 1 unit prices
	CompAffixLinear ComponentKind = "AFFIX_LINEAR" // other stat, linear on the same-name affix T5
	CompLuck        ComponentKind = "LUCK"         // treasure luck rating
	CompCDShield    ComponentKind = "CD_SHIELD"    // one-off shield on a cooldown, rule 2
	CompFunctional  ComponentKind = "FUNCTIONAL"   // rule 3
)

// PriceComponent is one priced part of an effect. Amount is in the stat's
// storage unit (anchor basis points for AXIS_PCT, stat units for
// AFFIX_LINEAR, rating for LUCK, shield as basis points of max HP for
// CD_SHIELD). Coverage converts a conditional value to a permanent one
// (duration / ICD or a rotation share); zero means 1.
type PriceComponent struct {
	Kind     ComponentKind
	Axis     AnchorAxis
	Affix    build.AffixID
	Amount   EPU
	Coverage EPU
}

// EffectStat is a stat source an effect provides while active.
type EffectStat struct {
	Stat      attr.StatID
	Kind      attr.ValueKind
	Raw       int64
	Condition attr.ConditionTag
}

// TriggerSpec is an effect's trigger (event, ICD, PVP self-effect scaling).
type TriggerSpec struct {
	On           string
	ICD          num.Millis
	PVPSelfScale bool
}

// EffectRow is one set/effects row (06_data/04 §6.5).
type EffectRow struct {
	Effect        string
	Pricing       PricingRule
	CooldownGroup string // e.g. the life-saving group; empty = none
	Components    []PriceComponent
	Stats         []EffectStat
	Trigger       *TriggerSpec
}

// SetThreshold is one sets.thresholds entry.
type SetThreshold struct {
	Pieces int
	Effect string
}

// SetRow is one sets row (06_data/04 §6.5).
type SetRow struct {
	Set        build.SetID
	PieceCount int
	Slots      []build.SlotID
	Class      build.ClassID // empty for generic sets
	Thresholds []SetThreshold
	Reserve    num.BPS
	MinGrade   build.Grade
	TopRealm   build.RealmID // realm every counted piece needs for the top threshold; empty = none
}

// PricingParams are the §9.3 pricing constants and the worst instance the
// check uses.
type PricingParams struct {
	FunctionalEPU    EPU
	CDShieldHPRatio  num.BPS
	LuckEPUPerRating EPU
	Grade            build.Grade
	Aptitude         num.BPS
}
