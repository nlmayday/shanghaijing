package api

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Cast is one cast of a skill, as the kernel's cast state machine sees it
// (combat-and-items.md §7).
type Cast struct {
	Skill     SkillID
	Caster    EntityID
	Target    EntityID // TARGETED skills; 0 otherwise
	Aim       Vec2     // GROUND and DIRECTIONAL skills
	Facing    Facing
	Seq       uint64 // per-map cast sequence, stable across replays
	StartedAt num.Millis
	CommitAt  num.Millis
	// Selected is how many targets the kernel selected by the skill's
	// geometry at the commit point (0 before it): single-target factors
	// read it (DEC-2026-140①).
	Selected int
}

// CastOutcome is how a cast ended.
type CastOutcome uint8

// Cast outcomes.
const (
	CastCompleted CastOutcome = iota + 1
	CastInterrupted
	CastCancelled
	CastFailed // rejected at commit, or a hook returned an error
)

// SkillBehavior is a skill with its own mechanism. The kernel calls it at
// fixed timings, in a fixed order, from the map loop (P1-A17). Hooks that
// return an error fail the cast: the kernel settles it as CastFailed and
// logs the error; a panic is isolated the same way.
type SkillBehavior interface {
	// Validate runs before the cast starts, after the kernel's own checks
	// (learned, cooldown, resource, range, line of sight). Return a
	// *Rejection to refuse the cast.
	Validate(ctx Context, c Cast) error
	// OnCommit runs at the commit point, after resources and cooldown.
	OnCommit(ctx Context, c Cast) error
	// OnHit runs once per target the kernel selected by the skill's
	// geometry, in target order. It replaces the generic settlement for that
	// target; call ctx.SettleDefault to keep it.
	OnHit(ctx Context, c Cast, target EntityID) error
	// OnTick runs for channelled or periodic skills, tick counting from 1.
	OnTick(ctx Context, c Cast, tick int) error
	// OnEnd runs once when the cast ends, whatever the outcome.
	OnEnd(ctx Context, c Cast, outcome CastOutcome)
}

// Displacing is implemented by a SkillBehavior that moves entities through
// Context.Displace. A skill whose configuration declares a movement_rule
// is displaced by the kernel at its commit point, so the registry check
// refuses a Displacing module on such a skill (DEC-2026-141②: one
// displacement owner per cast, checked at registration, not at run time).
type Displacing interface {
	DisplacesThroughContext() bool
}

// ReadOnlyRow is implemented by an EffectHandler whose rows are skill-level
// mechanism rows that only the skill's module reads (single_target_factor,
// consume_target_status_bonus, require_target_status,
// without_status_factor): when ReadOnlyRow reports true, the generic
// behaviour does not apply those rows of a cast as effects (no instance, no
// OnApply, no combat.effect.applied). Modules still read them (Effect,
// HitMod) and may apply them explicitly (S06 addition).
type ReadOnlyRow interface {
	ReadOnlyRow() bool
}

// EndReason is why an effect instance ended (status end_rules).
type EndReason string

// End reasons (06_data/04 §5.6 end_rules).
const (
	EndExpire       EndReason = "EXPIRE"
	EndConsumed     EndReason = "CONSUMED"
	EndDepleted     EndReason = "DEPLETED"
	EndOutOfCombat  EndReason = "OUT_OF_COMBAT"
	EndDeath        EndReason = "DEATH"
	EndMapChange    EndReason = "MAP_CHANGE"
	EndLeaveArea    EndReason = "LEAVE_AREA"
	EndCleanse      EndReason = "CLEANSE"
	EndRemoved      EndReason = "REMOVED"
	EndSourceLost   EndReason = "SOURCE_LOST"
	EndMechanicDone EndReason = "MECHANIC_END"
)

// ErrCleanupOnly is what every settling Context call (SettleDefault,
// Damage, Shield, Heal, ApplyEffect, SpawnZone) returns inside an OnExpire
// whose reason is EndDeath or EndMapChange: those two reasons only clean
// up the instance's own state (ISS-271③).
var ErrCleanupOnly = errors.New("api: DEATH and MAP_CHANGE expiry only cleans up")

// ErrNotFired is what a hit hook (OnHit, OnTakeHit, OnKill) returns when
// its own condition, one the row's trigger cannot express (the node's hit
// skill: 御风诀筑基 counts 缚灵术 hits only), does not hold: the call does
// not count as a fire of the row (its icd_ms and the once per target and
// root rule are left as they were) and is not a failure (P2-F04).
var ErrNotFired = errors.New("api: hook condition not met, not fired")

