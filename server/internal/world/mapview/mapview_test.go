package mapview_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
)

func atlas() *mapview.Atlas {
	return &mapview.Atlas{
		Regions: []mapview.Region{{ID: "qingqiu", NameKey: "loc.world.region.qingqiu"},
			{ID: "heishui", NameKey: "loc.world.region.heishui"}, {ID: "hub", NameKey: "loc.world.region.hub"}},
		MapRegion: map[string]string{"w01": "qingqiu", "w02": "heishui", "town01": "hub"},
		Waystones: []mapview.WaystoneDef{
			{ID: "lm_bs", NameKey: "loc.lm.bs", Map: "w02", Region: "heishui", Pos: &geom.Pt{X: 1000, Y: 2000}},
			{ID: "lm_qh", NameKey: "loc.lm.qh", Map: "w01", Region: "qingqiu"},
		},
	}
}

func sites() []mapview.Site {
	return []mapview.Site{
		{Kind: pb.MapSiteKind_MAP_SITE_KIND_CAMP, ID: "camp_qh", Pos: geom.Pt{X: 1, Y: 2}},
		{Kind: pb.MapSiteKind_MAP_SITE_KIND_WAYSTONE, ID: "lm_qh", Pos: geom.Pt{X: 3, Y: 4}},
		{Kind: pb.MapSiteKind_MAP_SITE_KIND_EXIT, ID: "portal_qh_bs", Pos: geom.Pt{X: 5, Y: 6}, DestMap: "w02"},
		{Kind: pb.MapSiteKind_MAP_SITE_KIND_RESPAWN, ID: "respawn_qh", Pos: geom.Pt{X: 7, Y: 8}},
	}
}

// 地图视图只给本人已发现、已到达、已激活的内容；未发现的区域只有 region_id 与 discovered=false。
func TestBuildWithholdsTheUndiscovered(t *testing.T) {
	v := mapview.Build(atlas(), "w01", sites(), mapview.Player{Maps: []string{"town01", "w01"}})
	if v.GetMapId() != "w01" || len(v.GetRegions()) != 3 {
		t.Fatalf("view %v", v)
	}
	qh, hs, hub := v.GetRegions()[0], v.GetRegions()[1], v.GetRegions()[2]
	if !qh.GetDiscovered() || qh.GetNameKey() != "loc.world.region.qingqiu" || len(qh.GetMapIds()) != 1 || qh.GetMapIds()[0] != "w01" {
		t.Errorf("qingqiu %v", qh)
	}
	if hs.GetRegionId() != "heishui" || hs.GetDiscovered() || hs.GetNameKey() != "" || len(hs.GetMapIds()) != 0 ||
		len(hs.GetCampLandmarkIds()) != 0 {
		t.Errorf("undiscovered heishui carries more than a placeholder: %v", hs)
	}
	if !hub.GetDiscovered() {
		t.Errorf("hub %v", hub)
	}
	if len(v.GetWaystones()) != 0 || len(qh.GetCampLandmarkIds()) != 0 {
		t.Errorf("no activation yet, view lists waystones %v / camps %v", v.GetWaystones(), qh.GetCampLandmarkIds())
	}
	for _, s := range v.GetSites() {
		if s.GetKind() == pb.MapSiteKind_MAP_SITE_KIND_WAYSTONE {
			t.Errorf("inactive waystone site shown: %v", s)
		}
	}
	if len(v.GetSites()) != 3 || v.GetSites()[1].GetDestMapId() != "w02" {
		t.Errorf("sites %v", v.GetSites())
	}
}

// 已激活的界碑：列进 waystones、所在区域的已到达营地与当前图的地点；位置不在本进程的图上时不填。
func TestBuildListsActivatedWaystones(t *testing.T) {
	v := mapview.Build(atlas(), "w01", sites(),
		mapview.Player{Maps: []string{"w01", "w02"}, Waystones: []string{"lm_bs", "lm_qh"}})
	if len(v.GetWaystones()) != 2 {
		t.Fatalf("waystones %v", v.GetWaystones())
	}
	bs, qh := v.GetWaystones()[0], v.GetWaystones()[1]
	if bs.GetLandmarkId() != "lm_bs" || bs.GetMapId() != "w02" || bs.GetRegionId() != "heishui" ||
		bs.GetNameKey() != "loc.lm.bs" || bs.GetPosition().GetXMm() != 1000 {
		t.Errorf("lm_bs %v", bs)
	}
	if qh.GetPosition() != nil {
		t.Errorf("lm_qh has a position without map data: %v", qh)
	}
	if c := v.GetRegions()[1].GetCampLandmarkIds(); len(c) != 1 || c[0] != "lm_bs" {
		t.Errorf("heishui camps %v", c)
	}
	found := false
	for _, s := range v.GetSites() {
		found = found || (s.GetKind() == pb.MapSiteKind_MAP_SITE_KIND_WAYSTONE && s.GetSiteId() == "lm_qh")
	}
	if !found {
		t.Errorf("activated waystone site missing: %v", v.GetSites())
	}
}

// 任务目标标记：未完成、未锁定、有导航点的目标；可提交的任务给交付人站位（submit）。
func TestBuildQuestMarks(t *testing.T) {
	pos := &pb.Vec2{XMm: 10, YMm: 20}
	quests := []*pb.QuestTrack{
		{QuestId: "q1", State: pb.QuestState_QUEST_STATE_ACTIVE, Objectives: []*pb.QuestObjective{
			{ObjectiveId: "o1", TargetMapId: "w01", TargetPosition: pos},
			{ObjectiveId: "o2", TargetMapId: "w01", TargetPosition: pos, Done: true},
			{ObjectiveId: "o3", TargetMapId: "w01", TargetPosition: pos, Locked: true},
			{ObjectiveId: "o4"},
		}},
		{QuestId: "q2", State: pb.QuestState_QUEST_STATE_COMPLETABLE, SubmitMapId: "w02", SubmitPosition: pos},
	}
	v := mapview.Build(atlas(), "w01", nil, mapview.Player{Maps: []string{"w01"}, Quests: quests})
	m := v.GetQuestMarks()
	if len(m) != 2 || m[0].GetQuestId() != "q1" || m[0].GetObjectiveId() != "o1" || m[0].GetSubmit() ||
		m[1].GetQuestId() != "q2" || !m[1].GetSubmit() || m[1].GetMapId() != "w02" || m[1].GetPosition().GetYMm() != 20 {
		t.Fatalf("quest marks %v", m)
	}
}

func TestBuildNilAtlas(t *testing.T) {
	if v := mapview.Build(nil, "w01", nil, mapview.Player{}); v != nil {
		t.Fatalf("nil atlas built %v", v)
	}
}
