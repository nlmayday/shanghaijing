package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Map view configuration (P2-S07h, mapview package): the regions in
// world/regions order, every map's region (world/maps, run here or not),
// every camp waystone (world/landmarks is_waystone, positioned on maps run
// here) and each run map's sites: its camp landing point, its camp
// waystones, its region exits and its respawn points. Bound after the
// exits and the travel configuration.
const regionsTable = "world/regions"

func (r *Runtime) bindMapView(src bind.Source, _ Options) error {
	a := &mapview.Atlas{MapRegion: map[string]string{}}
	for _, row := range src.ActiveRows(regionsTable) {
		id, _ := row["id"].(string)
		key, _ := row["display_name_key"].(string)
		a.Regions = append(a.Regions, mapview.Region{ID: id, NameKey: key})
	}
	camps := map[port.MapID]string{}
	for _, row := range src.ActiveRows(mapsTable) {
		id, _ := row["map_id"].(string)
		if _, ok := r.rangeMaps[port.MapID(id)]; ok {
			continue // test range fields are in no map view (P1-D15 follow-up)
		}
		region, _ := row["region_id"].(string)
		a.MapRegion[id] = region
		camps[port.MapID(id)], _ = row["camp_point_id"].(string)
	}
	if err := r.bindAtlasWaystones(src, a); err != nil {
		return err
	}
	r.atlas = a
	r.mapSites = map[port.MapID][]mapview.Site{}
	for id := range r.maps {
		r.mapSites[id] = r.sitesOf(id, camps[id])
	}
	return nil
}

// bindAtlasWaystones adds every camp waystone to a; the position only on
// maps run here (bindWaystones checked their markers).
func (r *Runtime) bindAtlasWaystones(src bind.Source, a *mapview.Atlas) error {
	for _, row := range src.ActiveRows(landmarksTable) {
		if w, _ := row["is_waystone"].(bool); !w {
			continue
		}
		id, _ := row["landmark_id"].(string)
		m, _ := row["map_id"].(string)
		key, _ := row["display_name_key"].(string)
		def := mapview.WaystoneDef{ID: id, NameKey: key, Map: m, Region: a.MapRegion[m]}
		if mr, ok := r.maps[port.MapID(m)]; ok {
			markerID, _ := row["marker_id"].(string)
			mk, ok := mr.in.Map.Marker(markerID)
			if !ok {
				return fmt.Errorf("landmark %s: no marker %s on %s", id, markerID, m)
			}
			c := mk.Center
			def.Pos = &c
		}
		a.Waystones = append(a.Waystones, def)
	}
	return nil
}

// sitesOf is run map id's sites: the camp (campPoint, "" for none), the
// camp waystones, the exits and the respawn points.
func (r *Runtime) sitesOf(id port.MapID, campPoint string) []mapview.Site {
	var out []mapview.Site
	if c := r.camps[id].at; c != nil && campPoint != "" {
		out = append(out, mapview.Site{Kind: pb.MapSiteKind_MAP_SITE_KIND_CAMP, ID: campPoint, Pos: *c})
	}
	for _, w := range r.waystones[id] {
		if !w.Plain {
			out = append(out, mapview.Site{Kind: pb.MapSiteKind_MAP_SITE_KIND_WAYSTONE, ID: w.ID, Pos: w.Center})
		}
	}
	for _, e := range r.exits[id] {
		out = append(out, mapview.Site{Kind: pb.MapSiteKind_MAP_SITE_KIND_EXIT, ID: e.ID, Pos: e.Center,
			DestMap: string(e.Destination)})
	}
	for _, sp := range r.maps[id].in.Map.RespawnPoints() {
		out = append(out, mapview.Site{Kind: pb.MapSiteKind_MAP_SITE_KIND_RESPAWN, ID: sp.ID, Pos: sp.Center})
	}
	return out
}
