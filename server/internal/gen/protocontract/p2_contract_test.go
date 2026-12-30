package protocontract

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// p2Contract lists, per file, the messages P2-S01 promises to the four lines.
var p2Contract = map[string][]string{
	"asset.proto": {
		"AssetCommand", "ExpectedVersion", "AssetCommandResult", "PickupItemResult", "AssetResultQuery", "AssetResultQueryReply",
		"AssetViewRequest", "AssetViewSync", "ContainerView", "ContainerSlot", "ItemInstanceView", "ItemAffix",
		"StackView", "WalletView", "PendingMark", "BuybackView", "BuybackEntry", "PendingClaimView", "SettingsView",
	},
	"asset_commands.proto": {
		"ItemMove", "StackSplit", "StackMerge", "ContainerSort", "ItemLock", "ItemUnlock", "ItemUse", "ItemDiscard",
		"ItemEquip", "ItemUnequip", "WarehouseDeposit", "WarehouseWithdraw", "ShopBuy", "ShopBuyUndo", "ShopSell",
		"ShopBuyback", "Teleport", "PendingClaimTake", "QuestAccept", "QuestAbandon", "QuestSubmit",
		"DialogueChoose", "RealmBreakthrough", "ManualSwitch", "SkillLoadoutSet", "SettingsWrite", "TutorialSkip",
	},
	"world_loot.proto": {
		"GroundDrop", "GroundDropOwner", "GroundDropRemoved", "PickupRequest", "BossPhaseChanged", "ContributionHint",
	},
	"world_progress.proto": {
		"RecallStart", "RecallCancel", "ChannelStarted", "ChannelInterrupted", "ChannelCompleted",
		"MapTransferNotice", "CultivationState", "CultivationChanged", "RealmNodeChanged", "QuestTrack",
		"QuestObjective", "QuestTrackerUpdate", "TutorialStep", "TutorialHighlight", "TutorialHudHighlight",
		"TutorialWorldMarker", "TutorialSkipOffer", "TutorialStepUpdate",
	},
	"world.proto":        {"EntityFlagsChanged"},
	"world_combat.proto": {"HealDone", "ShieldChanged"},
	"common_types.proto": {"RewardGrant"},
	"account.proto": {
		"ListCharacterLifecyclesRequest", "ListCharacterLifecyclesResponse", "CharacterLifecycle",
		"GetCharacterDeleteViewRequest", "GetCharacterDeleteViewResponse", "CharacterDeleteView", "DeleteQuota",
		"ReverifyIdentityRequest", "ReverifyIdentityResponse",
		"DeleteCharacterRequest", "DeleteCharacterResponse", "RestoreCharacterRequest", "RestoreCharacterResponse",
	},
}

