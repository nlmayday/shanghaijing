package bind

import (
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// shopSource is a test fixture of npc/offers with the tables it reads:
// shops in 黑水 (筑基) and 昆仑 (化神), and a city pharmacy whose NPC is in
// the neutral hub region (24 §4: 山海城不属于任何区域境界; ISS-300③) and
// whose tier_source is ACTIVATED_LANDMARKS.
func shopSource() *fakeSource {
	src := emptySource()
	src.tables["world/maps"] = []map[string]any{
		{"map_id": "w01", "region_id": "qingqiu"}, {"map_id": "w02", "region_id": "heishui"},
		{"map_id": "w05", "region_id": "kunlun"}, {"map_id": "city", "region_id": "hub"},
	}
	src.tables["world/regions"] = []map[string]any{
		{"id": "qingqiu", "region_realm": "lianqi"}, {"id": "heishui", "region_realm": "zhuji"},
		{"id": "kunlun", "region_realm": "huashen"}, {"id": "hub", "hub": true},
	}
	src.tables["realm/realms"] = []map[string]any{
		{"id": "lianqi", "realm_order": int64(1), "r_ratio_fp": int64(1000000)},
		{"id": "zhuji", "realm_order": int64(2), "r_ratio_fp": int64(1414214)},
		{"id": "huashen", "realm_order": int64(5), "r_ratio_fp": int64(4000000)},
	}
	src.tables["eco/currencies"] = []map[string]any{{"id": "spirit_stone", "currency_id": "SPIRIT_STONE", "scope": "CHARACTER"}}
	src.tables["item/item_templates"] = []map[string]any{
		{"template_id": "hp_t2", "display_name_key": "loc.item.hp_t2.name", "stack_limit_count": int64(99), "realm_tier": int64(2)},
		{"template_id": "mat_hs", "display_name_key": "loc.item.mat_hs.name", "stack_limit_count": int64(999)},
	}
	undo := "param:NPC-SHOP-V1/undo_window_ms"
	src.tables[ServicesTable] = []map[string]any{
		{"service_id": "svc_bs_shop", "type": "SHOP", "purchase_undo_window_ms_ref": undo, "tier_source": "REGION"},
		{"service_id": "svc_kl_shop", "type": "SHOP", "purchase_undo_window_ms_ref": undo, "tier_source": "REGION"},
		{"service_id": "svc_city_shop", "type": "SHOP", "purchase_undo_window_ms_ref": undo, "tier_source": "ACTIVATED_LANDMARKS"},
		{"service_id": "svc_tp", "type": "TRANSPORT"},
	}
	src.params["NPC-SHOP-V1"] = gamedata.ParamSet{ID: "NPC-SHOP-V1", Status: "active",
		Params: map[string]gamedata.Param{"undo_window_ms": {Type: "_ms", Value: int64(300000)}}}
	src.tables[NPCsTable] = []map[string]any{
		{"npc_id": "npc_bs", "region": "heishui", "map_id": "w02", "service_ids": []any{"svc_bs_shop"}},
		{"npc_id": "npc_kl", "region": "kunlun", "map_id": "w05", "service_ids": []any{"svc_kl_shop", "svc_tp"}},
		{"npc_id": "npc_city", "region": "hub", "map_id": "city", "service_ids": []any{"svc_city_shop"}},
	}
	src.tables[OffersTable] = []map[string]any{
		offer("o_bs_hp2", "svc_bs_shop", "hp_t2", 10, "ITEM_REALM_TIER", 2, 2, 30),
		offer("o_kl_hp2", "svc_kl_shop", "hp_t2", 10, "ITEM_REALM_TIER", 2, 5, 30),
		offer("o_kl_ref", "svc_kl_shop", "mat_hs", 25, "SHOP_REGION", 0, 0, 5),
		offer("o_city_hp2", "svc_city_shop", "hp_t2", 10, "ITEM_REALM_TIER", 2, 5, 30),
	}
	return src
}

func offer(id, shop, item string, base int64, rSource string, tier, maxTier, limit int64) map[string]any {
	o := map[string]any{"id": id, "display_name_key": "loc.npc.offer." + id, "offer_id": id, "offer_version": int64(1),
		"shop_id": shop, "item_id": item, "currency": "SPIRIT_STONE", "base_price": base, "r_source": rSource,
		"binding": "CHARACTER_ON_PURCHASE", "stock": nil, "limit": limit, "limit_scope": "CHARACTER",
		"reset": "BUSINESS_DAY", "buyback_eligible": false}
	if tier > 0 {
		o["realm_tier"], o["max_realm_tier"] = tier, maxTier
	}
	return o
}

func TestBindShopsResolvesPriceInputs(t *testing.T) {
	s, err := BindShops(shopSource())
	if err != nil {
		t.Fatal(err)
	}
	// 24 §2: 药品读自身 r_item，与商店所在区域无关（NS-02 前半句）。
	for _, id := range []string{"o_bs_hp2", "o_kl_hp2", "o_city_hp2"} {
		o, ok := s.Offer(id)
		if !ok || o.Radicand != num.RealmFoundation || !o.ItemTier || o.RealmTier != 2 {
			t.Errorf("%s = %+v %v, want the 筑基 multiplier read from the item", id, o, ok)
		}
	}
	// 补差材料按商店所在区域（昆仑 化神）；币种取 eco/currencies 行 id。
	o, ok := s.Offer("o_kl_ref")
	if !ok || o.Radicand != num.RealmSpiritTransformation || o.ItemTier || o.Currency != "spirit_stone" ||
		o.BaseCost != 25 || o.StackLimit != 999 || !o.Bound || !o.HasLimit || o.Limit != 5 ||
		o.LimitScope != "CHARACTER" || o.Reset != "BUSINESS_DAY" || o.HasStock || o.NameKey != "loc.item.mat_hs.name" {
		t.Errorf("o_kl_ref = %+v %v", o, ok)
	}
	sh, ok := s.Shop("svc_kl_shop")
	if !ok || sh.NPC != "npc_kl" || sh.Region != "kunlun" || sh.TierSource != TierRegion || len(sh.Offers) != 2 ||
		sh.Offers[0] != "o_kl_hp2" || sh.UndoWindow != 5*time.Minute {
		t.Errorf("svc_kl_shop = %+v %v", sh, ok)
	}
	// ISS-300③: the tier rule is the explicit tier_source, the city NPC's
	// region is the neutral hub.
	city, ok := s.Shop("svc_city_shop")
	if !ok || city.TierSource != TierActivatedLandmarks || city.Region != "hub" {
		t.Errorf("city shop = %+v %v", city, ok)
	}
	if _, ok := s.Shop("svc_tp"); ok {
		t.Error("a TRANSPORT service bound as a shop")
	}
	// 区域阶：地图所在区域的大境界序（山海城不属于任何区域，为 0）。
	if s.MapTier("w05") != 5 || s.MapTier("w02") != 2 || s.MapTier("city") != 0 || s.MapTier("nope") != 0 {
		t.Errorf("map tiers w05 %d w02 %d city %d", s.MapTier("w05"), s.MapTier("w02"), s.MapTier("city"))
	}
}

func TestBindShopsRejectsBadRows(t *testing.T) {
	cases := []struct {
		name string
		edit func(*fakeSource)
		want string
	}{
		{"unknown template", func(s *fakeSource) { s.tables[OffersTable][0]["item_id"] = "nope" }, "item_id"},
		{"tier differs from the item", func(s *fakeSource) { s.tables[OffersTable][0]["realm_tier"] = int64(1) }, "realm_tier"},
		{"max tier below tier", func(s *fakeSource) { s.tables[OffersTable][1]["max_realm_tier"] = int64(1) }, "max_realm_tier"},
		{"not a shop service", func(s *fakeSource) { s.tables[OffersTable][0]["shop_id"] = "svc_tp" }, "shop_id"},
		{"unknown currency", func(s *fakeSource) { s.tables[OffersTable][0]["currency"] = "GOLD" }, "currency"},
		{"region price in the city", func(s *fakeSource) { s.tables[OffersTable][3]["r_source"] = "SHOP_REGION" }, "region"},
		{"shop without NPC", func(s *fakeSource) { s.tables[NPCsTable] = s.tables[NPCsTable][1:] }, "NPC"},
		{"limit without scope", func(s *fakeSource) { delete(s.tables[OffersTable][2], "limit_scope") }, "limit_scope"},
		{"unknown binding", func(s *fakeSource) { s.tables[OffersTable][2]["binding"] = "ACCOUNT" }, "binding"},
		{"shop without undo window", func(s *fakeSource) { delete(s.tables[ServicesTable][0], "purchase_undo_window_ms_ref") }, "undo"},
		{"shop without tier_source", func(s *fakeSource) { delete(s.tables[ServicesTable][0], "tier_source") }, "tier_source"},
		{"unknown tier_source", func(s *fakeSource) { s.tables[ServicesTable][2]["tier_source"] = "NPC_REGION" }, "tier_source"},
	}
	for _, c := range cases {
		src := shopSource()
		c.edit(src)
		if _, err := BindShops(src); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one naming %q", c.name, err, c.want)
		}
	}
}

// 回购等按模板发放的结果行要带物品名（RewardGrant.name_key）：取物品与装备模板的 display_name_key，
// 不认识的模板为空。
func TestBindShopsNameKey(t *testing.T) {
	src := shopSource()
	src.tables["item/equipment_templates"] = []map[string]any{{"template_id": "eq_w", "display_name_key": "loc.item.eq_w.name"}}
	s, err := BindShops(src)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"mat_hs": "loc.item.mat_hs.name", "eq_w": "loc.item.eq_w.name", "nope": ""} {
		if got := s.NameKey(id); got != want {
			t.Errorf("NameKey(%q) = %q, want %q", id, got, want)
		}
	}
}
