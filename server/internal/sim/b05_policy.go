package sim

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// The high-level duel strategy of CBT-B05 (P1-D18; DEC-2026-105⑥: kiting
// and sticking, interrupting windups, dodging warnings), on the P1-A21
// movement interface. It decides only from what the kernel's View shows
// and from the two combatants' contracts known before the fight; it never
// looks at sides or IDs, so a duel stays independent of the side numbers.
//
// Interrupts are saved (P2-F01, ISS-182): against an opponent with
// interruptible skills the policy holds its interrupt skills back
// (MoveIntent.HoldSkills) until the opponent winds one up, then walks into
// the interrupt's distance; while its own interrupts are all on cooldown
// (View.Ready) it does not walk in. The cast distance and warned area are
// the kernel's own (timeline.CastRange, timeline.AimArea; ISS-174
// fallbacks, P1-A10 areas): the policy predicts with them, the kernel
// alone judges.

// highPlan is what a combatant's strategy knows before the fight.
type highPlan struct {
	Step   num.Millis
	Speed  int64 // own move speed at the start, mm/s (slows are not foreseen)
	Radius int64 // body radius
	// Kite: the ranged side keeps between KiteLo (the opponent's shortest
	// cast distance) plus a body radius and KiteHi (its basic attack's).
	Kite           bool
	KiteLo, KiteHi int64
	// InterruptRange is the shortest cast distance of own interrupt skills
	// (0: none, or not limited).
	InterruptRange int64
	// Interrupts are own interrupt skills to save (empty when the opponent
	// has no interruptible skill).
	Interrupts    []build.SkillID
	Interruptible map[build.SkillID]bool           // the opponent's interruptible skills
	Warned        map[build.SkillID]skill.Contract // the opponent's skills with a warned area
	Centre        geom.Pt                          // the field's centre (strafing turns toward it)
}

// highState is one combatant's strategy during one run.
type highState struct {
	plan            highPlan
	started         bool
	prev            geom.Pt // own position at the previous step
	prevKind        timeline.MoveKind
	prevCasting     build.SkillID
	cornered        bool
	seenID          string
	seenSkill       build.SkillID
	seenAt          num.Millis // when the opponent's current cast started
	aimSelf, aimOpp geom.Pt    // positions the cast was aimed with
}

func (p highPlan) state() *highState { return &highState{plan: p} }

// policy is the timeline policy of the plan with a fresh state.
func (p highPlan) policy(priority []build.SkillID) timeline.Policy {
	return timeline.Policy{Kind: timeline.PolicyPriority, Priority: priority, Move: p.state().move}
}

// move is the strategy's movement intent for a step.
func (s *highState) move(v timeline.View) timeline.MoveIntent {
	s.observe(v)
	in := s.decide(v)
	if len(s.plan.Interrupts) > 0 && !s.opponentInterruptible(v) && !in.HoldCasts {
		in.HoldSkills = s.plan.Interrupts
	}
	s.started, s.prev, s.prevKind, s.prevCasting = true, v.Self.Pos, in.Kind, v.Self.Casting
	return in
}

// observe notes when the target starts a cast: it began in the previous
// step (casts start after the step's intents), aimed at the positions then.
func (s *highState) observe(v timeline.View) {
	c := v.Target.Casting
	if c == s.seenSkill && v.Target.ID == s.seenID {
		return
	}
	s.seenID, s.seenSkill = v.Target.ID, c
	if c == "" {
		return
	}
	s.seenAt, s.aimSelf, s.aimOpp = v.At-s.plan.Step, v.Self.Pos, v.Target.Pos
	if s.started {
		s.aimSelf = s.prev
	}
}

func (s *highState) decide(v timeline.View) timeline.MoveIntent {
	if v.Target.ID == "" || v.Target.Dead {
		return timeline.MoveIntent{Kind: timeline.MoveStop}
	}
	if in, ok := s.dodge(v); ok {
		return in
	}
	if in, ok := s.interrupt(v); ok {
		return in
	}
	if s.plan.Kite {
		return s.kite(v)
	}
	return timeline.MoveIntent{Kind: timeline.MoveApproach} // stick: the kernel's next-skill distance
}

