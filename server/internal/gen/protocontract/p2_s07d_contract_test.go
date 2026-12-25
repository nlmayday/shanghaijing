package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07d (ISS-332①⑤, 总指挥 2026-12-25): the read-only ground warning of
// a damage area that no cast announced (variant affix echo and rift, later
// boss mechanics), and the variant affix on the entity view. Append-only.
func init() {
	p2Contract["world_combat.proto"] = append(p2Contract["world_combat.proto"], "GroundWarning")
}

func TestP2S07dKeyFields(t *testing.T) {
	str, msg, enum, i64, u64 := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind,
		protoreflect.Int64Kind, protoreflect.Uint64Kind
	for _, w := range []wantField{
		// ①: the warning rides in WorldTickUpdate.events like CastStarted.
		{"WorldEvent", 29, "ground_warning", msg, false},
		{"GroundWarning", 1, "warning_id", u64, false},
		{"GroundWarning", 2, "shape", msg, false},
		{"GroundWarning", 3, "source_entity_id", u64, false},
		{"GroundWarning", 4, "reason", enum, false},
		{"GroundWarning", 5, "starts_at_unix_ms", i64, false},
		{"GroundWarning", 6, "lands_at_unix_ms", i64, false},
		// ⑤: the affix on the entity view (snapshot and enter-view).
		{"EntityAppearance", 20, "affix_id", str, false},
		{"EntityAppearance", 21, "affix_name_key", str, false},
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
	if d := findMessage(t, "GroundWarning"); d != nil {
		if f := d.Fields().ByName("shape"); f == nil || f.Message() == nil || f.Message().Name() != "WarningShape" {
			t.Errorf("GroundWarning.shape must reuse WarningShape, got %v", f)
		}
	}
	if d := findMessage(t, "WorldEvent"); d != nil {
		if f := d.Fields().ByNumber(29); f == nil || f.ContainingOneof() == nil || f.ContainingOneof().Name() != "event" {
			t.Errorf("WorldEvent.ground_warning must be in oneof event, got %v", f)
		}
	}
}

func TestP2S07dReasons(t *testing.T) {
	ed := findEnum(t, "GroundWarningReason")
	if ed == nil {
		return
	}
	for n, num := range map[string]int32{"UNSPECIFIED": 0, "AFFIX_ECHO": 1, "AFFIX_RIFT": 2, "MECHANIC": 3} {
		v := ed.Values().ByName(protoreflect.Name("GROUND_WARNING_REASON_" + n))
		if v == nil || int32(v.Number()) != num {
			t.Errorf("GROUND_WARNING_REASON_%s = %v, want %d", n, v, num)
		}
	}
}

// The warning says it is server → client only, read-only, in absolute
// timestamps, sent to who can see the area, and that the damage lands no
// earlier than lands_at.
func TestGroundWarningDocumented(t *testing.T) {
	wantMentions(t, "GroundWarning", commentOf(t, "world_combat.proto", "message GroundWarning {"),
		"服务端 → 客户端", "只读", "WorldTickUpdate.events", "可见", "lands_at_unix_ms", "cue_id")
	wantMentions(t, "EntityAppearance.affix_id", commentOf(t, "world.proto", "string affix_id = 20;"),
		"variant_affixes", "为空")
}
