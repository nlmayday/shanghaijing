package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	_ "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

type wantField struct {
	msg      string
	num      protoreflect.FieldNumber
	name     protoreflect.Name
	kind     protoreflect.Kind
	repeated bool
}

// DEC-2026-128 protocol task b (DEC-2026-120①, 121, 124③, 130; ISS-157, 159):
// skill display data and move locks on SelfState, monster rank on
// EntityAppearance, the respawn point name key, and the authoritative tick on
// PositionCorrection, each as a new field number.
func TestProtocolTaskBFields(t *testing.T) {
	for _, w := range []wantField{
		{"SelfState", 27, "skills", protoreflect.MessageKind, true},
		{"SelfState", 28, "move_locks", protoreflect.EnumKind, true},
		{"SelfState", 29, "respawn_point_name_key", protoreflect.StringKind, false},
		{"EntityAppearance", 16, "rank", protoreflect.EnumKind, false},
		{"PositionCorrection", 5, "server_tick", protoreflect.Uint64Kind, false},
		{"EntityDied", 6, "respawn_point_name_key", protoreflect.StringKind, false},
		{"WorldEvent", 11, "move_lock_sync", protoreflect.MessageKind, false},
		{"SkillDisplay", 1, "skill_id", protoreflect.StringKind, false},
		{"SkillDisplay", 6, "range_mm", protoreflect.Uint32Kind, false},
	} {
		mt, err := protoregistry.GlobalTypes.FindMessageByName("shj.v1." + protoreflect.FullName(w.msg))
		if err != nil {
			t.Errorf("message %s missing: %v", w.msg, err)
			continue
		}
		d := mt.Descriptor()
		f := d.Fields().ByNumber(w.num)
		if f == nil || f.Name() != w.name || f.Kind() != w.kind || f.IsList() != w.repeated {
			t.Errorf("%s field %d = %v, want %s %v repeated=%v", d.FullName(), w.num, f, w.name, w.kind, w.repeated)
		}
	}
}

// DEC-2026-124③: rank values follow monster_templates.rank in data/config
// (02_requirements/10 §2 tiers); players and dummies leave it unspecified.
func TestMonsterRankValues(t *testing.T) {
	want := []string{"NORMAL_MELEE", "NORMAL_RANGED", "NORMAL_HEAVY", "RARE", "ELITE", "CAVE_BOSS", "REGION_BOSS", "TEAM_BOSS"}
	et, err := protoregistry.GlobalTypes.FindEnumByName("shj.v1.MonsterRank")
	if err != nil {
		t.Fatalf("enum MonsterRank missing: %v", err)
	}
	values := et.Descriptor().Values()
	for i, v := range want {
		ev := values.ByName(protoreflect.Name("MONSTER_RANK_" + v))
		if ev == nil || ev.Number() != protoreflect.EnumNumber(i+1) {
			t.Errorf("MONSTER_RANK_%s = %v, want %d", v, ev, i+1)
		}
	}
}
