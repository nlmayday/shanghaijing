package main

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

func menu(entries ...*pb.NpcQuestEntry) *pb.NpcServiceMenu {
	return &pb.NpcServiceMenu{NpcEntityId: 77, NpcId: "npc_a", Quests: entries}
}

func TestMenuChoiceOrder(t *testing.T) {
	d := testCh1Data()
	dlg := &pb.DialogueView{DialogueId: "d1", Lines: []*pb.DialogueLine{
		{DialogueId: "d1", NextDialogueId: "d2"},
		{DialogueId: "d2", Options: []*pb.DialogueOption{{OptionId: "yes"}, {OptionId: "no"}}},
	}}
	cases := []struct {
		name string
		m    *pb.NpcServiceMenu
		node uint32
		want menuCmd
	}{
		{"submit first", menu(&pb.NpcQuestEntry{QuestId: "qa", State: pb.QuestState_QUEST_STATE_AVAILABLE},
			&pb.NpcQuestEntry{QuestId: "qx", State: pb.QuestState_QUEST_STATE_COMPLETABLE}), 1,
			menuCmd{op: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, quest: "qx"}},
		{"dialogue choice picks the first option of the first screen with options",
			menu(&pb.NpcQuestEntry{QuestId: "qa", State: pb.QuestState_QUEST_STATE_ACTIVE, Dialogue: dlg}), 1,
			menuCmd{op: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, quest: "qa", dialogue: "d2", option: "yes"}},
		{"accept a chain quest", menu(&pb.NpcQuestEntry{QuestId: "qa", State: pb.QuestState_QUEST_STATE_AVAILABLE, RequiredNode: 1}), 1,
			menuCmd{op: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, quest: "qa"}},
		{"not below the required node", menu(&pb.NpcQuestEntry{QuestId: "qb", State: pb.QuestState_QUEST_STATE_AVAILABLE, RequiredNode: 2}), 1,
			menuCmd{}},
		{"not a quest outside the chain", menu(&pb.NpcQuestEntry{QuestId: "side", State: pb.QuestState_QUEST_STATE_AVAILABLE}), 1,
			menuCmd{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := chooseFromMenu(d, c.m, c.node, "")
			if got != c.want {
				t.Fatalf("got %+v want %+v", got, c.want)
			}
		})
	}
}

// The executor answers a menu with exactly one asset command carrying the
// NPC entity, the envelope request ID and the handshake's config hash.
func TestMenuCommandEnvelope(t *testing.T) {
	s := offlineSession()
	s.configHash = "h1"
	env := assetEnvelope(s, menuCmd{op: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, quest: "qa"}, 77)
	ac := env.GetAssetCommand()
	if ac == nil || ac.GetRequestId() == "" || ac.GetRequestId() != env.GetRequestId() || ac.GetConfigHashSeen() != "h1" {
		t.Fatalf("envelope %v", env)
	}
	if ac.GetQuestAccept().GetQuestId() != "qa" || ac.GetQuestAccept().GetNpcEntityId() != 77 ||
		ac.GetOperation() != pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT {
		t.Fatalf("body %v", ac)
	}
	env = assetEnvelope(s, menuCmd{op: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, dialogue: "d2", option: "yes"}, 77)
	if dc := env.GetAssetCommand().GetDialogueChoose(); dc.GetDialogueId() != "d2" || dc.GetOptionId() != "yes" || dc.GetNpcEntityId() != 77 {
		t.Fatalf("dialogue %v", env)
	}
	env = assetEnvelope(s, menuCmd{op: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, quest: "qx"}, 77)
	if sb := env.GetAssetCommand().GetQuestSubmit(); sb.GetQuestId() != "qx" || sb.GetNpcEntityId() != 77 {
		t.Fatalf("submit %v", env)
	}
}

func TestEquipCandidate(t *testing.T) {
	items := map[string]*pb.ItemInstanceView{
		"a": {InstanceId: "a", SlotId: "weapon", Location: pb.ItemLocation_ITEM_LOCATION_EQUIPPED, Version: 1},
		"b": {InstanceId: "b", SlotId: "", Location: pb.ItemLocation_ITEM_LOCATION_BAG},
		"c": {InstanceId: "c", SlotId: "weapon", Location: pb.ItemLocation_ITEM_LOCATION_BAG, Version: 3, CreatedAtUnixMs: 5},
		"d": {InstanceId: "d", SlotId: "ring", Location: pb.ItemLocation_ITEM_LOCATION_BAG, Version: 2, CreatedAtUnixMs: 9},
	}
	got := equipCandidate(items)
	if got == nil || got.GetInstanceId() != "d" {
		t.Fatalf("newest bag equipment: got %v", got)
	}
	delete(items, "d")
	delete(items, "c")
	if got := equipCandidate(items); got != nil {
		t.Fatalf("nothing to equip: got %v", got)
	}
}

func TestShapeContainsAndEscape(t *testing.T) {
	circle := &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_CIRCLE, Origin: &pb.Vec2{XMm: 0, YMm: 0}, RadiusMm: 3000}
	rect := &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_RECT, Origin: &pb.Vec2{}, Facing: &pb.Direction{AngleMdeg: 0},
		LengthMm: 6000, WidthMm: 2000}
	sector := &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_SECTOR, Origin: &pb.Vec2{}, Facing: &pb.Direction{AngleMdeg: 90000},
		RadiusMm: 4000, AngleMdeg: 90000}
	cases := []struct {
		name string
		sh   *pb.WarningShape
		p    geom.Pt
		in   bool
	}{
		{"circle in", circle, geom.Pt{X: 1000, Y: 1000}, true},
		{"circle out", circle, geom.Pt{X: 4000}, false},
		{"rect in", rect, geom.Pt{X: 3000, Y: 900}, true},
		{"rect beside", rect, geom.Pt{X: 3000, Y: 1500}, false},
		{"rect behind", rect, geom.Pt{X: -100}, false},
		{"sector in", sector, geom.Pt{X: 0, Y: 3000}, true},
		{"sector outside the angle", sector, geom.Pt{X: 3000, Y: 100}, false},
	}
	for _, c := range cases {
		if got := shapeContains(c.sh, c.p, 0); got != c.in {
			t.Errorf("%s: contains = %v", c.name, got)
		}
	}
	open := func(geom.Pt) bool { return true }
	for _, sh := range []*pb.WarningShape{circle, rect, sector} {
		from := geom.Pt{X: 500, Y: 500}
		if sh == rect {
			from = geom.Pt{X: 3000, Y: 0}
		}
		if sh == sector {
			from = geom.Pt{X: 0, Y: 2000}
		}
		to, ok := escapePoint(sh, from, open)
		if !ok || shapeContains(sh, to, dodgeMarginMm/2) {
			t.Errorf("%v: escape %v ok=%v still inside", sh.GetKind(), to, ok)
		}
	}
}

func TestFillLoadout(t *testing.T) {
	skills := map[string]*pb.SkillDisplay{"basic": {}, "s1": {}, "s2": {}}
	got, changed := fillLoadout([]string{"s1", "", ""}, skills, "basic")
	if !changed || got[0] != "s1" || got[1] != "s2" || got[2] != "" {
		t.Fatalf("got %v changed %v", got, changed)
	}
	if _, changed := fillLoadout([]string{"s1", "s2"}, skills, "basic"); changed {
		t.Fatal("full loadout must not change")
	}
}
