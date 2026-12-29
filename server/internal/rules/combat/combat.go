// Package combat resolves hits, heals, shields, lifesteal, control and
// triggers (02_requirements/05 §4–§8).
//
// Owner: A line (docs/tasks/README.md §2). P0-S04 fixes the types and
// signatures; P0-A03–A06 implement them. Results carry the formula version
// and the key fields of combat.damage.applied and combat.heal.applied
// (06_data/03 §4). Trigger is defined here so B-line set, unique and soul
// effects (item, soul) hand triggers to the timeline kernel.
package combat

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// SceneType is combat_rules.scene_modifiers.scene_type (06_data/04 §5.4).
type SceneType string

// Scene types.
const (
	ScenePVE     SceneType = "PVE"
	ScenePVP     SceneType = "PVP"
	SceneVeinWar SceneType = "VEIN_WAR"
	SceneDuel    SceneType = "DUEL"
	SceneCave    SceneType = "CAVE"
)

// Step is one step of the fixed resolution order (02_requirements/05 §4.4);
// combat_rules.step_order lists these names.
type Step string

// Resolution steps in order.
const (
	StepLegality         Step = "legality"
	StepGeometry         Step = "geometry"
	StepAttackSample     Step = "attack_sample"
	StepSkillCoefficient Step = "skill_coefficient"
	StepCrit             Step = "crit"
	StepDamageBonus      Step = "damage_bonus"
	StepVulnerability    Step = "vulnerability"
	StepDefense          Step = "defense"
	StepDamageReduction  Step = "damage_reduction"
	StepScene            Step = "scene"
	StepBlock            Step = "block"
	StepTransfer         Step = "transfer"
	StepShield           Step = "shield"
	StepHP               Step = "hp"
	StepLifeSave         Step = "life_save"
	StepDeath            Step = "death"
	StepDerived          Step = "derived"
)

// StepOrder returns the fixed order of 02_requirements/05 §4.4.
func StepOrder() []Step {
	return []Step{
		StepLegality, StepGeometry, StepAttackSample, StepSkillCoefficient,
		StepCrit, StepDamageBonus, StepVulnerability, StepDefense,
		StepDamageReduction, StepScene, StepBlock, StepTransfer, StepShield,
		StepHP, StepLifeSave, StepDeath, StepDerived,
	}
}

// StepValue is the intermediate value after one step.
type StepValue struct {
	Step  Step
	Value float64
}

// HitInput is one direct or periodic hit.
type HitInput struct {
	EventID       uint64 // combat event ID, seeds RNG_COMBAT
	HitSeq        uint64
	Attacker      attr.Snapshot // after ApplyConditions for this hit
	Target        attr.Snapshot
	TargetAnchors attr.NodeAnchors // K from the target's node (§4.1)
	Skill         build.SkillID
	Coefficient   num.RatioFP
	FlatDamage    int64
	DamageType    string
	Scene         SceneType
	Blockable     bool
	CanCrit       bool
	Steps         []Step // caller's order; must match Params.StepOrder (P0-A03)
	// StepBuf and RollBuf are optional reusable buffers: the result's Steps
	// and Rolls are appended to them (from length zero), so a caller that
	// keeps them resolves hits without allocating.
	StepBuf []StepValue
	RollBuf []contract.RollStep
}

// HitResult is the outcome up to and including block (P0-A03).
type HitResult struct {
	FormulaVersion       string
	ConfigHash           string
	AttackerPanelVersion uint64
	TargetPanelVersion   uint64
	AttackSample         float64
	Raw                  int64 // raw damage R, floored
	Mitigated            int64 // removed by defense, reduction, scene and block
	Critical             bool
	Blocked              bool
	Final                int64 // after block, before transfer and shield
	// Transfer marks transferred damage (TransferHit): ApplyDamage never
	// transfers it again (02_requirements/04 §6.2 承山护).
	Transfer bool
	Steps    []StepValue
	Rolls    []contract.RollStep
}

