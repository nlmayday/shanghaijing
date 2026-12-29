package timeline

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Movement with Space (P1-A21). Each step, after casts start: every living
// combatant that is not hard-controlled, has started and has no cast in
// progress walks by its intent at its authoritative move speed
// (attr.EffectiveMoveSpeed: MOVE_SPEED × (1 + MOVE_SPEED_BONUS) under the
// layer cap), in whole millimetres with the sub-millimetre remainder
// carried in integers. All walkers move from the positions the step began
// with, so the order of units never matters. A movement event marks every
// change of what a combatant's feet do (start, change of intent, stop).

// decide sets every acting unit's intent for this step.
func (r *runState) decide(t num.Millis) {
	for _, u := range r.units {
		if u.dead || t < u.stunned {
			continue
		}
		def := r.defaultIntent(u, t)
		if u.c.Policy.Move == nil {
			u.intent = def
			continue
		}
		u.intent = u.c.Policy.Move(r.view(u, t))
		if u.intent.Kind == MoveApproach && u.intent.Range == 0 {
			u.intent.Range = def.Range // the next wanted skill's range
		}
	}
}

// defaultIntent approaches the target until the next skill the policy
// wants is castable; with nothing to cast it stands.
func (r *runState) defaultIntent(u *unit, t num.Millis) MoveIntent {
	tgt := r.target(u)
	if tgt == nil {
		return MoveIntent{Kind: MoveStop}
	}
	for _, c := range u.cands {
		if r.ready(u, c, t) {
			if !Geometric(c) || CastRange(c) == 0 && !c.LineOfSight {
				return MoveIntent{Kind: MoveStop} // castable at any distance (ISS-163, ISS-174)
			}
			return MoveIntent{Kind: MoveApproach, Target: tgt.c.ID, Range: num.Millimetres(CastRange(c))}
		}
	}
	if b := u.c.BasicAttack; b.SkillID != "" && Geometric(b) {
		return MoveIntent{Kind: MoveApproach, Target: tgt.c.ID, Range: num.Millimetres(CastRange(b))}
	}
	return MoveIntent{Kind: MoveStop}
}

// view is what a movement policy sees.
func (r *runState) view(u *unit, t num.Millis) View {
	buf := r.sp.viewBuf[:0]
	for _, o := range r.units {
		buf = append(buf, unitView(o))
	}
	r.sp.viewBuf = buf
	if r.sp.ready == nil {
		r.sp.ready = map[build.SkillID]num.Millis{}
	}
	clear(r.sp.ready)
	for id, at := range u.cooldowns {
		r.sp.ready[id] = at
	}
	v := View{At: t, Self: unitView(u), Units: buf, Space: &r.sp.s, Ready: r.sp.ready}
	if tgt := r.target(u); tgt != nil {
		v.Target = unitView(tgt)
	}
	return v
}

func unitView(u *unit) UnitView {
	v := UnitView{ID: u.c.ID, Side: u.c.Side, Pos: u.pos, HP: u.hp, HPMax: stat(&u.snap, attr.StatHPMax), Dead: u.dead}
	if len(u.casts) > 0 {
		v.Casting, v.Committed = u.casts[0].c.SkillID, u.casts[0].st.Committed
	}
	return v
}

// walk moves the free units by their intents, all from the step's
// starting positions.
func (r *runState) walk(t num.Millis) {
	if cap(r.sp.next) < len(r.units) {
		r.sp.next = make([]geom.Pt, len(r.units))
	}
	next := r.sp.next[:len(r.units)]
	for i, u := range r.units {
		next[i] = u.pos
		if u.dead || t < u.stunned || t < u.c.StartAt || len(u.casts) > 0 {
			u.acc = 0
			continue
		}
		next[i] = r.stride(u)
	}
	for i, u := range r.units {
		kind := MoveStop
		if next[i] != u.pos {
			kind = u.intent.Kind
			u.bd.Travel += num.Millimetres(combat.Isqrt(geom.Dist2(u.pos, next[i])))
		} else {
			u.acc = 0
		}
		if kind != u.walked && (u.walked != "" || kind != MoveStop) {
			r.emit(Event{At: t, Kind: EventMove, Source: u.c.ID, Note: string(kind), Pos: u.pos})
		}
		u.walked, u.pos = kind, next[i]
	}
}

