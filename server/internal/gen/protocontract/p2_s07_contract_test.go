package protocontract

import (
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07 adds views and commands P2-S01 left out (shop, teleport destinations,
// item compare, single tutorial skip and replay, auto-pickup setting keys).
// Messages are registered here so the shared sender-comment and existence
// tests (p2_contract_test.go) cover them too.
func init() {
	p2Contract["asset_views.proto"] = []string{
		"ShopViewRequest", "ShopView", "ShopOffer", "ShopPurchaseRecord",
		"ShopSellPreviewRequest",
		"TeleportDestinationsRequest", "TeleportDestinationsView", "TeleportDestination",
		"ItemCompareRequest", "ItemCompareReply", "ItemCompareEntry",
	}
	// P2-B11b (ISS-306③): the preview and its line moved to asset.proto, so a
	// refused sale's AssetCommandResult can carry the preview.
	p2Contract["asset.proto"] = append(p2Contract["asset.proto"], "ShopSellPreview", "ShopSellLine")
	p2Contract["world_progress.proto"] = append(p2Contract["world_progress.proto"],
		"TutorialSkipItem", "TutorialReplay", "TutorialHelpRequest", "TutorialCommandReceipt",
		"TutorialHelpEntry", "TutorialHelpList")
}

func TestP2S07KeyFields(t *testing.T) {
	str, msg, enum, u32, u64, i64, boolean := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind,
		protoreflect.Uint32Kind, protoreflect.Uint64Kind, protoreflect.Int64Kind, protoreflect.BoolKind
	for _, w := range []wantField{
		// Envelope payloads: asset segment (1000-1999) and world segment (100-999).
		{"Envelope", 1003, "shop_view_request", msg, false},
		{"Envelope", 1004, "shop_sell_preview_request", msg, false},
		{"Envelope", 1005, "teleport_destinations_request", msg, false},
		{"Envelope", 1006, "item_compare_request", msg, false},
		{"Envelope", 1103, "shop_view", msg, false},
		{"Envelope", 1104, "shop_sell_preview", msg, false},
		{"Envelope", 1105, "teleport_destinations_view", msg, false},
		{"Envelope", 1106, "item_compare_reply", msg, false},
		{"Envelope", 111, "tutorial_skip_item", msg, false},
		{"Envelope", 112, "tutorial_replay", msg, false},
		{"Envelope", 113, "tutorial_help_request", msg, false},
		{"Envelope", 205, "tutorial_command_receipt", msg, false},
		{"Envelope", 206, "tutorial_help_list", msg, false},
		// Shop view (24 §8, §9; DEC-2026-155).
		{"ShopView", 1, "shop_id", str, false},
		{"ShopView", 3, "access", enum, false},
		{"ShopView", 5, "offers", msg, true},
		{"ShopView", 6, "buyback", msg, false},
		{"ShopView", 9, "recent_purchases", msg, true},
		{"ShopOffer", 1, "offer_id", str, false},
		{"ShopOffer", 2, "offer_version", u32, false},
		{"ShopOffer", 7, "unit_price", i64, false},
		{"ShopOffer", 11, "purchase_limit", u32, false},
		{"ShopOffer", 12, "purchased", u32, false},
		{"ShopOffer", 14, "reset_at_unix_ms", i64, false},
		{"ShopOffer", 16, "max_quantity", u32, false},
		{"ShopOffer", 17, "max_quantity_reason", enum, false},
		{"ShopOffer", 18, "merges_into_stack", boolean, false},
		{"ShopPurchaseRecord", 1, "purchase_request_id", str, false},
		{"ShopPurchaseRecord", 7, "undo_until_unix_ms", i64, false},
		{"ShopSellPreviewRequest", 1, "items", msg, true},
		{"ShopSellLine", 3, "unit_price", i64, false},
		{"ShopSellLine", 5, "block_reason", enum, false},
		{"ShopSellPreview", 2, "total", i64, false},
		{"ShopSellPreview", 7, "evict_count", u32, false},
		// Teleport destinations (24 §6; DEC-2026-158⑥).
		{"TeleportDestinationsRequest", 1, "npc_entity_id", u64, false},
		{"TeleportDestination", 1, "destination_id", str, false},
		{"TeleportDestination", 4, "discovered", boolean, false},
		{"TeleportDestination", 5, "cost", i64, false},
		{"TeleportDestination", 8, "block_reason", enum, false},
		{"TeleportDestinationsView", 1, "destinations", msg, true},
		// Item compare: deltas and verdict come from the server.
		{"ItemCompareRequest", 1, "item_id", str, false},
		{"ItemCompareReply", 3, "entries", msg, true},
		{"ItemCompareEntry", 1, "equip_slot", str, false},
		{"ItemCompareEntry", 2, "equipped_instance_id", str, false},
		{"ItemCompareEntry", 3, "deltas", msg, true},
		{"ItemCompareEntry", 4, "verdict", enum, false},
		// Tutorial single skip, replay, help list.
		{"TutorialSkipItem", 1, "flow_id", str, false},
		{"TutorialReplay", 1, "flow_id", str, false},
		{"TutorialCommandReceipt", 1, "flow_id", str, false},
		{"TutorialCommandReceipt", 3, "accepted", boolean, false},
		{"TutorialCommandReceipt", 4, "error_code", enum, false},
		{"TutorialHelpList", 1, "entries", msg, true},
		{"TutorialHelpEntry", 1, "flow_id", str, false},
		{"TutorialHelpEntry", 4, "state", enum, false},
		{"TutorialHelpEntry", 6, "can_skip", boolean, false},
		{"TutorialHelpEntry", 7, "can_replay", boolean, false},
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

// Teleport blocking states: NOT_DISCOVERED is its own value and comes first in
// the priority the server applies (DEC-2026-158⑥).
func TestTeleportBlockReasonDiscoveredFirst(t *testing.T) {
	ed := findEnum(t, "TeleportBlockReason")
	if ed == nil {
		return
	}
	none, nd := ed.Values().ByName("TELEPORT_BLOCK_REASON_NONE"), ed.Values().ByName("TELEPORT_BLOCK_REASON_NOT_DISCOVERED")
	if none == nil || nd == nil || none.Number() != 1 || nd.Number() != 2 {
		t.Errorf("NONE/NOT_DISCOVERED = %v/%v, want 1/2 (NOT_DISCOVERED is the first blocking state)", none, nd)
	}
	for _, n := range []string{"IN_COMBAT", "RED_NAME", "GRAY_NAME", "CAVE", "EXTRACTING", "CARRYING_SETTLEMENT_LOOT",
		"MATCH", "ESCORT", "TRADE", "MAP_CLOSING"} {
		if ed.Values().ByName(protoreflect.Name("TELEPORT_BLOCK_REASON_"+n)) == nil {
			t.Errorf("TELEPORT_BLOCK_REASON_%s missing (24 §6.2)", n)
		}
	}
}

func TestItemCompareVerdictValues(t *testing.T) {
	ed := findEnum(t, "CompareVerdict")
	if ed == nil {
		return
	}
	for _, n := range []string{"BETTER", "WORSE", "MIXED", "EQUAL", "EMPTY_SLOT"} {
		if ed.Values().ByName(protoreflect.Name("COMPARE_VERDICT_"+n)) == nil {
			t.Errorf("COMPARE_VERDICT_%s missing", n)
		}
	}
}

// DEC-2026-160①②: the auto-pickup account settings travel as SettingsWrite
// key/value pairs. The key names are fixed in the enum's comments.
func TestAutoPickupSettingKeys(t *testing.T) {
	ed := findEnum(t, "AutoPickupSettingKey")
	if ed == nil {
		return
	}
	raw, err := os.ReadFile(protoDir + "/asset_views.proto")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for name, key := range map[string]string{
		"ENABLED": "auto_pickup_enabled", "EQUIPMENT": "auto_pickup_equipment", "SOUL": "auto_pickup_soul",
		"MATERIAL": "auto_pickup_material", "MIN_QUALITY": "auto_pickup_min_quality",
	} {
		if ed.Values().ByName(protoreflect.Name("AUTO_PICKUP_SETTING_KEY_"+name)) == nil {
			t.Errorf("AUTO_PICKUP_SETTING_KEY_%s missing", name)
		}
		if !strings.Contains(text, "\""+key+"\"") {
			t.Errorf("setting key %q not documented in asset_views.proto", key)
		}
	}
}
