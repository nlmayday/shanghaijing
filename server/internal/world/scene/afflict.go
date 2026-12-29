package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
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
// its target at Land, unless a blocker stands between. cast is the cast as
// it stood at the commit (its OnHit runs on landing).
type shot struct {
	seq              uint64
	attacker, target entity.ID
	from             geom.Pt
	land             num.Millis
	cast             entity.Casting
	// follow marks a skill module's follow-up hit (Context.FollowUp,
	// repeated strikes, P2-F04): it lands through the generic settlement
	// and is cancelled on a lost target, not a blocked line (landFollowUp).
	follow bool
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
	k := *c
	k.NWatched, k.Hits = 0, nil
	s.fight.shots = append(s.fight.shots, shot{seq: seq, attacker: e.ID, target: tgt.ID, from: from,
		land: c.CommitAt() + num.Millis(flight), cast: k})
}

// flights lands the projectiles that are due, in launch order: the hit
// timing runs if the attacker is still there and nothing blocks the line
// from the launch point to where the target now stands.
func (s *Scene) flights(t zone.Tick) {
	kept := s.fight.shots[:0]
	for i := range s.fight.shots {
		sh := s.fight.shots[i]
		if sh.land > t.At {
			kept = append(kept, sh)
			continue
		}
		if sh.follow {
			s.landFollowUp(t, &sh)
			continue
		}
		e, okA := s.ents.Get(sh.attacker)
		tgt, okT := s.ents.Get(sh.target)
		if !okA || !okT || !tgt.Alive || tgt.Returning() || s.terrain.SegmentBlocked(sh.from, tgt.Move.Pos()) {
			continue
		}
		en := s.entry(&sh.cast.Contract)
		fr := frame{cast: &sh.cast, entry: en, hitTarget: tgt.ID, hitSeq: sh.seq, base: sh.seq}
		s.hitTarget(t, e, &fr, s.behaviorOf(en), tgt)
	}
	s.fight.shots = kept
}

// settleDefault is the generic settlement of a cast on tgt (Context
// SettleDefault): both sides engage, the skill row's damage goes through
// the damage pipeline, then its target-side effects are applied (they
// lock snapshots and stack statuses but settle nothing, so the detail's
// slices, which live in the resolver's buffers, stay valid until the next
// settlement).
func (s *Scene) settleDefault(t zone.Tick, e *entity.Entity, fr *frame, tgt *entity.Entity, mods []api.HitModStep) (resolve.Detail, bool) {
	c := fr.cast
	seq := fr.seqOf(tgt.ID)
	d, dealt := s.strike(t, e, tgt, &c.Contract, api.SettleRef{Skill: c.Skill}, mods, c.Root, seq, c.TestMarked, false)
	if fr.entry != nil && tgt.Alive {
		s.targetEffects(t, e, tgt, fr, seq)
	}
	return d, dealt
}

// strike settles one hit of skill row c on tgt through the damage
// pipeline (rule D1): engagement, ResolveHit and ApplyDamage, events,
// threat, then the effect hit hooks (ref names the settled row). It
// reports whether a hit was settled.
func (s *Scene) strike(t zone.Tick, e, tgt *entity.Entity, c *skill.Contract, ref api.SettleRef, mods []api.HitModStep, root, seq uint64,
	marked, noCrit bool) (resolve.Detail, bool) {
	if tgt.Returning() { // the one gate every settlement passes: no damage, no threat, no engagement (10 §4)
		return resolve.Detail{}, false
	}
	s.engage(t, e, tgt)
	s.engage(t, tgt, e)
	if s.cfg.Resolver == nil || !resolve.Deals(c) {
		return resolve.Detail{}, false
	}
	share, guard := s.sharing(t, tgt)
	d, err := s.cfg.Resolver.Resolve(resolve.Input{EventID: root, HitSeq: seq, Attacker: e, Target: tgt,
		Contract: c, Scene: s.combatScene(e, tgt), Conditions: s.conditionsOn(e, tgt), NoCrit: noCrit, Mods: mods, TransferBPS: share})
	if err != nil {
		s.fight.errs++
		return resolve.Detail{}, false
	}
	s.damaged(t, root, marked, &d)
	s.shareOut(t, e, guard, &d, c.SkillID, marked)
	s.lifesteal(t, e, tgt, c, d.Applied.HPDamage, seq, marked)
	s.threat(e, tgt, d.Applied.HPDamage, s.hitThreatFactor(c))
	if e.Kind == entity.Monster {
		s.affixOnHit(t, e, tgt)
	}
	if s.hooksAt(s.fight.trigDepth) && (hasHandlers(e) || hasHandlers(tgt)) {
		// A hook may settle again and reuse the resolver's buffers the
		// detail's slices point into: hand the caller its own copy.
		d = d.Clone()
		s.hitHooks(t, e, tgt, &d, ref, root, seq, marked, s.fight.trigDepth)
	}
	return d, true
}

// conditionsOn are the condition tags that hold for attacker e hitting
// tgt (rule A4): TARGET_HAS_<STATUS> for each status tgt carries. Only
// built when e's panel has conditional sources.
func (s *Scene) conditionsOn(e, tgt *entity.Entity) []attr.ConditionTag {
	if len(e.Stats.Conditional) == 0 {
		return nil
	}
	var out []attr.ConditionTag
	for i := range tgt.Combat.Effects {
		if st := tgt.Combat.Effects[i].Status; st != "" {
			out = append(out, attr.ConditionTag(conditionTargetHas+upper(st)))
		}
	}
	return out
}