func TestP2ContractMessagesExist(t *testing.T) {
	for file, names := range p2Contract {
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

func findMessage(t *testing.T, name string) protoreflect.MessageDescriptor {
	t.Helper()
	mt, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName("shj.v1." + name))
	if err != nil {
		t.Errorf("message %s missing: %v", name, err)
		return nil
	}
	return mt.Descriptor()
}

func findEnum(t *testing.T, name string) protoreflect.EnumDescriptor {
	t.Helper()
	et, err := protoregistry.GlobalTypes.FindEnumByName(protoreflect.FullName("shj.v1." + name))
	if err != nil {
		t.Errorf("enum %s missing: %v", name, err)
		return nil
	}
	return et.Descriptor()
}

// 05_technology/02 §2: exactly five results. UNKNOWN is the only "outcome
// unknown" value and FAILED_RETRYABLE (never committed) the only one a client
// may resend; no other value may be added without a contract change.
func TestAssetResultValues(t *testing.T) {
	ed := findEnum(t, "AssetResult")
	if ed == nil {
		return
	}
	want := []string{"ASSET_RESULT_UNSPECIFIED", "ASSET_RESULT_SUCCESS", "ASSET_RESULT_REJECTED",
		"ASSET_RESULT_FAILED_RETRYABLE", "ASSET_RESULT_FAILED_FINAL", "ASSET_RESULT_UNKNOWN"}
	var got []string
	for i := 0; i < ed.Values().Len(); i++ {
		v := ed.Values().Get(i)
		if int(v.Number()) != i {
			t.Errorf("%s = %d, want %d", v.Name(), v.Number(), i)
		}
		got = append(got, string(v.Name()))
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("AssetResult values = %v, want exactly %v", got, want)
	}
}

// serverOnlyOperations are AssetOperation values the server builds itself and
// no client sends, so they have no AssetCommand.body (P2-S06: GM_GRANT;
// ISS-275①: ITEM_USE_REFUND; P2-D09: GM_SET_QUEST_STATE, GM_EQUIP_ITEM).
var serverOnlyOperations = map[string]bool{"GM_GRANT": true, "ITEM_USE_REFUND": true, "STARTER_GRANT": true,
	"TUTORIAL_GRANT": true, "GM_SET_REALM_NODE": true, "GM_SET_QUEST_STATE": true, "GM_EQUIP_ITEM": true}

// Every AssetOperation value (except PICKUP, which travels as the world
// uplink PickupRequest, and the server-only operations) has a body of the
// same name in AssetCommand.body, and every body has an operation value.
func TestAssetOperationMatchesBody(t *testing.T) {
	ed := findEnum(t, "AssetOperation")
	md := findMessage(t, "AssetCommand")
	if ed == nil || md == nil {
		return
	}
	body := md.Oneofs().ByName("body")
	if body == nil {
		t.Fatal("AssetCommand.body oneof missing")
	}
	ops := map[string]bool{}
	for i := 0; i < ed.Values().Len(); i++ {
		n := strings.TrimPrefix(string(ed.Values().Get(i).Name()), "ASSET_OPERATION_")
		if n == "UNSPECIFIED" || n == "PICKUP" || serverOnlyOperations[n] {
			continue
		}
		ops[strings.ToLower(n)] = true
	}
	bodies := map[string]bool{}
	for i := 0; i < body.Fields().Len(); i++ {
		bodies[string(body.Fields().Get(i).Name())] = true
	}
	for op := range ops {
		if !bodies[op] {
			t.Errorf("AssetOperation %s has no AssetCommand.body field %q", strings.ToUpper(op), op)
		}
	}
	for b := range bodies {
		if !ops[b] {
			t.Errorf("AssetCommand.body field %q has no AssetOperation value", b)
		}
	}
	if ed.Values().ByName("ASSET_OPERATION_PICKUP") == nil {
		t.Error("ASSET_OPERATION_PICKUP missing (pickup results come back as AssetCommandResult)")
	}
}

// Field numbers of the five front-end contract items (ISS-189, 192, 195, 197,
// 209) plus ISS-179 and the asset envelope (§2). Front-end requests in
// docs/tasks/P2/C.md cite these numbers.
func TestP2KeyFields(t *testing.T) {
	str, msg, enum, u32, i64, boolean := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind,
		protoreflect.Uint32Kind, protoreflect.Int64Kind, protoreflect.BoolKind
	for _, w := range []wantField{
		// §2 request envelope and result.
		{"AssetCommand", 1, "request_id", str, false},
		{"AssetCommand", 2, "operation", enum, false},
		{"AssetCommand", 3, "target_ids", str, true},
		{"AssetCommand", 4, "expected_versions", msg, true},
		{"AssetCommand", 5, "config_hash_seen", str, false},
		{"AssetCommandResult", 1, "request_id", str, false},
		{"AssetCommandResult", 3, "result", enum, false},
		{"AssetCommandResult", 4, "error_code", enum, false},
		{"AssetCommandResult", 8, "grants", msg, true},
		{"AssetResultQuery", 1, "request_id", str, false},
		// ISS-189: HUD element IDs visible in this step.
		{"TutorialStep", 9, "hud_elements", str, true},
		// ISS-192: grants {nameKey, amount, bound}.
		{"TutorialSkipOffer", 1, "grants", msg, true},
		{"RewardGrant", 1, "name_key", str, false},
		{"RewardGrant", 2, "amount", i64, false},
		{"RewardGrant", 3, "bound", boolean, false},
		// ISS-195: world markers in world coordinates (mm), HUD hints by screen offset.
		{"TutorialWorldMarker", 1, "marker_id", str, false},
		{"TutorialWorldMarker", 2, "position", msg, false},
		{"TutorialHudHighlight", 1, "element", str, false},
		{"TutorialHudHighlight", 2, "offset_x_px", protoreflect.Int32Kind, false},
		{"TutorialHudHighlight", 3, "offset_y_px", protoreflect.Int32Kind, false},
		// ISS-197: recall start / cancel and the channel events.
		{"Envelope", 109, "recall_start", msg, false},
		{"Envelope", 110, "recall_cancel", msg, false},
		{"ChannelStarted", 5, "ends_at_unix_ms", i64, false},
		{"ChannelInterrupted", 3, "reason", enum, false},
		{"ChannelInterrupted", 4, "cooldown_ready_at_unix_ms", i64, false},
		// ISS-209: re-verify identity before deleting a character.
		{"ReverifyIdentityRequest", 1, "request_id", str, false},
		{"ReverifyIdentityRequest", 2, "password", str, false},
		{"ReverifyIdentityRequest", 3, "purpose", enum, false},
		{"ReverifyIdentityResponse", 1, "reverify_token", str, false},
		{"ReverifyIdentityResponse", 2, "expires_at_unix_ms", i64, false},
		{"DeleteCharacterRequest", 4, "reverify_token", str, false},
		// ISS-179: entity state flags (RETURNING).
		{"EntityAppearance", 17, "flags", enum, true},
		// Monster codex art resource ID (monster_templates.art_id).
		{"EntityAppearance", 18, "art_id", str, false},
		// FR-LOOT-002: ground drop protection and total expiry as absolute times.
		{"GroundDrop", 7, "protected_until_unix_ms", i64, false},
		{"GroundDrop", 8, "expires_at_unix_ms", i64, false},
		{"BuybackView", 3, "limit", u32, false},
		// DEC-2026-160: ground drop snapshot (ISS-214, ISS-218), pick-all (ISS-216), per-drop reason (ISS-217).
		{"GroundDrop", 4, "name_key", str, false},
		{"GroundDrop", 14, "owner", msg, false},
		{"GroundDrop", 15, "high_value", boolean, false},
		{"GroundDrop", 16, "risk_soul", boolean, false},
		{"GroundDrop", 17, "expiry_warning_lead_ms", u32, false},
		{"GroundDropOwner", 1, "kind", enum, false},
		{"GroundDropOwner", 2, "entity_id", protoreflect.Uint64Kind, false},
		{"GroundDropOwner", 3, "party_id", str, false},
		{"PickupRequest", 1, "drop_ids", str, true},
		{"AssetCommandResult", 10, "pickups", msg, true},
		{"PickupItemResult", 1, "drop_id", str, false},
		{"PickupItemResult", 2, "result", enum, false},
		{"PickupItemResult", 3, "error_code", enum, false},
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

func TestEntityFlagReturning(t *testing.T) {
	ed := findEnum(t, "EntityFlag")
	if ed == nil {
		return
	}
	if v := ed.Values().ByName("ENTITY_FLAG_RETURNING"); v == nil || v.Number() != 1 {
		t.Errorf("ENTITY_FLAG_RETURNING = %v, want 1", v)
	}
	// 合同变更（P2-C14 安全区显示）：只增不改。
	if v := ed.Values().ByName("ENTITY_FLAG_IN_SAFE_ZONE"); v == nil || v.Number() != 2 {
		t.Errorf("ENTITY_FLAG_IN_SAFE_ZONE = %v, want 2", v)
	}
}

// DEC-2026-151①, P2-B17: the test-account reason has its own code, distinct
// from the test-asset reason.
func TestTestAccountCodes(t *testing.T) {
	ed := findEnum(t, "ErrorCode")
	if ed == nil {
		return
	}
	for _, n := range []string{"ERROR_CODE_TEST_ACCOUNT", "ERROR_CODE_TEST_ASSET",
		// ISS-217: "taken by someone else" and "expired" are distinct per-drop reasons.
		"ERROR_CODE_LOOT_ALREADY_PICKED", "ERROR_CODE_LOOT_EXPIRED"} {
		if ed.Values().ByName(protoreflect.Name(n)) == nil {
			t.Errorf("%s missing", n)
		}
	}
}

func TestAccountServiceDeleteRPCs(t *testing.T) {
	fd, err := protoregistry.GlobalFiles.FindFileByPath(pkgPrefix + "account.proto")
	if err != nil {
		t.Fatal(err)
	}
	sd := fd.Services().ByName("AccountService")
	for _, m := range []string{"ListCharacterLifecycles", "GetCharacterDeleteView", "ReverifyIdentity",
		"DeleteCharacter", "RestoreCharacter"} {
		if sd.Methods().ByName(protoreflect.Name(m)) == nil {
			t.Errorf("AccountService.%s missing", m)
		}
	}
}

var (
	enumValueDecl = regexp.MustCompile(`^\s*(ERROR_CODE_\w+) = (\d+);`)
	assetMarker   = regexp.MustCompile(`资产：(不变|已变|未知)`)
)

// Every error code states whether assets changed (P2-S01). "资产：未知" codes
// must not also say "可重发": the only unknown-but-resendable outcome is none —
// unknown results are resolved by querying request_id (05_technology/02 §2,
// DEC-2026-116).
func TestErrorCodesDeclareAssetEffect(t *testing.T) {
	raw, err := os.ReadFile(protoDir + "/errors.proto")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	seen := 0
	for i, line := range lines {
		m := enumValueDecl.FindStringSubmatch(line)
		if m == nil || m[1] == "ERROR_CODE_UNSPECIFIED" {
			continue
		}
		seen++
		c := leadingComment(lines, i)
		marks := assetMarker.FindAllStringSubmatch(c, -1)
		if len(marks) != 1 {
			t.Errorf("%s: comment must carry exactly one 资产：不变/已变/未知 marker, found %d", m[1], len(marks))
			continue
		}
		if marks[0][1] == "未知" && strings.Contains(c, "可重发") {
			t.Errorf("%s: 资产：未知 must not be 可重发 (query request_id first)", m[1])
		}
	}
	if seen < 50 {
		t.Errorf("only %d error codes parsed from errors.proto", seen)
	}
}

// contractFiles is every file whose wire messages must document the sender.
func contractFiles() []string {
	set := map[string]bool{}
	for f := range p1Contract {
		set[f] = true
	}
	for f := range p2Contract {
		set[f] = true
	}
	var out []string
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}
