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
	// MinCooldown is the skill's own minimum cooldown (§10.4 "技能最小CD").
	MinCooldown num.Millis
	// CooldownGroup names a cooldown group; groups listed in
	// Params.CDRExemptGroups (public, save, trigger, consumable) ignore
	// cooldown reduction (§10.4).
	CooldownGroup string
	// Displacement is the skill's single displacement (movement_rule);
	// LongDisplacement authorises a finisher up to the higher limit (§10.3).
	Displacement     num.Millimetres
	LongDisplacement bool
	// Movement is movement_rule (MovementDash, MovementDashToTarget; empty:
	// none): the kernel moves the caster at the commit point, before it
	// picks targets (DEC-2026-140②, 141). Omitted from JSON when empty.
	Movement        string `json:",omitempty"`
	CastStability   int    // cast_stability; 0 = interrupt_rules default
	InterruptImmune bool   // interrupt_immune

	// Resource.
	ResourceID  string
	Cost        int64
	RefundRule  string
	ChargeCount int
	// BudgetCoefficient is budget_coefficient_fp, the input of the mana cost
	// formula (06_data/04 §5.3, DEC-2026-071).
	BudgetCoefficient num.RatioFP
	// BudgetClass is the 02_requirements/04 §4.1 row the skill is checked
	// against (empty: no row applies). MaxHPRatio is its heal or shield as a
	// share of max HP, SelfShield the part on the caster, ControlDuration its
	// base hard control or root.
	BudgetClass     string
	MaxHPRatio      num.BPS
	SelfShield      num.BPS
	ControlDuration num.Millis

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
	Coefficient num.RatioFP // coefficient_fp
	// WithoutStateFactor multiplies Coefficient when the skill is cast
	// without the state it consumes (震脉反击 without a counter: 80%,
	// 02_requirements/04 §6.2); 0 = the skill has no such reduction.
	WithoutStateFactor    num.RatioFP
	FlatValue             int64
	DamageType            string
	FormulaVersion        string
	HitTiming             string
	Blockable             bool
	Interruptible         bool
	InterruptPower        int
	InterruptByDamagePct  num.BPS // interrupt_by_damage_pct
	PVPSelfEffectScaleRef string  // pvp_self_effect_scale_ref (02_requirements/05 §6.5)
	// LifestealAuthorized is lifesteal_authorized: only an authorised
	// direct skill draws skill lifesteal (02_requirements/05 §6.3,
	// ISS-272③); monster skills never do. Omitted from JSON when false.
	LifestealAuthorized bool `json:",omitempty"`

	// Status.
	ApplyEffectIDs []string
	Duration       num.Millis
	StackRule      string
	DispelTags     []string
	DRGroup        string
}
