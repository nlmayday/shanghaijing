package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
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

// Movement rules the kernel displaces with (skills.movement_rule). The
// landing geometry (Land, the dash points, the path test) and DashLimit are
// rules/combat's and rules/skill's, shared with the timeline kernel
// (P1-A21: one rule, one implementation).
const (
	MovementDash         = skill.MovementDash
	MovementDashToTarget = skill.MovementDashToTarget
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
	return int64(skill.DashLimit(m.book.skill, k))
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
	return combat.Land(g, from, goal)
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
		if !combat.OnPath(from, goal, p, r) {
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

// dashPlan is a displacement settled for its cast's commit this tick.
type dashPlan struct {
	root uint64 // the cast it was settled for
	to   geom.Pt
	stop entity.ID
}

// PlanDashes settles, before a tick steps its casts, the displacements
// that commit at now (ISS-177, DEC-2026-154①): each lands where it would
// from the positions before any of them moved, and conflicting landings
// are settled by combat.SettleDashes (the longer first, then the order
// drawn from each cast's root event), not by the entity order the tick
// steps them in. A lone displacement is left to its commit as before; so
// is a cast started and committed within the tick.
func (m *Machine) PlanDashes(w World, now num.Millis) {
	clear(m.plans)
	m.dashes, m.dashers, m.stops = m.dashes[:0], m.dashers[:0], m.stops[:0]
	for _, e := range w.All() {
		c := &e.Cast
		if !e.Alive || !c.Active || !c.Dash || !skill.StepCast(c.Contract, c.State, now).Commit {
			continue
		}
		to, stop, _ := m.landingStop(w, e, c, true)
		key := contract.PlatformStreams{}.Combat(c.Root, uint64(now), combat.DashOrderTag).Uint64()
		m.dashes = append(m.dashes, combat.Dash{From: e.Move.Pos(), To: to, Key: key})
		m.dashers, m.stops = append(m.dashers, e), append(m.stops, stop)
	}
	if len(m.dashes) < 2 {
		return
	}
	var ground combat.Ground // nil without terrain
	if g, ok := w.(Ground); ok {
		ground = g
	}
	lands := combat.SettleDashes(m.dashes, m.apart, ground)
	if m.plans == nil {
		m.plans = map[entity.ID]dashPlan{}
	}
	for i, e := range m.dashers {
		p := dashPlan{root: e.Cast.Root, to: lands[i], stop: m.stops[i]}
		if lands[i] != m.dashes[i].To {
			p.stop = 0 // a simultaneous dash stopped it short
		}
		m.plans[e.ID] = p
	}
}

// apart is the clearance between the paths of two of the tick's dashers:
// the larger body radius when either is hostile to the other, 0 otherwise
// (they pass through each other).
func (m *Machine) apart(i, j int) int64 {
	a, b := m.dashers[i], m.dashers[j]
	if !hit.Hostile(a, b) && !hit.Hostile(b, a) {
		return 0
	}
	return max(m.book.BodyRadius(a), m.book.BodyRadius(b))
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
	var to geom.Pt
	var stop entity.ID
	if p, ok := m.plans[e.ID]; ok && p.root == c.Root {
		to, stop = p.to, p.stop // settled with the tick's other displacements
		delete(m.plans, e.ID)
	} else {
		to, stop, _ = m.landingStop(w, e, c, true)
	}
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

func toward(a, b geom.Pt, limit int64) geom.Pt { return combat.Toward(a, b, limit) }

func along(a geom.Pt, facing uint32, dist int64) geom.Pt { return combat.Along(a, facing, dist) }

func front(t, from geom.Pt, r int64) geom.Pt { return combat.Front(t, from, r) }
