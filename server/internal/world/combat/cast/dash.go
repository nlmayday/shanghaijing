package cast

import (
	"math"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"google.golang.org/protobuf/proto"
)

// BodyRadius is e's body radius in millimetres (DEC-2026-141③):
// WORLD-RUNTIME-V1 world_runtime.body_radius_m for players,
// body_radius_monster_m for monsters and dummies (placeholders, ISS-169).
func (b *Book) BodyRadius(e *entity.Entity) int64 {
	if e.Kind == entity.Player {
		return int64(b.runtime.BodyRadius)
	}
	return int64(b.runtime.BodyRadiusMonster)
}

// dashStep is the walk-back granularity of a landing search along the
// dash line (engineering constant, not a gameplay number).
const dashStep = 100

// Movement rules the kernel displaces with (skills.movement_rule).
const (
	MovementDash         = "DASH"
	MovementDashToTarget = "DASH_TO_TARGET"
)

// Ground is the terrain a displacement skill moves its caster on; the
// scene implements it. A World without it moves casters without terrain
// checks.
type Ground interface {
	Standable(p geom.Pt) bool
	SegmentBlocked(a, b geom.Pt) bool
	Place(e *entity.Entity, p geom.Pt)
}

// DashLimit is a skill's displacement within the single (or authorised
// finisher) displacement limit (05 §10.3).
func (m *Machine) DashLimit(k skill.Contract) int64 {
	sp := m.book.skill
	limit := sp.MaxDisplacement
	if k.LongDisplacement {
		limit = sp.FinisherDisplacement
	}
	if k.Displacement > 0 && (limit <= 0 || k.Displacement < limit) {
		limit = k.Displacement
	}
	return int64(limit)
}

// landing is where e lands casting a displacement skill now
// (DEC-2026-140②), and false for any other skill. DASH goes toward the
// ground point or along facing, at most DashLimit; DASH_TO_TARGET to one
// body radius in front of the target on e's side. Both stop one body
// radius in front of the first enemy on the path (DEC-2026-141①), and the
// terrain decides the end by Land (SEC-003 as DEC-2026-141② restates
// it). The predicted
// landing the warning is drawn at (terrain false) is the nominal one,
// before walls and pits (DEC-2026-140②: 预警按预计落点、判定按实际落点).
func (m *Machine) landing(w World, e *entity.Entity, c *entity.Casting, terrain bool) (geom.Pt, bool) {
	p, _, ok := m.landingStop(w, e, c, terrain)
	return p, ok
}

// landingStop is landing and the enemy that stopped the dash: the first
// enemy on the path when the dash reached the point in front of it, 0
// when no enemy was on the path or the terrain stopped it short
// (DEC-2026-143: a directional single-target dash hits that enemy).
func (m *Machine) landingStop(w World, e *entity.Entity, c *entity.Casting, terrain bool) (geom.Pt, entity.ID, bool) {
	from := e.Move.Pos()
	var goal geom.Pt
	switch m.movementOf(c) {
	case MovementDash:
		goal = from
		if aimKinds[c.Contract.TargetRule] == pb.SkillAimKind_SKILL_AIM_KIND_GROUND {
			goal = toward(from, c.Point, m.DashLimit(c.Contract))
		} else {
			goal = along(from, c.Facing, m.DashLimit(c.Contract))
		}
	case MovementDashToTarget:
		t, ok := w.Entity(c.Target)
		if !ok {
			return from, 0, true
		}
		goal = toward(from, front(t.Move.Pos(), from, m.book.BodyRadius(t)), m.DashLimit(c.Contract))
	default:
		return from, 0, false
	}
	goal, stop := m.firstEnemy(w, e, from, goal)
	g, ok := w.(Ground)
	if !ok || !terrain {
		return goal, stop, true
	}
	land := Land(g, from, goal)
	if land != goal {
		stop = 0 // the terrain stopped the dash, not the enemy
	}
	return land, stop, true
}

// Land is where a displacement from→goal ends on g (SEC-003 as
// DEC-2026-141② restates it): goal when the line is clear and goal
// standable; otherwise the point nearest goal on the line that is
// standable with a clear line from from (a wall stops it at the last
// standable point before it, an unstandable end walks back); from when
// there is none.
func Land(g Ground, from, goal geom.Pt) geom.Pt {
	if goal == from || !g.SegmentBlocked(from, goal) && g.Standable(goal) {
		return goal
	}
	return walkBack(g, from, goal)
}

