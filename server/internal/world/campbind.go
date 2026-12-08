package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Camp landing points (ISS-274①) and recall modes (ISS-279①).
// world/maps.camp_point_id names one of the map's markers, inside a safe
// zone (data-check CFG-X-MAP-REFS checks the same); recall and the 归营符
// land there, or on the map's nearest respawn point without one.
// world/maps.recall_mode: CAMP (needs camp_point_id), IN_CITY (recall
// refused as already in town) or FORBIDDEN (refused as not allowed). The
// field may be omitted until D05 fills every formal map (the backend's
// interim, agreed by 总指挥): an omitted mode is CAMP whatever the scene
// type, and the service logs one warning per such map.
const (
	mapsTable           = "world/maps"
	recallModeCamp      = "CAMP"
	recallModeInCity    = "IN_CITY"
	recallModeForbidden = "FORBIDDEN"
)

// camp is one run map's recall landing: at the configured camp (nil: the
// nearest respawn point); town and forbidden refuse recall (IN_CITY,
// FORBIDDEN); modeMissing marks a map without recall_mode.
type camp struct {
	at          *geom.Pt
	town        bool
	forbidden   bool
	modeMissing bool
}

// bindCamps reads camp_point_id and recall_mode of every run map (after
// bindSpawns).
func (r *Runtime) bindCamps(src bind.Source) error {
	r.camps = map[port.MapID]camp{}
	rows := map[port.MapID]map[string]any{}
	for _, row := range src.ActiveRows(mapsTable) {
		id, _ := row["map_id"].(string)
		rows[port.MapID(id)] = row
	}
	for id, mr := range r.maps {
		cp, err := campOf(id, mr, rows[id])
		if err != nil {
			return err
		}
		r.camps[id] = cp
	}
	return nil
}

// campOf binds one map's row.
func campOf(id port.MapID, mr *mapRuntime, row map[string]any) (camp, error) {
	mode, _ := row["recall_mode"].(string)
	point, _ := row["camp_point_id"].(string)
	cp := camp{modeMissing: mode == ""}
	switch mode {
	case "", recallModeCamp:
	case recallModeInCity:
		cp.town = true
	case recallModeForbidden:
		cp.forbidden = true
	default:
		return camp{}, fmt.Errorf("map %s: recall_mode %s is not CAMP, IN_CITY or FORBIDDEN", id, mode)
	}
	if point == "" {
		if mode == recallModeCamp {
			return camp{}, fmt.Errorf("map %s: recall_mode CAMP needs camp_point_id", id)
		}
		return cp, nil
	}
	mk, ok := mr.in.Map.Marker(point)
	if !ok {
		return camp{}, fmt.Errorf("map %s: camp_point_id %s: no marker on the map", id, point)
	}
	if !mr.in.Map.InSafeZone(mk.Center) {
		return camp{}, fmt.Errorf("map %s: camp_point_id %s at (%d, %d) mm is outside every safe zone", id, point,
			mk.Center.X, mk.Center.Y)
	}
	at := mk.Center
	cp.at = &at
	return cp, nil
}