// opponentInterruptible reports the target winding up an interruptible
// skill (not past its commit point).
func (s *highState) opponentInterruptible(v timeline.View) bool {
	return s.plan.Interruptible[v.Target.Casting] && !v.Target.Committed
}

// interruptReady reports one of the saved interrupts off cooldown (no saved
// list: assume ready, as before P2-F01).
func (s *highState) interruptReady(v timeline.View) bool {
	if len(s.plan.Interrupts) == 0 {
		return true
	}
	for _, id := range s.plan.Interrupts {
		if v.CooldownLeft(id) == 0 {
			return true
		}
	}
	return false
}

// interrupt walks into the interrupt skill's distance while the target
// winds up an interruptible skill and an interrupt is ready.
func (s *highState) interrupt(v timeline.View) (timeline.MoveIntent, bool) {
	if !s.opponentInterruptible(v) || s.plan.InterruptRange <= 0 || !s.interruptReady(v) {
		return timeline.MoveIntent{}, false
	}
	return timeline.MoveIntent{Kind: timeline.MoveApproach, Target: v.Target.ID, Range: num.Millimetres(s.plan.InterruptRange)}, true
}

// kite keeps the band; backed against the field (a retreat that made no
// progress while not casting) it strafes toward the field's centre.
func (s *highState) kite(v timeline.View) timeline.MoveIntent {
	d := combat.Isqrt(geom.Dist2(v.Self.Pos, v.Target.Pos))
	switch {
	case d <= s.plan.KiteLo+s.plan.Radius:
		stuck := s.started && s.prevKind == timeline.MoveRetreat && s.prev == v.Self.Pos && s.prevCasting == "" && v.Self.Casting == ""
		s.cornered = s.cornered || stuck
		if s.cornered {
			return timeline.MoveIntent{Kind: timeline.MoveCircle, Target: v.Target.ID, Clockwise: !s.ccwTowardCentre(v)}
		}
		return timeline.MoveIntent{Kind: timeline.MoveRetreat, Target: v.Target.ID}
	case d > s.plan.KiteHi:
		s.cornered = false
		return timeline.MoveIntent{Kind: timeline.MoveApproach, Target: v.Target.ID, Range: num.Millimetres(s.plan.KiteHi)}
	}
	s.cornered = false
	return timeline.MoveIntent{Kind: timeline.MoveStop}
}

// ccwTowardCentre reports whether strafing counter-clockwise around the
// target heads toward the field's centre (ties: counter-clockwise).
func (s *highState) ccwTowardCentre(v timeline.View) bool {
	rel := geom.Sub(v.Self.Pos, v.Target.Pos)
	ccw := geom.Pt{X: -rel.Y, Y: rel.X}
	to := geom.Sub(s.plan.Centre, v.Self.Pos)
	return ccw.X*to.X+ccw.Y*to.Y >= 0
}

// dodge walks out of the target's warned area when the remaining windup
// at the policy's speed is enough: straight away from the caster, else
// sideways either way; it holds casts so that no cast roots it.
func (s *highState) dodge(v timeline.View) (timeline.MoveIntent, bool) {
	c, ok := s.plan.Warned[v.Target.Casting]
	if !ok || v.Target.Committed || v.Self.Casting != "" {
		return timeline.MoveIntent{}, false
	}
	commit := s.seenAt + c.CommitAt
	shape := warnedShape(c, s.aimOpp, s.aimSelf)
	if v.At > commit || !inside(shape, v.Self.Pos) {
		return timeline.MoveIntent{}, false
	}
	steps := int64((commit-v.At)/s.plan.Step) + 1
	reach := steps * s.plan.Speed * int64(s.plan.Step) / num.MillisPerSecond
	rel := geom.Sub(v.Self.Pos, v.Target.Pos)
	ways := []struct {
		kind timeline.MoveKind
		cw   bool
		dir  geom.Pt
	}{{timeline.MoveRetreat, false, rel}, {timeline.MoveCircle, false, geom.Pt{X: -rel.Y, Y: rel.X}}, {timeline.MoveCircle, true, geom.Pt{X: rel.Y, Y: -rel.X}}}
	for _, w := range ways {
		if w.dir == (geom.Pt{}) {
			continue
		}
		if !inside(shape, along(v.Self.Pos, w.dir, reach)) {
			return timeline.MoveIntent{Kind: w.kind, Target: v.Target.ID, Clockwise: w.cw, HoldCasts: true}, true
		}
	}
	return timeline.MoveIntent{}, false
}

