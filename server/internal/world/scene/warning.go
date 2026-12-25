package scene

import (
	"errors"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Ground warnings (P2-S07d, ISS-332①; AGENTS.md §4 可见预警): a damage area
// no cast announced (a variant affix's extra hit or death area, later boss
// mechanics) must warn first. A cast's areas are announced by its
// CastStarted warning; every other damage area goes through startArea with
// a GroundWarning or is refused (ErrUnwarnedArea), so there is no path that
// lands unannounced damage. A warned area's first tick lands exactly at
// lands_at = spawn + Lead (its schedule starts one interval before), and
// the players who can see the area's origin (within the view's leave
// radius; every player when views are off) get a read-only GroundWarning
// on the spawn tick. Late viewers get none: the warnings last about a
// second, far less than walking into view and then into the area takes.

// ErrUnwarnedArea refuses a damage area without a cast or a valid ground
// warning, and a warning on an area that is not a damage area.
var ErrUnwarnedArea = errors.New("scene: a damage area outside a cast needs a ground warning")

// GroundWarning is the warning of an area spawned outside a cast: why
// (never UNSPECIFIED), how long before the first damage tick (> 0, from
// configuration) and the telegraph asset (empty: the default).
type GroundWarning struct {
	Reason pb.GroundWarningReason
	Lead   num.Millis
	Cue    string
}

// areaStart checks spec's warning and returns when the area's tick
// schedule starts: now, or one interval before lands_at when warned.
func (s *Scene) areaStart(t zone.Tick, d *cast.EffectDef, k areaKind, spec AreaSpec, fr *frame) (num.Millis, error) {
	w := spec.Warning
	if w == nil {
		if k == areaDamage && fr == nil && !s.knownSkill(spec.Skill) {
			return 0, fmt.Errorf("%w: area %s", ErrUnwarnedArea, d.ID)
		}
		return t.At, nil
	}
	if k != areaDamage || w.Lead <= 0 || w.Reason == pb.GroundWarningReason_GROUND_WARNING_REASON_UNSPECIFIED {
		return 0, fmt.Errorf("%w: area %s warning %+v", ErrUnwarnedArea, d.ID, *w)
	}
	return t.At + w.Lead - d.Interval, nil
}

// knownSkill reports a skill of the book: an area carrying it belongs to
// that skill's cast, which warned through CastStarted.
func (s *Scene) knownSkill(id api.SkillID) bool {
	if id == "" {
		return false
	}
	_, ok := s.cfg.Skills.Book().Entry(id)
	return ok
}

// warnGround sends area id's warning, spawned by e on this tick, to every
// player who can see its origin.
func (s *Scene) warnGround(t zone.Tick, e *entity.Entity, id uint64, spec AreaSpec) {
	w := spec.Warning
	msg := &pb.WorldEvent{Event: &pb.WorldEvent_GroundWarning{GroundWarning: &pb.GroundWarning{
		WarningId: id, Shape: warningShapeOf(spec.Shape, w.Cue), SourceEntityId: uint64(e.ID), Reason: w.Reason,
		StartsAtUnixMs: int64(t.At), LandsAtUnixMs: int64(t.At + w.Lead)}}}
	r := s.cfg.AOI.Leave
	for _, p := range s.ents.All() {
		if p.Kind != entity.Player {
			continue
		}
		if s.views != nil && geom.Dist2(p.Move.Pos(), spec.Shape.Origin) > r*r {
			continue
		}
		s.Emit(t, wsync.Event{Subject: p.ID, Private: true, Msg: msg})
	}
}

// warningShapeOf is the wire form of a placed shape (hit.ShapeOf reversed).
func warningShapeOf(sh combat.Shape, cue string) *pb.WarningShape {
	kind := pb.ShapeKind_SHAPE_KIND_UNSPECIFIED
	switch sh.Kind {
	case combat.ShapeSingle:
		kind = pb.ShapeKind_SHAPE_KIND_SINGLE
	case combat.ShapeCircle:
		kind = pb.ShapeKind_SHAPE_KIND_CIRCLE
	case combat.ShapeSector:
		kind = pb.ShapeKind_SHAPE_KIND_SECTOR
	case combat.ShapeRect:
		kind = pb.ShapeKind_SHAPE_KIND_RECT
	}
	return &pb.WarningShape{Kind: kind, Origin: &pb.Vec2{XMm: int32(sh.Origin.X), YMm: int32(sh.Origin.Y)},
		Facing: &pb.Direction{AngleMdeg: sh.Facing}, RadiusMm: uint32(sh.Radius), LengthMm: uint32(sh.Length),
		WidthMm: uint32(sh.Width), AngleMdeg: sh.AngleMdeg, CueId: cue}
}
