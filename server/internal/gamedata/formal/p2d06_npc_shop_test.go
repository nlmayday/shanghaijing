package formal

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// P2-D06 remainder: the 22 service NPCs of the stage roster against the
// service table of 02_requirements/24§4, the goods of §3 at the prices of §2,
// the teleport fees of §6.1, and the sale and buyback rules of §7 and §8.2.
// Prices and fees are computed by the formula library (rules/econ) from the
// bound configuration; the expected numbers are the design tables' own.

// The roster by camp: 青丘驿 6, 泽畔寨 4, 山海城 12 (24§4).
func TestP2D06ServiceNPCsPerCamp(t *testing.T) {
	scope, err := check.LoadScope(filepath.Join(repoData, "schema"))
	if err != nil || scope == nil {
		t.Fatalf("stage scope: %v", err)
	}
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	perMap := map[string]int{}
	for _, id := range scope.PlannedServiceNPCs {
		r, ok := npcs[id]
		if !ok {
			t.Errorf("roster NPC %s not in npc/npcs", id)
			continue
		}
		perMap[str(r["map_id"])]++
		if _, ok := scope.PlannedNPCServices[id]; !ok {
			t.Errorf("roster NPC %s has no 24§4 service list (planned_npc_services)", id)
		}
	}
	if want := map[string]int{"w01": 6, "w02": 4, "town01": 12}; fmt.Sprint(perMap) != fmt.Sprint(want) {
		t.Errorf("roster NPCs per map %v, want %v (24§4)", perMap, want)
	}
	if len(scope.PlannedNPCServices) != 22 {
		t.Errorf("planned_npc_services has %d NPCs, want 22", len(scope.PlannedNPCServices))
	}
}

// CFG-X-STAGE-SCOPE on the repository: no NPC offers other service types than
// 24§4, the unbuilt types are closed, and only the five 山海城 NPCs whose 24§4
// services all lack a service type still warn (ISS-398⑥: the warning stays
// until the types exist).
func TestP2D06RosterServicesOnFormalData(t *testing.T) {
	l := p2d07Line(p2d07Report(t), check.ExtraStageScope)
	var warned []string
	for _, f := range l.Findings {
		if f.Blocking {
			t.Errorf("blocking: %s", f)
			continue
		}
		if s := f.String(); strings.Contains(s, "planned_service_npcs") {
			if !strings.Contains(s, "待建") {
				t.Errorf("a roster warning must say the service type is pending: %s", s)
			}
			for _, id := range []string{"npc_sh_01", "npc_sh_02", "npc_sh_05", "npc_sh_06", "npc_sh_12"} {
				if strings.Contains(s, id+" ") {
					warned = append(warned, id)
				}
			}
		}
	}
	if want := []string{"npc_sh_01", "npc_sh_02", "npc_sh_05", "npc_sh_06", "npc_sh_12"}; !slices.Equal(warned, want) {
		t.Errorf("roster warnings for %v, want %v", warned, want)
	}
}

// CFG-CHK-010 no longer warns "34, want 35": the stage roster is checked by
// CFG-X-STAGE-SCOPE and the full 35 is 尚无数据.
func TestP2D06Chk010NoCountWarning(t *testing.T) {
	l := p2d07Line(p2d07Report(t), "CFG-CHK-010")
	if len(l.Findings) > 0 {
		t.Errorf("CFG-CHK-010 findings: %v", l.Findings)
	}
	if !strings.Contains(strings.Join(l.NoData, "\n"), "35") {
		t.Errorf("CFG-CHK-010 尚无数据 lines %v must name the full 35", l.NoData)
	}
}

type offerWant struct {
	shop, item string
	price      int64 // 24§2/§3 actual price in spirit stone
	limit      int64
}

