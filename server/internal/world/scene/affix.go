package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Variant affix triggers (P2-A10; 02_requirements/10 §6). A rare monster's
// affix (entity.Mob.Affix, put at spawn by spawn.Affixed) works through
// the three ways of rule D3, keyed by modifier kind and never by affix ID:
//
//   - STAT_RATIO, ATTACK_INTERVAL_RATIO: attribute sources and the interval,
//     set at spawn (affix.Provider, spawn.Affixed);
//   - ON_HIT_STATUS: each settled hit of the monster lands the modifier's
//     effects row on the target (a generic status whose stat source the
//     panel picks up, genericSource);
//   - NTH_BASIC_EXTRA_HIT: every n-th committed basic attack (the first of
//     the template's skill_ids, ISS-299⑤) spawns a one-tick damage area
//     of radius r on the monster's spot that lands after the warning;
//   - ON_DEATH_AREA: the death spawns the same at the corpse after delay;
//   - SAME_AFFIX_AURA: each AI phase counts the other living monsters with
//     the same affix within the radius and puts the capped bonus on the
//     affix provider when it changed.
//
// The extra areas are periodic hits (05 §8: no crit, no hooks) of a
// damage row synthesised from the modifier: coefficient, interval =
// duration = the delay, one tick. They add no loot rolls (affixes carry
// extra_loot_rolls 0; the drop is the template's).

// affixDefKey names a synthesised area row: the affix and the modifier
// kind.
type affixDefKey struct {
	a    *affix.Affix
	kind affix.Kind
}

// affixArea spawns the one-tick damage area of modifier m of e's affix
// at at behind a ground warning of m.Delay (P2-S07d): the tick lands at
// the warning's lands_at.
func (s *Scene) affixArea(t zone.Tick, e *entity.Entity, m affix.Modifier, at geom.Pt) {
	d := s.affixDef(e.Mob.Affix, m)
	shape := combat.Shape{Kind: combat.ShapeCircle, Origin: at, Radius: int64(m.Radius)}
	warn := &GroundWarning{Reason: warningReason(m.Kind), Lead: m.Delay, Cue: m.Telegraph}
	if _, err := s.startArea(t, e, d, nil, areaDamage, AreaSpec{Effect: d.ID, Shape: shape, Warning: warn}, nil, 0); err != nil {
		s.fight.errs++
		return
	}
	s.fight.zones[len(s.fight.zones)-1].limit = max(m.MaxTargets, 0)
}

// warningReason is the ground warning reason of an area modifier kind.
func warningReason(k affix.Kind) pb.GroundWarningReason {
	switch k {
	case affix.NthBasicHit:
		return pb.GroundWarningReason_GROUND_WARNING_REASON_AFFIX_ECHO
	case affix.OnDeathArea:
		return pb.GroundWarningReason_GROUND_WARNING_REASON_AFFIX_RIFT
	}
	return pb.GroundWarningReason_GROUND_WARNING_REASON_MECHANIC
}

// affixDef is the synthesised damage row of modifier m of affix a, made
// once per affix and kind.
func (s *Scene) affixDef(a *affix.Affix, m affix.Modifier) *cast.EffectDef {
	k := affixDefKey{a: a, kind: m.Kind}
	if d, ok := s.fight.affixDefs[k]; ok {
		return d
	}
	if s.fight.affixDefs == nil {
		s.fight.affixDefs = map[affixDefKey]*cast.EffectDef{}
	}
	d := &cast.EffectDef{ID: "affix:" + a.ID, Kind: kindDamage, Coef: m.Coef, Duration: m.Delay, Interval: m.Delay}
	s.fight.affixDefs[k] = d
	return d
}

// affixOnHit lands an ON_HIT_STATUS affix's row on the target of a hit
// monster e settled (casts only, not inside hooks).
func (s *Scene) affixOnHit(t zone.Tick, e, tgt *entity.Entity) {
	if e.Mob.Affix == nil || s.fight.trigDepth != 0 || !tgt.Alive || s.cfg.Skills == nil {
		return
	}
	m, ok := e.Mob.Affix.Mod(affix.OnHitStatus)
	if !ok {
		return
	}
	d, ok := s.cfg.Skills.Book().Effect(m.Effect)
	if !ok {
		s.fight.errs++
		return
	}
	if err := s.applyEffect(t, e, tgt, d, nil, 0); err != nil {
		s.fight.errs++
	}
}

// affixOnCommit counts monster e's committed basic attacks for an
// NTH_BASIC_EXTRA_HIT affix and spawns its area every n-th.
func (s *Scene) affixOnCommit(t zone.Tick, e *entity.Entity, c *entity.Casting) {
	if e.Mob.Affix == nil || len(e.Mob.Skills) == 0 || c.Skill != e.Mob.Skills[0] {
		return
	}
	m, ok := e.Mob.Affix.Mod(affix.NthBasicHit)
	if !ok || m.EveryN <= 0 {
		return
	}
	e.Mob.AffixBasics++
	if e.Mob.AffixBasics%m.EveryN == 0 {
		s.affixArea(t, e, m, e.Move.Pos())
	}
}

// affixOnDeath spawns an ON_DEATH_AREA affix's area where monster e died.
func (s *Scene) affixOnDeath(t zone.Tick, e *entity.Entity) {
	if e.Mob.Affix == nil {
		return
	}
	if m, ok := e.Mob.Affix.Mod(affix.OnDeathArea); ok {
		s.affixArea(t, e, m, e.Move.Pos())
	}
}

// affixAuras refreshes every SAME_AFFIX_AURA bonus (AI phase): n other
// living monsters with the same affix within the radius give
// combat.AuraBonus(n); a changed bonus replaces the affix provider.
func (s *Scene) affixAuras() {
	all := s.ents.All()
	for _, e := range all {
		if e.Kind != entity.Monster || e.Mob.Affix == nil {
			continue
		}
		m, ok := e.Mob.Affix.Mod(affix.SameAffixAura)
		if !ok {
			continue
		}
		n := 0
		if e.Alive {
			n = sameAffixNear(all, e, int64(m.Radius))
		}
		if b := combat.AuraBonus(n, m.PerUnitBPS, m.CapBPS); b != e.Mob.AuraBonus {
			e.Mob.AuraBonus = b
			e.Attrs.Put(affix.Provider{A: e.Mob.Affix, Aura: b})
		}
	}
}

// sameAffixNear counts the other living monsters with e's affix within r.
func sameAffixNear(all []*entity.Entity, e *entity.Entity, r int64) int {
	n := 0
	for _, o := range all {
		if o != e && o.Kind == entity.Monster && o.Alive && o.Mob.Affix == e.Mob.Affix &&
			geom.Dist2(o.Move.Pos(), e.Move.Pos()) <= r*r {
			n++
		}
	}
	return n
}
