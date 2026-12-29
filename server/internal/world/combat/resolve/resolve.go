// Package resolve settles damage on the map loop through the formula
// library (P1-A11; architecture rules D1, D2, D5): it assembles
// combat.ResolveHit's input from the two entities' panels and the skill
// contract, applies the result with combat.ApplyDamageInto (shields
// first, then HP) and writes the target's HP and shields back. There is
// no other damage arithmetic in the world: every multiplier is the
// formula library's. Random draws come only from RNG_COMBAT streams seeded
// by (combat event ID, hit sequence, use tag) through contract.Streams.
package resolve

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// ErrInvalidInput: a hit without attacker, target or skill contract.
var ErrInvalidInput = errors.New("resolve: invalid input")

// Config wires a resolver.
type Config struct {
	Combat combat.Params // bind.Bundle.Combat, validated
	Attr   attr.Params   // for conditional sources (rule A4)
	// Streams hands out RNG_COMBAT; nil is contract.PlatformStreams.
	Streams contract.Streams
}

// Input is one hit.
type Input struct {
	// EventID is the combat event (the cast's root event); HitSeq the hit's
	// ordinal within it, from 1. Together with the use tag they seed
	// RNG_COMBAT (05 §3.3), so replaying an event replays its draws.
	EventID, HitSeq  uint64
	Attacker, Target *entity.Entity
	// Contract is the skill row the hit settles: coefficient, flat value,
	// damage type and blockability come from it (rule D3: no numbers from
	// elsewhere).
	Contract *skill.Contract
	Scene    combat.SceneType
	// Conditions are the condition tags that hold for the attacker in this
	// hit (rule A4: e.g. TARGET_HAS_FLAW when the target carries 破绽);
	// the attacker's conditional sources count only when theirs hold.
	Conditions []attr.ConditionTag
	// NoCrit settles a hit that cannot crit (an effect row with can_crit
	// false); skill rows always can (P1-A11 ③).
	NoCrit bool
	// Mods are the hit's single-hit modifiers with the values read from
	// their effects rows (combat-and-items.md rule D6).
	Mods []api.HitModStep
	// TransferBPS is the target's damage sharing (05 §4.3 转移; P2-A06):
	// the share of the final damage the transfer step takes away
	// (Detail.Applied.Transferred), for the caller to land on the
	// protector with Transfer.
	TransferBPS num.BPS
}

// Detail is the full record of one settlement (rule D2): every step's
// intermediate value, the rolls, panel and formula versions and the
// config hash. The step and roll slices live in the resolver's buffers
// and are valid until its next call; Clone keeps a copy.
type Detail struct {
	EventID, HitSeq  uint64
	Attacker, Target entity.ID
	Skill            build.SkillID
	DamageType       string
	Scene            combat.SceneType
	Hit              combat.HitResult
	Applied          combat.DamageApplied
	// HPAfter and ShieldAfter are the target's HP and total shield after
	// the hit.
	HPAfter, ShieldAfter int64
	// In is the exact formula input of a direct hit (conditioned panels,
	// row values, seed; buffers cleared), so a replay or a "等于公式库结果"
	// check recomputes from it (rule D2, P1-A18). A periodic tick carries
	// Tick and Dot instead.
	In combat.HitInput
	// Mods are the single-hit modifier steps in the order applied (rule
	// D6), BaseCoefficient and BaseDamageBonus the row coefficient and the
	// attacker's DAMAGE_BONUS before them: In is what they produced.
	Mods            []api.HitModStep
	BaseCoefficient num.RatioFP
	BaseDamageBonus int64
	Periodic        bool
	// Transfer marks damage transferred from a protected target (Transfer,
	// P2-A06): no draws, no block, not transferred again.
	Transfer bool
	Tick     combat.DotTickInput
	Dot      combat.DotInstance
	// Effect is the effects row an early settlement settled (the DoT row,
	// Context.SettleDot) and Early its remaining ticks and ratio: Dot is
	// then the combined instance its one tick resolved (rules/combat
	// SettleRemaining). Empty for every other hit.
	Effect string
	Early  Early
	// RNGEvent is the combat event ID the RNG_COMBAT streams were seeded
	// with: EventID, or the test range's fixed seed. Control is the test
	// range's random control in force and Forced reports that it changed
	// how the hit was drawn (TR-21, P1-A20).
	RNGEvent uint64
	Control  Control
	Forced   bool
}

