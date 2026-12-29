package scene

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// kindTransfer is the effect kind of damage sharing (承山护 zyw_j2_share;
// 06_data/04 §5.8 effect_kind TRANSFER).
const kindTransfer = "TRANSFER"

// Damage sharing (P2-A06; 05 §4.3 转移 step, 04 §6.2 承山护): a TRANSFER
// instance on a target names its protector (the instance's source) and
// the share (the row's flat_value, basis points of the final damage). The
// transfer step of the single pipeline (combat.ApplyDamageInto) takes the
// share away before shields; the kernel lands it on the protector as a
// transferred hit (combat.TransferHit: no draws, no block, never
// transferred again). It is a status the kernel reads at a fixed
// checkpoint (rule D3 way 3), not a module changing a number.

// sharing returns tgt's damage sharing now: the share and its protector
// (0, nil: none). A sharing whose protector is dead, gone, or beyond the
// range of the skill that applied it (承山护 range_m: 超距中断) ends at
// once (SOURCE_LOST).
func (s *Scene) sharing(t zone.Tick, tgt *entity.Entity) (num.BPS, *entity.Entity) {
	if s.cfg.Skills == nil {
		return 0, nil
	}
	bk := s.cfg.Skills.Book()
	for i := range tgt.Combat.Effects {
		x := &tgt.Combat.Effects[i]
		d, ok := bk.Effect(x.Effect)
		if !ok || d.Kind != kindTransfer {
			continue
		}
		if g, ok := s.ents.Get(x.Source); ok && g.Alive && g != tgt && s.inShareRange(x, g, tgt) {
			return num.BPS(min(max(d.Flat, 0), num.BPSScale)), g
		}
		s.endSharing(t, tgt, x.Effect, x.Source)
		return 0, nil
	}
	return 0, nil
}

// inShareRange reports whether protector g is within the range of the
// skill that applied x (no range: always).
func (s *Scene) inShareRange(x *entity.Effect, g, tgt *entity.Entity) bool {
	en, ok := s.cfg.Skills.Book().Entry(x.Skill)
	if !ok || en.Contract.Range <= 0 {
		return true
	}
	r := int64(en.Contract.Range)
	return geom.Dist2(g.Move.Pos(), tgt.Move.Pos()) <= r*r
}

func (s *Scene) endSharing(t zone.Tick, tgt *entity.Entity, effect string, source entity.ID) {
	s.removeWhere(t, tgt, func(x *entity.Effect) bool { return x.Effect == effect && x.Source == source }, api.EndSourceLost)
}

// shareOut lands the damage d's transfer step took from its target on
// protector g: one more settlement (DamageDealt, telemetry, the damage
// log) under the same root event, then its threat. Transferred damage
// calls no hit hooks (05 §8.1: it is never a root event). The transfer's
// Detail has buffers of its own (resolve.Resolver.Transfer): d stays valid.
func (s *Scene) shareOut(t zone.Tick, atk, g *entity.Entity, d *resolve.Detail, skill build.SkillID, marked bool) {
	if g == nil || d.Applied.Transferred <= 0 || s.cfg.Resolver == nil || !g.Alive {
		return
	}
	det, err := s.cfg.Resolver.Transfer(resolve.TransferInput{EventID: d.EventID, HitSeq: d.HitSeq, Attacker: d.Attacker, Skill: skill,
		Target: g, Scene: s.combatScene(atk, g), Amount: d.Applied.Transferred})
	if err != nil {
		s.fight.errs++
		return
	}
	s.damaged(t, d.EventID, marked, &det)
	s.threat(atk, g, det.Applied.HPDamage, num.RatioOne)
}

// selfScaled reports whether stat row d applied by src on tgt counts at
// the PVP self-effect scale (05 §6.5, DEC-2026-073).
func (s *Scene) selfScaled(src, tgt *entity.Entity, d *cast.EffectDef) bool {
	if !d.SelfScaled || src != tgt || s.cfg.Skills == nil {
		return false
	}
	yes, err := combat.SelfEffectScaled(s.cfg.Skills.Book().Combat(), s.combatScene(src, tgt), true, inPVP(src))
	return err == nil && yes
}
