package protocontract

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// p1Contract lists, per file, the messages P1-S01 promises to the four lines.
var p1Contract = map[string][]string{
	"common.proto":       {"Envelope", "DisconnectNotice"},
	"errors.proto":       {"ErrorReply"}, // DEC-2026-118②
	"common_types.proto": {"Vec2", "Direction", "EntityRef"},
	"account.proto": {
		"RegisterRequest", "RegisterResponse", "LoginRequest", "LoginResponse",
		"LogoutRequest", "LogoutResponse", "ListCharactersRequest", "ListCharactersResponse",
		"CreateCharacterRequest", "CreateCharacterResponse", "SelectCharacterRequest",
		"SelectCharacterResponse", "ConfirmTakeoverRequest", "ConfirmTakeoverResponse",
	},
	"world.proto": {
		"EnterWorldRequest", "WorldSnapshot", "ResumeAck", "MoveIntent", "MoveStop",
		"PositionCorrection", "EntityAppearance", "EntityLeft", "EntityMove", "WorldTickUpdate",
		"SessionTakenOver", "RespawnRequest", "RespawnResult",
	},
	"world_combat.proto": {
		"SkillSubmit", "SkillCancel", "CastStarted", "WarningShape", "SkillResolved",
		"DamageDealt", "EffectApplied", "EffectRemoved", "CooldownSync", "ResourceSync",
		"AttributesSync", "EntityDied", "EntityRespawned",
	},
	"gm.proto": {
		"SpawnMonsterRequest", "PlaceDummyRequest", "SetAttributesRequest", "TeleportRequest",
		"ClearCooldownsRequest", "SetInvincibleRequest", "UnlockSkillsRequest",
		"SwitchManualRequest", "SubscribeCombatLogRequest", "SubscribeCombatLogResponse",
		"GetDamagePerSecondRequest", "GetDamagePerSecondResponse",
		// DEC-2026-110: private test-range instances (P1-A19).
		"OpenRangeRequest", "OpenRangeResponse", "CloseRangeRequest", "CloseRangeResponse",
	},
}

// DEC-2026-110: a cast refused because a target or self condition is not met
// has its own code, next after SKILL_LOADOUT_INVALID (1021).
func TestSkillConditionUnmetCode(t *testing.T) {
	if n, ok := pb.ErrorCode_value["ERROR_CODE_SKILL_CONDITION_UNMET"]; !ok || n != 1022 {
		t.Fatalf("ERROR_CODE_SKILL_CONDITION_UNMET = %d (present %v), want 1022", n, ok)
	}
}

// DEC-2026-110: GmDebugService exposes opening and closing a private range.
func TestGmRangeRPCs(t *testing.T) {
	sd := (&pb.SpawnMonsterRequest{}).ProtoReflect().Descriptor().ParentFile().Services().ByName("GmDebugService")
	for _, m := range []string{"OpenRange", "CloseRange"} {
		if sd.Methods().ByName(protoreflect.Name(m)) == nil {
			t.Errorf("GmDebugService.%s missing", m)
		}
	}
}

func TestP1ContractMessagesExist(t *testing.T) {
	for file, names := range p1Contract {
		fd, err := protoregistry.GlobalFiles.FindFileByPath(pkgPrefix + file)
		if err != nil {
			t.Errorf("%s not generated: %v", file, err)
			continue
		}
		for _, n := range names {
			if fd.Messages().ByName(protoreflect.Name(n)) == nil {
				t.Errorf("%s: message %s missing", file, n)
			}
		}
	}
}

// segment returns the Envelope payload number range owned by the file
// declaring the payload message (proto/shj/v1/README.md).
func segment(file string) (lo, hi protoreflect.FieldNumber) {
	switch {
	case file == "common.proto", file == "errors.proto":
		return 10, 99
	case strings.HasPrefix(file, "world"):
		return 100, 999
	case strings.HasPrefix(file, "account"), strings.HasPrefix(file, "asset"),
		strings.HasPrefix(file, "social"), strings.HasPrefix(file, "econ"):
		return 1000, 1999
	case strings.HasPrefix(file, "gm"):
		return 2000, 2999
	}
	return 0, 0
}

