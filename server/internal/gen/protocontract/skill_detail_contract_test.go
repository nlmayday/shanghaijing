package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Skill detail display data (playtest feedback: skill tooltips are too thin).
// Static fields ride on SkillDisplay; the expected damage range depends on the
// current attributes, so SkillDisplay carries the current value and a world
// event updates it. The server computes the range with rules; the client never
// computes a formula. Append-only.
func init() {
	p2Contract["world_combat.proto"] = append(p2Contract["world_combat.proto"], "SkillDamageSync", "SkillDamageRange")
}

func TestSkillDetailFields(t *testing.T) {
	str, msg, u32, i64, u64 := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.Uint32Kind,
		protoreflect.Int64Kind, protoreflect.Uint64Kind
	for _, w := range []wantField{
		{"SkillDisplay", 15, "description_key", str, false},
		{"SkillDisplay", 16, "damage_type", str, false},
		{"SkillDisplay", 17, "windup_ms", u32, false},
		{"SkillDisplay", 18, "effect_summary_key", str, false},
		{"SkillDisplay", 19, "damage_min", i64, false},
		{"SkillDisplay", 20, "damage_max", i64, false},
		{"WorldEvent", 28, "skill_damage_sync", msg, false},
		{"SkillDamageSync", 1, "ranges", msg, true},
		{"SkillDamageSync", 2, "panel_version", u64, false},
		{"SkillDamageRange", 1, "skill_id", str, false},
		{"SkillDamageRange", 2, "damage_min", i64, false},
		{"SkillDamageRange", 3, "damage_max", i64, false},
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

func TestSkillDetailDocumented(t *testing.T) {
	wantMentions(t, "SkillDisplay", commentOf(t, "world_combat.proto", "message SkillDisplay {"),
		"damage_min", "damage_max", "SkillDamageSync", "客户端不算公式", "技能详情")
	wantMentions(t, "SkillDamageSync", commentOf(t, "world_combat.proto", "message SkillDamageSync {"),
		"服务端 → 客户端", "AttributesSync", "panel_version", "整体替换", "rules")
	wantMentions(t, "SkillDamageRange", commentOf(t, "world_combat.proto", "message SkillDamageRange {"),
		"0", "不造成直接伤害")
}
