package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/escort"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// escortMarkerType is the map marker type of escort checkpoints
// (quest/escorts.checkpoint_marker_ids, x-map-ref markers/EVENT).
const escortMarkerType = "EVENT"

// bindEscorts reads the escorts (P2-A18) and resolves those of the run
// maps: the escort NPC must stand on the map and every checkpoint must be
// one of its EVENT markers. Escorts of maps not run here are skipped.
func (r *Runtime) bindEscorts(src bind.Source, _ Options) error {
	set, err := escort.SetFrom(src.ActiveRows(escort.Table))
	if err != nil {
		return fmt.Errorf("world: %w", err)
	}
	r.escorts = map[port.MapID][]escort.Route{}
	for _, id := range r.order {
		mr := r.maps[id]
		for _, d := range set.ForMap(string(id)) {
			route, err := mr.escortRoute(d)
			if err != nil {
				return err
			}
			r.escorts[id] = append(r.escorts[id], route)
		}
	}
	return nil
}

// escortRoute resolves d on mr.
func (mr *mapRuntime) escortRoute(d escort.Def) (escort.Route, error) {
	stands := false
	for _, st := range mr.npcs {
		stands = stands || st.NPC == d.NPC
	}
	if !stands {
		return escort.Route{}, fmt.Errorf("world: %w: escort %s NPC %s does not stand on %s", escort.ErrConfig, d.ID, d.NPC, d.Map)
	}
	route := escort.Route{Def: d}
	for _, id := range d.Checkpoints {
		mk, ok := mr.in.Map.Marker(id)
		if !ok || mk.Type != escortMarkerType {
			return escort.Route{}, fmt.Errorf("world: %w: escort %s checkpoint %s is not an %s marker of %s", escort.ErrConfig,
				d.ID, id, escortMarkerType, d.Map)
		}
		route.Points = append(route.Points, escort.Point{Center: geom.Pt(mk.Center), Radius: num.Millimetres(mk.RadiusMM)})
	}
	return route, nil
}
