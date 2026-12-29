package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
)

// Travel configuration (P2-A15): the recall rules (npc/recall_rules),
// each run map's camp waystones (world/landmarks rows with is_waystone on
// the map's LANDMARK markers) and the teleport routes leaving each run map
// (npc/transport; the landing is the destination's spawn point spawn_id).
// A route to a map not run here is kept and refused before any fee.
const (
	landmarksTable = "world/landmarks"
	markerLandmark = "LANDMARK"
	markerInteract = "INTERACT"
)

func (r *Runtime) bindTravel(src bind.Source, opt Options) error {
	var err error
	if r.recall, err = travel.Bind(src); err != nil {
		return err
	}
	// The recall rules' blocked states share the exits' registry; an
	// unregistered name fails assembly (ISS-276).
	if r.recallBlocks, err = scene.ResolveRecallBlocks(opt.exitBlocks(), r.recall); err != nil {
		return err
	}
	if err := r.bindCamps(src); err != nil {
		return err
	}
	if err := r.bindWaystones(src); err != nil {
		return err
	}
	r.bindInteracts()
	if err := r.bindInteractGroups(src); err != nil {
		return err
	}
	return r.bindTeleports(src)
}

// bindWaystones reads each run map's landmarks: the waystones, and the
// ordinary landmarks whose map marker is enabled (Plain, P2-S07e,
// ISS-333②: walking in records a discovery for the exploration
// objectives). An ordinary landmark with a disabled marker is not
// discovered yet.
func (r *Runtime) bindWaystones(src bind.Source) error {
	r.waystones = map[port.MapID][]scene.Waystone{}
	for _, row := range src.ActiveRows(landmarksTable) {
		w, _ := row["is_waystone"].(bool)
		id, _ := row["landmark_id"].(string)
		m, _ := row["map_id"].(string)
		mr, ok := r.maps[port.MapID(m)]
		if !ok {
			continue // the map is not run here
		}
		markerID, _ := row["marker_id"].(string)
		mk, ok := mr.in.Map.Marker(markerID)
		if !ok || mk.Type != markerLandmark {
			return fmt.Errorf("landmark %s: no LANDMARK marker %s on %s", id, markerID, m)
		}
		radius, ok := mapsrc.MM(row["discover_radius_m"])
		if !ok || radius <= 0 {
			return fmt.Errorf("landmark %s: discover_radius_m %v is not a positive length", id, row["discover_radius_m"])
		}
		if !w && !mk.Enabled {
			continue
		}
		key, _ := row["display_name_key"].(string)
		r.waystones[port.MapID(m)] = append(r.waystones[port.MapID(m)],
			scene.Waystone{ID: id, NameKey: key, Center: mk.Center, RadiusMM: radius, Plain: !w})
	}
	return nil
}

// bindInteracts reads each run map's interaction points: its INTERACT
// markers, enabled or not (P2-S07e; the loop refuses a disabled one).
func (r *Runtime) bindInteracts() {
	r.interacts = map[port.MapID][]scene.Interact{}
	for id, mr := range r.maps {
		for _, mk := range mr.in.Map.Markers() {
			if mk.Type == markerInteract {
				r.interacts[id] = append(r.interacts[id],
					scene.Interact{ID: mk.ID, Center: mk.Center, RadiusMM: mk.RadiusMM, Enabled: mk.Enabled})
			}
		}
	}
}

// bindInteractGroups reads the ordered interaction groups (P2-A19): every
// marker of a group on a run map must be one of its INTERACT markers;
// groups of maps not run here are kept (never looked up).
func (r *Runtime) bindInteractGroups(src bind.Source) error {
	set, err := igroup.SetFrom(src.ActiveRows(igroup.Table))
	if err != nil {
		return fmt.Errorf("world: %w", err)
	}
	for id := range r.maps {
		for _, g := range set.ForMap(string(id)) {
			for _, m := range g.Markers {
				if !r.hasInteract(id, m) {
					return fmt.Errorf("world: %w: group %s marker %s is not an INTERACT marker of %s", igroup.ErrConfig,
						g.ID, m, id)
				}
			}
		}
	}
	r.igroups = set
	return nil
}

func (r *Runtime) hasInteract(m port.MapID, id string) bool {
	for _, it := range r.interacts[m] {
		if it.ID == id {
			return true
		}
	}
	return false
}

func (r *Runtime) bindTeleports(src bind.Source) error {
	routes, err := travel.RoutesFrom(src.ActiveRows(travel.RoutesTable))
	if err != nil {
		return err
	}
	r.teleports = map[port.MapID]map[string]scene.Destination{}
	for _, rt := range routes.All() {
		from := port.MapID(rt.Origin)
		if _, ok := r.maps[from]; !ok {
			continue // the origin is not run here
		}
		if _, ok := r.rangeMaps[port.MapID(rt.Destination)]; ok {
			continue // test range fields are no teleport destination (P1-D15 follow-up)
		}
		d := scene.Destination{Route: rt.ID, Map: port.MapID(rt.Destination), Here: rt.Origin == rt.Destination, Risk: rt.Risk,
			Closed: !rt.Open}
		if dst, ok := r.maps[d.Map]; ok {
			sp, ok := dst.in.Map.SpawnPoint(rt.Spawn)
			if !ok {
				return fmt.Errorf("route %s: no spawn point %s on %s", rt.ID, rt.Spawn, rt.Destination)
			}
			d.Arrival, d.Runs = sp.Center, true
		}
		if r.teleports[from] == nil {
			r.teleports[from] = map[string]scene.Destination{}
		}
		r.teleports[from][rt.ID] = d
	}
	return nil
}
