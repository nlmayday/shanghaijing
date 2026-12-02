package protocontract

import (
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07c (DEC-2026-165④, ISS-228, 229, 240-244): why an item cannot be stored
// in a warehouse, the attribute detail view (value, caps, sources), shop
// additions, and the rule that every terminal result clears its pending mark.
// Append-only.
func init() {
	p2Contract["asset.proto"] = append(p2Contract["asset.proto"], "StoreBlock")
	p2Contract["world_combat.proto"] = append(p2Contract["world_combat.proto"],
		"AttributeDetailRequest", "AttributeDetailView", "AttributeDetail", "AttributeSource")
}

func TestP2S07cKeyFields(t *testing.T) {
	str, msg, enum, i64, u64, boolean := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind,
		protoreflect.Int64Kind, protoreflect.Uint64Kind, protoreflect.BoolKind
	for _, w := range []wantField{
		// ISS-228: why an item cannot go into a warehouse, per target warehouse.
		{"ItemInstanceView", 28, "store_blocks", msg, true},
		{"StackView", 14, "store_blocks", msg, true},
		{"StoreBlock", 1, "target", enum, false},
		{"StoreBlock", 2, "reason", enum, false},
		// ISS-229: attribute detail view.
		{"Envelope", 114, "attribute_detail_request", msg, false},
		{"Envelope", 207, "attribute_detail_view", msg, false},
		{"AttributeDetailRequest", 1, "subscribe", boolean, false},
		{"AttributeDetailView", 1, "attributes", msg, true},
		{"AttributeDetailView", 2, "panel_version", u64, false},
		{"AttributeDetail", 1, "stat_id", str, false},
		{"AttributeDetail", 2, "value", i64, false},
		{"AttributeDetail", 3, "permanent_cap", i64, false},
		{"AttributeDetail", 4, "combat_cap", i64, false},
		{"AttributeDetail", 5, "overflow", i64, false},
		{"AttributeDetail", 6, "sources", msg, true},
		{"AttributeSource", 1, "group", enum, false},
		{"AttributeSource", 2, "source_id", str, false},
		{"AttributeSource", 3, "raw_value", i64, false},
		{"AttributeSource", 4, "effective_value", i64, false},
		{"AttributeSource", 5, "overflow", i64, false},
		{"AttributeSource", 6, "cap_version", str, false},
		// ISS-240: buyback entry block reason, list-about-to-be-full flag.
		{"BuybackEntry", 7, "buyable", boolean, false},
		{"BuybackEntry", 8, "block_error_code", enum, false},
		{"BuybackView", 4, "near_full", boolean, false},
		// ISS-241, 242: limit period, where a purchase goes.
		{"ShopOffer", 21, "limit_period", enum, false},
		{"ShopOffer", 22, "destination", enum, false},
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

func TestP2S07cOptionalCaps(t *testing.T) {
	d := findMessage(t, "AttributeDetail")
	if d == nil {
		return
	}
	for _, n := range []protoreflect.Name{"permanent_cap", "combat_cap"} {
		f := d.Fields().ByName(n)
		if f == nil || !f.HasPresence() {
			t.Errorf("AttributeDetail.%s must be optional (absent = no such cap)", n)
		}
	}
}

func TestP2S07cEnums(t *testing.T) {
	for enumName, spec := range map[string]struct {
		prefix string
		values map[string]int32
	}{
		"StoreBlockReason": {"STORE_BLOCK_REASON_", map[string]int32{
			"EQUIPPED": 1, "ESCROW": 2, "QUEST_OCCUPIED": 3, "RISK_LOCKED": 4, "FROZEN": 5, "CHARACTER_BOUND": 6}},
		"AttributeSourceGroup": {"ATTRIBUTE_SOURCE_GROUP_", map[string]int32{
			"BASE": 1, "EQUIPMENT": 2, "MANUAL": 3, "BEAST_SOUL": 4, "REALM": 5, "SET": 6, "TEMPORARY": 7, "OTHER": 8}},
		"LimitPeriod":         {"LIMIT_PERIOD_", map[string]int32{"DAILY": 1, "WEEKLY": 2, "MONTHLY": 3, "PERMANENT": 4}},
		"PurchaseDestination": {"PURCHASE_DESTINATION_", map[string]int32{"BAG": 1, "PENDING_CLAIM": 2}},
	} {
		ed := findEnum(t, enumName)
		if ed == nil {
			continue
		}
		for n, num := range spec.values {
			v := ed.Values().ByName(protoreflect.Name(spec.prefix + n))
			if v == nil || int32(v.Number()) != num {
				t.Errorf("%s%s = %v, want %d", spec.prefix, n, v, num)
			}
		}
	}
}

// commentOf returns the comment directly above the first declaration whose
// line starts with prefix.
func commentOf(t *testing.T, file, prefix string) string {
	t.Helper()
	raw, err := os.ReadFile(protoDir + "/" + file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), prefix) {
			return leadingComment(lines, i)
		}
	}
	t.Errorf("%s: no declaration starting with %q", file, prefix)
	return ""
}

func wantMentions(t *testing.T, what, comment string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(comment, w) {
			t.Errorf("%s comment must mention %q", what, w)
		}
	}
}

// ISS-228: absent entry = storable; the comment says so and names the targets.
func TestStoreBlockDocumented(t *testing.T) {
	wantMentions(t, "StoreBlock", commentOf(t, "asset.proto", "message StoreBlock {"),
		"CHAR_WAREHOUSE", "ACCOUNT_WAREHOUSE", "不推断", "没有对应条目")
	wantMentions(t, "StoreBlockReason", commentOf(t, "asset.proto", "enum StoreBlockReason"),
		"CHARACTER_BOUND", "账号仓库")
}

// ISS-244: every terminal result clears its pending mark through
// AssetViewSync.pending_cleared, including results that carry no other view.
func TestTerminalResultClearsPendingMark(t *testing.T) {
	for what, c := range map[string]string{
		"AssetCommandResult": commentOf(t, "asset.proto", "message AssetCommandResult"),
		"AssetViewSync":      commentOf(t, "asset.proto", "message AssetViewSync"),
	} {
		wantMentions(t, what, c, "终态", "pending_cleared", "REJECTED", "FAILED_FINAL", "FAILED_RETRYABLE", "UNKNOWN", "SUCCESS")
	}
	wantMentions(t, "AssetCommandResult", commentOf(t, "asset.proto", "message AssetCommandResult"),
		"views", "必带", "不带其他视图", "客户端不自行清除")
}

// ISS-243: a currency is an ID string; unknown currencies are not dropped.
func TestShopCurrencyDocumented(t *testing.T) {
	wantMentions(t, "ShopOffer", commentOf(t, "asset_views.proto", "message ShopOffer"),
		"多币种", "灵石", "暂不支持")
}

// ISS-229: the attribute detail view says when it is sent and who computes caps.
func TestAttributeDetailDocumented(t *testing.T) {
	wantMentions(t, "AttributeDetailRequest", commentOf(t, "world_combat.proto", "message AttributeDetailRequest"),
		"客户端 → 服务端", "subscribe")
	wantMentions(t, "AttributeDetailView", commentOf(t, "world_combat.proto", "message AttributeDetailView"),
		"服务端 → 客户端", "AttributesSync", "request_id", "客户端不自行判断上限")
	wantMentions(t, "AttributeDetail", commentOf(t, "world_combat.proto", "message AttributeDetail {"),
		"永久上限", "战斗上限", "溢出")
}