// EffectInstance is one effect in an entity's effect container
// (combat-and-items.md §6). The kernel owns timing and stacking.
type EffectInstance struct {
	Effect      EffectID
	Status      StatusID
	Holder      EntityID
	Source      EntityID
	SourceSkill SkillID
	Stacks      int
	AppliedAt   num.Millis
	ExpiresAt   num.Millis // absolute; 0 for permanent passives
	Zone        ZoneID     // set for ground-zone effects
}

// HitEvent describes a settled hit for trigger timings. Root and Depth are
// the trigger chain the kernel limits (02_requirements/05 §8.1).
//
// The take-hit timing (P2-A06) reads what the holder took: HPDamage its
// effective HP damage, Shielded what its shields absorbed, Transferred
// what its damage sharing passed to its protector, Blocked whether the hit
// was blocked (only blockable direct hits are, 05 §4.3); Final is the
// damage after block, before transfer and shields.
type HitEvent struct {
	Attacker    EntityID
	Target      EntityID
	Ref         SettleRef
	Critical    bool
	Blocked     bool
	Final       int64
	HPDamage    int64
	Shielded    int64
	Transferred int64
	Lethal      bool
	Root        uint64
	Depth       int
}

// HealEvent describes a settled heal for the post-heal timing (P2-F03b
// 合同变更, 总指挥 2026-12-30). It is a copy: the heal is final when the
// timing runs and nothing a handler does changes it. Effect is the HEAL
// row settled; Skill the cast's skill when the heal came from a cast
// (empty for one applied outside a cast or inside a hook). Raw is the
// heal before the missing HP and the budget clipped it, Effective the HP
// restored, Overheal what the missing HP clipped; HP and MaxHP are the
// target's after the heal (its HP before is HP − Effective).
type HealEvent struct {
	Healer    EntityID
	Target    EntityID
	Effect    EffectID
	Skill     SkillID
	Raw       int64
	Effective int64
	Overheal  int64
	HP        int64
	MaxHP     int64
	Root      uint64
	Depth     int
}

// HealWatcher is the optional post-heal timing of an EffectHandler
// (P2-F03b 合同变更, 总指挥 2026-12-30): the kernel calls OnHealed of the
// healer's instances after an instant heal resolves (a heal area's ticks
// are periodic settlements and call nothing, 05 §8.1), after the row's
// trigger (event HEAL, condition, icd_ms) let it through. It only reads
// the result; follow-ups go through the Context (ApplyEffect, Shield,
// ...). Return ErrNotFired when its own condition does not hold.
type HealWatcher interface {
	OnHealed(ctx Context, e EffectInstance, ev HealEvent) error
}

// KillEvent describes a kill.
type KillEvent struct {
	Killer EntityID
	Victim EntityID
	Ref    SettleRef
}

// EffectHandler is an effect with its own mechanism: statuses, passives,
// set and unique effects, soul passives. Timings are fixed; trigger depth,
// rate caps and internal cooldowns are applied by the kernel before a
// timing hook runs (rule D3 way 2).
type EffectHandler interface {
	OnApply(ctx Context, e EffectInstance) error
	OnTick(ctx Context, e EffectInstance, tick int) error
	// OnExpire runs once when the instance ends, with the reason. When the
	// holder dies (EndDeath) or leaves the map (EndMapChange: a map change
	// or leaving the world) the instance only cleans up: it must not deal
	// damage, heal, shield, apply effects or produce assets, and the
	// kernel refuses every settling call with ErrCleanupOnly (ISS-271③).
	// A handler instance is carried across maps only when the handler
	// implements Carrier and its export agrees (and its status, if any, is
	// on_map_change KEEP); a carried instance does not get OnExpire on the
	// map it leaves. Every other instance ends with EndMapChange
	// (ISS-271①, P2-A14).
	OnExpire(ctx Context, e EffectInstance, reason EndReason) error
	// OnHit: the holder hit someone. OnTakeHit: the holder was hit.
	OnHit(ctx Context, e EffectInstance, ev HitEvent) error
	OnTakeHit(ctx Context, e EffectInstance, ev HitEvent) error
	OnKill(ctx Context, e EffectInstance, ev KillEvent) error
	// Sources appends the attribute sources the effect currently provides
	// (rule D3 way 1), e.g. per-layer bonuses with condition tags, and
	// returns buf. The kernel calls it when the holder is marked for
	// recalculation and aggregates the result; it must be pure.
	Sources(e EffectInstance, buf []attr.Source) []attr.Source
}

