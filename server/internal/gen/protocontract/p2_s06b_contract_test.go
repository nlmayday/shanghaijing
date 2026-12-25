package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-S06b (总指挥 2026-12-25): GM sets a test character's realm node.
// Append-only: a new GmDebugService method, its messages, the server-only
// command payload and the asset operation.
func TestP2S06bSetTestRealmNode(t *testing.T) {
	sd := (&pb.SpawnMonsterRequest{}).ProtoReflect().Descriptor().ParentFile().Services().ByName("GmDebugService")
	m := sd.Methods().ByName("SetTestRealmNode")
	if m == nil || m.Input().Name() != "SetTestRealmNodeRequest" || m.Output().Name() != "SetTestRealmNodeResponse" {
		t.Fatalf("GmDebugService.SetTestRealmNode = %v", m)
	}
	str, msg, u32, boolean := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.Uint32Kind,
		protoreflect.BoolKind
	for _, w := range []wantField{
		{"SetTestRealmNodeRequest", 1, "character_id", str, false},
		{"SetTestRealmNodeRequest", 2, "request_id", str, false},
		{"SetTestRealmNodeRequest", 3, "node", u32, false},
		{"SetTestRealmNodeResponse", 1, "result", msg, false},
		{"SetTestRealmNodeResponse", 2, "from_node", u32, false},
		{"SetTestRealmNodeResponse", 3, "to_node", u32, false},
		{"SetTestRealmNodeResponse", 4, "progress_refreshed", boolean, false},
		{"GmRealmNodeSet", 1, "node", u32, false},
		{"GmRealmNodeSet", 2, "operator", str, false},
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
	if v := findEnum(t, "AssetOperation").Values().ByName("ASSET_OPERATION_GM_SET_REALM_NODE"); v == nil || v.Number() != 35 {
		t.Errorf("ASSET_OPERATION_GM_SET_REALM_NODE = %v, want 35", v)
	}
}

// The comments state the rules a caller relies on.
func TestP2S06bSetTestRealmNodeDocumented(t *testing.T) {
	wantMentions(t, "SetTestRealmNodeRequest", commentOf(t, "gm.proto", "message SetTestRealmNodeRequest"),
		"GM_NOT_TEST_ACCOUNT", "GM_VALUE_OUT_OF_RANGE", "REQUEST_ID_REUSED", "request_id",
		"ASSET_OPERATION_GM_SET_REALM_NODE", "突破奖励", "降低")
	wantMentions(t, "GmRealmNodeSet", commentOf(t, "gm.proto", "message GmRealmNodeSet"),
		"ASSET_OPERATION_GM_SET_REALM_NODE", "AssetCommand.body")
}
