package main

import (
	"math"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// menuCmd is the asset command the bot answers an NPC menu with; op
// UNSPECIFIED means nothing to do there.
type menuCmd struct {
	op       pb.AssetOperation
	quest    string
	dialogue string
	option   string
	// qty and cost are a purchase's quantity and total price.
	qty, cost int64
}

// chooseFromMenu picks what a player following the chain does at this
// NPC: hand in first, then answer a pending dialogue choice, then accept
// a chain quest the character's node allows, or the side quest the bot
// went for (want). The menu is the server's judgement of what is possible;
// the bot only picks. A faction-view screen (P2-B19) has a single confirm
// option, which the first-option rule answers.
func chooseFromMenu(d *ch1Data, m *pb.NpcServiceMenu, node uint32, want string) menuCmd {
	for _, e := range m.GetQuests() {
		if e.GetState() == pb.QuestState_QUEST_STATE_COMPLETABLE {
			return menuCmd{op: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, quest: e.GetQuestId()}
		}
	}
	for _, e := range m.GetQuests() {
		if e.GetState() != pb.QuestState_QUEST_STATE_ACTIVE {
			continue
		}
		for _, l := range e.GetDialogue().GetLines() {
			if len(l.GetOptions()) > 0 {
				return menuCmd{op: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, quest: e.GetQuestId(),
					dialogue: l.GetDialogueId(), option: l.GetOptions()[0].GetOptionId()}
			}
		}
	}
	for _, e := range m.GetQuests() {
		if e.GetState() != pb.QuestState_QUEST_STATE_AVAILABLE || node < e.GetRequiredNode() {
			continue
		}
		if _, ok := d.quest(e.GetQuestId()); ok || (want != "" && e.GetQuestId() == want) {
			return menuCmd{op: pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, quest: e.GetQuestId()}
		}
	}
	return menuCmd{}
}

// assetEnvelope wraps cmd as an AssetCommand for the NPC entity npc.
func assetEnvelope(s *session, cmd menuCmd, npc uint64) *pb.Envelope {
	ac := &pb.AssetCommand{RequestId: requestID(), Operation: cmd.op, ConfigHashSeen: s.configHash, ClientBuild: s.cfg.build}
	switch cmd.op {
	case pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT:
		ac.Body = &pb.AssetCommand_QuestAccept{QuestAccept: &pb.QuestAccept{QuestId: cmd.quest, NpcEntityId: npc}}
	case pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT:
		ac.Body = &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: cmd.quest, NpcEntityId: npc}}
	case pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE:
		ac.Body = &pb.AssetCommand_DialogueChoose{DialogueChoose: &pb.DialogueChoose{NpcEntityId: npc, DialogueId: cmd.dialogue, OptionId: cmd.option}}
	}
	return &pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
}

// equipEnvelope wears item in its slot, as the bag's equip button does
// (slot_id as the equip slot, the instance version as expected version).
func equipEnvelope(s *session, item *pb.ItemInstanceView) *pb.Envelope {
	ac := &pb.AssetCommand{RequestId: requestID(), Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP,
		TargetIds:        []string{item.GetInstanceId()},
		ExpectedVersions: []*pb.ExpectedVersion{{TargetId: item.GetInstanceId(), Version: item.GetVersion()}},
		ConfigHashSeen:   s.configHash, ClientBuild: s.cfg.build,
		Body: &pb.AssetCommand_ItemEquip{ItemEquip: &pb.ItemEquip{InstanceId: item.GetInstanceId(), EquipSlot: item.GetSlotId()}}}
	return &pb.Envelope{RequestId: ac.GetRequestId(), Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
}

// equipCandidate is the newest equipment piece in the bag, or nil.
func equipCandidate(items map[string]*pb.ItemInstanceView) *pb.ItemInstanceView {
	var best *pb.ItemInstanceView
	for _, it := range items {
		if it.GetSlotId() == "" || it.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || it.GetPendingRequestId() != "" {
			continue
		}
		if best == nil || it.GetCreatedAtUnixMs() > best.GetCreatedAtUnixMs() ||
			(it.GetCreatedAtUnixMs() == best.GetCreatedAtUnixMs() && it.GetInstanceId() > best.GetInstanceId()) {
			best = it
		}
	}
	return best
}

// dodgeMarginMm is how far outside a warning the bot steps (a test-tool
// value: body radius plus prediction slack).
const dodgeMarginMm = 1500

// shapeContains reports whether p lies in the warning grown by grow mm.
// SINGLE shapes are judged by the caller (they follow their target).
func shapeContains(sh *pb.WarningShape, p geom.Pt, grow int64) bool {
	o := toPt(sh.GetOrigin())
	dx, dy := float64(p.X-o.X), float64(p.Y-o.Y)
	g := float64(grow)
	face := float64(sh.GetFacing().GetAngleMdeg()) * math.Pi / 180000
	switch sh.GetKind() {
	case pb.ShapeKind_SHAPE_KIND_CIRCLE:
		return math.Hypot(dx, dy) <= float64(sh.GetRadiusMm())+g
	case pb.ShapeKind_SHAPE_KIND_SECTOR:
		d := math.Hypot(dx, dy)
		if d > float64(sh.GetRadiusMm())+g {
			return false
		}
		if d <= g {
			return true
		}
		diff := math.Abs(math.Remainder(math.Atan2(dy, dx)-face, 2*math.Pi))
		half := float64(sh.GetAngleMdeg()) * math.Pi / 360000
		return diff <= half+math.Asin(math.Min(1, g/d))
	case pb.ShapeKind_SHAPE_KIND_RECT:
		along := dx*math.Cos(face) + dy*math.Sin(face)
		across := -dx*math.Sin(face) + dy*math.Cos(face)
		return along >= -g && along <= float64(sh.GetLengthMm())+g && math.Abs(across) <= float64(sh.GetWidthMm())/2+g
	}
	return false
}

// escapePoint is the nearest standable point outside the warning (plus
// dodgeMarginMm), searched on rings around from.
func escapePoint(sh *pb.WarningShape, from geom.Pt, standable func(geom.Pt) bool) (geom.Pt, bool) {
	const ringStep, ringMax, dirs = 1000, 12000, 16
	for r := int64(ringStep); r <= ringMax; r += ringStep {
		for i := 0; i < dirs; i++ {
			a := float64(i) * 2 * math.Pi / dirs
			q := geom.Pt{X: from.X + int64(math.Round(float64(r)*math.Cos(a))), Y: from.Y + int64(math.Round(float64(r)*math.Sin(a)))}
			if !shapeContains(sh, q, dodgeMarginMm) && standable(q) {
				return q, true
			}
		}
	}
	return geom.Pt{}, false
}
