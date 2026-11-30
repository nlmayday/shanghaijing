package scene

import (
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// dotSeqBase offsets DOT tick sequence numbers from the direct hits of the
// same root event (RNG_COMBAT seeds never collide): tick k of hit h is
// h<<16 + k.
const dotSeqBase = 16

// shot is a projectile in flight (P1-A14: skills with collision
// PROJECTILE): it was launched at the commit point from From and lands on
// its target at Land, unless a blocker stands between.
type shot struct {
	root, seq        uint64
	attacker, target entity.ID
	from             geom.Pt
	land             num.Millis
	contract         skill.Contract
	marked           bool
}

// entry is the cast book entry of a skill, nil without one.
func (s *Scene) entry(c *skill.Contract) *cast.Entry {
	if s.cfg.Skills == nil {
		return nil
	}
	en, _ := s.cfg.Skills.Book().Entry(c.SkillID)
	return en
}

// launch starts hit seq of a projectile cast at its commit point: the
// flight takes distance ÷ projectile speed (ceil); a blocker on the line
// at launch stops it at once (10 §4 反制: 遮挡).
func (s *Scene) launch(e, tgt *entity.Entity, c *entity.Casting, seq uint64, speed int64) {
	from, to := e.Move.Pos(), tgt.Move.Pos()
	if s.terrain.SegmentBlocked(from, to) {
		return
	}
	flight, err := num.MulSqrtRatio(1000, speed, geom.Dist2(from, to), 1, num.Ceil)
	if err != nil {
		s.fight.errs++
		return
	}
	s.fight.shots = append(s.fight.shots, shot{root: c.Root, seq: seq, attacker: e.ID, target: tgt.ID, from: from,
		land: c.CommitAt() + num.Millis(flight), contract: c.Contract, marked: c.TestMarked})
}

// flights lands the projectiles that are due, in launch order: the hit
// settles if the attacker is still there and nothing blocks the line from
// the launch point to where the target now stands.
func (s *Scene) flights(t zone.Tick) {
	kept := s.fight.shots[:0]
	for i := range s.fight.shots {
		sh := s.fight.shots[i]
		if sh.land > t.At {
			kept = append(kept, sh)
			continue
		}
		e, okA := s.ents.Get(sh.attacker)
		tgt, okT := s.ents.Get(sh.target)
		if !okA || !okT || !tgt.Alive || tgt.Returning() || s.terrain.SegmentBlocked(sh.from, tgt.Move.Pos()) {
			continue
		}
		s.hit(t, e, tgt, &sh.contract, sh.root, sh.seq, sh.marked)
	}
	s.fight.shots = kept
}

// hit settles one hit of a cast on tgt through the damage pipeline, then
// applies the skill's damage-over-time effects.
func (s *Scene) hit(t zone.Tick, e, tgt *entity.Entity, c *skill.Contract, root, seq uint64, marked bool) {
	s.engage(t, e, tgt)
	s.engage(t, tgt, e)
	if s.cfg.Resolver == nil || !resolve.Deals(c) {
		return
	}
	d, err := s.cfg.Resolver.Resolve(resolve.Input{EventID: root, HitSeq: seq, Attacker: e, Target: tgt,
		Contract: c, Scene: s.combatScene(e, tgt)})
	if err != nil {
		s.fight.errs++
		return
	}
	s.damaged(t, root, marked, &d)
	s.threat(e, tgt, d.Applied.HPDamage)
	if en := s.entry(c); en != nil {
		s.afflict(t, e, tgt, en, root, seq)
	}
}

// afflict puts the entry's DOTs on tgt with e's panel locked now; the
// same status from the same source refreshes (combat.RefreshDot).
func (s *Scene) afflict(t zone.Tick, e, tgt *entity.Entity, en *cast.Entry, root, seq uint64) {
	src := strconv.FormatUint(uint64(e.ID), 10)
	for _, def := range en.Dots {
		fresh := combat.NewDot(src, def.Status, e.Stats, def.Coef, def.Flat, t.At, def.Duration, def.Interval)
		k := findDot(tgt.Combat.Dots, def.Status, e.ID)
		if k < 0 {
			tgt.Combat.Dots = append(tgt.Combat.Dots, entity.Dot{Inst: fresh, Source: e.ID, Skill: en.Contract.SkillID, Root: root, Seq: seq})
			continue
		}
		if nd, err := combat.RefreshDot(tgt.Combat.Dots[k].Inst, fresh); err == nil {
			tgt.Combat.Dots[k].Inst = nd
		}
	}
}

func findDot(ds []entity.Dot, status string, src entity.ID) int {
	for i, d := range ds {
		if d.Inst.StatusID == status && d.Source == src {
			return i
		}
	}
	return -1
}

// dotTicks lands every DOT tick that is due by now (02_requirements/05 §8:
// the first one interval after application, floor(duration ÷ interval)
// in all) and drops finished DOTs. A monster walking home sheds them.
func (s *Scene) dotTicks(t zone.Tick) {
	for _, e := range s.ents.All() {
		if len(e.Combat.Dots) == 0 || !e.Alive {
			continue
		}
		kept := e.Combat.Dots[:0]
		for i := range e.Combat.Dots {
			d := e.Combat.Dots[i]
			for e.Alive && d.Ticked < d.Inst.TicksUntil(t.At) {
				d.Ticked++
				s.dotTick(t, e, &d)
			}
			if d.Ticked < d.Inst.TotalTicks() && e.Alive {
				kept = append(kept, d)
			}
		}
		e.Combat.Dots = kept
	}
}

func (s *Scene) dotTick(t zone.Tick, e *entity.Entity, d *entity.Dot) {
	if s.cfg.Resolver == nil {
		return
	}
	src := e
	if a, ok := s.ents.Get(d.Source); ok {
		src = a
	}
	det, err := s.cfg.Resolver.Tick(resolve.TickInput{EventID: d.Root, HitSeq: d.Seq<<dotSeqBase + uint64(d.Ticked), Dot: &d.Inst,
		Attacker: d.Source, Skill: d.Skill, Target: e, Scene: s.combatScene(src, e)})
	if err != nil {
		s.fight.errs++
		return
	}
	s.damaged(t, d.Root, false, &det)
}
