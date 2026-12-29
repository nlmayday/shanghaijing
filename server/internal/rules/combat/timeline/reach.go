package timeline

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// Cast geometry with Space (P1-A21), the timeline side of P1-A10's hit
// judgement: a skill casts only with its target within its cast distance
// (and in sight when it needs line of sight); the hit area is fixed when
// the cast starts and judged at the commit point against the positions
// then, with rules/combat.Shape.Contains (the runtime's one function).
// Targets that were inside at the start and have left by the commit count
// one effective dodge each. Displacement skills move the caster at the
// commit point first and judge at the landing (DEC-2026-140②, 141, 143).

// Target rules that aim at an enemy, a direction or a point, or around the
// caster; the others (self, ally) keep the P0 targeting.
var geometricRules = map[string]bool{"ENEMY": true, "DIRECTION": true, "GROUND_POINT": true, "SELF_AREA": true}

// aim is a cast's hit area, fixed when it starts.
type aim struct {
	target *unit        // the target the cast was aimed at
	point  geom.Pt      // that target's position then (direction, ground point)
	shape  combat.Shape // the warned area
	warned []*unit      // enemies inside it at the start (dodge candidates)
}

// Geometric reports whether c is judged by geometry with Space.
func Geometric(c skill.Contract) bool {
	return geometricRules[c.TargetRule] && c.Shape != "" && c.Shape != "NONE"
}

// CastRange is the distance within which c may be cast: range_m, else the
// size of a caster-centred area; 0 is not limited (ISS-163, ISS-174).
func CastRange(c skill.Contract) int64 {
	switch {
	case c.Range > 0:
		return int64(c.Range)
	case c.Shape == combat.ShapeCircle || c.Shape == combat.ShapeSector:
		return int64(c.Radius)
	case c.Shape == combat.ShapeRect:
		return int64(c.Length)
	}
	return 0
}

func within(a, b geom.Pt, r int64) bool { return r <= 0 || geom.Dist2(a, b) <= r*r }

// castable reports whether u may cast c at tgt now (always without Space or
// for a non-geometric skill).
func (r *runState) castable(u *unit, c skill.Contract, tgt *unit) bool {
	if r.sp == nil || !Geometric(c) {
		return true
	}
	if tgt == nil || !within(u.pos, tgt.pos, CastRange(c)) {
		return false
	}
	return !c.LineOfSight || !r.sp.sightBlocked(u.pos, tgt.pos)
}

// aimAt fixes a starting cast's hit area (Space, geometric skills): the
// caster turns to its target; a single target within the cast distance of
// the caster, a circle on the ground point, the target or the caster, a
// sector or rectangle from the caster along its facing.
func (r *runState) aimAt(u *unit, cs *cast) {
	c, tgt := cs.c, r.target(u)
	if r.sp == nil || !Geometric(c) || tgt == nil {
		return
	}
	u.facing = combat.FacingTo(u.pos, tgt.pos)
	a := &aim{target: tgt, point: tgt.pos, shape: AimArea(c, u.pos, tgt.pos)}
	cs.aim = a
	if c.CommitAt > 0 && c.Movement == "" {
		for _, o := range r.units {
			if r.inArea(u, a, o) {
				a.warned = append(a.warned, o)
			}
		}
	}
}

// AimArea is the area a cast of c from caster at target is fixed with when
// it starts: a single target within the cast distance of the caster, a
// circle on the target (on the caster for SELF_AREA), a sector or
// rectangle from the caster toward the target.
func AimArea(c skill.Contract, caster, target geom.Pt) combat.Shape {
	s := combat.Shape{Kind: c.Shape, Origin: caster, Facing: combat.FacingTo(caster, target)}
	switch c.Shape {
	case combat.ShapeSingle:
		s.Radius = CastRange(c)
	case combat.ShapeCircle:
		s.Radius = int64(c.Radius)
		if c.TargetRule != "SELF_AREA" {
			s.Origin = target
		}
	case combat.ShapeSector:
		s.Radius, s.AngleMdeg = int64(c.Radius), uint32(c.AngleDeg)*1000
	case combat.ShapeRect:
		s.Length, s.Width = int64(c.Length), int64(c.Width)
	}
	return s
}

// contains is Shape.Contains with an unknown size (0) not limited.
func contains(s combat.Shape, p geom.Pt) bool {
	switch {
	case s.Kind == combat.ShapeCircle && s.Radius <= 0, s.Kind == combat.ShapeSector && s.Radius <= 0:
		return true
	case s.Kind == combat.ShapeRect && (s.Length <= 0 || s.Width <= 0):
		return true
	}
	return s.Contains(p)
}

// inArea reports whether o is a living enemy of u inside a's area (only
// the aimed target for a single-target skill).
func (r *runState) inArea(u *unit, a *aim, o *unit) bool {
	if o.dead || o.c.Side == u.c.Side || (a.shape.Kind == combat.ShapeSingle && o != a.target) {
		return false
	}
	return contains(a.shape, o.pos)
}

