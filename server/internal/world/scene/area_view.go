package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Ground area views (P2-C12 持续地面区域状态, 总指挥 2026-12-26; proto
// GroundArea): each player is shown the live ground areas whose origin it
// can see (within the view's leave radius, as ground warnings; every area
// when views are off), one private GroundArea per area with the stance
// hit.AreaStance gives that player. The sync phase compares what each
// player was shown with the areas now: an area that ended is removed
// EXPIRED (its last tick or expiry) or CANCELLED (an early end), one out of
// sight OUT_OF_RANGE; a new or newly visible area is upserted, and so is a
// shown one whose stance changed. Snapshots list the visible areas and
// reset what the player was shown. Steady ticks allocate nothing.
//
// Early end (总指挥 2026-12-26): the caster leaving the map (logging off,
// changing map) ends its areas unless their row sets end_on_caster_leave
// false; its death ends them only when the row sets end_on_caster_death.

// shownArea is one area a player was shown, with the stance it was told.
type shownArea struct {
	id     uint64
	stance pb.GroundAreaStance
}

// areaViewer is what one player has been shown.
type areaViewer struct {
	shown []shownArea
	gen   uint64
}

// areaView is every player's shown areas, the areas cancelled and dropped
// this tick, and this tick's messages (one per area and stance).
type areaView struct {
	viewers   map[entity.ID]*areaViewer
	gen       uint64
	cancelled []uint64
	msgs      []areaMsg
}

type areaMsg struct {
	id     uint64
	stance pb.GroundAreaStance
	msg    *pb.GroundArea
}

// endAreasOf ends early the live areas owner spawned, as its death (dead)
// or its leaving the map ends them by their rows.
func (s *Scene) endAreasOf(owner entity.ID, dead bool) {
	for i := range s.fight.zones {
		z := &s.fight.zones[i]
		if z.owner != owner || z.ended {
			continue
		}
		if (dead && z.effect.EndOnCasterDeath) || (!dead && z.effect.EndOnCasterLeave) {
			z.ended = true
		}
	}
}

// RelationChanged is the hook for a change of who is whose ally or enemy
// (a party join or leave; later attack modes, red name, guild — P2-C12):
// the viewers of ids get their appearances again with the new stance on
// the next sync, and areas pick up a changed stance every sync anyway.
// Call it on the loop after the relation changed.
func (s *Scene) RelationChanged(ids ...entity.ID) {
	if s.syncer != nil {
		s.syncer.RelationChanged(ids...)
	}
}

// areaCancelled records an ended area dropped before this tick's sync.
func (s *Scene) areaCancelled(id uint64) { s.areas.cancelled = append(s.areas.cancelled, id) }

// areaCue is the telegraph asset of a spawned area's shape: its ground
// warning's, else its skill's.
func (s *Scene) areaCue(spec AreaSpec) string {
	if spec.Warning != nil {
		return spec.Warning.Cue
	}
	if s.cfg.Skills == nil {
		return ""
	}
	if d, ok := s.cfg.Skills.Book().Effect(spec.Effect); ok && d.Cue != "" {
		return d.Cue // the row's own presentation (vfx_cue)
	}
	if spec.Skill == "" {
		return ""
	}
	if en, ok := s.cfg.Skills.Book().Entry(spec.Skill); ok {
		return en.Telegraph
	}
	return ""
}

// areaSync sends this tick's ground area news to each player (sync phase,
// before the frames are flushed).
func (s *Scene) areaSync(t zone.Tick) {
	v := &s.areas
	v.gen++
	v.msgs = v.msgs[:0]
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player || e.Conn == "" {
			continue
		}
		if len(s.fight.zones) == 0 && v.viewers[e.ID] == nil {
			continue
		}
		vw := v.viewer(e.ID)
		vw.gen = v.gen
		s.areaRefresh(t, e, vw)
		s.areaEnter(t, e, vw)
	}
	for id, vw := range v.viewers {
		if vw.gen != v.gen {
			delete(v.viewers, id)
		}
	}
	v.cancelled = v.cancelled[:0]
}

func (v *areaView) viewer(id entity.ID) *areaViewer {
	if v.viewers == nil {
		v.viewers = map[entity.ID]*areaViewer{}
	}
	vw := v.viewers[id]
	if vw == nil {
		vw = &areaViewer{}
		v.viewers[id] = vw
	}
	return vw
}

