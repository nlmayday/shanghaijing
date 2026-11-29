package api

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ShapeKind is a hit geometry (skills.shape; 06_data/04 §5.3).
type ShapeKind string

// Shape kinds (draft codes, ISS-090).
const (
	ShapeNone   ShapeKind = "NONE"
	ShapeSingle ShapeKind = "SINGLE"
	ShapeCircle ShapeKind = "CIRCLE"
	ShapeSector ShapeKind = "SECTOR"
)

// Shape is a placed geometry: kind and size from configuration, origin and
// facing from the cast. AngleMdeg is the full sector angle.
type Shape struct {
	Kind      ShapeKind
	Origin    Vec2
	Facing    Facing
	Radius    num.Millimetres
	Length    num.Millimetres
	Width     num.Millimetres
	AngleMdeg uint32
}

// Side selects which entities a query returns relative to Context.Self.
type Side uint8

// Sides. P1 has no player-versus-player damage: the kernel decides which
// entities count as enemies (P1 scope).
const (
	SideEnemy Side = iota + 1
	SideAlly
	SideSelf
)

// TargetQuery asks the kernel for entities inside a shape.
type TargetQuery struct {
	Shape       Shape
	Side        Side
	Max         int  // 0: no limit beyond the shape
	LineOfSight bool // skills.line_of_sight
	Exclude     EntityID
}

// SkillDef is the read-only view of one skills row a module needs. It
// carries references, not formulas: settling a row goes through Context.
type SkillDef struct {
	ID          SkillID
	Behavior    BehaviorID
	CastType    string
	TargetRule  string
	Range       num.Millimetres
	Shape       Shape // Origin and Facing zero; the kernel places it
	MaxTargets  int
	LineOfSight bool
	// Movement is skills.movement_rule; Displacement its distance.
	Movement     string
	Displacement num.Millimetres
	ApplyEffects []EffectID
	HitCount     int
	FxKeys       FxKeys
}

// FxKeys are the presentation keys of a skill (06_data/04 §5.3 表现组);
// the client looks modules up by them (web/src/world/fx).
type FxKeys struct {
	Telegraph string
	Cast      string
	Impact    string
	VFX       string
	Audio     string
}

// EffectDef is the read-only view of one effects row (06_data/04 §5.8).
// Flat and Coefficient are what a handler interprets for its mechanism
// (layer thresholds, hit counts, ratios: 06_data/04 §5.3 DEC-2026-082).
type EffectDef struct {
	ID           EffectID
	Kind         string // DAMAGE|HEAL|SHIELD|STAT|TAG|TRANSFER
	Status       StatusID
	Handler      HandlerID
	Duration     num.Millis
	TickInterval num.Millis
	Coefficient  num.RatioFP
	Flat         int64
	CanCrit      bool
}