// along is the point dist from p in direction dir.
func along(p, dir geom.Pt, dist int64) geom.Pt {
	n := combat.Isqrt(geom.Dist2(geom.Pt{}, dir))
	return geom.Pt{X: p.X + dir.X*dist/n, Y: p.Y + dir.Y*dist/n}
}

// warnedShape is the area a cast was aimed with: the kernel's own aim.
func warnedShape(c skill.Contract, caster, target geom.Pt) combat.Shape {
	return timeline.AimArea(c, caster, target)
}

// inside is Shape.Contains with an unknown size (0) unlimited, as the
// kernel judges it: such an area cannot be left.
func inside(s combat.Shape, p geom.Pt) bool {
	switch {
	case (s.Kind == combat.ShapeCircle || s.Kind == combat.ShapeSector || s.Kind == combat.ShapeSingle) && s.Radius <= 0:
		return true
	case s.Kind == combat.ShapeRect && (s.Length <= 0 || s.Width <= 0):
		return true
	}
	return s.Contains(p)
}

// actives are a combatant's bar skills and soul abilities in bar order.
func actives(c timeline.Combatant) []skill.Contract {
	return append(append([]skill.Contract{}, c.SkillBar...), c.SoulAbilities...)
}

// highPriority is the high-level casting order: interrupt skills first when
// the opponent has interruptible skills, then (sticking) displacement
// skills, then the rest in bar order.
func highPriority(self, opp timeline.Combatant, kite bool) []build.SkillID {
	interruptible := false
	for _, c := range actives(opp) {
		interruptible = interruptible || c.Interruptible
	}
	tiers := [3][]build.SkillID{}
	for _, c := range actives(self) {
		switch {
		case interruptible && c.InterruptPower > 0:
			tiers[0] = append(tiers[0], c.SkillID)
		case !kite && c.Movement != "":
			tiers[1] = append(tiers[1], c.SkillID)
		default:
			tiers[2] = append(tiers[2], c.SkillID)
		}
	}
	return append(append(tiers[0], tiers[1]...), tiers[2]...)
}

// newHighPlan reads the plan of self against opp.
func newHighPlan(self, opp timeline.Combatant, step num.Millis, radius num.Millimetres, centre geom.Pt) highPlan {
	p := highPlan{Step: step, Radius: int64(radius), Centre: centre, Speed: self.Panel.Stats[attr.StatMoveSpeed].Effective,
		Interruptible: map[build.SkillID]bool{}, Warned: map[build.SkillID]skill.Contract{}}
	if self.Snapshot != nil {
		p.Speed = attr.EffectiveMoveSpeed(*self.Snapshot)
	}
	oppMin := int64(0)
	for _, c := range append(actives(opp), opp.BasicAttack) {
		if r := timeline.CastRange(c); timeline.Geometric(c) && r > 0 && (oppMin == 0 || r < oppMin) {
			oppMin = r
		}
		if c.Interruptible {
			p.Interruptible[c.SkillID] = true
		}
		if timeline.Geometric(c) && c.CommitAt > 0 && c.Movement == "" && c.Route != skill.RouteBasic {
			p.Warned[c.SkillID] = c
		}
	}
	mine := timeline.CastRange(self.BasicAttack)
	if oppMin > 0 && mine > oppMin+p.Radius {
		p.Kite, p.KiteLo, p.KiteHi = true, oppMin, mine
	}
	for _, c := range actives(self) {
		if c.InterruptPower > 0 && len(p.Interruptible) > 0 {
			p.Interrupts = append(p.Interrupts, c.SkillID)
		}
		if r := timeline.CastRange(c); c.InterruptPower > 0 && r > 0 && (p.InterruptRange == 0 || r < p.InterruptRange) {
			p.InterruptRange = r
		}
	}
	return p
}
