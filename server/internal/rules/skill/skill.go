// Package skill holds the skill contract, cast stepping, cooldowns, mana and
// budget checks (02_requirements/04; 02_requirements/05 §10.3–§10.4;
// 06_data/04 §5.3).
//
// Owner: A line (docs/tasks/README.md §2). P0-S04 fixes Contract, Params and
// the validation signatures; P0-A07/A08 implement them. soul.AbilityContract
// (B line) returns a Contract so the timeline kernel runs soul abilities like
// any other skill.
package skill

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Contract is a skill row in formula terms; fields follow 06_data/04 §5.3
// (presentation and AI groups omitted: formulas do not read them).
type Contract struct {
	// Identity.
	SkillID    build.SkillID
	Owner      string // class, monster or soul owner
	Route      string
	UnlockNode build.Node
	IsFinisher bool

	// Cast.
	CastType   string
	TargetRule string
	Range      num.Millimetres // range_m
	Windup     num.Millis      // windup_ms
	CommitAt   num.Millis      // commit_at_ms
	Recovery   num.Millis      // recovery_ms
	Cooldown   num.Millis      // cooldown_ms

	// Resource.
	ResourceID  string
	Cost        int64
	RefundRule  string
	ChargeCount int

	// Geometry.
	Shape       string
	Radius      num.Millimetres
	Length      num.Millimetres
	Width       num.Millimetres
	AngleDeg    int
	MaxTargets  int
	Collision   string
	LineOfSight bool

	// Resolution.
	Coefficient           num.RatioFP // coefficient_fp
	FlatValue             int64
	DamageType            string
	FormulaVersion        string
	HitTiming             string
	Blockable             bool
	Interruptible         bool
	InterruptPower        int
	InterruptByDamagePct  num.BPS // interrupt_by_damage_pct
	PVPSelfEffectScaleRef string  // pvp_self_effect_scale_ref (02_requirements/05 §6.5)

	// Status.
	ApplyEffectIDs []string
	Duration       num.Millis
	StackRule      string
	DispelTags     []string
	DRGroup        string
}

// Params are the skill parameters (action floor, cooldown cap, budget
// coefficients); P0-A07/A08 add the fields.
type Params struct {
	FormulaVersion string
}

// Validate checks the parameters.
func (p Params) Validate() error { return contract.NotImplemented("skill.Params.Validate") }

// ValidateContract checks one contract: monotonic timeline, non-negative
// ranges, reachable resources, displacement limits (P0-A07).
func ValidateContract(p Params, c Contract) error {
	return contract.NotImplemented("skill.ValidateContract")
}

// ValidateBar checks a loadout's skill bar against its class, manual and node
// (P0-A07).
func ValidateBar(p Params, lo build.Loadout) error {
	return contract.NotImplemented("skill.ValidateBar")
}
