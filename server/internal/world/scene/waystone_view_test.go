package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-S07h: the waystone as a visible entity and the map view.

func newWaystoneViewRig(t *testing.T) *castRig {
	t.Helper()
	return newRecallRig(t, func(c *scene.Config) {
		c.Waystones = []scene.Waystone{{ID: "lm_fx_camp", NameKey: "loc.lm.fx_camp", Center: waystoneAt, RadiusMM: 3000},
			{ID: "lm_fx_stone", Center: geom.Pt{X: start - 8000, Y: start}, RadiusMM: 3000, Plain: true}}
		c.Discover = func(scene.DiscoverRequest) {}
		c.Quests = &scene.QuestConfig{}
		c.MapView = &mapview.Atlas{
			Regions:   []mapview.Region{{ID: "qingqiu", NameKey: "loc.r.qq"}, {ID: "heishui", NameKey: "loc.r.hs"}},
			MapRegion: map[string]string{"w01": "qingqiu", "w02": "heishui"},
			Waystones: []mapview.WaystoneDef{{ID: "lm_fx_camp", NameKey: "loc.lm.fx_camp", Map: "w01", Region: "qingqiu",
				Pos: &waystoneAt}},
		}
		c.MapSites = []mapview.Site{{Kind: pb.MapSiteKind_MAP_SITE_KIND_WAYSTONE, ID: "lm_fx_camp", Pos: waystoneAt}}
	})
}

// waystonesSeen are the waystone appearances in env list, in order.
func waystonesSeen(list []*pb.Envelope) []*pb.EntityAppearance {
	var out []*pb.EntityAppearance
	for _, env := range list {
		apps := env.GetWorldTickUpdate().GetEntered()
		if s := env.GetWorldSnapshot(); s != nil {
			apps = s.GetVisible()
		}
		for _, a := range apps {
			if a.GetRef().GetKind() == pb.EntityKind_ENTITY_KIND_WAYSTONE {
				out = append(out, a)
			}
		}
	}
	return out
}

func mapViewsSeen(list []*pb.Envelope) []*pb.MapView {
	var out []*pb.MapView
	for _, env := range list {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if v := ev.GetMapView(); v != nil {
				out = append(out, v)
			}
		}
	}
	return out
}

func (r *castRig) join30(t *testing.T, lo entity.Loadout) *pb.WorldSnapshot {
	t.Helper()
	st := port.CharacterState{Character: 30, Map: "w01", PosXMM: int32(start), PosYMM: int32(start), HP: 10, MP: 10}
	r.n++
	j, err := r.sc.Join(zone.Tick{Seq: r.n, At: r.at()}, scene.Arrival{Character: 30, Conn: "c30", Saved: &st, Loadout: lo})
	if err != nil {
		t.Fatal(err)
	}
	return j.Snapshot
}

// 界碑（is_waystone）进入视野时下发：实体种类 WAYSTONE，带 landmark_id、名称键与是否已对本人激活；
// 普通地标不是实体。
func TestWaystoneEntityEntersView(t *testing.T) {
	r := newWaystoneViewRig(t)
	snap := r.join30(t, entity.Loadout{Maps: []string{"w01"}})
	ws := waystonesSeen([]*pb.Envelope{{Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: snap}}})
	if len(ws) != 1 {
		t.Fatalf("waystones in the join snapshot: %v", ws)
	}
	w := ws[0]
	if w.GetLandmarkId() != "lm_fx_camp" || w.GetLandmarkNameKey() != "loc.lm.fx_camp" || w.GetWaystoneActive() ||
		w.GetHp() != 0 || w.GetMove().GetPosition().GetXMm() != int32(waystoneAt.X) {
		t.Errorf("waystone appearance %v", w)
	}
	snap2 := r.join30Again(t, entity.Loadout{Maps: []string{"w01"}, Waystones: []string{"lm_fx_camp"}})
	if ws := waystonesSeen([]*pb.Envelope{{Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: snap2}}}); len(ws) != 1 || !ws[0].GetWaystoneActive() {
		t.Errorf("activated waystone in the join snapshot: %v", ws)
	}
}

func (r *castRig) join30Again(t *testing.T, lo entity.Loadout) *pb.WorldSnapshot {
	t.Helper()
	r.sc.Leave(zone.Tick{Seq: r.n, At: r.at()}, 30, "c30", true)
	return r.join30(t, lo)
}

// 激活提交后：本人收到界碑的新外观（waystone_active）与新的地图视图；别人看到的界碑不变。
func TestWaystoneActivatedUpdatesOnlyTheActivator(t *testing.T) {
	r := newWaystoneViewRig(t)
	r.tick()
	r.fr.take()
	r.sc.WaystoneActivated(r.next(), 9, "lm_fx_camp")
	r.tick()
	mine := r.fr.takeFor("c9")
	ws := waystonesSeen(mine)
	if len(ws) != 1 || !ws[0].GetWaystoneActive() {
		t.Fatalf("activator's waystone update %v", ws)
	}
	views := mapViewsSeen(mine)
	if len(views) != 1 || len(views[0].GetWaystones()) != 1 || views[0].GetWaystones()[0].GetLandmarkId() != "lm_fx_camp" {
		t.Fatalf("activator's map view %v", views)
	}
	if got := r.pl.Skills.Waystones; len(got) != 1 || got[0] != "lm_fx_camp" {
		t.Errorf("loadout waystones %v", got)
	}
	if ws := waystonesSeen(r.fr.takeFor("c8")); len(ws) != 0 {
		t.Errorf("peer got a waystone update: %v", ws)
	}
	r.sc.WaystoneActivated(r.next(), 9, "lm_fx_camp") // repeat: nothing new
	r.tick()
	if again := r.fr.takeFor("c9"); len(waystonesSeen(again)) != 0 || len(mapViewsSeen(again)) != 0 {
		t.Errorf("repeated activation resent: %v", again)
	}
}

// 地图视图随每条快照下发：未发现的区域只有占位；未激活的界碑不出现。
func TestSnapshotCarriesTheMapView(t *testing.T) {
	r := newWaystoneViewRig(t)
	v := r.join30(t, entity.Loadout{Maps: []string{"w01"}}).GetMapView()
	if v.GetMapId() != "w01" || len(v.GetRegions()) != 2 {
		t.Fatalf("map view %v", v)
	}
	if hs := v.GetRegions()[1]; hs.GetDiscovered() || hs.GetNameKey() != "" {
		t.Errorf("undiscovered region %v", hs)
	}
	if len(v.GetWaystones()) != 0 || len(v.GetSites()) != 0 {
		t.Errorf("inactive waystone listed: %v / %v", v.GetWaystones(), v.GetSites())
	}
}

// 任务变化（追踪更新）时本人收到新的地图视图。
func TestQuestChangeResendsTheMapView(t *testing.T) {
	r := newWaystoneViewRig(t)
	r.tick()
	r.fr.take()
	log := port.QuestLog{Version: 2, Tracks: []*pb.QuestTrack{{QuestId: "q1", State: pb.QuestState_QUEST_STATE_ACTIVE,
		Objectives: []*pb.QuestObjective{{ObjectiveId: "o1", TargetMapId: "w01", TargetPosition: &pb.Vec2{XMm: 5, YMm: 6}}}}}}
	r.sc.QuestsLoaded(r.next(), 9, log, nil)
	r.tick()
	views := mapViewsSeen(r.fr.takeFor("c9"))
	if len(views) != 1 || len(views[0].GetQuestMarks()) != 1 || views[0].GetQuestMarks()[0].GetObjectiveId() != "o1" {
		t.Fatalf("map view after a quest change %v", views)
	}
}