// areaRefresh removes what e no longer sees and upserts the shown areas
// whose stance changed.
func (s *Scene) areaRefresh(t zone.Tick, e *entity.Entity, vw *areaViewer) {
	kept := vw.shown[:0]
	for _, sh := range vw.shown {
		z := s.zoneByID(sh.id)
		reason := pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_UNSPECIFIED
		switch {
		case z == nil && s.wasCancelled(sh.id), z != nil && z.ended:
			reason = pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_CANCELLED
		case z == nil || !z.live(t.At):
			reason = pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_EXPIRED
		case !s.seesArea(e, z):
			reason = pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_OUT_OF_RANGE
		}
		if reason != pb.GroundAreaRemoveReason_GROUND_AREA_REMOVE_REASON_UNSPECIFIED {
			s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_GroundAreaRemoved{
				GroundAreaRemoved: &pb.GroundAreaRemoved{AreaId: sh.id, Reason: reason}}}})
			continue
		}
		if st := s.areaStance(z, e); st != sh.stance {
			sh.stance = st
			s.emitArea(t, e, z, st)
		}
		kept = append(kept, sh)
	}
	clear(vw.shown[len(kept):])
	vw.shown = kept
}

// areaEnter upserts the live areas e sees and was not shown.
func (s *Scene) areaEnter(t zone.Tick, e *entity.Entity, vw *areaViewer) {
	for i := range s.fight.zones {
		z := &s.fight.zones[i]
		if !z.live(t.At) || vw.has(z.id) || !s.seesArea(e, z) {
			continue
		}
		st := s.areaStance(z, e)
		vw.shown = append(vw.shown, shownArea{id: z.id, stance: st})
		s.emitArea(t, e, z, st)
	}
}

func (vw *areaViewer) has(id uint64) bool {
	for _, sh := range vw.shown {
		if sh.id == id {
			return true
		}
	}
	return false
}

func (s *Scene) wasCancelled(id uint64) bool {
	for _, c := range s.areas.cancelled {
		if c == id {
			return true
		}
	}
	return false
}

func (s *Scene) zoneByID(id uint64) *groundZone {
	for i := range s.fight.zones {
		if s.fight.zones[i].id == id {
			return &s.fight.zones[i]
		}
	}
	return nil
}

// seesArea reports whether player e can see z's origin.
func (s *Scene) seesArea(e *entity.Entity, z *groundZone) bool {
	if s.views == nil {
		return true
	}
	r := s.cfg.AOI.Leave
	return geom.Dist2(e.Move.Pos(), z.shape.Origin) <= r*r
}

// areaStance is how viewer sees z (hit.AreaStance, the one rule).
func (s *Scene) areaStance(z *groundZone, viewer *entity.Entity) pb.GroundAreaStance {
	return hit.AreaStance(z.area == areaHeal, s.ownerOf(z), viewer)
}

func (s *Scene) emitArea(t zone.Tick, e *entity.Entity, z *groundZone, st pb.GroundAreaStance) {
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_GroundAreaUpsert{GroundAreaUpsert: s.areaMessage(z, st)}}})
}

// areaMessage is z's GroundArea with stance st, shared by the viewers of
// one stance this tick.
func (s *Scene) areaMessage(z *groundZone, st pb.GroundAreaStance) *pb.GroundArea {
	for _, m := range s.areas.msgs {
		if m.id == z.id && m.stance == st {
			return m.msg
		}
	}
	m := &pb.GroundArea{AreaId: z.id, CasterEntityId: uint64(z.owner), SkillId: string(z.skill), EffectId: z.effect.ID,
		Shape: warningShapeOf(z.shape, z.cue), StartedAtUnixMs: int64(z.born), ExpiresAtUnixMs: int64(z.dot.ExpiresAt),
		Kind: areaKinds[z.area], Stance: st, RootEventId: z.root}
	if z.area != areaAura {
		m.TickIntervalMs = uint32(z.dot.Interval)
	}
	s.areas.msgs = append(s.areas.msgs, areaMsg{id: z.id, stance: st, msg: m})
	return m
}

var areaKinds = map[areaKind]pb.GroundAreaKind{
	areaDamage: pb.GroundAreaKind_GROUND_AREA_KIND_DAMAGE, areaHeal: pb.GroundAreaKind_GROUND_AREA_KIND_HEAL,
	areaStatus: pb.GroundAreaKind_GROUND_AREA_KIND_STATUS, areaAura: pb.GroundAreaKind_GROUND_AREA_KIND_SLOW,
}

// areaSnapshot lists the live areas player e sees for its snapshot
// (sync.Config.GroundAreas) and records them as what it has been shown.
func (s *Scene) areaSnapshot(e *entity.Entity) []*pb.GroundArea {
	vw := s.areas.viewer(e.ID)
	vw.gen = s.areas.gen
	vw.shown = vw.shown[:0]
	var out []*pb.GroundArea
	for i := range s.fight.zones {
		z := &s.fight.zones[i]
		if !z.live(s.at) || !s.seesArea(e, z) {
			continue
		}
		st := s.areaStance(z, e)
		vw.shown = append(vw.shown, shownArea{id: z.id, stance: st})
		out = append(out, s.areaMessage(z, st))
	}
	return out
}
