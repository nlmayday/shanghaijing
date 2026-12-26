package protocontract

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-C12b (总指挥 2026-12-26, fields agreed with the frontend): every
// wallet ledger row of an own command or a push reaches the client as a
// WalletEntryView in AssetViewSync.wallet_entries (currency chat lines),
// SourceClass gains the two values the server already writes, and
// CultivationState names the next realm node.

func TestP2C12bKeyFields(t *testing.T) {
	i64, str, enum, msg := protoreflect.Int64Kind, protoreflect.StringKind, protoreflect.EnumKind, protoreflect.MessageKind
	checkFields(t, []wantField{
		{"WalletEntryView", 1, "entry_id", i64, false},
		{"WalletEntryView", 2, "currency_id", str, false},
		{"WalletEntryView", 3, "direction", enum, false},
		{"WalletEntryView", 4, "amount", i64, false},
		{"WalletEntryView", 5, "balance_after", i64, false},
		{"WalletEntryView", 6, "source_class", enum, false},
		{"WalletEntryView", 7, "reason", enum, false},
		{"WalletEntryView", 8, "request_id", str, false},
		{"WalletEntryView", 9, "root_event_id", str, false},
		{"WalletEntryView", 10, "created_at_unix_ms", i64, false},
		{"WalletEntryView", 11, "counterparty_ref", str, false},
		{"WalletEntryView", 12, "source_name_key", str, false},
		{"AssetViewSync", 15, "wallet_entries", msg, true},
		{"CultivationState", 9, "next_node", protoreflect.Uint32Kind, false},
	})
	checkType(t, "WalletEntryView", 3, "WalletDirection")
	checkType(t, "WalletEntryView", 6, "SourceClass")
	checkType(t, "WalletEntryView", 7, "WalletEntryReason")
	checkType(t, "AssetViewSync", 15, "WalletEntryView")
}

func TestP2C12bEnums(t *testing.T) {
	wantEnum(t, "WalletDirection", "WALLET_DIRECTION_", []string{"UNSPECIFIED", "GAIN", "LOSS"})
	wantEnum(t, "WalletEntryReason", "WALLET_ENTRY_REASON_", []string{
		"UNSPECIFIED", "KILL", "QUEST_REWARD", "TUTORIAL_REWARD", "SHOP_BUY", "SHOP_BUY_UNDO", "SHOP_SELL",
		"SHOP_BUYBACK", "TELEPORT_FEE", "MANUAL_SWITCH_FEE", "GM_GRANT", "REVERSAL", "COMPENSATION",
	})
	ed := findEnum(t, "SourceClass")
	if ed == nil {
		return
	}
	for name, num := range map[string]protoreflect.EnumNumber{"SOURCE_CLASS_SINK": 14, "SOURCE_CLASS_VENDOR_SALE": 15} {
		if v := ed.Values().ByName(protoreflect.Name(name)); v == nil || v.Number() != num {
			t.Errorf("%s = %v, want %d", name, v, num)
		}
	}
}

// The comments carry the client contract the frontend relies on.
func TestP2C12bDocumented(t *testing.T) {
	wantMentions(t, "WalletEntryView", commentOf(t, "asset.proto", "message WalletEntryView {"),
		"→", "entry_id", "账本", "去重")
	wantMentions(t, "AssetViewSync.wallet_entries", commentOf(t, "asset.proto", "repeated WalletEntryView wallet_entries = 15;"),
		"full", "grants", "推送", "不合并")
	wantMentions(t, "CultivationState.next_node", commentOf(t, "world_progress.proto", "uint32 next_node = 9;"),
		"0", "最后")
}
