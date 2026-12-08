package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-S06: GM test grant of stacks and equipment. Append-only: a new
// GmDebugService method, its messages, and the server-only asset operation.
func TestP2S06GrantTestItems(t *testing.T) {
	sd := (&pb.SpawnMonsterRequest{}).ProtoReflect().Descriptor().ParentFile().Services().ByName("GmDebugService")
	m := sd.Methods().ByName("GrantTestItems")
	if m == nil || m.Input().Name() != "GrantTestItemsRequest" || m.Output().Name() != "GrantTestItemsResponse" {
		t.Fatalf("GmDebugService.GrantTestItems = %v", m)
	}
	str, msg, i64, u32, boolean, enum := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.Int64Kind,
		protoreflect.Uint32Kind, protoreflect.BoolKind, protoreflect.EnumKind
	for _, w := range []wantField{
		{"GrantTestItemsRequest", 1, "character_id", str, false},
		{"GrantTestItemsRequest", 2, "request_id", str, false},
		{"GrantTestItemsRequest", 3, "stacks", msg, true},
		{"GrantTestItemsRequest", 4, "equipment", msg, true},
		{"GrantStackSpec", 1, "template_id", str, false},
		{"GrantStackSpec", 2, "amount", i64, false},
		{"GrantStackSpec", 3, "slot", u32, false},
		{"GrantStackSpec", 4, "bound", boolean, false},
		{"GrantAffixSpec", 1, "affix_id", str, false},
		{"GrantAffixSpec", 2, "tier", u32, false},
		{"GrantEquipmentSpec", 1, "template_id", str, false},
		{"GrantEquipmentSpec", 2, "quality_id", str, false},
		{"GrantEquipmentSpec", 3, "item_level", u32, false},
		{"GrantEquipmentSpec", 4, "aptitude_micro", i64, false},
		{"GrantEquipmentSpec", 5, "affixes", msg, true},
		{"GrantEquipmentSpec", 6, "slot", u32, false},
		{"GrantEquipmentSpec", 7, "bound", boolean, false},
		{"GrantTestItemsResponse", 1, "result", msg, false},
		{"GrantTestItemsResponse", 2, "view_refreshed", boolean, false},
		{"AssetCommandResult", 2, "operation", enum, false},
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
	for msgName, fields := range map[string][]protoreflect.Name{
		"GrantStackSpec":     {"slot"},
		"GrantEquipmentSpec": {"item_level", "aptitude_micro", "slot"},
	} {
		d := findMessage(t, msgName)
		for _, n := range fields {
			if f := d.Fields().ByName(n); f == nil || !f.HasPresence() {
				t.Errorf("%s.%s must be optional (absent = server chooses)", msgName, n)
			}
		}
	}
	if v := findEnum(t, "AssetOperation").Values().ByName("ASSET_OPERATION_GM_GRANT"); v == nil || v.Number() != 29 {
		t.Errorf("ASSET_OPERATION_GM_GRANT = %v, want 29", v)
	}
	if n, ok := pb.ErrorCode_value["ERROR_CODE_GM_NOT_TEST_ACCOUNT"]; !ok || n != 3007 {
		t.Errorf("ERROR_CODE_GM_NOT_TEST_ACCOUNT = %d (present %v), want 3007", n, ok)
	}
}

// The grant's comment states the rules a caller relies on.
func TestP2S06GrantDocumented(t *testing.T) {
	wantMentions(t, "GrantTestItemsRequest", commentOf(t, "gm.proto", "message GrantTestItemsRequest"),
		"GM_NOT_TEST_ACCOUNT", "TEST", "test_marked", "BAG_FULL", "request_id", "ASSET_OPERATION_GM_GRANT", "击杀结算")
	wantMentions(t, "GrantEquipmentSpec", commentOf(t, "gm.proto", "message GrantEquipmentSpec"),
		"生成输入", "RNG_GEN")
}
