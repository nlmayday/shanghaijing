package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07e (ISS-333①⑤⑥, ISS-329; 总指挥 2026-12-25): the interaction request
// and its receipt, the objective hint, the submit dialogue on a
// COMPLETABLE menu entry, the quest's node gate and the error codes of
// interactions and node gates. Append-only.
func init() {
	p2Contract["world_npc.proto"] = append(p2Contract["world_npc.proto"], "InteractRequest", "InteractReceipt")
}

func TestP2S07eKeyFields(t *testing.T) {
	str, msg, enum, u32, boolean := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind,
		protoreflect.Uint32Kind, protoreflect.BoolKind
	for _, w := range []wantField{
		{"Envelope", 116, "interact_request", msg, false},
		{"Envelope", 209, "interact_receipt", msg, false},
		{"InteractRequest", 1, "marker_id", str, false},
		{"InteractReceipt", 1, "marker_id", str, false},
		{"InteractReceipt", 2, "accepted", boolean, false},
		{"InteractReceipt", 3, "error_code", enum, false},
		{"QuestObjective", 9, "hint_key", str, false},
		{"NpcQuestEntry", 6, "required_node", u32, false},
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
}

func TestP2S07eErrorCodes(t *testing.T) {
	ed := findEnum(t, "ErrorCode")
	if ed == nil {
		return
	}
	for n, num := range map[string]int32{
		"WORLD_INTERACT_OUT_OF_RANGE":    1063,
		"WORLD_INTERACT_DISABLED":        1064,
		"WORLD_INTERACT_CONDITION_UNMET": 1065,
		"QUEST_NODE_INSUFFICIENT":        2208,
	} {
		v := ed.Values().ByName(protoreflect.Name("ERROR_CODE_" + n))
		if v == nil || int32(v.Number()) != num {
			t.Errorf("ERROR_CODE_%s = %v, want %d", n, v, num)
		}
	}
}