// Every offer of the formal data at its design price (24§3.1, §3.2: potions
// ceil(10×r_item) = 10/15/20/29/40 by tier; 归营符 25, 求援烟标 15, the refine
// supplement 25, each × the shop's region: 青丘 1.00, 黑水泽 1.42), 30/10/5 per
// character per business day, bound on purchase and out of the buyback list.
func p2d06Offers() map[string]offerWant {
	w := map[string]offerWant{
		"offer_qh_hp_t1":  {"svc_qh_03_shop", "item_hp_potion_t1", 10, 30},
		"offer_qh_mp_t1":  {"svc_qh_03_shop", "item_mp_potion_t1", 10, 30},
		"offer_qh_return": {"svc_qh_03_shop", "item_return_talisman", 25, 10},
		"offer_qh_flare":  {"svc_qh_03_shop", "item_help_flare", 15, 10},
		"offer_qh_ref_lq": {"svc_qh_07_shop", "mat_ref_lq", 25, 5},
		"offer_bs_hp_t1":  {"svc_bs_01_shop", "item_hp_potion_t1", 10, 30},
		"offer_bs_hp_t2":  {"svc_bs_01_shop", "item_hp_potion_t2", 15, 30},
		"offer_bs_mp_t1":  {"svc_bs_01_shop", "item_mp_potion_t1", 10, 30},
		"offer_bs_mp_t2":  {"svc_bs_01_shop", "item_mp_potion_t2", 15, 30},
		"offer_bs_return": {"svc_bs_01_shop", "item_return_talisman", 36, 10},
		"offer_bs_flare":  {"svc_bs_01_shop", "item_help_flare", 22, 10},
		// 24§3.2 SHOP-REF-ZJ 玄水铁: 墨铆 NPC-BS-05 “玄水铁补差” (24§4), 36 灵石.
		"offer_bs_ref_zj": {"svc_bs_05_shop", "mat_ref_zj", 36, 5},
	}
	for tier, price := range []int64{10, 15, 20, 29, 40} {
		for _, kind := range []string{"hp", "mp"} {
			w[fmt.Sprintf("offer_sh_%s_t%d", kind, tier+1)] = offerWant{"svc_sh_08_shop", fmt.Sprintf("item_%s_potion_t%d", kind, tier+1), price, 30}
		}
	}
	return w
}

func TestP2D06OfferPricesAndLimits(t *testing.T) {
	shops, err := bind.BindShops(snap(t))
	if err != nil {
		t.Fatal(err)
	}
	want := p2d06Offers()
	if n := len(table(t, "npc/offers")); n != len(want) {
		t.Errorf("%d offers, want %d", n, len(want))
	}
	for id, w := range want {
		o, ok := shops.Offer(id)
		if !ok {
			t.Errorf("offer %s missing", id)
			continue
		}
		price, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != w.shop || o.TemplateID != w.item || price != w.price {
			t.Errorf("%s: shop/item/price %s/%s/%d, want %s/%s/%d", id, o.ShopID, o.TemplateID, price, w.shop, w.item, w.price)
		}
		if !o.HasLimit || o.Limit != w.limit || o.LimitScope != "CHARACTER" || o.Reset != "BUSINESS_DAY" {
			t.Errorf("%s: limit %v %d %s %s, want %d per character per business day", id, o.HasLimit, o.Limit, o.LimitScope, o.Reset, w.limit)
		}
		if !o.Bound || o.BuybackEligible || o.HasStock || o.Currency != "spirit_stone" {
			t.Errorf("%s: bound %v buyback %v stock %v currency %s", id, o.Bound, o.BuybackEligible, o.HasStock, o.Currency)
		}
		// 24§2: potions price by their own tier, the rest by the shop's region.
		if potion := strings.Contains(w.item, "_potion_"); o.ItemTier != potion {
			t.Errorf("%s: priced by item tier %v, want %v", id, o.ItemTier, potion)
		}
	}
}

// 24§3.1: every supply shop sells tier 1 up to its region's tier, no higher;
// the 山海城 pharmacy (ACTIVATED_LANDMARKS) up to tier 5 by waystones.
func TestP2D06SupplyShopTopTier(t *testing.T) {
	shops, err := bind.BindShops(snap(t))
	if err != nil {
		t.Fatal(err)
	}
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	for _, id := range []string{"svc_qh_03_shop", "svc_bs_01_shop", "svc_sh_08_shop"} {
		sh, ok := shops.Shop(id)
		if !ok {
			t.Fatalf("shop %s missing", id)
		}
		top := 5
		if !sh.ByLandmarks() {
			top = shops.MapTier(str(npcs[sh.NPC]["map_id"]))
		}
		tiers := map[string][]int{}
		for _, o := range shops.Offers(id) {
			if !o.ItemTier {
				continue
			}
			if o.MaxRealmTier != top {
				t.Errorf("%s: max_realm_tier %d, want %d", o.ID, o.MaxRealmTier, top)
			}
			kind := strings.Split(o.TemplateID, "_")[1]
			tiers[kind] = append(tiers[kind], o.RealmTier)
		}
		for _, kind := range []string{"hp", "mp"} {
			got := tiers[kind]
			slices.Sort(got)
			var w []int
			for i := 1; i <= top; i++ {
				w = append(w, i)
			}
			if !slices.Equal(got, w) {
				t.Errorf("%s: %s potion tiers %v, want %v", id, kind, got, w)
			}
		}
	}
}

