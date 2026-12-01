package scene

import (
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// groundZone is a persistent ground area ticking a damage effect
// (Context.SpawnZone, generic ground skills like qmj_q2): the owner's
// panel is locked when it is spawned (05 §8), each tick lands on every
// hostile target inside the shape, the first one interval after spawning.
// Targets standing in a safe zone are not hit (09 §3.1).
type groundZone struct {
	id     uint64
	owner  entity.ID
	kind   entity.Kind // the owner's kind, for hostility after it left
	skill  api.SkillID
	shape  combat.Shape
	dot    combat.DotInstance
	ticked int64
	root   uint64
	seq    uint64
	marked bool
}

// shapeOfWarning is the hit area of a cast's warning.
func shapeOfWarning(w *pb.WarningShape) combat.Shape { return hit.ShapeOf(w) }

// shapeOf places an api shape.
func shapeOf(a api.Shape) combat.Shape {
	return combat.Shape{Kind: string(a.Kind), Origin: pt(a.Origin), Facing: uint32(a.Facing), Radius: int64(a.Radius),
		Length: int64(a.Length), Width: int64(a.Width), AngleMdeg: a.AngleMdeg}
}

// spawnZone starts a ground zone of d at shape owned by e.
func (s *Scene) spawnZone(t zone.Tick, e *entity.Entity, d *cast.EffectDef, shape combat.Shape, fr *frame, seq uint64) uint64 {
	root, sk, marked := s.rootOf(fr)
	s.fight.zoneSeq++
	z := groundZone{id: s.fight.zoneSeq, owner: e.ID, kind: e.Kind, skill: sk, shape: shape, root: root, seq: seq, marked: marked,
		dot: combat.NewDot(strconv.FormatUint(uint64(e.ID), 10), d.ID, e.Stats, d.Coef, d.Flat, t.At, d.Duration, d.Interval)}
	s.fight.zones = append(s.fight.zones, z)
	s.emitApplied(t, e, e, d.ID, "", d.Duration, 0, 1, marked)
	return z.id
}

// zoneTicks lands the due ticks of every zone and drops finished ones.
func (s *Scene) zoneTicks(t zone.Tick) {
	kept := s.fight.zones[:0]
	for i := range s.fight.zones {
		z := s.fight.zones[i]
		for z.ticked < z.dot.TicksUntil(t.At) {
			z.ticked++
			s.zoneTick(t, &z)
		}
		if z.ticked < z.dot.TotalTicks() {
			kept = append(kept, z)
		}
	}
	s.fight.zones = kept
}

// zoneTick lands tick z.ticked on every legal target inside, in entity
// order: hit i of tick k has hit sequence seq<<16 + k<<8 + i.
func (s *Scene) zoneTick(t zone.Tick, z *groundZone) {
	if s.cfg.Resolver == nil {
		return
	}
	owner, ok := s.ents.Get(z.owner)
	if !ok {
		owner = &entity.Entity{ID: z.owner, Kind: z.kind, Alive: true}
	}
	n := uint64(0)
	for _, tgt := range s.ents.All() {
		p := tgt.Move.Pos()
		if !hit.Hostile(owner, tgt) || tgt.Returning() || s.InSafeZone(p) || !z.shape.Contains(p) {
			continue
		}
		seq := z.seq<<dotSeqBase + uint64(z.ticked)<<8 + n
		n++
		det, err := s.cfg.Resolver.Tick(resolve.TickInput{EventID: z.root, HitSeq: seq, Dot: &z.dot, Attacker: z.owner,
			Skill: z.skill, Target: tgt, Scene: s.combatScene(owner, tgt)})
		if err != nil {
			s.fight.errs++
			continue
		}
		s.damaged(t, z.root, z.marked, &det)
		s.threat(owner, tgt, det.Applied.HPDamage)
	}
}

// effectContract is the settlement row of a damage effect: the cast's
// skill row (damage type, identity) with the effect's coefficient and flat
// value, never blockable (rule D3: numbers from the effects row).
func (s *Scene) effectContract(fr *frame, d *cast.EffectDef) skill.Contract {
	var c skill.Contract
	if fr != nil {
		c = fr.cast.Contract
	}
	if c.DamageType == "" {
		c.DamageType = damageTypeDirect
	}
	c.Coefficient, c.FlatValue, c.Blockable = d.Coef, d.Flat, false
	return c
}

// damageTypeDirect is the damage type of an effect hit outside a cast.
const damageTypeDirect = "DIRECT"

func pt(v api.Vec2) geom.Pt { return geom.Pt{X: int64(v.X), Y: int64(v.Y)} }
