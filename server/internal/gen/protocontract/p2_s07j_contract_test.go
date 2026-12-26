package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07j (总指挥 2026-12-26, 前端霸体“免控”飘字): a control that super
// armour, DR immunity or the knockback window resisted becomes the
// world event ControlResisted, sent to the target and its viewers once per
// resisted application. Append-only: a new message, a new enum and a new
// WorldEvent oneof member.

func TestP2S07jKeyFields(t *testing.T) {
	u64, str, enum := protoreflect.Uint64Kind, protoreflect.StringKind, protoreflect.EnumKind
	for _, w := range []wantField{
		{"ControlResisted", 1, "target_entity_id", u64, false},
		{"ControlResisted", 2, "source_entity_id", u64, false},
		{"ControlResisted", 3, "status_id", str, false},
		{"ControlResisted", 4, "category", enum, false},
		{"ControlResisted", 5, "reason", enum, false},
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
	if d := findMessage(t, "ControlResisted"); d != nil {
		if f := d.Fields().ByNumber(4); f != nil && f.Enum() != nil && f.Enum().Name() != "StatusCategory" {
			t.Errorf("ControlResisted.category is %s, want StatusCategory", f.Enum().Name())
		}
		if f := d.Fields().ByNumber(5); f != nil && f.Enum() != nil && f.Enum().Name() != "ControlResistReason" {
			t.Errorf("ControlResisted.reason is %s, want ControlResistReason", f.Enum().Name())
		}
	}
	if d := findMessage(t, "WorldEvent"); d != nil {
		f := d.Fields().ByNumber(33)
		if f == nil || f.Name() != "control_resisted" || f.Message() == nil || f.Message().Name() != "ControlResisted" ||
			f.ContainingOneof() == nil || f.ContainingOneof().Name() != "event" {
			t.Errorf("WorldEvent field 33 = %v, want control_resisted ControlResisted in oneof event", f)
		}
	}
}

// ControlResistReason mirrors rules/combat ApplyControl's reasons.
func TestP2S07jEnums(t *testing.T) {
	if ed := findEnum(t, "ControlResistReason"); ed != nil {
		for i, n := range []string{"UNSPECIFIED", "SUPER_ARMOR", "DR_IMMUNE", "KNOCKBACK_WINDOW"} {
			v := ed.Values().ByName(protoreflect.Name("CONTROL_RESIST_REASON_" + n))
			if v == nil || int(v.Number()) != i {
				t.Errorf("CONTROL_RESIST_REASON_%s = %v, want %d", n, v, i)
			}
		}
		if ed.Values().Len() != 4 {
			t.Errorf("ControlResistReason has %d values, want 4", ed.Values().Len())
		}
	}
}

// The comment says who receives it and that a landed control sends none.
func TestP2S07jDocumented(t *testing.T) {
	wantMentions(t, "ControlResisted", commentOf(t, "world_combat.proto", "message ControlResisted {"),
		"目标及其可见者", "霸体", "不发")
}