// Early is what an early settlement of a damage over time combined: the
// ticks left and the share settled (P2-F03 合同变更 2026-12-30).
type Early struct {
	Remaining int64
	Ratio     num.RatioFP
}

// Clone returns a copy that owns its step and roll slices.
func (d Detail) Clone() Detail {
	d.Hit.Steps = slices.Clone(d.Hit.Steps)
	d.Hit.Rolls = slices.Clone(d.Hit.Rolls)
	d.Mods = slices.Clone(d.Mods)
	d.Applied.Steps = slices.Clone(d.Applied.Steps)
	d.Applied.Target.Shields = slices.Clone(d.Applied.Target.Shields)
	return d
}

// Resolver settles hits for one map loop.
type Resolver struct {
	cfg   Config
	steps []combat.StepValue
	rolls []contract.RollStep
	mods  []api.HitModStep
	buf   combat.ApplyBuf
	// tsteps and tbuf hold transferred hits (Transfer), so the protected
	// target's Detail stays valid while its share lands.
	tsteps []combat.StepValue
	tbuf   combat.ApplyBuf
	// lazy derives the crit and block streams on demand (DEC-2026-135①).
	lazy lazyStreams
	// ctl is the test range's random control (control.go).
	ctl Control
}

// New returns a resolver over validated parameters.
func New(cfg Config) (*Resolver, error) {
	if cfg.Streams == nil {
		cfg.Streams = contract.PlatformStreams{}
	}
	if err := cfg.Combat.Validate(); err != nil {
		return nil, fmt.Errorf("resolve: %w", err)
	}
	return &Resolver{cfg: cfg, lazy: lazyStreams{inner: cfg.Streams}}, nil
}

// Params are the combat parameters the resolver settles with.
func (r *Resolver) Params() combat.Params { return r.cfg.Combat }

// Deals reports whether a skill row deals damage (coefficient or flat
// value); others resolve no hit.
func Deals(c *skill.Contract) bool { return c.Coefficient != 0 || c.FlatValue != 0 }

// Resolve settles one hit and writes the target's HP and shields.
func (r *Resolver) Resolve(in Input) (Detail, error) {
	if in.Attacker == nil || in.Target == nil || in.Contract == nil {
		return Detail{}, fmt.Errorf("%w: attacker, target and skill contract required", ErrInvalidInput)
	}
	atk, err := r.conditioned(in.Attacker, in.Conditions)
	if err != nil {
		return Detail{}, err
	}
	tgt, err := r.conditioned(in.Target, nil)
	if err != nil {
		return Detail{}, err
	}
	c := in.Contract
	r.lazy.reset(!c.Blockable, r.critForce(!in.NoCrit))
	rngEv := r.rngEvent(in.EventID)
	bonus, _ := attr.StatDamageBonus.Index()
	baseBonus := atk.Values[bonus]
	coef, err := modified(c.Coefficient, &atk, bonus, in.Mods)
	if err != nil {
		return Detail{}, fmt.Errorf("resolve: %s %d→%d: %w", c.SkillID, in.Attacker.ID, in.Target.ID, err)
	}
	hin := combat.HitInput{
		EventID: rngEv, HitSeq: in.HitSeq, Attacker: atk, Target: tgt, TargetAnchors: in.Target.Attrs.Anchors(),
		Skill: c.SkillID, Coefficient: coef, FlatDamage: c.FlatValue, DamageType: c.DamageType,
		Scene: in.Scene, Blockable: c.Blockable, CanCrit: !in.NoCrit, StepBuf: r.steps, RollBuf: r.rolls,
	}
	hit, err := combat.ResolveHit(r.cfg.Combat, hin, &r.lazy)
	if err != nil {
		return Detail{}, fmt.Errorf("resolve: %s %d→%d: %w", c.SkillID, in.Attacker.ID, in.Target.ID, err)
	}
	hin.StepBuf, hin.RollBuf = nil, nil
	r.mods = append(r.mods[:0], in.Mods...)
	d := Detail{EventID: in.EventID, HitSeq: in.HitSeq, Attacker: in.Attacker.ID, Target: in.Target.ID, Skill: c.SkillID,
		DamageType: c.DamageType, Scene: in.Scene, Hit: hit, In: hin, Mods: r.mods, BaseCoefficient: c.Coefficient,
		BaseDamageBonus: baseBonus}
	r.stamp(&d, rngEv)
	return r.apply(d, in.Target, in.TransferBPS)
}

