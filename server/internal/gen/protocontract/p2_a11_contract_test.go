package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-A11 (区域妖王：阶段、贡献与归属): the boss phase event and the
// contribution hint become live (fields added), W01's phantom decoys get
// an entity kind and a source field, and the public region boss spawn
// window (09 §6 第 5 条) is a new message in the snapshot and the event
// stream. Append-only.
func init() {
	p2Contract["world_loot.proto"] = append(p2Contract["world_loot.proto"], "RegionBossWindow")
}

func TestP2A11KeyFields(t *testing.T) {
	str, msg, enum, i64, u32, u64 := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind,
		protoreflect.Int64Kind, protoreflect.Uint32Kind, protoreflect.Uint64Kind
	for _, w := range []wantField{
		{"BossPhaseChanged", 5, "phase_count", u32, false},
		{"BossPhaseChanged", 6, "hp_threshold_bps", u32, false},
		{"EntityAppearance", 22, "phantom_source_entity_id", u64, false},
		{"WorldEvent", 31, "region_boss_window", msg, false},
		{"WorldSnapshot", 13, "region_boss_windows", msg, true},
		{"RegionBossWindow", 1, "pool_id", str, false},
		{"RegionBossWindow", 2, "monster_template_id", str, false},
		{"RegionBossWindow", 3, "name_key", str, false},
		{"RegionBossWindow", 4, "state", enum, false},
		{"RegionBossWindow", 5, "opens_at_unix_ms", i64, false},
		{"RegionBossWindow", 6, "closes_at_unix_ms", i64, false},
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
		if f := d.Fields().ByNumber(31); f == nil || f.ContainingOneof() == nil || f.ContainingOneof().Name() != "event" {
			t.Errorf("WorldEvent.region_boss_window must be in oneof event, got %v", f)
		}
	}
	// The window carries no position: the exact point is only visible
	// once the boss is an entity in view (09 §6 第 5 条).
	if d := findMessage(t, "RegionBossWindow"); d != nil {
		for i := range d.Fields().Len() {
			if f := d.Fields().Get(i); f.Kind() == msg {
				t.Errorf("RegionBossWindow.%s is a message; the window must not carry a position", f.Name())
			}
		}
	}
}

func TestP2A11Enums(t *testing.T) {
	if ed := findEnum(t, "EntityKind"); ed != nil {
		if v := ed.Values().ByName("ENTITY_KIND_PHANTOM"); v == nil || v.Number() != 5 {
			t.Errorf("ENTITY_KIND_PHANTOM = %v, want 5", v)
		}
	}
	ed := findEnum(t, "RegionBossState")
	if ed == nil {
		return
	}
	for n, num := range map[string]int32{"UNSPECIFIED": 0, "ALIVE": 1, "RESPAWNING": 2} {
		v := ed.Values().ByName(protoreflect.Name("REGION_BOSS_STATE_" + n))
		if v == nil || int32(v.Number()) != num {
			t.Errorf("REGION_BOSS_STATE_%s = %v, want %d", n, v, num)
		}
	}
}

// The comments say who gets what and when: the phase event once per
// threshold, the hint only to the player with the frozen death snapshot,
// the window without coordinates in absolute timestamps.
func TestP2A11Documented(t *testing.T) {
	wantMentions(t, "BossPhaseChanged", commentOf(t, "world_loot.proto", "message BossPhaseChanged {"),
		"boss_phase.enter_hp_bps", "只发一次", "不锁血")
	wantMentions(t, "ContributionHint", commentOf(t, "world_loot.proto", "message ContributionHint {"),
		"只发给本人", "冻结", "门槛", "脱战",
		"hint_interval_ms_ref", "资格翻转", "立即", "重击") // ISS-337②④ cadence and key mechanic
	wantMentions(t, "RegionBossWindow", commentOf(t, "world_loot.proto", "message RegionBossWindow {"),
		"服务端 → 客户端", "不含任何坐标", "绝对", "WorldSnapshot.region_boss_windows")
	wantMentions(t, "EntityAppearance.phantom_source_entity_id",
		commentOf(t, "world.proto", "uint64 phantom_source_entity_id = 22;"), "PHANTOM", "为 0")
}
