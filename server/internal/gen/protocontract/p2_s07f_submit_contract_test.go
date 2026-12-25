package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07f 补 (前端 P2-C17, 2026-12-26): once a quest is COMPLETABLE the
// tracker has nothing left to navigate to; QuestTrack names the hand-in
// NPC and its stand (same Vec2 as QuestObjective.target_position).
// Append-only.
func TestP2S07fSubmitKeyFields(t *testing.T) {
	str, msg := protoreflect.StringKind, protoreflect.MessageKind
	for _, w := range []wantField{
		{"QuestTrack", 9, "submit_npc_id", str, false},
		{"QuestTrack", 10, "submit_map_id", str, false},
		{"QuestTrack", 11, "submit_position", msg, false},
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
	tr, obj := findMessage(t, "QuestTrack"), findMessage(t, "QuestObjective")
	if tr == nil || obj == nil {
		return
	}
	pos, want := tr.Fields().ByName("submit_position"), obj.Fields().ByName("target_position")
	if pos == nil || pos.Message() == nil || pos.Message().FullName() != want.Message().FullName() {
		t.Errorf("QuestTrack.submit_position must use QuestObjective.target_position's type, got %v", pos)
	}
}

// The comments say where the values come from, that they are filled in
// every state, and when they are empty.
func TestQuestTrackSubmitDocumented(t *testing.T) {
	wantMentions(t, "QuestTrack.submit_npc_id", commentOf(t, "world_progress.proto", "string submit_npc_id = 9;"),
		"submit_npc_id", "COMPLETABLE", "为空", "站位")
	wantMentions(t, "QuestTrack.submit_position", commentOf(t, "world_progress.proto", "Vec2 submit_position = 11;"),
		"毫米", "target_position")
}