// stride is where u's intent takes it this step.
func (r *runState) stride(u *unit) geom.Pt {
	in := u.intent
	tgt := r.target(u)
	if in.Target != "" {
		tgt = r.unitByID(in.Target)
	}
	if in.Kind == MoveStop || in.Kind == "" || (in.Kind != MoveTo && (tgt == nil || tgt.dead)) {
		return u.pos
	}
	u.acc += attr.EffectiveMoveSpeed(u.snap) * int64(r.p.Step)
	d := u.acc / num.MillisPerSecond
	u.acc %= num.MillisPerSecond
	if d <= 0 {
		return u.pos
	}
	switch in.Kind {
	case MoveApproach:
		return r.approach(u, tgt, int64(in.Range), d)
	case MoveTo:
		return r.follow(u.pos, in.Point, d, 0)
	case MoveRetreat:
		return combat.Land(r.sp, u.pos, extend(u.pos, geom.Pt{X: 2*u.pos.X - tgt.pos.X, Y: 2*u.pos.Y - tgt.pos.Y}, d))
	case MoveCircle:
		rel := geom.Sub(u.pos, tgt.pos)
		side := geom.Pt{X: -rel.Y, Y: rel.X}
		if in.Clockwise {
			side = geom.Pt{X: rel.Y, Y: -rel.X}
		}
		return combat.Land(r.sp, u.pos, extend(u.pos, geom.Pt{X: u.pos.X + side.X, Y: u.pos.Y + side.Y}, d))
	}
	return u.pos
}

// approach walks toward tgt until within want of it (0: any distance) and
// in sight.
func (r *runState) approach(u, tgt *unit, want, d int64) geom.Pt {
	if within(u.pos, tgt.pos, want) && !r.sp.sightBlocked(u.pos, tgt.pos) {
		return u.pos
	}
	return r.follow(u.pos, tgt.pos, d, want)
}

// follow walks d toward goal along a route around the walls; on the final
// straight leg it stops stop short of goal. Without a route it stays.
func (r *runState) follow(from, goal geom.Pt, d, stop int64) geom.Pt {
	path := r.sp.route(from, goal)
	cur := from
	for i, wp := range path {
		if i == len(path)-1 && stop > 0 {
			wp = short(wp, cur, stop)
		}
		n := combat.Isqrt(geom.Dist2(cur, wp))
		if n == 0 {
			continue
		}
		if d < n {
			cur = geom.Pt{X: cur.X + (wp.X-cur.X)*d/n, Y: cur.Y + (wp.Y-cur.Y)*d/n}
			break
		}
		d -= n
		cur = wp
	}
	if cur != from && (r.sp.SegmentBlocked(from, cur) && len(path) == 1 || !r.sp.Standable(cur)) {
		return combat.Land(r.sp, from, cur)
	}
	return cur
}

// short is the point on the line goal→from at most stop from goal (from
// itself when already that close): the walk to it ends within stop.
func short(goal, from geom.Pt, stop int64) geom.Pt {
	d2 := geom.Dist2(goal, from)
	if d2 <= stop*stop {
		return from
	}
	n := combat.Isqrt(d2)
	for s := stop; s > 0; s-- {
		p := geom.Pt{X: goal.X + (from.X-goal.X)*s/n, Y: goal.Y + (from.Y-goal.Y)*s/n}
		if geom.Dist2(goal, p) <= stop*stop {
			return p
		}
	}
	return goal
}

// accrue adds the step to every living unit inside the objective circle.
func (r *runState) accrue() {
	o := r.sp.s.Objective
	if o.Radius <= 0 {
		return
	}
	for _, u := range r.units {
		if !u.dead && within(o.Centre, u.pos, int64(o.Radius)) {
			u.bd.ObjectiveTime += r.p.Step
		}
	}
}
