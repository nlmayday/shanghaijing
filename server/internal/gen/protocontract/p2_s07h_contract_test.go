package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07h (总指挥 2026-12-26，proto 只增): the waystone becomes a visible
// entity (EntityKind WAYSTONE, its landmark and whether the viewer
// activated it), and the map view (discovered regions, arrived camps,
// activated waystones, the current map's sites, quest target marks) goes
// with every WorldSnapshot and, after an activation or a quest change, as
// a private WorldEvent. Append-only.

func TestP2S07hKeyFields(t *testing.T) {
	str, b, msg, enum := protoreflect.StringKind, protoreflect.BoolKind, protoreflect.MessageKind, protoreflect.EnumKind
	for _, w := range []wantField{
		{"EntityAppearance", 26, "landmark_id", str, false},
		{"EntityAppearance", 27, "landmark_name_key", str, false},
		{"EntityAppearance", 28, "waystone_active", b, false},
		{"WorldSnapshot", 15, "map_view", msg, false},
		{"MapView", 1, "map_id", str, false},
		{"MapView", 2, "regions", msg, true},
		{"MapView", 3, "sites", msg, true},
		{"MapView", 4, "waystones", msg, true},
		{"MapView", 5, "quest_marks", msg, true},
		{"MapRegionView", 1, "region_id", str, false},
		{"MapRegionView", 2, "discovered", b, false},
		{"MapRegionView", 3, "name_key", str, false},
		{"MapRegionView", 4, "map_ids", str, true},
		{"MapRegionView", 5, "camp_landmark_ids", str, true},
		{"MapWaystone", 1, "landmark_id", str, false},
		{"MapWaystone", 2, "name_key", str, false},
		{"MapWaystone", 3, "map_id", str, false},
		{"MapWaystone", 4, "region_id", str, false},
		{"MapWaystone", 5, "position", msg, false},
		{"MapSite", 1, "kind", enum, false},
		{"MapSite", 2, "site_id", str, false},
		{"MapSite", 3, "position", msg, false},
		{"MapSite", 4, "dest_map_id", str, false},
		{"MapQuestMark", 1, "quest_id", str, false},
		{"MapQuestMark", 2, "objective_id", str, false},
		{"MapQuestMark", 3, "map_id", str, false},
		{"MapQuestMark", 4, "position", msg, false},
		{"MapQuestMark", 5, "submit", b, false},
	} {
		d := findMessage(t, w.msg)
		if d == nil {
			continue
		}
		f := d.Fields().ByNumber(w.num)
		if f == nil || f.Name() != w.name || f.Kind() != w.kind || f.IsList() != w.repeated {
			t.Errorf("%s field %d = %v, want %s %v repeated=%v", d.FullName(), w.num, f, w.name, w.kind, w.repeated)
		}
	}
	if d := findMessage(t, "WorldEvent"); d != nil {
		f := d.Fields().ByNumber(37)
		if f == nil || f.Name() != "map_view" || f.Message() == nil || f.Message().Name() != "MapView" ||
			f.ContainingOneof() == nil || f.ContainingOneof().Name() != "event" {
			t.Errorf("WorldEvent field 37 = %v, want map_view MapView in oneof event", f)
		}
	}
}

func TestP2S07hEnums(t *testing.T) {
	if ed := findEnum(t, "EntityKind"); ed != nil {
		if v := ed.Values().ByName("ENTITY_KIND_WAYSTONE"); v == nil || v.Number() != 6 {
			t.Errorf("ENTITY_KIND_WAYSTONE = %v, want 6", v)
		}
	}
	if ed := findEnum(t, "MapSiteKind"); ed != nil {
		for i, n := range []string{"UNSPECIFIED", "CAMP", "WAYSTONE", "EXIT", "RESPAWN"} {
			v := ed.Values().ByName(protoreflect.Name("MAP_SITE_KIND_" + n))
			if v == nil || int(v.Number()) != i {
				t.Errorf("MAP_SITE_KIND_%s = %v, want %d", n, v, i)
			}
		}
	}
}

// The comments say what is withheld and when the view is sent.
func TestP2S07hDocumented(t *testing.T) {
	wantMentions(t, "MapView", commentOf(t, "world_map.proto", "message MapView {"),
		"只发给本人", "整体替换", "WorldSnapshot", "激活", "任务")
	wantMentions(t, "MapRegionView", commentOf(t, "world_map.proto", "message MapRegionView {"),
		"未发现", "未知")
}
