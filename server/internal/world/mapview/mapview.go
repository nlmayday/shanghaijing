// Package mapview builds a character's map view (P2-S07h; 04_ux/02 §4.6
// UI-MAP-001, UI-MAP-002; 02_requirements/24 §6.1): the regions with
// only a placeholder for the undiscovered ones, the waystones the
// character activated (its arrived camps), the current map's sites and the
// quest target marks. It holds no state and does no IO: the scene calls
// Build on the map loop with the static Atlas bound from configuration and
// the character's loadout.
package mapview

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Region is one world/regions row.
type Region struct {
	ID      string
	NameKey string
}

// WaystoneDef is one world/landmarks row with is_waystone; Pos is its
// LANDMARK marker centre, nil when the map does not run in this process.
type WaystoneDef struct {
	ID      string
	NameKey string
	Map     string
	Region  string
	Pos     *geom.Pt
}

// Atlas is the configuration the views are built from: the regions in
// configuration order, every map's region and every waystone.
type Atlas struct {
	Regions   []Region
	MapRegion map[string]string
	Waystones []WaystoneDef
}

// Site is one site of a map (MapSite); a WAYSTONE site's ID is its
// landmark_id and is shown only once activated.
type Site struct {
	Kind    pb.MapSiteKind
	ID      string
	Pos     geom.Pt
	DestMap string
}

// Player is what the view depends on of the character: the maps it
// entered, the waystones it activated and its quest log.
type Player struct {
	Maps      []string
	Waystones []string
	Quests    []*pb.QuestTrack
}

// Build is p's map view on map mapID with that map's sites; nil without
// an atlas.
func Build(a *Atlas, mapID string, sites []Site, p Player) *pb.MapView {
	if a == nil {
		return nil
	}
	v := &pb.MapView{MapId: mapID, Regions: a.regions(p)}
	for _, s := range sites {
		if s.Kind == pb.MapSiteKind_MAP_SITE_KIND_WAYSTONE && !slices.Contains(p.Waystones, s.ID) {
			continue
		}
		v.Sites = append(v.Sites, &pb.MapSite{Kind: s.Kind, SiteId: s.ID, Position: vec(s.Pos), DestMapId: s.DestMap})
	}
	v.Waystones = a.waystones(p.Waystones)
	v.QuestMarks = questMarks(p.Quests)
	return v
}

// regions is every region: discovered ones with their name, maps and
// arrived camps, the others a placeholder.
func (a *Atlas) regions(p Player) []*pb.MapRegionView {
	out := make([]*pb.MapRegionView, 0, len(a.Regions))
	for _, r := range a.Regions {
		v := &pb.MapRegionView{RegionId: r.ID}
		for _, m := range p.Maps {
			if a.MapRegion[m] == r.ID {
				v.MapIds = append(v.MapIds, m)
			}
		}
		if len(v.MapIds) > 0 {
			slices.Sort(v.MapIds)
			v.Discovered, v.NameKey = true, r.NameKey
			v.CampLandmarkIds = a.campsIn(r.ID, p.Waystones)
		}
		out = append(out, v)
	}
	return out
}

// campsIn are the activated waystones of region, sorted.
func (a *Atlas) campsIn(region string, active []string) []string {
	var out []string
	for _, w := range a.Waystones {
		if w.Region == region && slices.Contains(active, w.ID) {
			out = append(out, w.ID)
		}
	}
	slices.Sort(out)
	return out
}

// waystones are the activated waystones still configured, sorted by ID.
func (a *Atlas) waystones(active []string) []*pb.MapWaystone {
	var out []*pb.MapWaystone
	for _, w := range a.Waystones {
		if !slices.Contains(active, w.ID) {
			continue
		}
		m := &pb.MapWaystone{LandmarkId: w.ID, NameKey: w.NameKey, MapId: w.Map, RegionId: w.Region}
		if w.Pos != nil {
			m.Position = vec(*w.Pos)
		}
		out = append(out, m)
	}
	slices.SortFunc(out, func(x, y *pb.MapWaystone) int {
		switch {
		case x.GetLandmarkId() < y.GetLandmarkId():
			return -1
		case x.GetLandmarkId() > y.GetLandmarkId():
			return 1
		}
		return 0
	})
	return out
}

// questMarks are the open, unlocked objectives with a navigation point
// and, for a completable quest, its submitter's stand.
func questMarks(tracks []*pb.QuestTrack) []*pb.MapQuestMark {
	var out []*pb.MapQuestMark
	for _, q := range tracks {
		for _, o := range q.GetObjectives() {
			if o.GetDone() || o.GetLocked() || o.GetTargetMapId() == "" {
				continue
			}
			out = append(out, &pb.MapQuestMark{QuestId: q.GetQuestId(), ObjectiveId: o.GetObjectiveId(),
				MapId: o.GetTargetMapId(), Position: o.GetTargetPosition()})
		}
		if q.GetState() == pb.QuestState_QUEST_STATE_COMPLETABLE && q.GetSubmitMapId() != "" {
			out = append(out, &pb.MapQuestMark{QuestId: q.GetQuestId(), MapId: q.GetSubmitMapId(),
				Position: q.GetSubmitPosition(), Submit: true})
		}
	}
	return out
}

func vec(p geom.Pt) *pb.Vec2 { return &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)} }
