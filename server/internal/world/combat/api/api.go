// Package api is the content interface of the combat kernel (P1-S06;
// docs/architecture/combat-and-items.md §5–§7). Behaviour modules in
// server/internal/content implement SkillBehavior or EffectHandler and act
// on the world only through Context. The package imports nothing from the
// world loop, so content never sees the loop's internal types.
//
// What a module can and cannot do follows the kernel rules:
//
//   - D1: every damage, heal and shield goes through Context, which runs the
//     single pipeline (rules/combat ResolveHit → ApplyDamage, ResolveShield).
//   - D2: every settlement returns its step-by-step detail (Report); the
//     same detail feeds the combat log, the test range and telemetry.
//   - D3: a module affects settlement only by (1) attribute sources, from
//     EffectHandler.Sources or configured effects, (2) the fixed trigger
//     timings below, (3) statuses and tags. Settlement specs name the
//     configuration row to settle (SettleRef), never a number, and reports
//     are copies: changing them changes nothing.
//
// Numbers live in data/config. Modules read the rows they need through
// Context.Skill and Context.Effect and contain no gameplay numbers.
//
// Context, Cast and the instances passed to hooks are valid only during the
// call; modules must not retain them. Hooks run inside the map loop: they
// must not block, start goroutines, or keep mutable package state.
package api

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// EntityID is a world entity (characters, monsters, dummies) within one map
// instance, as on the wire (EntityRef.entity_id).
type EntityID uint64

// SkillID is a skills row ID.
type SkillID = build.SkillID

// EffectID is an effects row ID (06_data/04 §5.8).
type EffectID string

// StatusID is a status row ID.
type StatusID string

// BehaviorID is skills.behavior_id: the registry key of a SkillBehavior.
// Empty means the generic behaviour.
type BehaviorID string

// HandlerID is effects.handler_id: the registry key of an EffectHandler.
// Empty means the generic handler (DEC-2026-055).
type HandlerID string

// Tag is a state label the kernel reads at fixed checkpoints (super armour,
// untargetable, in combat, ...). Values come from configuration.
type Tag string

// ZoneID is a ground zone spawned through Context.SpawnZone.
type ZoneID uint64

// Vec2 is a map position in millimetres from the south-west corner.
type Vec2 struct {
	X, Y num.Millimetres
}

// Facing is a direction in millidegrees in [0, 360000), counter-clockwise
// from +X (east), as Direction.angle_mdeg on the wire.
type Facing uint32