// 24§6.1: 传送费 = ceil(50 × r_destination), the design table 青丘驿 50, 泽畔寨 71,
// 赤炎关 100, 山海城 50; back to 山海城 always the lowest multiplier.
func TestP2D06TransportFees(t *testing.T) {
	tr, err := bind.BindTransport(snap(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{
		"route_qh_city": 50, "route_qh_bs": 71, "route_bs_city": 50, "route_bs_qh": 50,
		"route_city_qh": 50, "route_city_bs": 71, "route_city_cy": 100, "route_cy_city": 50,
	}
	if n := len(table(t, "npc/transport")); n != len(want) {
		t.Errorf("%d routes, want %d", n, len(want))
	}
	lowest := int64(0)
	for id := range want {
		r, ok := tr.Route(id)
		if !ok {
			t.Fatalf("route %s missing", id)
		}
		if lowest == 0 || int64(r.Radicand) < lowest {
			lowest = int64(r.Radicand)
		}
	}
	for id, fee := range want {
		r, _ := tr.Route(id)
		got, err := econ.TeleportFee(r.BaseCost, r.Radicand)
		if err != nil {
			t.Fatal(err)
		}
		if got != fee || r.Currency != "spirit_stone" {
			t.Errorf("%s: fee %d %s, want %d spirit_stone", id, got, r.Currency, fee)
		}
		if r.Destination == "town01" && int64(r.Radicand) != lowest {
			t.Errorf("%s: back to 山海城 at radicand %d, want the lowest %d", id, r.Radicand, lowest)
		}
	}
}

// 24§8.2 + DEC-2026-155: the buyback list holds 30 entries for 24 hours from
// the sale commit (one source: ACCOUNT-INVENTORY-RULES-V1, bound by
// bind.BindBuyback); npc/buyback (24§11 npc_buy_rule) says which goods the
// NPC buys at all (24§7.1, §7.2): only basic equipment pieces.
func TestP2D06BuybackRules(t *testing.T) {
	b, err := bind.BindBuyback(snap(t))
	if err != nil {
		t.Fatal(err)
	}
	if b.Cap != 30 || b.TTL != 24*time.Hour {
		t.Errorf("buyback cap %d ttl %v, want 30 and 24h (24§8.2)", b.Cap, b.TTL)
	}
	// ISS-401 (总指挥 2026-12-30): codes reuse existing enums — equipment_type
	// (affix/budgets), item category (item/item_templates), drop_kind
	// (loot/high_value_rules), asset_type (eco/valuation_rules), currency_id
	// (eco/currencies), entitlement_kind (quest/reward_bundles), SellBlockReason
	// (asset.proto); PREMIUM_GOODS and ILLEGAL_SOURCE are newly made.
	want := map[string]bool{
		"NORMAL": true, "SET_MEMBER": false, "UNIQUE": false, "MATERIAL": false, "CONSUMABLE": false,
		"SOUL": false, "SOUL_FRAGMENT": false, "SOUL_ESSENCE": false, "COSMETIC": false, "PREMIUM_GOODS": false,
		"QUEST_ITEM": false, "TEST_MARKED": false, "ILLEGAL_SOURCE": false,
	}
	anomaly := map[string]bool{"QUEST_ITEM": true, "TEST_MARKED": true, "ILLEGAL_SOURCE": true}
	got := map[string]bool{}
	for _, r := range table(t, "npc/buyback") {
		buys, _ := r["npc_buys"].(bool)
		got[str(r["item_filter"])] = buys
		if buys && (str(r["formula_version"]) == "" || str(r["protection"]) == "") {
			t.Errorf("%s: a bought filter needs formula_version and protection", str(r["id"]))
		}
		if str(r["reject_reason"]) == "" {
			t.Errorf("%s: no reject_reason", str(r["id"]))
		}
		if rec, _ := r["record_anomaly"].(bool); rec != anomaly[str(r["item_filter"])] {
			t.Errorf("%s: record_anomaly %v; 任务物、测试资产、非法来源 are refused and recorded (24§7.2)", str(r["id"]), rec)
		}
		if buys && str(r["protection"]) != "PROTECTED" {
			t.Errorf("%s: protection %v, want PROTECTED (SellBlockReason)", str(r["id"]), r["protection"])
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("npc/buyback filters %v, want %v", got, want)
	}
}

// ISS-401: codes the npc/buyback schema takes from the protocol
// (x-code-sources "proto:SellBlockReason") are values of that enum;
// CFG-X-CODE-REUSE verifies the schema-sourced ones, this test the rest.
func TestP2D06BuybackProtoCodes(t *testing.T) {
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	tb, _ := reg.Table("npc/buyback")
	srcs, _ := tb.Extension("x-code-sources").(map[string]any)
	n := 0
	for field, m := range srcs {
		codes, _ := m.(map[string]any)
		for code, src := range codes {
			if src != "proto:SellBlockReason" {
				continue
			}
			n++
			if _, ok := pb.SellBlockReason_value["SELL_BLOCK_REASON_"+code]; !ok {
				t.Errorf("%s %s: not a SellBlockReason value", field, code)
			}
		}
	}
	if n == 0 {
		t.Fatal("no code taken from SellBlockReason")
	}
}
