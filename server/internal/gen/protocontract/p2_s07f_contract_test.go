package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07f (总指挥 2026-12-25; tutorial step 3 "leave combat, then equip"):
// the player's own combat state with its absolute leave-combat moment, the
// same moment on SelfState for reconnects, and the interaction marker an
// INTERACT objective waits for. Append-only.
func init() {
	p2Contract["world_combat.proto"] = append(p2Contract["world_combat.proto"], "SelfCombatState")
}

func TestP2S07fKeyFields(t *testing.T) {
	str, msg, i64, boolean := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.Int64Kind,
		protoreflect.BoolKind
	for _, w := range []wantField{
		// The event rides in WorldTickUpdate.events, private to the player.
		{"WorldEvent", 30, "self_combat_state", msg, false},
		{"SelfCombatState", 1, "in_combat", boolean, false},
		{"SelfCombatState", 2, "leaves_combat_at_unix_ms", i64, false},
		{"SelfState", 36, "leaves_combat_at_unix_ms", i64, false},
		{"QuestObjective", 10, "interact_marker_id", str, false},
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
		if f := d.Fields().ByNumber(30); f == nil || f.ContainingOneof() == nil || f.ContainingOneof().Name() != "event" {
			t.Errorf("WorldEvent.self_combat_state must be in oneof event, got %v", f)
		}
	}
}

// The event says it is server → client, only for the player, in absolute
// timestamps, when it is sent (enter, leave, extension past the threshold)
// and that the threshold comes from configuration.
func TestSelfCombatStateDocumented(t *testing.T) {
	wantMentions(t, "SelfCombatState", commentOf(t, "world_combat.proto", "message SelfCombatState {"),
		"服务端 → 客户端", "WorldTickUpdate.events", "只发给本人", "绝对", "resend_threshold", "SelfState.leaves_combat_at_unix_ms")
	wantMentions(t, "SelfState.leaves_combat_at_unix_ms", commentOf(t, "world.proto", "int64 leaves_combat_at_unix_ms = 36;"),
		"重连", "SelfCombatState")
	wantMentions(t, "QuestObjective.interact_marker_id", commentOf(t, "world_progress.proto", "string interact_marker_id = 10;"),
		"INTERACT", "InteractRequest.marker_id", "为空")
}
