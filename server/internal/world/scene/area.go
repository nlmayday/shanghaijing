package scene

import (
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Slow areas (aura kind, zones.go): every loop tick after movement each
// live aura area takes its targets inside (hostile, capped by the skill's
// max_targets, nearest first) as its members; first every instance an
// area holds on a non-member ends (LEAVE_AREA: off the tick its holder
// leaves), then each member without the area's instance gets one, from
// the area's owner and skill, expiring with the area. Removal comes first
// so a target leaving one of two overlapping areas of one owner is taken
// over by the other in the same tick. A member whose instance something
// else removed (a cleanse) gets it again, as with the terrain's slow zones
// (hazards.go).

// areaAuras keeps the aura areas' instances in step with where entities
// stand (movement phase, after hazards).
func (s *Scene) areaAuras(t zone.Tick) {
	if !s.hasAuras() {
		return
	}
	for i := range s.fight.zones {
		z := &s.fight.zones[i]
		if z.area != areaAura {
			continue
		}
		z.members = z.members[:0]
		if z.live(t.At) {
			for _, c := range s.areaTargets(z, s.ownerOf(z)) {
				z.members = append(z.members, c.ID)
			}
		}
	}
	for i := range s.fight.zones {
		if z := &s.fight.zones[i]; z.area == areaAura {
			s.auraLeave(t, z)
		}
	}
	for i := range s.fight.zones {
		if z := &s.fight.zones[i]; z.area == areaAura && z.live(t.At) {
			s.auraEnter(t, z)
		}
	}
}

func (s *Scene) hasAuras() bool {
	for i := range s.fight.zones {
		if s.fight.zones[i].area == areaAura {
			return true
		}
	}
	return false
}

// auraLeave ends z's instances on the entities that are not its members.
func (s *Scene) auraLeave(t zone.Tick, z *groundZone) {
	for _, e := range s.ents.All() {
		if slices.Contains(z.members, e.ID) || !holdsArea(e, z.id) {
			continue
		}
		id := z.id
		s.removeWhere(t, e, func(x *entity.Effect) bool { return x.Area == id }, api.EndLeaveArea)
	}
}

// auraEnter puts z's instance on each member without one from z's owner.
func (s *Scene) auraEnter(t zone.Tick, z *groundZone) {
	owner := s.ownerOf(z)
	d := z.effect
	for _, id := range z.members {
		e, ok := s.ents.Get(id)
		if !ok || holdsAura(e, z) {
			continue
		}
		inst := entity.Effect{Effect: d.ID, Status: d.Status, Source: z.owner, Skill: z.skill, Stacks: 1, Value: magnitude(d),
			AppliedAt: t.At, ExpiresAt: z.dot.ExpiresAt, Root: z.root, Area: z.id}
		before, after, err := s.addInstance(e, inst)
		if err != nil {
			s.fight.errs++
			continue
		}
		if !s.justHeld(e) {
			s.emitApplied(t, owner, e, d.ID, d.Status, z.dot.ExpiresAt-t.At, before, after, z.marked)
		}
	}
}

// holdsArea reports an instance held by area on e (effective or held).
func holdsArea(e *entity.Entity, area uint64) bool {
	for i := range e.Combat.Effects {
		if e.Combat.Effects[i].Area == area {
			return true
		}
	}
	for i := range e.Combat.Held {
		if e.Combat.Held[i].Area == area {
			return true
		}
	}
	return false
}

// holdsAura reports an area instance of z's row from z's owner on e (from
// z or from another area of the same owner and row).
func holdsAura(e *entity.Entity, z *groundZone) bool {
	match := func(x *entity.Effect) bool {
		return x.Area != 0 && x.Effect == z.effect.ID && x.Source == z.owner && x.Skill == z.skill
	}
	for i := range e.Combat.Effects {
		if match(&e.Combat.Effects[i]) {
			return true
		}
	}
	for i := range e.Combat.Held {
		if match(&e.Combat.Held[i]) {
			return true
		}
	}
	return false
}