// ErrBadMod: a single-hit modifier with an unknown use.
var ErrBadMod = errors.New("resolve: unknown single-hit modifier use")

// modified applies the single-hit modifiers (combat-and-items.md rule D6)
// to the row coefficient and the attacker's output group, the same way
// the timeline binding does: the FACTOR coefficients multiply into one
// factor (each product floored), the coefficient is multiplied by it
// (floored); DAMAGE_BONUS coefficients add to DAMAGE_BONUS as basis
// points.
func modified(coef num.RatioFP, atk *attr.Snapshot, bonus attr.StatIndex, mods []api.HitModStep) (num.RatioFP, error) {
	if len(mods) == 0 {
		return coef, nil
	}
	factor := num.RatioOne
	for _, m := range mods {
		var err error
		switch m.Use {
		case api.ModFactor, api.ModStacks:
			factor, err = factor.Mul(m.Coefficient, num.Floor)
		case api.ModDamageBonus:
			atk.Values[bonus] += int64(m.Coefficient)
		default:
			err = fmt.Errorf("%w: %d (effect %s)", ErrBadMod, m.Use, m.Effect)
		}
		if err != nil {
			return 0, err
		}
	}
	out, err := coef.Mul(factor, num.Floor)
	if err != nil {
		return 0, fmt.Errorf("resolve: modified coefficient: %w", err)
	}
	return out, nil
}

// TickInput is one tick of a damage-over-time effect on Target: the
// instance (attacker snapshot locked when applied), its source entity and
// skill for the detail, and the tick's RNG_COMBAT seed.
type TickInput struct {
	EventID, HitSeq uint64
	Dot             *combat.DotInstance
	Attacker        entity.ID
	Skill           build.SkillID
	Target          *entity.Entity
	Scene           combat.SceneType
	// TransferBPS is the target's damage sharing, as Input.TransferBPS.
	TransferBPS num.BPS
}

// Tick settles one DOT tick through the same pipeline (combat.DotTick,
// then ApplyDamage) and writes the target's HP and shields.
func (r *Resolver) Tick(in TickInput) (Detail, error) {
	if in.Dot == nil || in.Target == nil {
		return Detail{}, fmt.Errorf("%w: DOT and target required", ErrInvalidInput)
	}
	tgt, err := r.conditioned(in.Target, nil)
	if err != nil {
		return Detail{}, err
	}
	rngEv := r.rngEvent(in.EventID)
	tin := combat.DotTickInput{Target: tgt, TargetAnchors: in.Target.Attrs.Anchors(), Scene: in.Scene, EventID: rngEv, Seq: in.HitSeq}
	streams := r.cfg.Streams
	if r.ctl != (Control{}) {
		r.lazy.reset(true, r.critForce(in.Dot.CanCrit))
		streams = &r.lazy
	}
	hit, err := combat.DotTick(r.cfg.Combat, *in.Dot, tin, streams)
	if err != nil {
		return Detail{}, fmt.Errorf("resolve: DOT %s %d→%d: %w", in.Dot.StatusID, in.Attacker, in.Target.ID, err)
	}
	d := Detail{EventID: in.EventID, HitSeq: in.HitSeq, Attacker: in.Attacker, Target: in.Target.ID, Skill: in.Skill,
		Scene: in.Scene, Hit: hit, Periodic: true, Tick: tin, Dot: *in.Dot}
	r.stamp(&d, rngEv)
	return r.apply(d, in.Target, in.TransferBPS)
}

