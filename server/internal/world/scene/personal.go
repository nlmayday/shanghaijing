package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Personal quest units (P2-A20; personal package). A player whose
// unfinished objective waits for a unit's event and who stands in its
// trigger circle gets the unit's monster at the circle's centre, built
// from its own quest_personal template like any monster (stats recomputed
// whole from rank and node). The monster exists for that player only
// (entity.OnlyFor): the views show it to nobody else and entity.Apart
// keeps everyone else out of its target legality, its threat table and
// its areas, both ways. It belongs to no spawn pool (no budget), and its
// death settles no kill (no drops, cultivation or spirit stones): the
// owner is handed one KILL fact of its template instead, which only an
// objective waiting for it counts.
//
// Each tick after the movement phase the units are judged: the owner gone
// from the map (a disconnect, a map change), farther than the leave radius
// from the centre or no longer waiting for the event takes the unit off
// (DESPAWNED). One unit per player at a time. After a defeat the unit does
// not come back until the owner leaves the circle or the quest log the
// loop holds changes (the kill counted). Everything here is memory of the
// loop only.

// PersonalUnit is a configured personal unit resolved on this map: its
// trigger marker's centre and its monster template.
type PersonalUnit struct {
	personal.Def
	Center   geom.Pt
	Template spawn.Template
}

// personalRun is one player's personal unit: ent is the monster, 0 after
// its defeat while the respawn is held (version: the owner's quest log
// version at the defeat).
type personalRun struct {
	unit      int
	character port.CharacterID
	owner     entity.ID
	ent       entity.ID
	version   int64
}

// personalStep judges the units in play and gives the players in a
// circle theirs (movement phase). Nothing runs without configured units.
func (s *Scene) personalStep(t zone.Tick) {
	if len(s.cfg.PersonalUnits) == 0 {
		return
	}
	kept := s.personals[:0]
	for _, r := range s.personals {
		if s.personalKept(t, &r) {
			kept = append(kept, r)
		}
	}
	clear(s.personals[len(kept):])
	s.personals = kept
	for _, e := range s.ents.All() { // a unit added now is appended past the range
		if e.Kind == entity.Player {
			s.personalSpawn(e)
		}
	}
}

// personalKept reports whether r stays; a unit whose owner left, went too
// far or no longer waits for its event is taken off.
func (s *Scene) personalKept(t zone.Tick, r *personalRun) bool {
	u := &s.cfg.PersonalUnits[r.unit]
	p, ok := s.ents.Get(r.owner)
	here := ok && p.Character == r.character
	if r.ent == 0 {
		return here && p.Skills.Quests.Version == r.version && within(p.Move.Pos(), u.Center, u.TriggerRadius)
	}
	if !here || !personalWanted(p, u) || !within(p.Move.Pos(), u.Center, u.LeaveRadius) {
		s.personalDespawn(t, r.ent)
		return false
	}
	_, alive := s.ents.Get(r.ent)
	return alive
}

// personalWanted reports whether player p's objectives wait for u's event.
func personalWanted(p *entity.Entity, u *PersonalUnit) bool {
	return p.Skills.QuestsLoaded && p.Skills.Quests.Watching(u.Kind, u.Ref)
}

// personalSpawn gives living player e the first unit whose circle it
// stands in and whose event it waits for, unless it has one.
func (s *Scene) personalSpawn(e *entity.Entity) {
	if !e.Alive || !e.Skills.QuestsLoaded {
		return
	}
	for i := range s.personals {
		if s.personals[i].character == e.Character {
			return
		}
	}
	for i := range s.cfg.PersonalUnits {
		u := &s.cfg.PersonalUnits[i]
		if personalWanted(e, u) && within(e.Move.Pos(), u.Center, u.TriggerRadius) {
			s.personalAdd(e, i)
			return
		}
	}
}

// personalAdd builds unit i's monster at its centre for player e.
func (s *Scene) personalAdd(e *entity.Entity, i int) {
	u := &s.cfg.PersonalUnits[i]
	if s.cfg.Monsters == nil {
		return
	}
	m, err := s.cfg.Monsters.Monster(u.Template.At(0), u.Center)
	if err != nil {
		s.personalErrs++
		return
	}
	m.Home = entity.Home{Pos: u.Center, ReturnRadius: u.LeaveRadius}
	m.OnlyFor = e.ID
	added, err := s.ents.Add(m)
	if err != nil {
		s.personalErrs++
		return
	}
	s.personals = append(s.personals, personalRun{unit: i, character: e.Character, owner: e.ID, ent: added.ID})
}

// PersonalErrors counts personal units that could not be built (never
// expected: assembly checks the templates).
func (s *Scene) PersonalErrors() uint64 { return s.personalErrs }

// personalDied hands the owner of dead personal unit e its KILL fact and
// holds the respawn (death phase; no kill settlement).
func (s *Scene) personalDied(t zone.Tick, e *entity.Entity) {
	p, ok := s.ents.Get(e.OnlyFor)
	if !ok || p.Kind != entity.Player {
		return
	}
	s.questFact(p, QuestFact{Kind: port.QuestKill, Ref: e.Template, Map: s.cfg.MapID, At: t.At, Root: e.Death.Root})
	for i := range s.personals {
		if s.personals[i].ent == e.ID {
			s.personals[i].ent, s.personals[i].version = 0, p.Skills.Quests.Version
		}
	}
}

// personalDespawn takes personal unit id off the map: its cast ends, its
// areas end as on leaving, auto attacks on it stop, hit counts on it go.
func (s *Scene) personalDespawn(t zone.Tick, id entity.ID) {
	e, ok := s.ents.Get(id)
	if !ok {
		return
	}
	if s.cfg.Skills != nil {
		if o, ok := s.cfg.Skills.Abort(e); ok {
			s.resolved(t, e, o)
		}
	}
	s.endAreasOf(id, false)
	for _, p := range s.ents.All() {
		if p.Auto.On && p.Auto.Target == id {
			s.stopAuto(t, p, pb.AutoAttackStopReason_AUTO_ATTACK_STOP_REASON_TARGET_INVALID)
		}
	}
	s.despawn(id)
	s.forgetTarget(id)
}
