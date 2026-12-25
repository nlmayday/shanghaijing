package scene

import (
	"fmt"
	"slices"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Ground areas (P1-A17, generalised by P2-A04; 02_requirements/05 §8): a
// persistent shape on the ground owned by one entity, of one of four kinds
// fixed by its effects row:
//
//   - damage: a DAMAGE row with tick_interval_ms and no status (qmj_q2_field,
//     e02_field) lands a damage-over-time tick on the hostile targets inside;
//   - heal: a HEAL row with tick_interval_ms, no status and no share of a
//     maximum (bcd_h1_field) heals the friendly targets inside; of several
//     same-skill heal areas covering one target only the highest heals
//     (04 §7.2 BCD-H1 “多丹修同阵取最高”, rules/combat AreaHealPotency);
//   - status: a TAG row with tick_interval_ms and no status only ticks; the
//     spec's Apply row lands on the targets inside at each tick;
//   - slow (aura): a row whose status ends by LEAVE_AREA (wly_f1_slow,
//     e02_slow) is held by the hostile targets standing inside, checked
//     every loop tick after movement, and ends the tick they leave; the
//     status's own stacking applies (slows keep the highest, 05 §7.1).
//
// The owner's panel is locked when the area spawns (05 §8: attack and
// damage bonus at the commit); ticks read the target's panel and scene.
// The first tick comes one interval after spawning, floor(duration ÷
// interval) in all. The target cap is the skill's max_targets and counts
// per tick: each tick takes the nearest targets inside, then by entity ID
// (hit.Select). Hostile kinds skip targets in a safe zone (09 §3.1) and
// monsters walking home (10 §4). Periodic ticks never crit, never
// lifesteal and call no hit hooks (05 §8, §8.1).

// areaKind is the kind of a ground area.
type areaKind uint8

const (
	areaDamage areaKind = iota + 1
	areaHeal
	areaStatus
	areaAura
)

// groundZone is one ground area. dot holds the schedule (applied at, expiry,
// interval) and the owner's panel locked at spawning.
type groundZone struct {
	id      uint64
	owner   entity.ID
	kind    entity.Kind // the owner's kind, for hostility after it left
	skill   api.SkillID
	effect  *cast.EffectDef
	apply   *cast.EffectDef // status areas: the row put on each target a tick
	area    areaKind
	shape   combat.Shape
	dot     combat.DotInstance
	limit   int   // per-tick target cap (0: none)
	potency int64 // heal areas: rank among same-skill areas
	ticked  int64
	root    uint64
	seq     uint64
	marked  bool
	members []entity.ID // aura areas: the targets holding it this tick
}

// AreaSpec is one ground area to spawn (Scene.SpawnArea): the area's
// effects row (its kind, duration and interval), an optional row Apply
// lands on each target inside at every tick, the skill whose max_targets
// caps each tick (empty: no cap), the placed shape and the ground warning
// a damage area outside a cast needs (warning.go).
type AreaSpec struct {
	Effect  string
	Apply   string
	Skill   api.SkillID
	Shape   combat.Shape
	Warning *GroundWarning
}

// areaKindOf is the kind of area effects row d spawns; false when d is no
// area row.
func (s *Scene) areaKindOf(d *cast.EffectDef) (areaKind, bool) {
	switch {
	case d.Interval > 0 && d.Status == "" && d.Kind == kindDamage:
		return areaDamage, true
	case d.Interval > 0 && d.Status == "" && d.Kind == kindHeal && !isRegen(d):
		return areaHeal, true
	case d.Interval > 0 && d.Status == "" && d.Kind == kindTag:
		return areaStatus, true
	case d.Duration > 0 && s.leavesArea(d.Status):
		return areaAura, true
	}
	return 0, false
}

const kindTag = "TAG"

// leavesArea reports a status whose end_rules hold LEAVE_AREA.
func (s *Scene) leavesArea(status string) bool {
	sd, ok := s.statusDef(status)
	return ok && slices.Contains(sd.EndRules, combat.EndLeaveArea)
}

// isAura reports a row a cast that spawns an area holds as a slow area on
// the same shape.
func (s *Scene) isAura(d *cast.EffectDef) bool {
	k, ok := s.areaKindOf(d)
	return ok && k == areaAura && d.Handler == ""
}

// SpawnArea spawns a ground area owned by owner outside a cast (the test
// range, monster mechanics, tests); casts spawn theirs at the commit and
// through Context.SpawnZone. Call it on the loop.
func (s *Scene) SpawnArea(t zone.Tick, owner *entity.Entity, spec AreaSpec) (uint64, error) {
	s.begin(t)
	return s.spawnArea(t, owner, spec, nil, 0)
}

// spawnArea checks spec's rows and starts the area.
func (s *Scene) spawnArea(t zone.Tick, e *entity.Entity, spec AreaSpec, fr *frame, seq uint64) (uint64, error) {
	if s.cfg.Skills == nil {
		return 0, fmt.Errorf("%w: no skill book", errNoRow)
	}
	d, ok := s.cfg.Skills.Book().Effect(spec.Effect)
	if !ok {
		return 0, fmt.Errorf("%w: area effect %q", errNoRow, spec.Effect)
	}
	k, ok := s.areaKindOf(d)
	if !ok {
		return 0, fmt.Errorf("scene: effect %s is not an area row", d.ID)
	}
	var apply *cast.EffectDef
	if spec.Apply != "" {
		if apply, ok = s.cfg.Skills.Book().Effect(spec.Apply); !ok {
			return 0, fmt.Errorf("%w: area apply effect %q", errNoRow, spec.Apply)
		}
		if _, isArea := s.areaKindOf(apply); isArea || k == areaAura {
			return 0, fmt.Errorf("scene: area %s cannot apply %s", d.ID, apply.ID)
		}
	} else if k == areaStatus {
		return 0, fmt.Errorf("scene: status area %s needs a row to apply", d.ID)
	}
	return s.startArea(t, e, d, apply, k, spec, fr, seq)
}

// startArea locks the owner's panel and adds the area; every area goes
// through here, so a damage area outside a cast without a ground warning
// is refused here (areaStart) and a warned one warns here.
func (s *Scene) startArea(t zone.Tick, e *entity.Entity, d, apply *cast.EffectDef, k areaKind, spec AreaSpec,
	fr *frame, seq uint64) (uint64, error) {
	from, err := s.areaStart(t, d, k, spec, fr)
	if err != nil {
		return 0, err
	}
	root, _, marked := s.rootOf(fr)
	if seq == 0 {
		seq = 1
	}
	s.fight.zoneSeq++
	z := groundZone{id: s.fight.zoneSeq, owner: e.ID, kind: e.Kind, skill: spec.Skill, effect: d, apply: apply, area: k,
		shape: spec.Shape, root: root, seq: seq, marked: marked, limit: s.areaLimit(spec.Skill),
		dot: combat.NewDot(strconv.FormatUint(uint64(e.ID), 10), d.ID, e.Stats, d.Coef, d.Flat, from, d.Duration, d.Interval)}
	if k == areaHeal {
		p, err := combat.AreaHealPotency(e.Stats, d.Coef, d.Flat)
		if err != nil {
			return 0, fmt.Errorf("scene: heal area %s: %w", d.ID, err)
		}
		z.potency = p
	}
	s.fight.zones = append(s.fight.zones, z)
	if spec.Warning != nil {
		s.warnGround(t, e, z.id, spec)
	}
	s.emitApplied(t, e, e, d.ID, "", d.Duration, 0, 1, marked)
	return z.id, nil
}

// areaLimit is the per-tick target cap of a skill's areas: its
// max_targets (0: none).
func (s *Scene) areaLimit(id api.SkillID) int {
	if id == "" {
		return 0
	}
	if en, ok := s.cfg.Skills.Book().Entry(id); ok {
		return max(en.Contract.MaxTargets, 0)
	}
	return 0
}

// spawnZone starts the area of row d at shape for a cast's frame (the
// generic commit and Context.SpawnZone); apply is the status area's row.
func (s *Scene) spawnZone(t zone.Tick, e *entity.Entity, d *cast.EffectDef, apply string, shape combat.Shape, fr *frame,
	seq uint64) (uint64, error) {
	_, sk, _ := s.rootOf(fr)
	return s.spawnArea(t, e, AreaSpec{Effect: d.ID, Apply: apply, Skill: sk, Shape: shape}, fr, seq)
}

// shapeOfWarning is the hit area of a cast's warning.
func shapeOfWarning(w *pb.WarningShape) combat.Shape { return hit.ShapeOf(w) }

// shapeOf places an api shape.
func shapeOf(a api.Shape) combat.Shape {
	return combat.Shape{Kind: string(a.Kind), Origin: pt(a.Origin), Facing: uint32(a.Facing), Radius: int64(a.Radius),
		Length: int64(a.Length), Width: int64(a.Width), AngleMdeg: a.AngleMdeg}
}

// zoneTicks lands the due ticks of every ticking area and drops finished
// areas (effect phase). Areas spawned by a tick's hooks are kept and tick
// from their own schedule.
func (s *Scene) zoneTicks(t zone.Tick) {
	for i := 0; i < len(s.fight.zones); i++ {
		z := s.fight.zones[i]
		if z.area == areaAura {
			continue
		}
		for z.ticked < z.dot.TicksUntil(t.At) {
			z.ticked++
			s.fight.zones[i].ticked = z.ticked
			s.zoneTick(t, &z)
		}
	}
	kept := s.fight.zones[:0]
	for _, z := range s.fight.zones {
		if z.live(t.At) {
			kept = append(kept, z)
		}
	}
	clear(s.fight.zones[len(kept):])
	s.fight.zones = kept
}

// live reports an area still running at now: a ticking one until its
// last tick, an aura until its expiry.
func (z *groundZone) live(now num.Millis) bool {
	if z.area == areaAura {
		return now < z.dot.ExpiresAt
	}
	return z.ticked < z.dot.TotalTicks()
}

// ownerOf is z's owner, or a stand-in with its ID and kind after it left.
func (s *Scene) ownerOf(z *groundZone) *entity.Entity {
	if o, ok := s.ents.Get(z.owner); ok {
		return o
	}
	return &entity.Entity{ID: z.owner, Kind: z.kind, Alive: true}
}

// zoneTick lands tick z.ticked on the selected targets, nearest first:
// hit i of tick k has hit sequence seq<<16 + k<<8 + i.
func (s *Scene) zoneTick(t zone.Tick, z *groundZone) {
	owner := s.ownerOf(z)
	picks := s.areaTargets(z, owner)
	for i := range picks {
		tgt, ok := s.ents.Get(picks[i].ID)
		if !ok || !tgt.Alive {
			continue
		}
		seq := z.seq<<dotSeqBase + uint64(z.ticked)<<8 + uint64(i)
		switch z.area {
		case areaDamage:
			s.zoneDamage(t, z, owner, tgt, seq)
		case areaHeal:
			s.zoneHeal(t, z, owner, tgt)
		}
		if z.apply != nil && tgt.Alive {
			if err := s.applyEffect(t, owner, tgt, z.apply, nil, seq); err != nil {
				s.fight.errs++
			}
		}
	}
}

// areaTargets selects z's legal targets inside, at most its cap, in the
// scene's area buffer (reused: valid until the next call).
func (s *Scene) areaTargets(z *groundZone, owner *entity.Entity) []hit.Cand {
	cands := s.fight.areaCands[:0]
	for _, tgt := range s.ents.All() {
		p := tgt.Move.Pos()
		if z.shape.Contains(p) && s.areaLegal(z, owner, tgt, p) {
			cands = append(cands, hit.Cand{ID: tgt.ID, Pos: p})
		}
	}
	s.fight.areaCands = cands
	s.fight.areaPicks = hit.Select(z.shape, 0, cands, z.limit, s.fight.areaPicks)
	return s.fight.areaPicks
}

// areaLegal reports whether tgt at p is a target of z: an ally of the
// owner for a heal area, otherwise a hostile one outside a safe zone; a
// monster walking home is nobody's target.
func (s *Scene) areaLegal(z *groundZone, owner, tgt *entity.Entity, p geom.Pt) bool {
	if !tgt.Alive || tgt.Returning() {
		return false
	}
	if z.area == areaHeal {
		return friendly(owner, tgt)
	}
	return hit.Hostile(owner, tgt) && !s.InSafeZone(p)
}

// friendly reports an ally a heal area of a heals, by the same target
// relation as attacks (hit.Hostile; ISS-328③ 总指挥 2026-12-25).
func friendly(a, b *entity.Entity) bool { return friendlyBy(hit.Hostile, a, b) }

// friendlyBy is friendly under relation hostile: the owner itself always;
// otherwise only an entity of its own kind (players for a player, monsters
// for a monster) that it cannot currently attack. Until P4's relation matrix
// (attack modes, red name, guild) lands in hit.Hostile no player is hostile
// to another, so a player heals every player; from then on a player hostile
// to the caster is never healed.
func friendlyBy(hostile func(a, b *entity.Entity) bool, a, b *entity.Entity) bool {
	if a.ID == b.ID {
		return true
	}
	switch a.Kind {
	case entity.Player, entity.Monster:
		return b.Kind == a.Kind && !hostile(a, b)
	}
	return false
}

// zoneDamage lands one damage tick of z on tgt through the damage
// pipeline with the locked panel (combat.DotTick, rule D1).
func (s *Scene) zoneDamage(t zone.Tick, z *groundZone, owner, tgt *entity.Entity, seq uint64) {
	if s.cfg.Resolver == nil {
		return
	}
	det, err := s.cfg.Resolver.Tick(resolve.TickInput{EventID: z.root, HitSeq: seq, Dot: &z.dot, Attacker: z.owner,
		Skill: z.skill, Target: tgt, Scene: s.combatScene(owner, tgt)})
	if err != nil {
		s.fight.errs++
		return
	}
	s.damaged(t, z.root, z.marked, &det)
	s.threat(owner, tgt, det.Applied.HPDamage)
}

// zoneHeal heals tgt with one tick of z unless a same-skill heal area
// outranks z on tgt (BCD-H1 同阵取最高): base = flat_value + floor(max HP ×
// max_hp_ratio_bps), the owner's panel locked at spawning, area falloff and
// the five-second budget (§6.1, §6.4).
func (s *Scene) zoneHeal(t zone.Tick, z *groundZone, owner, tgt *entity.Entity) {
	if s.outranked(t, z, tgt) {
		return
	}
	if _, err := s.healAs(t, owner, z.dot.Attacker, tgt, z.effect, true, z.marked); err != nil {
		s.fight.errs++
	}
}

// outranked reports another live heal area of z's skill covering tgt with
// a higher potency (equal: the earlier area wins).
func (s *Scene) outranked(t zone.Tick, z *groundZone, tgt *entity.Entity) bool {
	if z.skill == "" {
		return false
	}
	p := tgt.Move.Pos()
	for i := range s.fight.zones {
		o := &s.fight.zones[i]
		if o.id == z.id || o.area != areaHeal || o.skill != z.skill || !o.live(t.At) || o.dot.AppliedAt > t.At {
			continue
		}
		if !o.shape.Contains(p) || !friendly(s.ownerOf(o), tgt) {
			continue
		}
		if o.potency > z.potency || (o.potency == z.potency && o.id < z.id) {
			return true
		}
	}
	return false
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
