package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/escort"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Escorts (P2-A18; escort package). A player whose objective waits for an
// escort's mechanic event opens the escort NPC's menu within the escort's
// start radius: a copy of the NPC (kind NPC, so nobody's target and in no
// threat table) appears at the stand, seen by the escorter only
// (entity.OnlyFor), while the stand NPC is hidden from the escorter alone
// (entity.HiddenFrom) and stays put for everyone else. The copy walks the
// checkpoints on the navmesh at the escort's speed. One escort per NPC
// and per player at a time.
//
// Each tick after the movement phase the run judges the copy and its
// escorter (escort.Run.Step). A checkpoint reached hands the escort's
// MECHANIC fact out of the loop for it and for every checkpoint reached
// before (fixed roots: the quest book counts each once, so a failed
// record is retried by the next one and a restart counts nothing twice).
// Away from the radius the copy waits, too long the escort ends; stuck it
// goes back to the last checkpoint reached. The escorter leaving the map
// (a disconnect too), dying or no longer waiting for the event ends the
// escort: the copy leaves (DESPAWNED), the stand NPC shows again; the
// checkpoints reached stay counted in the book. Everything here is memory
// of the loop only.

// escortRun is one escort in progress on this map.
type escortRun struct {
	run       *escort.Run
	character port.CharacterID
	escorter  entity.ID
	stand     entity.ID
	copy      entity.ID
	seq       uint32
	// told is the state last sent to the escorter (EscortStateChanged).
	told escortTold
}

// escortTold is one EscortStateChanged as far as change goes.
type escortTold struct {
	state     pb.EscortState
	abandonAt num.Millis
	reached   int
}

// escortEnds maps the run's ends to the wire; LeftMap has no entry: the
// escorter is not here to be told.
var escortEnds = map[escort.End]pb.EscortEnd{
	escort.Success:       pb.EscortEnd_ESCORT_END_SUCCESS,
	escort.Abandoned:     pb.EscortEnd_ESCORT_END_ABANDONED_TOO_FAR,
	escort.Died:          pb.EscortEnd_ESCORT_END_ESCORTER_DIED,
	escort.ObjectiveGone: pb.EscortEnd_ESCORT_END_OBJECTIVE_GONE,
}

// escortStart starts the escort of the stand NPC id for player e when one
// is configured and may start (escortStart is called after e's menu of
// that NPC opened).
func (s *Scene) escortStart(t zone.Tick, e *entity.Entity, id entity.ID) {
	st, isNPC := s.npcs[id]
	n, there := s.ents.Get(id)
	if !isNPC || !there || len(s.cfg.Escorts) == 0 {
		return
	}
	route, ok := s.escortRoute(st.NPC)
	if !ok || !s.escorting(e, route.Def) || !within(e.Move.Pos(), n.Move.Pos(), route.StartRadius) {
		return
	}
	for _, r := range s.escorts {
		if r.stand == id || r.character == e.Character {
			return
		}
	}
	run := escort.NewRun(route, n.Move.Pos(), t.At)
	// An interrupted escort goes on from the last checkpoint the book
	// counted (总指挥 2026-12-26).
	at := run.Resume(e.Skills.Quests.Progress(port.QuestMechanic, route.Mechanic), t.At)
	c := entity.Entity{Kind: entity.NPC, Alive: true, Move: move.NewMover(at, n.Move.Facing(), t.At),
		Profile: n.Profile, OnlyFor: e.ID}
	if i, ok := attr.StatMoveSpeed.Index(); ok {
		c.Stats.Values[i] = route.Speed
	}
	added, err := s.ents.Add(c)
	if err != nil {
		return
	}
	n.HiddenFrom = e.ID
	r := &escortRun{run: run, character: e.Character,
		escorter: e.ID, stand: id, copy: added.ID}
	s.escorts = append(s.escorts, r)
	s.escortTell(t, r, pb.EscortState_ESCORT_STATE_FOLLOWING, escort.None)
}

// escortRoute is the escort of NPC npc on this map.
func (s *Scene) escortRoute(npc string) (escort.Route, bool) {
	for _, r := range s.cfg.Escorts {
		if r.NPC == npc {
			return r, true
		}
	}
	return escort.Route{}, false
}

// escorting reports whether player e may escort d: alive, its objective
// waiting for d's event.
func (s *Scene) escorting(e *entity.Entity, d escort.Def) bool {
	return e.Kind == entity.Player && e.Alive && e.Skills.QuestsLoaded && e.Skills.Quests.Watching(port.QuestMechanic, d.Mechanic)
}

