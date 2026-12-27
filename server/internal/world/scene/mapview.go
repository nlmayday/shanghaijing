package scene

import (
	"fmt"
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Waystone entities and the map view (P2-S07h; 04_ux/02 UI-MAP-001,
// UI-MAP-002; 02_requirements/24 §6.1). Each camp waystone of the map
// (Config.Waystones without Plain) stands as an inert entity on its
// marker; whether a viewer activated it is per viewer (the viewer's
// loadout Waystones, read before the join and extended on the loop when
// an activation commits). The map view goes with every snapshot and, as a
// private WorldEvent, after a committed activation and a quest tracker
// change.

// placeWaystones adds the map's camp waystones at their markers.
func (s *Scene) placeWaystones() error {
	s.waystoneEnts = map[string]entity.ID{}
	for _, w := range s.cfg.Waystones {
		if w.Plain {
			continue
		}
		e, err := s.ents.Add(entity.Entity{Kind: entity.Waystone, Alive: true, Move: move.NewMover(w.Center, 0, 0),
			Profile: entity.Profile{LandmarkID: w.ID, LandmarkNameKey: w.NameKey}})
		if err != nil {
			return fmt.Errorf("scene: waystone %s: %w", w.ID, err)
		}
		s.waystoneEnts[w.ID] = e.ID
	}
	return nil
}

// mapView is player e's map view on this map; nil without Config.MapView.
func (s *Scene) mapView(e *entity.Entity) *pb.MapView {
	return mapview.Build(s.cfg.MapView, s.cfg.MapID, s.cfg.MapSites,
		mapview.Player{Maps: e.Skills.Maps, Waystones: e.Skills.Waystones, Quests: e.Skills.Quests.Tracks})
}

// emitMapView sends player e its map view now (private).
func (s *Scene) emitMapView(t zone.Tick, e *entity.Entity) {
	v := s.mapView(e)
	if v == nil {
		return
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_MapView{MapView: v}}})
}

// WaystoneActivated records that character c's activation of waystone id
// committed (P2-B12): the loadout lists it, the player sees this map's
// waystone entity again as activated and gets a new map view. A waystone
// already listed, or a character no longer here, changes nothing.
func (s *Scene) WaystoneActivated(t zone.Tick, c port.CharacterID, id string) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || slices.Contains(e.Skills.Waystones, id) {
		return
	}
	ws := append(slices.Clone(e.Skills.Waystones), id)
	slices.Sort(ws)
	e.Skills.Waystones = ws
	if ent, ok := s.waystoneEnts[id]; ok && s.syncer != nil {
		s.syncer.Reshow(e.ID, ent)
	}
	s.emitMapView(t, e)
}