// Carrier is the optional export and import interface of an EffectHandler
// whose instances follow their holder to another map (ISS-271①). The
// kernel carries the instance itself (effect, status, stacks, absolute
// expiry, ticks landed; the source only when it is the holder) and the
// state Export returns. Both run without a Context: they must not settle
// anything (a map change only moves the instance).
type Carrier interface {
	// ExportCarry returns the state to carry with e; ok false leaves e
	// behind, ending with EndMapChange.
	ExportCarry(e EffectInstance) (state []byte, ok bool)
	// ImportCarry takes e on the new map with the exported state; an error
	// drops the instance (logged), with no OnExpire.
	ImportCarry(e EffectInstance, state []byte) error
}

// RejectReason is why a behaviour refused a cast; the kernel maps it to a
// SKILL_* error code for the client (world/combat.RejectCode).
type RejectReason string

// Reject reasons.
const (
	RejectInvalidTarget        RejectReason = "INVALID_TARGET"
	RejectInsufficientResource RejectReason = "INSUFFICIENT_RESOURCE"
	RejectOutOfRange           RejectReason = "OUT_OF_RANGE"
	// RejectConditionUnmet: a target or self mechanism precondition failed
	// (追魂剑 without 破绽); reported as SKILL_CONDITION_UNMET (DEC-2026-110).
	RejectConditionUnmet RejectReason = "CONDITION_UNMET"
	// RejectTargetNotMarked: the skill needs its target to carry 兽印 and
	// it does not (万灵同契); reported as SKILL_TARGET_NOT_MARKED (总指挥
	// 裁定 ISS-374).
	RejectTargetNotMarked RejectReason = "TARGET_NOT_MARKED"
)

// Rejection is a refused cast. It is not a failure: nothing is spent and
// no cooldown starts.
type Rejection struct {
	Reason RejectReason
	Detail string
}

// Error implements error.
func (r *Rejection) Error() string {
	return fmt.Sprintf("api: cast rejected: %s: %s", r.Reason, r.Detail)
}

// Reject returns a *Rejection.
func Reject(reason RejectReason, detail string) error {
	return &Rejection{Reason: reason, Detail: detail}
}

// RejectionOf returns the rejection carried by err, if any.
func RejectionOf(err error) (*Rejection, bool) {
	var r *Rejection
	ok := errors.As(err, &r)
	return r, ok
}

// BaseSkill implements SkillBehavior with the generic timings: no extra
// checks, generic settlement on hit, nothing on commit, tick or end. Embed
// it and override only the timings a mechanism needs.
type BaseSkill struct{}

var _ SkillBehavior = BaseSkill{}

// Validate implements SkillBehavior.
func (BaseSkill) Validate(Context, Cast) error { return nil }

// OnCommit implements SkillBehavior.
func (BaseSkill) OnCommit(Context, Cast) error { return nil }

// OnHit implements SkillBehavior with the generic settlement.
func (BaseSkill) OnHit(ctx Context, _ Cast, target EntityID) error {
	if _, err := ctx.SettleDefault(target); err != nil {
		return fmt.Errorf("api: default settlement on %d: %w", target, err)
	}
	return nil
}

// OnTick implements SkillBehavior.
func (BaseSkill) OnTick(Context, Cast, int) error { return nil }

// OnEnd implements SkillBehavior.
func (BaseSkill) OnEnd(Context, Cast, CastOutcome) {}

// BaseEffect implements EffectHandler doing nothing beyond the generic
// handling the kernel already performs. Embed it and override only the
// timings a mechanism needs.
type BaseEffect struct{}

var _ EffectHandler = BaseEffect{}

// OnApply implements EffectHandler.
func (BaseEffect) OnApply(Context, EffectInstance) error { return nil }

// OnTick implements EffectHandler.
func (BaseEffect) OnTick(Context, EffectInstance, int) error { return nil }

// OnExpire implements EffectHandler.
func (BaseEffect) OnExpire(Context, EffectInstance, EndReason) error { return nil }

// OnHit implements EffectHandler.
func (BaseEffect) OnHit(Context, EffectInstance, HitEvent) error { return nil }

// OnTakeHit implements EffectHandler.
func (BaseEffect) OnTakeHit(Context, EffectInstance, HitEvent) error { return nil }

// OnKill implements EffectHandler.
func (BaseEffect) OnKill(Context, EffectInstance, KillEvent) error { return nil }

// Sources implements EffectHandler.
func (BaseEffect) Sources(_ EffectInstance, buf []attr.Source) []attr.Source { return buf }