func TestEnvelopePayloadSegmentsAndClass(t *testing.T) {
	env := (&pb.Envelope{}).ProtoReflect().Descriptor()
	payload := env.Oneofs().ByName("payload")
	if payload == nil {
		t.Fatal("Envelope.payload oneof missing")
	}
	for i := 0; i < payload.Fields().Len(); i++ {
		f := payload.Fields().Get(i)
		file := strings.TrimPrefix(f.Message().ParentFile().Path(), pkgPrefix)
		lo, hi := segment(file)
		if f.Number() < lo || f.Number() > hi {
			t.Errorf("payload %s = %d declared in %s, outside segment %d–%d", f.Name(), f.Number(), file, lo, hi)
		}
		opts, _ := f.Options().(*descriptorpb.FieldOptions)
		class, _ := proto.GetExtension(opts, pb.E_PayloadClass).(pb.PayloadClass)
		if class == pb.PayloadClass_PAYLOAD_CLASS_UNSPECIFIED {
			t.Errorf("payload %s has no (payload_class) option", f.Name())
		}
	}
}

func TestErrorCodeSegments(t *testing.T) {
	prefixes := []struct {
		prefix string
		lo, hi int32
	}{
		{"ERROR_CODE_WORLD_", 1000, 1999}, {"ERROR_CODE_SKILL_", 1000, 1999},
		{"ERROR_CODE_RESPAWN_", 1000, 1999},
		// P2-S01: ground loot and recall are world-side.
		{"ERROR_CODE_LOOT_", 1000, 1999}, {"ERROR_CODE_RECALL_", 1000, 1999},
		{"ERROR_CODE_AUTH_", 2000, 2999}, {"ERROR_CODE_ACCOUNT_", 2000, 2999},
		{"ERROR_CODE_CHARACTER_", 2000, 2999},
		// P2-S01: asset kernel and the domains built on it.
		{"ERROR_CODE_ASSET_", 2000, 2999}, {"ERROR_CODE_BAG_", 2000, 2999},
		{"ERROR_CODE_EQUIP_", 2000, 2999}, {"ERROR_CODE_WAREHOUSE_", 2000, 2999},
		{"ERROR_CODE_WALLET_", 2000, 2999}, {"ERROR_CODE_SHOP_", 2000, 2999},
		{"ERROR_CODE_TELEPORT_", 2000, 2999}, {"ERROR_CODE_QUEST_", 2000, 2999},
		// P2-B11b (ISS-306②③): sale protection and the buyback eviction
		// confirmation, named by the ruling, in the shop range.
		{"ERROR_CODE_SELL_", 2000, 2999}, {"ERROR_CODE_BUYBACK_", 2000, 2999},
		{"ERROR_CODE_REALM_", 2000, 2999}, {"ERROR_CODE_SETTINGS_", 2000, 2999},
		{"ERROR_CODE_TEST_", 2000, 2999},
		{"ERROR_CODE_GM_", 3000, 3999},
	}
	values := pb.ErrorCode(0).Descriptor().Values()
	for i := 0; i < values.Len(); i++ {
		v := values.Get(i)
		lo, hi := int32(0), int32(999)
		for _, p := range prefixes {
			if strings.HasPrefix(string(v.Name()), p.prefix) {
				lo, hi = p.lo, p.hi
				break
			}
		}
		if n := int32(v.Number()); n < lo || n > hi {
			t.Errorf("%s = %d outside segment %d–%d", v.Name(), n, lo, hi)
		}
	}
}

