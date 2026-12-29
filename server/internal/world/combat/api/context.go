package api

import (
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Context is a behaviour module's only way to act on the world (P1-S06).
// The kernel (P1-A17) implements it over the map loop; combattest (P1-A18)
// drives the same implementation. Each method maps to one kernel capability:
// geometry targeting, settlement through the formula library, statuses,
// displacement requests, ground zones, school resources, threat, events.
type Context interface {
	// Now is the map loop's current server time.
	Now() num.Millis
	// Self is the caster for a SkillBehavior and the holder for an
	// EffectHandler.
	Self() EntityID

	// Position and Alive read entity state; ok is false for an entity not in
	// this map instance.
	Position(e EntityID) (pos Vec2, ok bool)
	Alive(e EntityID) bool
	// HP is e's current HP and max HP (its combat panel's HP_MAX); ok is
	// false for an entity not in this map instance (P2-A06: 金刚诀炼气
	// compares one hit with a share of max HP).
	HP(e EntityID) (hp, maxHP int64, ok bool)
	// Stacks is the current layer count of status s on e (0: absent).
	Stacks(e EntityID, s StatusID) int
	// HasTag reports a kernel tag on e (super armour, in combat, ...).
	HasTag(e EntityID, t Tag) bool

	// Skill and Effect read configuration rows; modules take every number
	// from here.
	Skill(id SkillID) (SkillDef, bool)
	Effect(id EffectID) (EffectDef, bool)

	// Targets appends to buf the entities matching q, in the kernel's stable
	// order (distance, then entity ID), at most q.Max, and returns it.
	Targets(q TargetQuery, buf []EntityID) []EntityID

	// SettleDefault runs the generic settlement of the current cast on one
	// target: the skill row's damage, then its apply_effect_ids. BaseSkill's
	// OnHit calls it; a module overriding OnHit calls it to keep the generic
	// part.
	// mods are this hit's single-hit modifiers (rule D6): rows and uses
	// only, the values are the rows'.
	SettleDefault(target EntityID, mods ...HitMod) (DamageReport, error)
	// Damage, Shield and Heal settle the configuration row named by spec.From
	// through the single pipeline (rule D1) and return its detail (rule D2).
	Damage(spec DamageSpec) (DamageReport, error)
	Shield(spec ShieldSpec) (ShieldReport, error)
	Heal(spec HealSpec) (HealReport, error) // P2: P1 kernels return ErrUnsupported

	// ApplyEffect applies an effects row (its status, duration, stacking
	// from configuration) to spec.Target; RemoveStatus removes s from e and
	// reports whether it was present.
	ApplyEffect(spec EffectSpec) error
	RemoveStatus(e EntityID, s StatusID) (bool, error)
	// RemoveOwnStatus removes from e only the instances of s whose source
	// is Self (ended as consumed) and returns how many layers went; other
	// sources' instances stay (P2-F03 合同变更 2026-12-30: 蚀骨引 clears
	// the caster's own 毒蚀 after its ModStacks hit).
	RemoveOwnStatus(e EntityID, s StatusID) (int, error)
	// AddSchoolResource adds delta layers (negative consumes) of a
	// SCHOOL_RESOURCE status on e, within status.max_stacks, and returns
	// the new count (破绽, 剑气; 06_data/04 §5.6).
	AddSchoolResource(e EntityID, s StatusID, delta int) (int, error)

	// HitCount, IncHitCount and ResetHitCount are the kernel's hit counts of
	// Self's instance of effects row effect, per target (S06 addition: "every
	// N hits on the same target", 杀伐炼气). The count lives on the instance
	// (the first one of that row in Self's container) and is cleared when
	// the instance ends (expiry, removal, consumption, Self's death), when
	// Self leaves combat, and, for that target only, when the target dies or
	// leaves the map. HitCount is 0 without an instance; IncHitCount adds one
	// and returns the new count, failing when Self holds no instance of the
	// row; ResetHitCount sets the target's count back to 0.
	HitCount(effect EffectID, target EntityID) int
	IncHitCount(effect EffectID, target EntityID) (int, error)
	ResetHitCount(effect EffectID, target EntityID)
	// CountComplete is called by a counting node passive when its count on
	// target has reached the row's threshold: it reports whether the payoff
	// may fire now and, when it may, sets the count back to 0. A trigger
	// source declared counting (effects trigger.counting; ISS-380, 总指挥
	// 2026-12-29) counts every qualifying hit, and only its payoff goes
	// through its interval: within the interval CountComplete is false and
	// the count is kept, so the next counted hit after the interval pays
	// off. For any other row (its interval gated the call) it is always
	// true.
	CountComplete(effect EffectID, target EntityID) bool

	// HasEffect reports whether e carries an instance of effects row
	// effect, a mounted manual node passive among them (P2-F04: a skill
	// whose mechanism a node changes, 灵兽扑袭 under 契兽诀筑基).
	HasEffect(e EntityID, effect EffectID) bool
	// RefreshStatus restarts the duration of Self's timed instances of
	// status s on e from their own rows (刷新, 02_requirements/04 §8.3) and
	// reports whether one was refreshed. It adds no layer and applies
	// nothing new.
	RefreshStatus(e EntityID, s StatusID) (bool, error)
	// ReduceCooldown brings Self's running cooldown of skill forward by d,
	// never before now, tells the player and returns the new ready time
	// (0: the skill is ready). A skill not cooling down is left alone
	// (P2-F04: 御风诀筑基). d comes from a configuration row.
	ReduceCooldown(skill SkillID, d num.Millis) (num.Millis, error)
	// FollowUp queues one more independent hit of the current cast on
	// target, delay after now (a repeated strike, 万灵同契; 总指挥裁定
	// ISS-374): when it lands the kernel runs the generic settlement of the
	// cast's skill row on target (its own damage pipeline pass, crit roll
	// and detail, the cast's root event, its own hit sequence). It is
	// cancelled, and nothing is undone, when by then the caster or the
	// target is dead or gone from the map, the target walks home, or a
	// player caster no longer sees it. Only a skill hook may call it.
	FollowUp(target EntityID, delay num.Millis) error

	// SettleDot settles early, as one hit, the ticks not landed yet of every
	// damage-over-time instance of effects row spec.Dot on spec.Target whose
	// source is Self, the caster; other sources' instances are not touched
	// (P2-F03 合同变更 2026-12-30, 百毒归炉): per instance the remaining
	// ticks' coefficient and flat damage times spec.Ratio's coefficient_fp
	// (rules/combat SettleRemaining), at the instance's locked snapshot and
	// layers, through the same pipeline as a tick (rule D1), credited to
	// the instance's source, with a detail naming the DoT row, the ticks
	// left and the ratio (rule D2). Like a tick it is not a root event (no
	// hit hooks). Each settled instance is then removed (CONSUMED). It
	// returns how many instances settled (0: none on the target).
	SettleDot(spec DotSettleSpec) (int, error)

	// Displace asks the kernel to move spec.Mover by the current skill's
	// movement_rule. The path and destination are checked like any move: a
	// blocked or unstandable destination fails with ErrDestinationBlocked and
	// nothing moves (SEC-003).
	Displace(spec DisplaceSpec) (DisplaceResult, error)
	// SpawnZone creates a persistent ground zone ticking spec.Effect; the
	// first tick is one interval after spawning (TC-DOT-001).
	SpawnZone(spec ZoneSpec) (ZoneID, error)
	// AddThreat adds threat from source on a monster holder; non-monster
	// holders ignore it.
	AddThreat(holder, source EntityID, amount int64)
	// AddFixedThreat adds the fixed threat of effects row from for source
	// on monster holder: the row's coefficient_fp of holder's current
	// highest threat (镇岳击 20%, 02_requirements/04 §6.1), not multiplied
	// by any class hit factor (10 §4). It returns the threat added in
	// thousandths of a point (0 on a non-monster holder; P2-A06).
	AddFixedThreat(holder, source EntityID, from EffectID) (int64, error)
	// Threat is source's threat on monster holder, in thousandths of a
	// point (rules/combat ThreatScale); 0 off its table (P2-A06).
	Threat(holder, source EntityID) int64
	// Emit publishes a combat event (combat.effect.applied, ...) to the
	// event stream, combat log and telemetry.
	Emit(ev Event)
}

// ErrDestinationBlocked: a displacement's path or destination is not
// standable (SEC-003).
var ErrDestinationBlocked = errors.New("api: displacement destination blocked")

// SettleRef names the configuration row a settlement uses: exactly one of
// Skill or Effect is set. Coefficient, flat value, damage type, crit and
// block flags all come from that row (rule D3: no numbers from modules).
type SettleRef struct {
	Skill  SkillID
	Effect EffectID
}

// DamageSpec settles one damage hit on Target, with the single-hit
// modifiers Mods (rule D6).
type DamageSpec struct {
	Target EntityID
	From   SettleRef
	Mods   []HitMod
}

// HitModUse is where a single-hit modifier enters the damage pipeline
// (combat-and-items.md rule D6; 05 §4.3, §4.4).
type HitModUse uint8

// Modifier uses.
const (
	// ModFactor multiplies this hit's skill coefficient by the row's
	// coefficient_fp (the 技能系数 step; products and the product's use
	// floor).
	ModFactor HitModUse = iota + 1
	// ModDamageBonus adds the row's coefficient_fp, read as basis points,
	// to this hit's attacker output group (the 输出增幅 step).
	ModDamageBonus
	// ModStacks multiplies this hit's skill coefficient by the layers of the
	// row's status_id on the hit target that the caster (Self) put there,
	// at most the row's flat_value when it is set (the 技能系数 step; P2-F03
	// 合同变更 2026-12-30, 蚀骨引); other sources' layers do not count. The
	// kernel reads the layers itself and changes nothing: consuming them is
	// the module's (Context.RemoveOwnStatus).
	ModStacks
)

// HitMod is a single-hit modifier: which effects row and which use. It
// carries no number (DEC-2026-140①); the kernel reads coefficient_fp.
type HitMod struct {
	Effect EffectID
	Use    HitModUse
}

// HitModStep is one modifier as settled: the step the detail records
// (rule D2).
type HitModStep struct {
	Effect      EffectID
	Use         HitModUse
	Coefficient num.RatioFP
	// Stacks is the layer count a ModStacks step read (its Coefficient is
	// Stacks × 1.0); 0 for the other uses.
	Stacks int
}

// DotSettleSpec settles early the damage over time of effects row Dot on
// Target at the share Ratio's coefficient_fp (Context.SettleDot).
type DotSettleSpec struct {
	Target EntityID
	Dot    EffectID
	Ratio  EffectID
}

// ShieldSpec grants the shield of From to Target.
type ShieldSpec struct {
	Target EntityID
	From   SettleRef
}

// HealSpec heals Target by From.
type HealSpec struct {
	Target EntityID
	From   SettleRef
}

// EffectSpec applies one effects row.
type EffectSpec struct {
	Target EntityID
	Effect EffectID
}

// DisplaceSpec requests a skill displacement. Toward is the aimed point;
// Target is set for DASH_TO_TARGET rules.
type DisplaceSpec struct {
	Mover  EntityID
	Toward Vec2
	Target EntityID
}

// DisplaceResult is where the mover ended.
type DisplaceResult struct {
	From, To Vec2
	Distance num.Millimetres
}

// ZoneSpec spawns a ground area of Shape (P2-A04). Effect's row fixes its
// kind: a timed DAMAGE or HEAL row without a status ticks damage on the
// hostile or heals on the friendly targets inside; a row whose status ends
// by LEAVE_AREA (a slow) is held by the hostile targets standing inside; a
// timed TAG row without a status only ticks and needs Apply. Apply, when
// set, is a row landed on each target inside at every tick (its own
// duration and stacking). The per-tick target cap is the casting skill's
// max_targets.
type ZoneSpec struct {
	Shape  Shape
	Effect EffectID
	Apply  EffectID
}

// DamageReport is the full detail of one hit (copies; rule D2).
type DamageReport struct {
	Target  EntityID
	Hit     combat.HitResult
	Applied combat.DamageApplied
	// BaseCoefficient is the row's coefficient before the modifiers; Mods
	// the single-hit modifier steps in the order applied.
	BaseCoefficient num.RatioFP
	Mods            []HitModStep
}

// ShieldReport is the detail of one shield application.
type ShieldReport struct {
	Target EntityID
	Result combat.ShieldResult
}

// HealReport is the detail of one heal.
type HealReport struct {
	Target EntityID
	Result combat.HealResult
}

// Event is a combat event a module publishes. Name is a registered event
// name (06_data/03 §4, e.g. "combat.effect.applied").
type Event struct {
	Name    string
	Subject EntityID
	Ref     SettleRef
	Status  StatusID
	Stacks  int
}
