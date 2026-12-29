package scene

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Slow zones (P2-A14; world/hazard_zones SLOW_ZONE, the map's slow_zones):
// standing in one puts the hazard's slow effect on the entity as an
// instance without expiry from the entity itself; leaving takes it off
// (LEAVE_AREA). The slow status stacks by its dictionary rule (HIGHEST),
// one instance per source (ISS-273②, status/held.go): a skill slow and the
// zone's slow are never multiplied, the higher one counts, and the other
// is kept and takes over when the higher one ends; leaving the zone takes
// only the zone's instance off, a skill slow keeps its own expiry. The
// zone's source is the holder itself with the hazard's effect and no
// skill. While the entity stays its zone instance is put back if anything
// else removed it (a cleanse).

// Hazard is one slow zone hazard: the effect it applies and whom it
// applies to (applies_to).
type Hazard struct {
	Effect   string
	Players  bool
	Monsters bool
}

const kindStat = "STAT"

// slowZones is the map's slow zone query (mapdata.Map implements it).
type slowZones interface {
	SlowZoneAt(geom.Pt) (mapdata.SlowZone, bool)
}

// magnitude is the value HIGHEST stack rules compare for an applied
// effect: a STAT effect's amount without its sign (a slow's flat_value is
// negative), the flat_value otherwise.
func magnitude(d *cast.EffectDef) int64 {
	if d.Kind == kindStat && d.Flat < 0 {
		return -d.Flat
	}
	return d.Flat
}

// hazards keeps the slow zones' slows in step with where entities stand
// (after movement).
func (s *Scene) hazards(t zone.Tick) {
	z, ok := s.terrain.(slowZones)
	if !ok || len(s.cfg.Hazards) == 0 {
		return
	}
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player && e.Kind != entity.Monster {
			continue
		}
		id := ""
		if sz, in := z.SlowZoneAt(e.Move.Pos()); in && e.Alive && s.hazardApplies(sz.HazardID, e) {
			id = sz.HazardID
		}
		if e.Hazard != "" && e.Hazard != id {
			s.leaveHazard(t, e)
		}
		e.Hazard = id
		if id != "" {
			s.keepHazard(t, e, s.cfg.Hazards[id])
		}
	}
}

func (s *Scene) hazardApplies(id string, e *entity.Entity) bool {
	h, ok := s.cfg.Hazards[id]
	if !ok {
		return false
	}
	if e.Kind == entity.Monster {
		return h.Monsters
	}
	return h.Players
}

// keepHazard puts h's slow on e unless e holds the zone's instance
// (effective or held).
func (s *Scene) keepHazard(t zone.Tick, e *entity.Entity, h Hazard) {
	if s.cfg.Skills == nil {
		return
	}
	d, ok := s.cfg.Skills.Book().Effect(h.Effect)
	if !ok || d.Status == "" {
		return
	}
	if hasZoneSlow(e.Combat.Effects, e.ID, d.ID) || hasZoneSlow(e.Combat.Held, e.ID, d.ID) {
		return
	}
	inst := entity.Effect{Effect: d.ID, Status: d.Status, Source: e.ID, Stacks: 1, Value: magnitude(d), AppliedAt: t.At}
	if _, _, err := s.addInstance(e, inst); err != nil {
		s.fight.errs++
	}
}

// hasZoneSlow reports a zone instance of effect on holder among xs: from
// the holder itself, without skill or expiry.
func hasZoneSlow(xs []entity.Effect, holder entity.ID, effect string) bool {
	for i := range xs {
		if x := &xs[i]; x.Effect == effect && x.Source == holder && x.Skill == "" && x.ExpiresAt == 0 {
			return true
		}
	}
	return false
}

// leaveHazard takes the slow of the zone e stood in off e.
func (s *Scene) leaveHazard(t zone.Tick, e *entity.Entity) {
	effect := s.cfg.Hazards[e.Hazard].Effect
	s.removeWhere(t, e, func(x *entity.Effect) bool {
		return x.Effect == effect && x.Source == e.ID && x.ExpiresAt == 0
	}, api.EndLeaveArea)
	e.Hazard = ""
}

// holderStat: the status categories whose generic STAT row is an
// attribute source of the holder (SLOW, ANTI_HEAL, STAT_DEBUFF).
func holderStat(c combat.StatusCategory) bool {
	return c == combat.CategorySlow || c == combat.CategoryAntiHeal || c == combat.CategoryStatDebuff
}

// slowSource appends the attribute source of a generic slow instance (a
// status of category SLOW applied by a STAT effect without a handler): its
// effect's flat_value on its stat_id, combat layer (DEC-2026-092: a slow
// is a negative MOVE_SPEED_BONUS source). Other generic instances add no
// source.
func (s *Scene) slowSource(x *entity.Effect, dst []attr.Source) []attr.Source {
	return s.statSource(x, dst, false)
}

// genericSource is the row stat of a generic instance: the holder-stat
// statuses (slowSource) and BUFF_STAT (P2-A06: 金身诀's damage reduction,
// 不动壁's block rate and block reduction are rows the kernel reads; rule
// D3 way 1).
func (s *Scene) genericSource(x *entity.Effect, dst []attr.Source) []attr.Source {
	return s.statSource(x, dst, true)
}

// handlerStatSource is the row stat of a handler instance: a STAT row's
// own stat_id and flat_value, for the holder-stat statuses and BUFF_STAT
// (the kernel reads the row, the handler adds only extra Sources; P2-F04
// 御风诀炼气's speed). A node mounted without status gives none.
func (s *Scene) handlerStatSource(x *entity.Effect, dst []attr.Source) []attr.Source {
	return s.statSource(x, dst, true)
}

func (s *Scene) statSource(x *entity.Effect, dst []attr.Source, withBuff bool) []attr.Source {
	if x.Status == "" || s.cfg.Skills == nil {
		return dst
	}
	sd, ok := s.statusDef(x.Status)
	if !ok || !holderStat(sd.Category) && !(withBuff && sd.Category == combat.CategoryBuffStat) {
		return dst
	}
	d, ok := s.cfg.Skills.Book().Effect(x.Effect)
	if !ok || d.Kind != kindStat || d.StatID == "" {
		return dst
	}
	raw := d.Flat
	if x.SelfScaled { // applied by its holder in player combat (05 §6.5)
		raw = combat.SelfScaledStat(s.cfg.Skills.Book().Combat(), raw)
	}
	src := attr.Source{ID: attr.SourceID(fmt.Sprintf("effect:%s@%d", d.ID, x.Source)), Group: attr.Group(x.Status),
		Stat: attr.StatID(d.StatID), Kind: attr.KindFixed, Layer: attr.LayerCombat, Raw: raw}
	if d.Coef != 0 { // coefficient_fp is a ratio of the stat (W02 atk_down -10%, ISS-302)
		src.Kind, src.Raw = attr.KindRatio, int64(d.Coef)*num.BPSScale/num.RatioScale
	}
	return append(dst, src)
}