// Login failure reasons of 02_requirements/15 §2.2 plus DEC-2026-106 rate limits
// each need their own code.
func TestLoginFailureCodesDistinct(t *testing.T) {
	want := []string{
		"ERROR_CODE_AUTH_INVALID_CREDENTIALS", "ERROR_CODE_AUTH_REAL_NAME_REQUIRED",
		"ERROR_CODE_AUTH_REAL_NAME_FAILED", "ERROR_CODE_AUTH_REAL_NAME_REVIEW",
		"ERROR_CODE_AUTH_MINOR_TIME_RESTRICTED", "ERROR_CODE_VERSION_INCOMPATIBLE",
		"ERROR_CODE_MAINTENANCE", "ERROR_CODE_AUTH_ACCOUNT_FROZEN",
		"ERROR_CODE_AUTH_CHARACTER_SETTLING", "ERROR_CODE_WORLD_MAP_UNAVAILABLE",
		"ERROR_CODE_TIMEOUT", "ERROR_CODE_AUTH_ACCOUNT_LOCKED",
		"ERROR_CODE_AUTH_DEVICE_RATE_LIMITED", "ERROR_CODE_AUTH_IP_RATE_LIMITED",
		"ERROR_CODE_UNAVAILABLE",
	}
	values := pb.ErrorCode(0).Descriptor().Values()
	for _, n := range want {
		if values.ByName(protoreflect.Name(n)) == nil {
			t.Errorf("error code %s missing", n)
		}
	}
}

var (
	messageDecl = regexp.MustCompile(`^(message|service) (\w+) \{`)
	rpcDecl     = regexp.MustCompile(`^\s*rpc (\w+)\(`)
)

// wireMessages are the messages that travel on their own: Envelope payloads and
// RPC requests/responses. Each must say who sends it and when.
func wireMessages() map[string]bool {
	out := make(map[string]bool)
	env := (&pb.Envelope{}).ProtoReflect().Descriptor().Oneofs().ByName("payload")
	for i := 0; i < env.Fields().Len(); i++ {
		out[string(env.Fields().Get(i).Message().Name())] = true
	}
	for _, fd := range shjFiles() {
		for i := 0; i < fd.Services().Len(); i++ {
			ms := fd.Services().Get(i).Methods()
			for j := 0; j < ms.Len(); j++ {
				out[string(ms.Get(j).Input().Name())] = true
				out[string(ms.Get(j).Output().Name())] = true
			}
		}
	}
	return out
}

// TestWireMessagesDocumentSender checks the comment directly above each wire
// message in the P1 and P2 contract files names the sender with an arrow, e.g. "客户端 → 服务端".
func TestWireMessagesDocumentSender(t *testing.T) {
	wire := wireMessages()
	for _, file := range contractFiles() {
		raw, err := os.ReadFile(protoDir + "/" + file)
		if err != nil {
			t.Errorf("read %s: %v", file, err)
			continue
		}
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			m := messageDecl.FindStringSubmatch(line)
			if m == nil || m[1] != "message" || !wire[m[2]] {
				continue
			}
			if !strings.Contains(leadingComment(lines, i), "→") {
				t.Errorf("%s: message %s lacks a sender/trigger comment (\"发送方 → 接收方：触发时机\")", file, m[2])
			}
		}
	}
}

// TestRPCsDocumented checks every rpc in the contract files carries a comment.
func TestRPCsDocumented(t *testing.T) {
	for _, file := range contractFiles() {
		raw, err := os.ReadFile(protoDir + "/" + file)
		if err != nil {
			continue
		}
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			if m := rpcDecl.FindStringSubmatch(line); m != nil && leadingComment(lines, i) == "" {
				t.Errorf("%s: rpc %s has no comment", file, m[1])
			}
		}
	}
}

func leadingComment(lines []string, i int) string {
	var b strings.Builder
	for j := i - 1; j >= 0; j-- {
		s := strings.TrimSpace(lines[j])
		if !strings.HasPrefix(s, "//") {
			break
		}
		b.WriteString(s)
	}
	return b.String()
}
