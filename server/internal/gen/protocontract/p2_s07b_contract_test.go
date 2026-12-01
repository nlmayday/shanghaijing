package protocontract

import (
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// P2-S07b fills the asset-view gaps the client reported after P2-S01/S07:
// stack quality and category, item class, capacity sources and the next
// expansion node, what a full view contains, clearing pending marks, and an
// explicit "request never received" answer to a result query. Append-only.
func init() {
	p2Contract["asset.proto"] = append(p2Contract["asset.proto"], "CapacitySource", "NextExpansion")
}

func TestP2S07bKeyFields(t *testing.T) {
	str, msg, enum, u32 := protoreflect.StringKind, protoreflect.MessageKind, protoreflect.EnumKind, protoreflect.Uint32Kind
	for _, w := range []wantField{
		// a) stack quality and category; instance class.
		{"StackView", 12, "quality_id", str, false},
		{"StackView", 13, "category", enum, false},
		{"ItemInstanceView", 27, "item_class", enum, false},
		// b) capacity sources and next expansion.
		{"ContainerView", 6, "capacity_sources", msg, true},
		{"ContainerView", 7, "next_expansion", msg, false},
		{"ContainerView", 8, "capacity_limit", u32, false},
		{"CapacitySource", 1, "kind", enum, false},
		{"CapacitySource", 2, "slots", u32, false},
		{"NextExpansion", 1, "kind", enum, false},
		{"NextExpansion", 2, "node", u32, false},
		{"NextExpansion", 3, "bonus_slots", u32, false},
		// c) full view content and pending clearing.
		{"AssetViewSync", 12, "pending_cleared", str, true},
		{"AssetViewSync", 13, "kinds_included", enum, true},
		// d) result query: the code that goes with NOT_FOUND.
		{"AssetResultQueryReply", 4, "error_code", enum, false},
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

func TestP2S07bEnums(t *testing.T) {
	for enumName, spec := range map[string]struct {
		prefix string
		values map[string]int32
	}{
		// Aligned with item_templates.category (ISS-222).
		"StackCategory": {"STACK_CATEGORY_", map[string]int32{"MATERIAL": 1, "CONSUMABLE": 2, "QUEST_ITEM": 3}},
		"ItemClass":     {"ITEM_CLASS_", map[string]int32{"EQUIPMENT": 1, "BEAST_SOUL": 2}},
		// inventory_rules: base, breakthrough bonus, paid extension.
		"CapacitySourceKind": {"CAPACITY_SOURCE_KIND_", map[string]int32{"BASE": 1, "REALM_BREAKTHROUGH": 2, "PAID_CONVENIENCE": 3}},
		"ExpansionKind":      {"EXPANSION_KIND_", map[string]int32{"REALM_BREAKTHROUGH": 1, "PAID_CONVENIENCE": 2}},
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

// d) A query for a request_id the server never received has one dedicated code,
// carried with status NOT_FOUND. The status stays the machine branch; the code
// only supplies the copy key, and the comments say so.
func TestAssetRequestUnknownCode(t *testing.T) {
	ed := findEnum(t, "ErrorCode")
	if ed == nil {
		return
	}
	v := ed.Values().ByName("ERROR_CODE_ASSET_REQUEST_UNKNOWN")
	if v == nil || v.Number() != 2110 {
		t.Errorf("ERROR_CODE_ASSET_REQUEST_UNKNOWN = %v, want 2110", v)
	}
	asset, err := os.ReadFile(protoDir + "/asset.proto")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(asset), "\n")
	found := false
	for i, l := range lines {
		if strings.HasPrefix(l, "message AssetResultQueryReply") {
			found = true
			c := leadingComment(lines, i)
			for _, want := range []string{"ASSET_REQUEST_UNKNOWN", "NOT_FOUND"} {
				if !strings.Contains(c, want) {
					t.Errorf("AssetResultQueryReply comment must explain %s", want)
				}
			}
		}
		if strings.Contains(l, "ASSET_QUERY_STATUS_NOT_FOUND = 3") && !strings.Contains(leadingComment(lines, i), "ASSET_REQUEST_UNKNOWN") {
			t.Errorf("ASSET_QUERY_STATUS_NOT_FOUND comment must name ASSET_REQUEST_UNKNOWN")
		}
	}
	if !found {
		t.Error("AssetResultQueryReply not found in asset.proto")
	}
}

// c) The full view states which kinds it holds and what each must contain.
func TestFullViewContentDocumented(t *testing.T) {
	raw, err := os.ReadFile(protoDir + "/asset.proto")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	var c string
	for i, l := range lines {
		if strings.HasPrefix(l, "message AssetViewSync") {
			c = leadingComment(lines, i)
		}
	}
	if c == "" {
		t.Fatal("AssetViewSync comment missing")
	}
	for _, want := range []string{"整份视图必含", "BAG", "QUEST_BAG", "EQUIPPED", "CHAR_WAREHOUSE", "ACCOUNT_WAREHOUSE",
		"kinds_included", "pending_cleared", "只加不删"} {
		if !strings.Contains(c, want) {
			t.Errorf("AssetViewSync comment must mention %q", want)
		}
	}
}