// Shield is one active shield on a target.
type Shield struct {
	ID        string
	Kind      string // same kind keeps the higher remaining value (§6.2)
	Remaining int64
	ExpiresAt num.Millis
}

// TargetState is the caller-held state damage is applied to.
type TargetState struct {
	HP      int64
	Shields []Shield
	// TransferBPS is the share of a hit's final damage the target's damage
	// sharing takes away before shields (05 §4.3 转移; 04 §6.2 承山护). It
	// is an input only: the state after a hit carries 0.
	TransferBPS num.BPS
}

// DamageApplied fills combat.damage.applied (06_data/03 §4).
type DamageApplied struct {
	FormulaVersion string
	ConfigHash     string
	Steps          []StepValue // transfer, shield, HP, life-save and death steps
	Raw            int64
	Mitigated      int64
	Shielded       int64
	HPDamage       int64
	// Transferred is the damage the transfer step took to the protector
	// (TargetState.TransferBPS); the kernel lands it with TransferHit.
	Transferred int64
	Critical    bool
	Blocked     bool
	Lethal      bool
	Target      TargetState // state after application
}

// RecoveryEntry is one recovery inside the rolling budget window.
type RecoveryEntry struct {
	At     num.Millis
	Amount int64
}

// RecoveryWindow is the per-target five-second budget window (§6.4); the
// caller holds it and passes it in and out.
type RecoveryWindow struct {
	Entries []RecoveryEntry
}

// HealInput is one heal or lifesteal event.
type HealInput struct {
	Caster      attr.Snapshot
	Target      attr.Snapshot
	Scene       SceneType
	Base        int64 // pre-scaling amount from the skill or source
	Coefficient num.RatioFP
	Missing     int64 // target's missing HP
	SelfCast    bool  // self heal subject to PVP self-heal scaling (§6.5)
	Area        bool  // area heal subject to multi-caster falloff
	SourceSeq   int   // caster order within the falloff window
	At          num.Millis
	// CasterInPVPCombat: the caster is in player combat state (§2.2); self
	// heals are then halved (§6.5, DEC-2026-073).
	CasterInPVPCombat bool
	// TargetInPVPCombat: in CAVE the budget uses the PVP row (DEC-2026-050).
	TargetInPVPCombat bool
	// SelfScaleExempt: the skill row already states the PVP halving.
	SelfScaleExempt bool
}

// HealResult fills combat.heal.applied (06_data/03 §4).
type HealResult struct {
	FormulaVersion     string
	ConfigHash         string
	CasterPanelVersion uint64
	TargetPanelVersion uint64
	Steps              []StepValue
	Rolls              []contract.RollStep
	Raw                int64 // theoretical value
	Effective          int64
	Overheal           int64
	BudgetClipped      int64
}

// Trigger is a triggered effect from a skill, set, unique, passive or
// mutation (02_requirements/05 §8.1).
type Trigger struct {
	ID           string
	Source       string // owning set, unique, passive, mutation or skill ID
	On           string // triggering event kind
	EffectID     string
	MinInterval  num.Millis // internal cooldown
	PVPSelfScale bool       // self heal or shield scaled in PVP (§6.5)
	Emits        []string   // event kinds the effect produces (trigger graph check)
}

// OrderKey sorts same-instant events (P0-A06 documents the comparison).
type OrderKey struct {
	At     num.Millis
	Class  int
	Source string
	Seq    uint64
}

// Params are the combat_rules parameters (06_data/04 §5.4); P0-A03–A06 add
// the fields.
type Params struct {
	FormulaVersion string
	ConfigHash     string // echoed into every result (architecture rule D2)
	StepOrder      []Step
	CritCap        num.BPS         // scene crit total cap (§4.2, §10.2)
	Scenes         []SceneModifier // combat_rules.scene_modifiers
	Heal           HealParams      // recovery budget, shields, lifesteal (P0-A04)
	Control        ControlParams   // control DR, interrupts, status dictionary (P0-A05)
	Triggers       TriggerParams   // derived trigger limits (P0-A06)
}
