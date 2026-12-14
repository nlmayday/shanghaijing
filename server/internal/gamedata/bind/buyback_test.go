package bind

import (
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const invRules = "ACCOUNT-INVENTORY-RULES-V1"

// buybackSource has the tables BindBuyback reads: account/inventory_rules
// with its buyback references, the parameter set, item/qualities,
// affix/aptitude_bands and eco/currencies.
func buybackSource() *fakeSource {
	src := emptySource()
	p := "param:" + invRules + "/"
	src.tables[InventoryRulesTable] = []map[string]any{{"id": "inventory_default",
		"buyback_list_cap_ref": p + "buyback.list_cap_count", "buyback_ttl_ref": p + "buyback.ttl_ms",
		"buyback_overflow_policy": "EVICT_OLDEST"}}
	src.params[invRules] = gamedata.ParamSet{ID: invRules, Status: "active", Params: map[string]gamedata.Param{
		"buyback.list_cap_count":                 {Type: "_count", Value: int64(30)},
		"buyback.ttl_ms":                         {Type: "_ms", Value: int64(86400000)},
		"lock.unlock_cooldown_ms":                {Type: "_ms", Value: int64(30000)},
		"sell.batch_protected_quality_ids":       {Type: "_ids", Value: []any{"bao", "xian", "shen"}},
		"sell.batch_protected_aptitude_band_ids": {Type: "_ids", Value: []any{"superb", "natural_limit"}},
	}}
	src.tables["item/qualities"] = []map[string]any{{"quality_id": "fan"}, {"quality_id": "ling"}, {"quality_id": "bao"},
		{"quality_id": "xian"}, {"quality_id": "shen"}}
	src.tables["affix/aptitude_bands"] = []map[string]any{{"band_id": "normal"}, {"band_id": "superb"},
		{"band_id": "natural_limit"}}
	src.tables["eco/currencies"] = []map[string]any{{"id": "spirit_stone", "currency_id": "SPIRIT_STONE", "scope": "CHARACTER"}}
	return src
}

// The buyback rules (24 §7.1, §8.2; 15 §6.2, §8; DEC-2026-155): 30 entries,
// 24 hours, evict the oldest, spirit stone; batch sales keep 宝品以上 and
// 极品资质 / 天然极限 out.
func TestBindBuyback(t *testing.T) {
	b, err := BindBuyback(buybackSource())
	if err != nil {
		t.Fatal(err)
	}
	if b.Cap != 30 || b.TTL != 24*time.Hour || b.UnlockCooldown != 30*time.Second || b.Currency != "spirit_stone" {
		t.Fatalf("rules %+v", b)
	}
	for _, q := range []string{"bao", "xian", "shen"} {
		if !b.BatchProtected(q, "normal") {
			t.Errorf("quality %s not batch-protected", q)
		}
	}
	for _, band := range []string{"superb", "natural_limit"} {
		if !b.BatchProtected("fan", band) {
			t.Errorf("band %s not batch-protected", band)
		}
	}
	if b.BatchProtected("ling", "normal") {
		t.Error("ling normal is batch-protected")
	}
}

func TestBindBuybackRejectsBadRows(t *testing.T) {
	cases := map[string]struct {
		edit func(*fakeSource)
		want string
	}{
		"overflow policy": {func(s *fakeSource) { s.tables[InventoryRulesTable][0]["buyback_overflow_policy"] = "REJECT" }, "EVICT_OLDEST"},
		"unknown quality": {func(s *fakeSource) {
			s.params[invRules].Params["sell.batch_protected_quality_ids"] = gamedata.Param{Type: "_ids", Value: []any{"jade"}}
		}, "jade"},
		"unknown band": {func(s *fakeSource) {
			s.params[invRules].Params["sell.batch_protected_aptitude_band_ids"] = gamedata.Param{Type: "_ids", Value: []any{"x"}}
		}, "x"},
		"zero cap": {func(s *fakeSource) {
			s.params[invRules].Params["buyback.list_cap_count"] = gamedata.Param{Type: "_count", Value: int64(0)}
		}, "cap"},
		"no currency": {func(s *fakeSource) { s.tables["eco/currencies"] = nil }, "spirit_stone"},
	}
	for name, c := range cases {
		src := buybackSource()
		c.edit(src)
		if _, err := BindBuyback(src); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want mention of %q", name, err, c.want)
		}
	}
}
