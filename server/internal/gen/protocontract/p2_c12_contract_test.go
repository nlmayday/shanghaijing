package protocontract

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-C12 服务端数据 (总指挥 2026-12-26, field draft agreed with the
// frontend): the raw target rule, the second stage of a recast skill and
// its open window, the conditions a skill needs (display only), the
// persistent ground areas with their per-viewer stance, and the stance of
// every visible entity relative to the viewer. Append-only: new enums and
// messages, SkillDisplay 24–26, SelfState 40, WorldSnapshot 14,
// EntityAppearance 25 and WorldEvent 34–36.

func checkFields(t *testing.T, fields []wantField) {
	t.Helper()
	for _, w := range fields {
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

// checkType reports a field whose message or enum type is not want.
func checkType(t *testing.T, msg string, num protoreflect.FieldNumber, want string) {
	t.Helper()
	d := findMessage(t, msg)
	if d == nil {
		return
	}
	f := d.Fields().ByNumber(num)
	if f == nil {
		t.Errorf("%s field %d missing", msg, num)
		return
	}
	var got protoreflect.Name
	switch {
	case f.Message() != nil:
		got = f.Message().Name()
	case f.Enum() != nil:
		got = f.Enum().Name()
	}
	if string(got) != want {
		t.Errorf("%s field %d is %s, want %s", msg, num, got, want)
	}
}

func TestP2C12KeyFields(t *testing.T) {
	u32, u64, i64, str := protoreflect.Uint32Kind, protoreflect.Uint64Kind, protoreflect.Int64Kind, protoreflect.StringKind
	enum, msg := protoreflect.EnumKind, protoreflect.MessageKind
	checkFields(t, []wantField{
		{"SkillDisplay", 24, "target_rule", enum, false},
		{"SkillDisplay", 25, "recast", msg, false},
		{"SkillDisplay", 26, "conditions", msg, true},
		{"SkillRecast", 1, "window_ms", u32, false},
		{"SkillRecast", 2, "stage2_skill_id", str, false},
		{"SkillRecast", 3, "stage2_target_rule", enum, false},
		{"SkillRecast", 4, "stage2_aim_kind", enum, false},
		{"SkillRecast", 5, "stage2_range_mm", u32, false},
		{"SkillRecastWindow", 1, "skill_id", str, false},
		{"SkillRecastWindow", 2, "expires_at_unix_ms", i64, false},
		{"SelfState", 40, "recast_windows", msg, true},
		{"SkillCondition", 1, "holder", enum, false},
		{"SkillCondition", 2, "status_id", str, false},
		{"SkillCondition", 3, "min_stacks", u32, false},
		{"SkillCondition", 4, "category", enum, false},
		{"GroundArea", 1, "area_id", u64, false},
		{"GroundArea", 2, "caster_entity_id", u64, false},
		{"GroundArea", 3, "skill_id", str, false},
		{"GroundArea", 4, "effect_id", str, false},
		{"GroundArea", 5, "shape", msg, false},
		{"GroundArea", 6, "started_at_unix_ms", i64, false},
		{"GroundArea", 7, "expires_at_unix_ms", i64, false},
		{"GroundArea", 8, "kind", enum, false},
		{"GroundArea", 9, "stance", enum, false},
		{"GroundArea", 10, "root_event_id", u64, false},
		{"GroundArea", 11, "tick_interval_ms", u32, false},
		{"GroundAreaRemoved", 1, "area_id", u64, false},
		{"GroundAreaRemoved", 2, "reason", enum, false},
		{"WorldSnapshot", 14, "ground_areas", msg, true},
		{"EntityAppearance", 25, "stance", enum, false},
	})
	for _, c := range []struct {
		msg  string
		num  protoreflect.FieldNumber
		want string
	}{
		{"SkillDisplay", 24, "SkillTargetRule"}, {"SkillDisplay", 25, "SkillRecast"}, {"SkillDisplay", 26, "SkillCondition"},
		{"SkillRecast", 3, "SkillTargetRule"}, {"SkillRecast", 4, "SkillAimKind"},
		{"SelfState", 40, "SkillRecastWindow"},
		{"SkillCondition", 1, "SkillConditionHolder"}, {"SkillCondition", 4, "StatusCategory"},
		{"GroundArea", 5, "WarningShape"}, {"GroundArea", 8, "GroundAreaKind"}, {"GroundArea", 9, "GroundAreaStance"},
		{"GroundAreaRemoved", 2, "GroundAreaRemoveReason"},
		{"WorldSnapshot", 14, "GroundArea"}, {"EntityAppearance", 25, "GroundAreaStance"},
	} {
		checkType(t, c.msg, c.num, c.want)
	}
	if d := findMessage(t, "WorldEvent"); d != nil {
		for num, w := range map[protoreflect.FieldNumber][2]string{
			34: {"ground_area_upsert", "GroundArea"},
			35: {"ground_area_removed", "GroundAreaRemoved"},
			36: {"skill_recast_window", "SkillRecastWindow"},
		} {
			f := d.Fields().ByNumber(num)
			if f == nil || string(f.Name()) != w[0] || f.Message() == nil || string(f.Message().Name()) != w[1] ||
				f.ContainingOneof() == nil || f.ContainingOneof().Name() != "event" {
				t.Errorf("WorldEvent field %d = %v, want %s %s in oneof event", num, f, w[0], w[1])
			}
		}
	}
}

func wantEnum(t *testing.T, name, prefix string, values []string) {
	t.Helper()
	ed := findEnum(t, name)
	if ed == nil {
		return
	}
	for i, n := range values {
		v := ed.Values().ByName(protoreflect.Name(prefix + n))
		if v == nil || int(v.Number()) != i {
			t.Errorf("%s%s = %v, want %d", prefix, n, v, i)
		}
	}
	if ed.Values().Len() != len(values) {
		t.Errorf("%s has %d values, want %d", name, ed.Values().Len(), len(values))
	}
}

// SkillTargetRule is 1:1 with skills.target_rule; the others as agreed.
func TestP2C12Enums(t *testing.T) {
	wantEnum(t, "SkillTargetRule", "SKILL_TARGET_RULE_",
		[]string{"UNSPECIFIED", "ENEMY", "ALLY", "ALLY_OR_SELF", "DIRECTION", "GROUND_POINT", "SELF", "SELF_AREA"})
	wantEnum(t, "SkillConditionHolder", "SKILL_CONDITION_HOLDER_", []string{"UNSPECIFIED", "TARGET", "SELF"})
	wantEnum(t, "GroundAreaKind", "GROUND_AREA_KIND_", []string{"UNSPECIFIED", "DAMAGE", "HEAL", "STATUS", "SLOW"})
	wantEnum(t, "GroundAreaStance", "GROUND_AREA_STANCE_", []string{"UNSPECIFIED", "HOSTILE", "FRIENDLY", "NEUTRAL"})
	wantEnum(t, "GroundAreaRemoveReason", "GROUND_AREA_REMOVE_REASON_",
		[]string{"UNSPECIFIED", "EXPIRED", "CANCELLED", "OUT_OF_RANGE"})
}

// The comments say who receives what, that the client only displays, and
// the rules the frontend relies on.
func TestP2C12Documented(t *testing.T) {
	wantMentions(t, "SkillCondition", commentOf(t, "world_combat.proto", "message SkillCondition {"),
		"status_id", "category", "SKILL_CONDITION_UNMET", "全部")
	wantMentions(t, "SkillRecast", commentOf(t, "world_combat.proto", "message SkillRecast {"),
		"第二段", "冷却")
	wantMentions(t, "SkillRecastWindow", commentOf(t, "world_combat.proto", "message SkillRecastWindow {"),
		"→", "本人", "0")
	wantMentions(t, "GroundArea", commentOf(t, "world_combat.proto", "message GroundArea {"),
		"→", "warning_id", "离开半径", "快照")
	wantMentions(t, "GroundAreaRemoved", commentOf(t, "world_combat.proto", "message GroundAreaRemoved {"),
		"→")
	wantMentions(t, "GroundAreaStance", commentOf(t, "world_combat.proto", "enum GroundAreaStance {"),
		"观察者", "服务端")
}

// 总指挥 2026-12-26: an ally or self skill cast from a safe zone at a
// target outside it is refused with its own code, next in the SKILL_ range.
func TestP2C12TargetNotInSafeZoneCode(t *testing.T) {
	if n, ok := pb.ErrorCode_value["ERROR_CODE_SKILL_TARGET_NOT_IN_SAFE_ZONE"]; !ok || n != 1023 {
		t.Fatalf("ERROR_CODE_SKILL_TARGET_NOT_IN_SAFE_ZONE = %d (present %v), want 1023", n, ok)
	}
	wantMentions(t, "SKILL_TARGET_NOT_IN_SAFE_ZONE", commentOf(t, "errors.proto", "ERROR_CODE_SKILL_TARGET_NOT_IN_SAFE_ZONE"),
		"安全区", "资产：不变")
}

// 总指挥 2026-12-26 (frontend P2-C03 bag filter “等级”): equipment instances
// carry their realm tier and the realm node wearing them requires, both
// filled by the server from configuration.
func TestP2C12ItemTierFields(t *testing.T) {
	checkFields(t, []wantField{
		{"ItemInstanceView", 32, "realm_tier", protoreflect.Int32Kind, false},
		{"ItemInstanceView", 33, "required_realm_node", protoreflect.Uint32Kind, false},
	})
	wantMentions(t, "ItemInstanceView.realm_tier", commentOf(t, "asset.proto", "int32 realm_tier = 32;"), "realm_order")
	wantMentions(t, "ItemInstanceView.required_realm_node", commentOf(t, "asset.proto", "uint32 required_realm_node = 33;"), "穿戴")
}