// hitTargets lists the enemies a cast hits at its commit point: the P0
// targets without Space or for a non-geometric skill; otherwise, after the
// displacement of a dash, the living enemies in the area (in sight of its
// origin for a line-of-sight skill), nearest first then in ID order, up to
// the P0 limit. Enemies warned at the start that have left the area emit
// a dodge.
func (r *runState) hitTargets(u *unit, cs *cast, t num.Millis) []*unit {
	if r.sp == nil || cs.aim == nil {
		return r.targets(u, cs.c)
	}
	a, c := cs.aim, cs.c
	var stop *unit
	if c.Movement != "" {
		stop = r.dash(u, cs, t)
	}
	var out []*unit
	for _, o := range r.units {
		if r.inArea(u, a, o) && (!c.LineOfSight || !r.sp.sightBlocked(a.shape.Origin, o.pos)) {
			out = append(out, o)
		}
	}
	if c.Movement != "" && c.TargetRule == "DIRECTION" && c.Shape == combat.ShapeSingle {
		out = out[:0] // DEC-2026-143: the enemy that stopped the dash, or none
		if stop != nil {
			out = append(out, stop)
		}
	}
	for _, o := range a.warned {
		if !o.dead && !contains(a.shape, o.pos) {
			r.emit(Event{At: t, Kind: EventDodge, Source: o.c.ID, Target: u.c.ID, Skill: c.SkillID})
		}
	}
	slices.SortStableFunc(out, func(x, y *unit) int {
		return cmpInt(geom.Dist2(a.shape.Origin, x.pos), geom.Dist2(a.shape.Origin, y.pos))
	})
	return out[:min(len(out), r.limit(c))]
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// limit is the P0 target count of c (targets).
func (r *runState) limit(c skill.Contract) int {
	limit := 1
	if area(c.Shape) {
		limit = len(r.units)
		if c.MaxTargets > 0 {
			limit = c.MaxTargets
		}
	}
	if c.MaxTargets > 1 {
		limit = c.MaxTargets
	}
	return limit
}

// dash records a displacement skill's settled displacement at the commit
// point and re-places the area at the landing; it returns the enemy that
// stopped the dash (nil when none did, or terrain or a simultaneous dash
// stopped it short). The caster moves after every commit of the step has
// judged (landDashes, ISS-177).
func (r *runState) dash(u *unit, cs *cast, t num.Millis) *unit {
	p, a := cs.dash, cs.aim
	if p.land != p.from {
		u.bd.Travel += num.Millimetres(combat.Isqrt(geom.Dist2(p.from, p.land)))
		r.emit(Event{At: t, Kind: EventDisplace, Source: u.c.ID, Skill: cs.c.SkillID, Pos: p.from, To: p.land})
	}
	if a.shape.Kind != combat.ShapeCircle || cs.c.TargetRule == "SELF_AREA" {
		a.shape.Origin = p.land
	}
	return p.stop
}

// landing is where a displacement skill's caster lands from where it
// stands, and the enemy that stopped it (nil when none did, or the terrain
// stopped it short). DASH runs along the aim for DashLimit; DASH_TO_TARGET
// to one body radius in front of the target. Both stop one body radius in
// front of the first enemy on the path (DEC-2026-141①); the terrain decides
// the end (combat.Land, SEC-003 as DEC-2026-141② restates it).
func (r *runState) landing(u *unit, cs *cast) (geom.Pt, *unit) {
	from, a, lim := u.pos, cs.aim, int64(skill.DashLimit(r.p.Skill, cs.c))
	goal := from
	switch cs.c.Movement {
	case skill.MovementDash:
		goal = extend(from, a.point, lim)
	case skill.MovementDashToTarget:
		if !a.target.dead {
			goal = combat.Toward(from, combat.Front(a.target.pos, from, r.sp.radius), lim)
		}
	}
	goal, stop := r.firstEnemy(u, from, goal)
	land := combat.Land(r.sp, from, goal)
	if land != goal {
		stop = nil
	}
	return land, stop
}

// extend is the point dist from a along a→b (a when b is a).
func extend(a, b geom.Pt, dist int64) geom.Pt {
	n := combat.Isqrt(geom.Dist2(a, b))
	if n == 0 {
		return a
	}
	return geom.Pt{X: a.X + (b.X-a.X)*dist/n, Y: a.Y + (b.Y-a.Y)*dist/n}
}

// firstEnemy cuts a dash from→goal one body radius in front of the nearest
// enemy whose body the path touches (DEC-2026-141①).
func (r *runState) firstEnemy(u *unit, from, goal geom.Pt) (geom.Pt, *unit) {
	var best *unit
	var bestD int64
	for _, o := range r.units {
		if o.dead || o.c.Side == u.c.Side || !combat.OnPath(from, goal, o.pos, r.sp.radius) {
			continue
		}
		if d := geom.Dist2(from, o.pos); best == nil || d < bestD {
			best, bestD = o, d
		}
	}
	if best == nil {
		return goal, nil
	}
	return combat.Front(best.pos, from, r.sp.radius), best
}

// inBand reports whether a hit lies in a distance band: the scenario
// distance without Space, the live distance between the two with it.
func (r *runState) inBand(h pendingHit, b DistanceBand) bool {
	if r.sp == nil {
		return r.sc.Distance >= b.Min && r.sc.Distance <= b.Max
	}
	d2 := geom.Dist2(h.from.pos, h.to.pos)
	return d2 >= int64(b.Min)*int64(b.Min) && d2 <= int64(b.Max)*int64(b.Max)
}
