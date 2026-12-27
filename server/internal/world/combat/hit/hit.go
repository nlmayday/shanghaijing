// Package hit is the runtime's hit geometry and target legality (P1-A10;
// 05 §4.4 the first two steps "目标/阵营/无敌合法性 → 几何命中"): the warning
// shape fixed at a cast's start, the very same shape judged at its commit
// with rules/combat.Shape, and the target choice in a stable order
// (distance, then entity ID). Every function runs on the map loop.
package hit

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// mdegPerDeg converts the configuration's degrees to millidegrees.
const mdegPerDeg = 1000

// Hostile reports whether a may attack b: b is alive and another entity,
// and the two are enemies. Players attack monsters and dummies, monsters
// attack players; player against player is never attackable in P1–P3 (the
// hostility step stays, A 线共同约定), monsters do not attack monsters.
// Service NPCs and boss phantoms are nobody's enemy and attack nobody
// (P2-A17, P2-A11). A personal quest unit fights its owner only
// (entity.Apart, P2-A20).
func Hostile(a, b *entity.Entity) bool { return b.Alive && Enemies(a, b) }

// Enemies is the relation behind Hostile without the life check: a and b
// are other entities on opposing sides (P2-C12: the stance a viewer sees
// does not flip while either is dead).
func Enemies(a, b *entity.Entity) bool {
	if a == b || a.ID == b.ID || inert(a) || inert(b) || entity.Apart(a, b) {
		return false
	}
	switch {
	case a.Kind == entity.Player && b.Kind == entity.Player:
		return false
	case a.Kind == entity.Player, b.Kind == entity.Player:
		return true
	}
	return false
}

// Friendly reports whether b is a's ally, the target of a heal area or an
// ally-target skill: FriendlyBy under Hostile (ISS-328③, ISS-352).
func Friendly(a, b *entity.Entity) bool { return FriendlyBy(Hostile, a, b) }

// FriendlyBy is Friendly under relation hostile: a itself always;
// otherwise only an entity of its own kind (players for a player, monsters
// for a monster) that it cannot currently attack. Until P4's relation matrix
// (attack modes, red name, guild) lands in Hostile no player is hostile to
// another, so a player is every player's ally; from then on a player
// hostile to a is never its ally. A personal quest unit is nobody's ally
// but its own (entity.Apart, P2-A20).
func FriendlyBy(hostile func(a, b *entity.Entity) bool, a, b *entity.Entity) bool {
	if a.ID == b.ID {
		return true
	}
	if entity.Apart(a, b) {
		return false
	}
	switch a.Kind {
	case entity.Player, entity.Monster:
		return b.Kind == a.Kind && !hostile(a, b)
	}
	return false
}

// inert: an entity that never fights (service NPC, boss phantom).
func inert(e *entity.Entity) bool {
	return e.Kind == entity.NPC || e.Kind == entity.Phantom || e.Kind == entity.Waystone
}

// Warning is the warning shape of a cast starting now (CastStarted.warning,
// P1-A10): kind and sizes from the contract, origin and facing from the
// caster, its target or its ground point, cue from telegraph_asset. Nil for
// a skill without a hit area (shape NONE).
func Warning(k skill.Contract, cue string, caster geom.Pt, facing uint32, target *entity.Entity, point geom.Pt, aim pb.SkillAimKind) *pb.WarningShape {
	kind, ok := pb.ShapeKind_value["SHAPE_KIND_"+k.Shape]
	if !ok || pb.ShapeKind(kind) == pb.ShapeKind_SHAPE_KIND_NONE {
		return nil
	}
	w := &pb.WarningShape{Kind: pb.ShapeKind(kind), Origin: vec(caster), Facing: &pb.Direction{AngleMdeg: facing}, CueId: cue}
	switch w.Kind {
	case pb.ShapeKind_SHAPE_KIND_SINGLE:
		w.RadiusMm = uint32(k.Range)
		if target != nil {
			w.TargetEntityId = uint64(target.ID)
		}
	case pb.ShapeKind_SHAPE_KIND_CIRCLE:
		w.RadiusMm = uint32(k.Radius)
		switch {
		case aim == pb.SkillAimKind_SKILL_AIM_KIND_GROUND:
			w.Origin = vec(point)
		case target != nil:
			w.Origin = vec(target.Move.Pos())
		}
	case pb.ShapeKind_SHAPE_KIND_SECTOR:
		w.RadiusMm, w.AngleMdeg = uint32(k.Radius), uint32(k.AngleDeg)*mdegPerDeg
	case pb.ShapeKind_SHAPE_KIND_RECT:
		w.LengthMm, w.WidthMm = uint32(k.Length), uint32(k.Width)
	}
	return w
}

