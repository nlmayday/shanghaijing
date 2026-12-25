package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07g (前端 P2-C15 请求，2026-12-26): effects become live on the wire.
// EffectState gains the status category (the whole status.category set,
// STAT_DEBUFF included, so the client can sort debuffs before buffs), the
// appearance carries the boss phase thresholds and the current phase, and
// a monster in combat gets ENTITY_FLAG_IN_COMBAT. Append-only.

func TestP2S07gKeyFields(t *testing.T) {
	enum, u32 := protoreflect.EnumKind, protoreflect.Uint32Kind
	for _, w := range []wantField{
		{"EffectState", 9, "category", enum, false},
		{"EntityAppearance", 23, "phase_thresholds_bps", u32, true},
		{"EntityAppearance", 24, "phase_index", u32, false},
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
	if d := findMessage(t, "EffectState"); d != nil {
		if f := d.Fields().ByNumber(9); f != nil && f.Enum() != nil && f.Enum().Name() != "StatusCategory" {
			t.Errorf("EffectState.category is %s, want StatusCategory", f.Enum().Name())
		}
	}
}

// StatusCategory mirrors status.category (06_data/04 §5.8, 02_requirements/05
// §7.0.1) plus STAT_DEBUFF (ISS-302), in rules/combat AllCategories order.
func TestP2S07gEnums(t *testing.T) {
	if ed := findEnum(t, "StatusCategory"); ed != nil {
		for i, n := range []string{"UNSPECIFIED", "HARD_CC", "ROOT", "KNOCKBACK", "BEHAVIOR_LIMIT", "SLOW", "ANTI_HEAL", "DOT",
			"MARK", "SHIELD", "SUPER_ARMOR", "BUFF_STAT", "SCHOOL_RESOURCE", "INSTANCE_MECHANIC", "STAT_DEBUFF"} {
			v := ed.Values().ByName(protoreflect.Name("STATUS_CATEGORY_" + n))
			if v == nil || int(v.Number()) != i {
				t.Errorf("STATUS_CATEGORY_%s = %v, want %d", n, v, i)
			}
		}
		if ed.Values().Len() != 15 {
			t.Errorf("StatusCategory has %d values, want 15", ed.Values().Len())
		}
	}
	if ed := findEnum(t, "EntityFlag"); ed != nil {
		if v := ed.Values().ByName("ENTITY_FLAG_IN_COMBAT"); v == nil || v.Number() != 3 {
			t.Errorf("ENTITY_FLAG_IN_COMBAT = %v, want 3", v)
		}
	}
}

// The comments say where the category comes from, when effects are sent
// (throttle) and what the phase fields hold for monsters without phases.
func TestP2S07gDocumented(t *testing.T) {
	wantMentions(t, "StatusCategory", commentOf(t, "world_combat.proto", "enum StatusCategory {"),
		"status.category", "STAT_DEBUFF", "减益")
	wantMentions(t, "EffectState.category", commentOf(t, "world_combat.proto", "StatusCategory category = 9;"),
		"status.category", "UNSPECIFIED")
	wantMentions(t, "EffectApplied", commentOf(t, "world_combat.proto", "message EffectApplied {"),
		"DOT", "不单独发")
	wantMentions(t, "EntityAppearance.phase_thresholds_bps",
		commentOf(t, "world.proto", "repeated uint32 phase_thresholds_bps = 23;"), "boss_phase.enter_hp_bps", "为空")
	wantMentions(t, "EntityAppearance.phase_index", commentOf(t, "world.proto", "uint32 phase_index = 24;"),
		"从 1 起", "BossPhaseChanged", "0")
	wantMentions(t, "ENTITY_FLAG_IN_COMBAT", commentOf(t, "world.proto", "ENTITY_FLAG_IN_COMBAT = 3;"),
		"EntityFlagsChanged", "回位")
}