// escortsStep judges every escort in progress (movement phase).
func (s *Scene) escortsStep(t zone.Tick) {
	if len(s.escorts) == 0 {
		return
	}
	kept := s.escorts[:0]
	for _, r := range s.escorts {
		if s.escortStep(t, r) {
			kept = append(kept, r)
			continue
		}
		s.escortEnd(r)
	}
	clear(s.escorts[len(kept):])
	s.escorts = kept
}

// escortStep advances r; false when the escort is over.
func (s *Scene) escortStep(t zone.Tick, r *escortRun) bool {
	c, ok := s.ents.Get(r.copy)
	if !ok {
		return false
	}
	p, o := s.escortObserve(t, r, c)
	v := r.run.Step(o)
	if v.Arrived {
		s.escortFacts(t, p, r)
	}
	if v.End != escort.None {
		s.escortTell(t, r, pb.EscortState_ESCORT_STATE_ENDED, v.End)
		return false
	}
	state := pb.EscortState_ESCORT_STATE_FOLLOWING
	switch {
	case v.Halt:
		r.seq++
		c.Move.Stop(r.seq, c.Move.Facing())
	case v.Unstick:
		c.Move.Place(r.run.Back())
		state = pb.EscortState_ESCORT_STATE_RECOVERING
	}
	if r.run.Waiting {
		state = pb.EscortState_ESCORT_STATE_WAITING
	} else if !c.Move.Moving() {
		s.escortWalk(c, r)
	}
	s.escortTell(t, r, state, escort.None)
	return true
}

// escortObserve is r's escorter (nil when not on the map) and the
// observation of this tick.
func (s *Scene) escortObserve(t zone.Tick, r *escortRun, c *entity.Entity) (*entity.Entity, escort.Observation) {
	o := escort.Observation{Now: t.At, Escort: c.Move.Pos()}
	p, here := s.ents.Get(r.escorter)
	switch {
	case !here || p.Character != r.character:
		return nil, o // escort.LeftMap
	case !p.Alive:
		o.Why = escort.Died
	case !s.escorting(p, r.run.Route.Def):
		o.Why = escort.ObjectiveGone
	default:
		o.Present, o.Escorter = true, p.Move.Pos()
	}
	return p, o
}

// escortTell sends the escorter r's state when it changed (state,
// checkpoints reached or abandon countdown), and the end once. Nothing is
// built otherwise; an escorter no longer here is not told.
func (s *Scene) escortTell(t zone.Tick, r *escortRun, state pb.EscortState, end escort.End) {
	now := escortTold{state: state, abandonAt: r.run.AbandonAt(), reached: r.run.Reached}
	if state == pb.EscortState_ESCORT_STATE_ENDED {
		now.abandonAt = 0
	}
	reason, told := escortEnds[end]
	if now == r.told || (end != escort.None && !told) {
		return
	}
	r.told = now
	d := r.run.Route.Def
	s.Emit(t, wsync.Event{Subject: r.escorter, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EscortStateChanged{
		EscortStateChanged: &pb.EscortStateChanged{EscortEntityId: uint64(r.copy), EscortId: d.ID, MechanicEventId: d.Mechanic,
			State: state, AbandonAtUnixMs: int64(now.abandonAt), EndReason: reason,
			CheckpointsReached: uint32(now.reached), CheckpointCount: uint32(len(r.run.Route.Points))}}}})
}

// escortWalk sends the copy towards its next checkpoint.
func (s *Scene) escortWalk(c *entity.Entity, r *escortRun) {
	goal := r.run.Target()
	s.wps = s.wps[:0]
	if s.cfg.Pather != nil {
		wps, err := s.cfg.Pather.Path(c.Move.Pos(), goal, s.wps)
		if err != nil || len(wps) < 2 {
			return // no path: stuck until the stuck rule moves it
		}
		s.wps = wps[1:]
	} else {
		s.wps = append(s.wps, goal)
	}
	r.seq++
	c.Move.Path(r.seq, s.wps, s.terrain, c.Lock())
}

// escortFacts hands out the escort's fact for every checkpoint reached
// so far, the newest last.
func (s *Scene) escortFacts(t zone.Tick, p *entity.Entity, r *escortRun) {
	d := r.run.Route.Def
	for n := 1; n <= r.run.Reached; n++ {
		s.questFact(p, QuestFact{Kind: port.QuestMechanic, Ref: d.Mechanic, Map: s.cfg.MapID, At: t.At,
			RootID: escort.Root(int64(r.character), s.cfg.MapID, d.ID, n)})
	}
}

// escortEnd takes r's copy off the map and shows the stand NPC again.
func (s *Scene) escortEnd(r *escortRun) {
	s.despawn(r.copy)
	if n, ok := s.ents.Get(r.stand); ok && n.HiddenFrom == r.escorter {
		n.HiddenFrom = 0
	}
}