// Marker is the ring a monster's skill without a hit shape (NONE) shows
// while it winds up: a circle of radius mm centred on the caster, cue from
// telegraph_asset. It is drawn only; the commit never judges with it. Nil
// when the skill has a hit shape (Warning covers it), no windup, no cue or
// no radius (radius is 0 for every player and soul skill).
func Marker(k skill.Contract, cue string, radius num.Millimetres, caster geom.Pt, facing uint32) *pb.WarningShape {
	if k.Shape != "NONE" || k.Windup <= 0 || cue == "" || radius <= 0 {
		return nil
	}
	return &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_CIRCLE, Origin: vec(caster),
		Facing: &pb.Direction{AngleMdeg: facing}, RadiusMm: uint32(radius), CueId: cue}
}

func vec(p geom.Pt) *pb.Vec2 { return &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)} }

// ShapeOf is the rules shape of a warning: the commit judges hits with
// exactly what the warning showed.
func ShapeOf(w *pb.WarningShape) combat.Shape {
	if w == nil {
		return combat.Shape{}
	}
	kind := ""
	switch w.Kind {
	case pb.ShapeKind_SHAPE_KIND_SINGLE:
		kind = combat.ShapeSingle
	case pb.ShapeKind_SHAPE_KIND_CIRCLE:
		kind = combat.ShapeCircle
	case pb.ShapeKind_SHAPE_KIND_SECTOR:
		kind = combat.ShapeSector
	case pb.ShapeKind_SHAPE_KIND_RECT:
		kind = combat.ShapeRect
	}
	return combat.Shape{Kind: kind, Origin: geom.Pt{X: int64(w.GetOrigin().GetXMm()), Y: int64(w.GetOrigin().GetYMm())},
		Facing: w.GetFacing().GetAngleMdeg(), Radius: int64(w.RadiusMm), Length: int64(w.LengthMm), Width: int64(w.WidthMm), AngleMdeg: w.AngleMdeg}
}

// Cand is a legal target candidate and its authoritative position.
type Cand struct {
	ID  entity.ID
	Pos geom.Pt
}

// Select appends to buf the candidates inside s, nearest to its origin
// first and then by entity ID, at most limit (0 = no limit), and returns
// it. A single-target shape takes only target. buf is reused: no
// allocation once it has grown.
func Select(s combat.Shape, target entity.ID, cands []Cand, limit int, buf []Cand) []Cand {
	buf = buf[:0]
	for _, c := range cands {
		if s.Kind == combat.ShapeSingle && c.ID != target {
			continue
		}
		if !s.Contains(c.Pos) {
			continue
		}
		buf = append(buf, c)
		for i := len(buf) - 1; i > 0 && before(s.Origin, buf[i], buf[i-1]); i-- {
			buf[i], buf[i-1] = buf[i-1], buf[i]
		}
	}
	if limit > 0 && len(buf) > limit {
		buf = buf[:limit]
	}
	return buf
}

func before(o geom.Pt, a, b Cand) bool {
	da, db := geom.Dist2(o, a.Pos), geom.Dist2(o, b.Pos)
	if da != db {
		return da < db
	}
	return a.ID < b.ID
}