// firstEnemy cuts a dash from→goal at the first enemy whose body the path
// touches: one body radius in front of it on the dasher's side, as
// 追魂剑's landing (DEC-2026-141①). First is nearest to from (then entity
// ID). It returns the cut goal and that enemy (goal and 0 without one).
func (m *Machine) firstEnemy(w World, e *entity.Entity, from, goal geom.Pt) (geom.Pt, entity.ID) {
	var best *entity.Entity
	var bestD int64
	for _, o := range w.All() {
		if !hit.Hostile(e, o) {
			continue
		}
		p, r := o.Move.Pos(), m.book.BodyRadius(o)
		if geom.Dot(geom.Sub(p, from), geom.Sub(goal, from)) <= 0 || geom.SegDistAtLeast(p, from, goal, r) {
			continue // behind the dasher, or clear of the path
		}
		if d := geom.Dist2(from, p); best == nil || d < bestD {
			best, bestD = o, d
		}
	}
	if best == nil {
		return goal, 0
	}
	return front(best.Move.Pos(), from, m.book.BodyRadius(best)), best.ID
}

func (m *Machine) movementOf(c *entity.Casting) string {
	if en, ok := m.book.Entry(c.Skill); ok {
		return en.Movement
	}
	return ""
}

// walkBack is the point nearest goal on the line from→goal that is
// standable with a clear line from from, in dashStep steps; from without
// one.
func walkBack(g Ground, from, goal geom.Pt) geom.Pt {
	n := isqrt(geom.Dist2(from, goal))
	for d := n - dashStep; d > 0; d -= dashStep {
		p := geom.Pt{X: from.X + (goal.X-from.X)*d/n, Y: from.Y + (goal.Y-from.Y)*d/n}
		if !g.SegmentBlocked(from, p) && g.Standable(p) {
			return p
		}
	}
	return from
}

// dashCommit moves a displacement skill's caster at the commit point and
// sets the shape the commit judges with: the warning, re-placed at the
// actual landing when it was drawn at a predicted one the caster did not
// reach (DEC-2026-140②).
func (m *Machine) dashCommit(w World, e *entity.Entity) {
	c := &e.Cast
	if !c.Dash {
		return
	}
	to, stop, _ := m.landingStop(w, e, c, true)
	c.DashStop = stop
	if g, ok := w.(Ground); ok && to != e.Move.Pos() {
		g.Place(e, to)
	}
	if c.Warning == nil || to == c.Landing || ptOf(c.Warning.GetOrigin()) != c.Landing {
		return
	}
	j := proto.Clone(c.Warning).(*pb.WarningShape)
	j.Origin = &pb.Vec2{XMm: int32(to.X), YMm: int32(to.Y)}
	c.Judged = j
}

// judged is the shape the commit judges hits with.
func judged(c *entity.Casting) *pb.WarningShape {
	if c.Judged != nil {
		return c.Judged
	}
	return c.Warning
}

func ptOf(v *pb.Vec2) geom.Pt { return geom.Pt{X: int64(v.GetXMm()), Y: int64(v.GetYMm())} }

// toward is the point at most limit from a toward b (b itself when
// nearer; limit ≤ 0: b).
func toward(a, b geom.Pt, limit int64) geom.Pt {
	d2 := geom.Dist2(a, b)
	if limit <= 0 || d2 <= limit*limit {
		return b
	}
	n := isqrt(d2)
	return geom.Pt{X: a.X + (b.X-a.X)*limit/n, Y: a.Y + (b.Y-a.Y)*limit/n}
}

// along is the point dist from a along facing (millidegrees), each axis
// rounded to the millimetre.
func along(a geom.Pt, facing uint32, dist int64) geom.Pt {
	s, c := math.Sincos(float64(facing) / 1000 * math.Pi / 180)
	return geom.Pt{X: a.X + int64(math.Round(c*float64(dist))), Y: a.Y + int64(math.Round(s*float64(dist)))}
}

// front is the point r from t toward from (t's side facing from); from
// itself when it is already that close.
func front(t, from geom.Pt, r int64) geom.Pt {
	d2 := geom.Dist2(t, from)
	if d2 <= r*r {
		return from
	}
	n := isqrt(d2)
	return geom.Pt{X: t.X + (from.X-t.X)*r/n, Y: t.Y + (from.Y-t.Y)*r/n}
}

// isqrt is floor(sqrt(v)) for v ≥ 0.
func isqrt(v int64) int64 {
	r := int64(math.Sqrt(float64(v)))
	for r*r > v {
		r--
	}
	for (r+1)*(r+1) <= v {
		r++
	}
	return r
}