// TransferInput is damage a protected target's sharing took away
// (Detail.Applied.Transferred), landing on its protector Target.
type TransferInput struct {
	EventID, HitSeq uint64
	Attacker        entity.ID
	Skill           build.SkillID
	Target          *entity.Entity
	Scene           combat.SceneType
	Amount          int64
}

// Transfer lands transferred damage on the protector through the same
// pipeline's tail (combat.TransferHit, then ApplyDamage: shields, HP): no
// draws, no block, never transferred again (02_requirements/04 §6.2). Its
// Detail lives in buffers of its own: the protected target's Detail from
// the last Resolve or Tick stays valid.
func (r *Resolver) Transfer(in TransferInput) (Detail, error) {
	if in.Target == nil {
		return Detail{}, fmt.Errorf("%w: transfer target required", ErrInvalidInput)
	}
	hit := combat.TransferHit(r.cfg.Combat, in.Amount, r.tsteps)
	r.tsteps = hit.Steps
	d := Detail{EventID: in.EventID, HitSeq: in.HitSeq, Attacker: in.Attacker, Target: in.Target.ID, Skill: in.Skill,
		Scene: in.Scene, Hit: hit, Transfer: true}
	r.stamp(&d, r.rngEvent(in.EventID))
	return r.applyInto(d, in.Target, 0, &r.tbuf)
}

// apply lands d.Hit on target (shields first, then HP) and completes d.
func (r *Resolver) apply(d Detail, target *entity.Entity, transfer num.BPS) (Detail, error) {
	r.steps, r.rolls = d.Hit.Steps, d.Hit.Rolls
	return r.applyInto(d, target, transfer, &r.buf)
}

// applyInto runs the pipeline's tail on target with the applied steps in
// buf.
func (r *Resolver) applyInto(d Detail, target *entity.Entity, transfer num.BPS, buf *combat.ApplyBuf) (Detail, error) {
	t := &target.Combat
	app, err := combat.ApplyDamageInto(r.cfg.Combat, d.Hit, combat.TargetState{HP: t.HP, Shields: t.Shields, TransferBPS: transfer}, buf)
	if err != nil {
		return Detail{}, fmt.Errorf("resolve: %s %d→%d: %w", d.Skill, d.Attacker, d.Target, err)
	}
	t.HP = app.Target.HP
	t.Shields = append(t.Shields[:0], app.Target.Shields...)
	var shield int64
	for _, s := range t.Shields {
		shield += s.Remaining
	}
	d.Applied, d.HPAfter, d.ShieldAfter = app, t.HP, shield
	return d, nil
}

// conditioned folds e's conditional sources whose tags hold (conds) in for
// this settlement (rule A4); a panel without conditional sources is used
// as it is.
func (r *Resolver) conditioned(e *entity.Entity, conds []attr.ConditionTag) (attr.Snapshot, error) {
	if len(e.Stats.Conditional) == 0 {
		return e.Stats, nil
	}
	s, err := attr.ApplyConditions(r.cfg.Attr, e.Stats, attr.Context{PanelVersion: e.Stats.PanelVersion, Anchors: e.Attrs.Anchors(),
		Conditions: conds})
	if err != nil {
		return attr.Snapshot{}, fmt.Errorf("resolve: entity %d conditions: %w", e.ID, err)
	}
	return s, nil
}
