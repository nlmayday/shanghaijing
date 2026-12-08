package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Camp landing points (ISS-274①): world/maps.camp_point_id names one of
// the map's markers, inside a safe zone (data-check CFG-X-MAP-REFS checks
// the same); recall and the 归营符 land there. A map without one lands on
// its nearest respawn point until D05 fills the field, except a town (scene
// type SAFE: 山海城), where recall is refused as already in town.
const (
	mapsTable     = "world/maps"
	sceneTypeTown = "SAFE"
)

// camp is one run map's recall landing: at the configured camp (nil: the
// nearest respawn point), town refusing recall when there is none.
type camp struct {
	at   *geom.Pt
	town bool
}

// bindCamps reads camp_point_id of every run map (after bindSpawns).
func (r *Runtime) bindCamps(src bind.Source) error {
	r.camps = map[port.MapID]camp{}
	rows := map[port.MapID]map[string]any{}
	for _, row := range src.ActiveRows(mapsTable) {
		id, _ := row["map_id"].(string)
		rows[port.MapID(id)] = row
	}
	for id, mr := range r.maps {
		point, _ := rows[id]["camp_point_id"].(string)
		if point == "" {
			r.camps[id] = camp{town: mr.in.Map.SceneType() == sceneTypeTown}
			continue
		}
		mk, ok := mr.in.Map.Marker(point)
		if !ok {
			return fmt.Errorf("map %s: camp_point_id %s: no marker on the map", id, point)
		}
		if !mr.in.Map.InSafeZone(mk.Center) {
			return fmt.Errorf("map %s: camp_point_id %s at (%d, %d) mm is outside every safe zone", id, point,
				mk.Center.X, mk.Center.Y)
		}
		at := mk.Center
		r.camps[id] = camp{at: &at}
	}
	return nil
}
