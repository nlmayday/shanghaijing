package formal

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P2-D06 (Qingqiu post part): the six service NPCs of 青丘驿 (plus, since DEC-173
// v3, three quest NPCs without services), their services and
// shop offers. Expected values: 02_requirements/24 §2 (regional multiplier),
// §3 (goods), §4 (service table), §8.1 (undo window); 15 §8 (default NPC
// interaction distance 3 m); 03_content/10 §3.1 (stand positions).

type qhNPC struct {
	id       string
	stand    [2]float64 // map source position, metres (layout v2/v3, DEC-173)
	services []qhService
	source   string
	design   [2]float64 // 03_content/10 §3.1, metres; stand may move ≤5 m (03_content/10 §1)
	facing   int64      // marker facing_deg, 0 east counter-clockwise (DEC-173 v3; camera side, controller 2026-12-17)
}

type qhService struct {
	id   string
	kind string
	open bool
}

func qhNPCs() []qhNPC {
	return []qhNPC{
		// 任务、帮助、本命试用入口：只有“任务”有服务类型；帮助与本命试用见 ISSUES 登记项。
		{"npc_qh_01", [2]float64{25, 30}, []qhService{{"svc_qh_01_quest", "QUEST", true}}, "24§4 NPC-QH-01", [2]float64{25, 30}, 270},
		// 本命选择、兽魂维修、图鉴：兽魂维修本阶段未开放。
		{"npc_qh_02", [2]float64{31, 34}, []qhService{{"svc_qh_02_soul_repair", "SOUL_REPAIR", false},
			{"svc_qh_02_quest", "QUEST", true}}, "24§4 NPC-QH-02", [2]float64{31, 34}, 270},
		// 布局 v2：门前 6×6 米空地不压出生圈与复活圈（03_content/10§6），挪 ≤5 米。
		// P2-D19：SQ106 与顾长林对话（dlg_sq106_gu）要一条 QUEST 服务，24§4 只列商店（见 D.md P2-D19 进度）。
		{"npc_qh_03", [2]float64{39.2, 29}, []qhService{{"svc_qh_03_shop", "SHOP", true}, {"svc_qh_03_quest", "QUEST", true}}, "24§4 NPC-QH-03", [2]float64{39, 27}, 180},
		// DEC-173：山海城、黑水泽进地图数据后加回区域传送 svc_qh_05_transport（route_qh_city、route_qh_bs）。
		{"npc_qh_05", [2]float64{22, 40}, []qhService{{"svc_qh_05_quest", "QUEST", true}, {"svc_qh_05_transport", "TRANSPORT", true}},
			"24§4 NPC-QH-05", [2]float64{22, 40}, 270},
		{"npc_qh_06", [2]float64{22, 19.5}, []qhService{
			{"svc_qh_06_warehouse", "WAREHOUSE", true}, {"svc_qh_06_market", "MARKET", false}, {"svc_qh_06_buyback", "BUYBACK", true}}, "24§4 NPC-QH-06", [2]float64{26, 21}, 270},
		{"npc_qh_07", [2]float64{37, 20}, []qhService{{"svc_qh_07_forge", "FORGE", false}, {"svc_qh_07_shop", "SHOP", true}}, "24§4 NPC-QH-07", [2]float64{37, 20}, 180},
		// DEC-173 v3：三名任务 NPC（03_content/08§7.1 人物 ID）；2026-12-26 起各挂一个 QUEST 服务
		// （MQ102 交付、MQ103–105 接交要 NPC 有 QUEST 服务，CFG-X-QUEST-NPC-SERVICE）。
		{"npc_qh_04", [2]float64{18, 30}, []qhService{{"svc_qh_04_quest", "QUEST", true}}, "10§3.1 任务NPC 阿绫", [2]float64{18, 30}, 270},
		{"npc_wl_02", [2]float64{35, 42.5}, []qhService{{"svc_wl_02_quest", "QUEST", true}}, "10§3.1 任务NPC 鹿青崖", [2]float64{36, 42}, 270},
		// 闻溪照挪离草谷环路起点：离路边 ≥3 米、离其他 NPC ≥4 米。
		{"npc_qm_02", [2]float64{39, 39.8}, []qhService{{"svc_qm_02_quest", "QUEST", true}}, "10§3.1 任务NPC 闻溪照", [2]float64{42, 36}, 225},
	}
}

func TestP2D06QingqiuNPCsExist(t *testing.T) {
	rows := byKey(t, table(t, "npc/npcs"), "id")
	wants := qhNPCs()
	// Since DEC-173 other maps (w02, town01) have NPCs too: count 青丘驿's.
	onW01 := 0
	for _, r := range rows {
		if str(r["map_id"]) == "w01" {
			onW01++
		}
	}
	if onW01 != len(wants) {
		t.Errorf("%d NPCs on w01, want %d", onW01, len(wants))
	}
	for _, w := range wants {
		r, ok := rows[w.id]
		if !ok {
			t.Errorf("NPC %s missing (%s)", w.id, w.source)
			continue
		}
		if str(r["npc_id"]) != w.id || str(r["map_id"]) != "w01" || str(r["region"]) != "qingqiu" {
			t.Errorf("%s: npc_id/map/region %s/%s/%s", w.id, str(r["npc_id"]), str(r["map_id"]), str(r["region"]))
		}
		if str(r["stand_marker_id"]) != w.id+"_stand" {
			t.Errorf("%s: stand_marker_id %q", w.id, str(r["stand_marker_id"]))
		}
		var ids []string
		for _, s := range w.services {
			ids = append(ids, s.id)
		}
		if got := strs(r["service_ids"]); !slices.Equal(got, ids) {
			t.Errorf("%s: service_ids %v, want %v (%s)", w.id, got, ids, w.source)
		}
		if str(r["display_name_key"]) != "loc.npc."+strings.TrimPrefix(w.id, "npc_")+".name" {
			t.Errorf("%s: display_name_key %q", w.id, str(r["display_name_key"]))
		}
		if str(r["visual_id"]) == "" {
			t.Errorf("%s: visual_id empty", w.id)
		}
	}
}

func TestP2D06QingqiuServices(t *testing.T) {
	services := byKey(t, table(t, "npc/shops"), "id")
	total := 0
	for _, n := range qhNPCs() {
		for _, w := range n.services {
			total++
			r, ok := services[w.id]
			if !ok {
				t.Errorf("service %s missing (%s)", w.id, n.source)
				continue
			}
			if str(r["service_id"]) != w.id || str(r["type"]) != w.kind {
				t.Errorf("%s: service_id/type %s/%s, want %s", w.id, str(r["service_id"]), str(r["type"]), w.kind)
			}
			// 15§8: default interaction distance 3 m, same for every service.
			if got := milli(t, r["distance"]); got != 3000 {
				t.Errorf("%s: distance %d mm, want 3000 (15§8)", w.id, got)
			}
			open := true
			if v, has := r["open"]; has {
				open, _ = v.(bool)
			}
			if open != w.open {
				t.Errorf("%s: open=%v, want %v (market, forge, soul repair are not open in P2)", w.id, open, w.open)
			}
			// 24§1: asset interfaces cannot be opened in combat, while channeling,
			// during a map transfer or with an open asset transaction.
			if w.kind != "QUEST" {
				for _, s := range []string{"OUT_OF_COMBAT", "NOT_CHANNELING", "NOT_MAP_TRANSFER", "NO_OPEN_ASSET_TRANSACTION"} {
					if w.kind == "TRANSPORT" && s != "OUT_OF_COMBAT" && s != "NOT_MAP_TRANSFER" {
						continue // 24§6.2 forbids combat and migration; fee and move are one transaction
					}
					if !slices.Contains(strs(r["state_requirements"]), s) {
						t.Errorf("%s: state_requirements lacks %s (24§1)", w.id, s)
					}
				}
			}
			if !slices.Contains(strs(r["state_requirements"]), "ALIVE") {
				t.Errorf("%s: state_requirements lacks ALIVE", w.id)
			}
			if w.kind == "SHOP" {
				if got := paramNum(t, r["purchase_undo_window_ms_ref"]); got != 5*60*1000 {
					t.Errorf("%s: undo window %d ms, want 300000 (24§8.1)", w.id, got)
				}
				// ISS-300③: 青丘驿 shops sell by their region, not by waystones.
				if str(r["tier_source"]) != "REGION" {
					t.Errorf("%s: tier_source %v, want REGION", w.id, r["tier_source"])
				}
			}
		}
	}
	// Since DEC-173 the w02 and town01 NPCs have services too: every service
	// a 青丘驿 NPC offers is one of the expected ones.
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	offered := 0
	for _, r := range npcs {
		if str(r["map_id"]) == "w01" {
			offered += len(strs(r["service_ids"]))
		}
	}
	if offered != total {
		t.Errorf("青丘驿 NPCs offer %d services, want %d", offered, total)
	}
}

// ISS-300③: 山海城 is the neutral region hub (no realm) for the city's
// NPCs and maps; the five realm regions keep their realms.
func TestISS300HubRegion(t *testing.T) {
	regions := byKey(t, table(t, "world/regions"), "id")
	hub, ok := regions["hub"]
	if !ok || hub["hub"] != true {
		t.Fatalf("world/regions hub = %v %v, want a row with hub: true", hub, ok)
	}
	if _, has := hub["region_realm"]; has {
		t.Errorf("hub has region_realm %v", hub["region_realm"])
	}
	for id, r := range regions {
		if id != "hub" && (r["hub"] != nil || str(r["region_realm"]) == "") {
			t.Errorf("region %s: hub %v, realm %q", id, r["hub"], str(r["region_realm"]))
		}
	}
	if len(regions) != 6 {
		t.Errorf("%d regions, want the five realm regions and the hub", len(regions))
	}
}

// 24§2 + §3: goods sold in 青丘驿 (regional multiplier 1.00).
func TestP2D06QingqiuOffers(t *testing.T) {
	type want struct {
		offer, shop, item, rSource string
		base, limit                int64
		tier                       int64 // 0 = region priced
	}
	wants := []want{
		{"offer_qh_hp_t1", "svc_qh_03_shop", "item_hp_potion_t1", "ITEM_REALM_TIER", 10, 30, 1},
		{"offer_qh_mp_t1", "svc_qh_03_shop", "item_mp_potion_t1", "ITEM_REALM_TIER", 10, 30, 1},
		{"offer_qh_return", "svc_qh_03_shop", "item_return_talisman", "SHOP_REGION", 25, 10, 0},
		{"offer_qh_flare", "svc_qh_03_shop", "item_help_flare", "SHOP_REGION", 15, 10, 0},
		{"offer_qh_ref_lq", "svc_qh_07_shop", "mat_ref_lq", "SHOP_REGION", 25, 5, 0},
	}
	rows := byKey(t, table(t, "npc/offers"), "id")
	qh := 0
	for _, r := range rows {
		if strings.HasPrefix(str(r["id"]), "offer_qh_") {
			qh++
		}
	}
	if qh != len(wants) {
		t.Errorf("%d 青丘驿 offers, want %d", qh, len(wants))
	}
	for _, w := range wants {
		r, ok := rows[w.offer]
		if !ok {
			t.Errorf("offer %s missing", w.offer)
			continue
		}
		if str(r["shop_id"]) != w.shop || str(r["item_id"]) != w.item || str(r["r_source"]) != w.rSource {
			t.Errorf("%s: shop/item/r_source %s/%s/%s", w.offer, str(r["shop_id"]), str(r["item_id"]), str(r["r_source"]))
		}
		if ival(t, r["base_price"]) != w.base || str(r["currency"]) != "SPIRIT_STONE" {
			t.Errorf("%s: price %v %s, want %d SPIRIT_STONE", w.offer, r["base_price"], str(r["currency"]), w.base)
		}
		if ival(t, r["limit"]) != w.limit || str(r["limit_scope"]) != "CHARACTER" || str(r["reset"]) != "BUSINESS_DAY" {
			t.Errorf("%s: limit %v/%s/%s, want %d per character per business day", w.offer, r["limit"], str(r["limit_scope"]), str(r["reset"]), w.limit)
		}
		if str(r["binding"]) != "CHARACTER_ON_PURCHASE" || r["buyback_eligible"] != false {
			t.Errorf("%s: binding %s buyback %v", w.offer, str(r["binding"]), r["buyback_eligible"])
		}
		if w.tier != 0 {
			// Only tier 1 up to the region's own realm (炼气 = tier 1).
			if ival(t, r["realm_tier"]) != w.tier || ival(t, r["max_realm_tier"]) != 1 {
				t.Errorf("%s: realm tier %v..%v, want %d..1", w.offer, r["realm_tier"], r["max_realm_tier"], w.tier)
			}
		}
		// 24§2: ceil(base × 1.00).
		if got := int64(math.Ceil(float64(w.base) * 1.0)); got != w.base {
			t.Errorf("%s: regional price %d", w.offer, got)
		}
	}
}

// 24§3.1/§7.2: the potion shop sells nothing above tier 1 and only the 青石砂
// refine supplement of this region; no offer sits on a non-shop service.
func TestP2D06OffersOnShopServicesOnly(t *testing.T) {
	services := byKey(t, table(t, "npc/shops"), "id")
	for _, o := range table(t, "npc/offers") {
		s, ok := services[str(o["shop_id"])]
		if !ok || str(s["type"]) != "SHOP" {
			t.Errorf("offer %s: shop %s is not a SHOP service", str(o["id"]), str(o["shop_id"]))
		}
		// P2-D06: 泽畔寨墨铆 sells 玄水铁 (24§3.2, §4 NPC-BS-05); only 青丘驿's
		// shops (svc_qh_*) are kept to 青石砂.
		if str(o["item_id"]) == "mat_ref_zj" && strings.HasPrefix(str(o["shop_id"]), "svc_qh_") {
			t.Errorf("offer %s sells 玄水铁 in 青丘驿 (24§3.2: only this region's material)", str(o["id"]))
		}
	}
}

// 03_content/10§3.1: stand markers on the w01 source: exact coordinates inside
// the camp safe zone, outside every blocker, and not on top of each other.
func TestP2D06QingqiuStandMarkers(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(repoData, "maps", "w01", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	m := obj(doc)
	markers := map[string]map[string]any{}
	for _, e := range list(m["markers"]) {
		r := obj(e)
		markers[str(r["id"])] = r
	}
	coord := func(v any) float64 {
		switch x := v.(type) {
		case int64:
			return float64(x)
		case yamlx.Decimal:
			f, err := strconv.ParseFloat(string(x), 64)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
		t.Fatalf("not a number: %#v", v)
		return 0
	}
	safe := obj(obj(list(m["safe_zones"])[0])["circle"])
	cx, cy, cr := coord(safe["x_m"]), coord(safe["y_m"]), coord(safe["radius_m"])
	var pts [][2]float64
	for _, n := range qhNPCs() {
		r, ok := markers[n.id+"_stand"]
		if !ok {
			t.Errorf("marker %s_stand missing", n.id)
			continue
		}
		if str(r["marker_type"]) != "NPC" || r["enabled"] == false {
			t.Errorf("%s_stand: type %s enabled %v", n.id, str(r["marker_type"]), r["enabled"])
		}
		p := [2]float64{coord(r["x_m"]), coord(r["y_m"])}
		if p != n.stand {
			t.Errorf("%s_stand at %v, want %v (layout v2/v3)", n.id, p, n.stand)
		}
		if d := math.Hypot(p[0]-n.design[0], p[1]-n.design[1]); d > 5 {
			t.Errorf("%s_stand %v is %.2f m from the design point %v, max 5 m (03_content/10§1)", n.id, p, d, n.design)
		}
		if f, ok := r["facing_deg"].(int64); !ok || f != n.facing {
			t.Errorf("%s_stand facing_deg %v, want %d", n.id, r["facing_deg"], n.facing)
		}
		if math.Hypot(p[0]-cx, p[1]-cy) > cr {
			t.Errorf("%s_stand %v outside the camp safe zone", n.id, p)
		}
		for _, b := range list(m["blockers"]) {
			if inPolygon(t, p, obj(b)["polygon"], coord) {
				t.Errorf("%s_stand %v inside blocker %s", n.id, p, str(obj(b)["id"]))
			}
		}
		pts = append(pts, p)
	}
	for i := range pts {
		for j := i + 1; j < len(pts); j++ {
			// 03_content/10§6: NPCs at least 4 m apart.
			if d := math.Hypot(pts[i][0]-pts[j][0], pts[i][1]-pts[j][1]); d < 4 {
				t.Errorf("stand points %v and %v only %.2f m apart", pts[i], pts[j], d)
			}
		}
	}
}

func inPolygon(t *testing.T, p [2]float64, poly any, coord func(any) float64) bool {
	t.Helper()
	var v [][2]float64
	for _, e := range list(poly) {
		xy := list(e)
		if len(xy) != 2 {
			t.Fatalf("bad vertex %v", e)
		}
		v = append(v, [2]float64{coord(xy[0]), coord(xy[1])})
	}
	in := false
	for i, j := 0, len(v)-1; i < len(v); j, i = i, i+1 {
		if (v[i][1] > p[1]) != (v[j][1] > p[1]) &&
			p[0] < (v[j][0]-v[i][0])*(p[1]-v[i][1])/(v[j][1]-v[i][1])+v[i][0] {
			in = !in
		}
	}
	return in
}

var _ = fmt.Sprintf

// 24§4 NPC-SH-08 + §3.1 + §2: the city pharmacy sells 归血散/回灵散 tier 1..5 only
// (no 归营符/求援烟标, no refine materials), each at its own r_item price
// ceil(10×r_item) = 10/15/20/29/40, bound, 30 per character per business day.
func TestISS313cCityPharmacy(t *testing.T) {
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	n, ok := npcs["npc_sh_08"]
	if !ok || str(n["region"]) != "hub" {
		t.Fatalf("npc_sh_08 = %v %v", n, ok)
	}
	linked := false
	for _, v := range n["service_ids"].([]any) {
		linked = linked || str(v) == "svc_sh_08_shop"
	}
	if !linked {
		t.Errorf("npc_sh_08 service_ids %v lacks svc_sh_08_shop", n["service_ids"])
	}
	shop, ok := byKey(t, table(t, "npc/shops"), "id")["svc_sh_08_shop"]
	if !ok || str(shop["type"]) != "SHOP" || str(shop["tier_source"]) != "ACTIVATED_LANDMARKS" {
		t.Fatalf("svc_sh_08_shop = %v %v", shop, ok)
	}
	got := 0
	for _, o := range table(t, "npc/offers") {
		if str(o["shop_id"]) != "svc_sh_08_shop" {
			continue
		}
		got++
		tier := ival(t, o["realm_tier"])
		item := str(o["item_id"])
		if tier < 1 || tier > 5 || (item != fmt.Sprintf("item_hp_potion_t%d", tier) && item != fmt.Sprintf("item_mp_potion_t%d", tier)) {
			t.Errorf("%s: item %s tier %d", str(o["id"]), item, tier)
			continue
		}
		if str(o["r_source"]) != "ITEM_REALM_TIER" || ival(t, o["max_realm_tier"]) != 5 || ival(t, o["base_price"]) != 10 {
			t.Errorf("%s: r_source/max/base %v %v %v", str(o["id"]), o["r_source"], o["max_realm_tier"], o["base_price"])
		}
		if ival(t, o["limit"]) != 30 || str(o["limit_scope"]) != "CHARACTER" || str(o["reset"]) != "BUSINESS_DAY" ||
			str(o["binding"]) != "CHARACTER_ON_PURCHASE" || o["buyback_eligible"] != false {
			t.Errorf("%s: limits/binding %v", str(o["id"]), o)
		}
	}
	if got != 10 {
		t.Errorf("%d offers on svc_sh_08_shop, want 10 (hp+mp, tiers 1..5)", got)
	}
}

// 24§4 NPC-BS-01 + §3.1 + §2（ISS-313c 的黑水泽部分）：泽畔寨苏蘅的基础补给是 SHOP，
// 卖归血散/回灵散一至二阶（黑水泽筑基＝二阶，不卖更高阶；价格读药品自身 r_item）、
// 归营符与求援烟标（按商店所在区域黑水泽定价，SHOP_REGION），购买即角色绑定，限购同青丘驿。
func TestISS313cZephyrCampSupply(t *testing.T) {
	npcs := byKey(t, table(t, "npc/npcs"), "id")
	n, ok := npcs["npc_bs_01"]
	if !ok || str(n["region"]) != "heishui" {
		t.Fatalf("npc_bs_01 = %v %v", n, ok)
	}
	linked := false
	for _, v := range n["service_ids"].([]any) {
		linked = linked || str(v) == "svc_bs_01_shop"
	}
	if !linked {
		t.Errorf("npc_bs_01 service_ids %v lacks svc_bs_01_shop", n["service_ids"])
	}
	shop, ok := byKey(t, table(t, "npc/shops"), "id")["svc_bs_01_shop"]
	if !ok || str(shop["type"]) != "SHOP" || str(shop["tier_source"]) != "REGION" {
		t.Fatalf("svc_bs_01_shop = %v %v", shop, ok)
	}
	type spec struct {
		item        string
		base, limit int64
		tier        int64 // 0: not a potion
	}
	want := map[string]spec{
		"offer_bs_hp_t1": {"item_hp_potion_t1", 10, 30, 1}, "offer_bs_hp_t2": {"item_hp_potion_t2", 10, 30, 2},
		"offer_bs_mp_t1": {"item_mp_potion_t1", 10, 30, 1}, "offer_bs_mp_t2": {"item_mp_potion_t2", 10, 30, 2},
		"offer_bs_return": {"item_return_talisman", 25, 10, 0}, "offer_bs_flare": {"item_help_flare", 15, 10, 0},
	}
	got := 0
	for _, o := range table(t, "npc/offers") {
		if str(o["shop_id"]) != "svc_bs_01_shop" {
			continue
		}
		got++
		w, ok := want[str(o["id"])]
		if !ok {
			t.Errorf("unexpected offer %s on svc_bs_01_shop", str(o["id"]))
			continue
		}
		if str(o["item_id"]) != w.item || ival(t, o["base_price"]) != w.base || ival(t, o["limit"]) != w.limit {
			t.Errorf("%s: item/base/limit %v %v %v", str(o["id"]), o["item_id"], o["base_price"], o["limit"])
		}
		if w.tier > 0 {
			if str(o["r_source"]) != "ITEM_REALM_TIER" || ival(t, o["realm_tier"]) != w.tier || ival(t, o["max_realm_tier"]) != 2 {
				t.Errorf("%s: potion tier fields %v", str(o["id"]), o)
			}
		} else if str(o["r_source"]) != "SHOP_REGION" {
			t.Errorf("%s: r_source %v, want SHOP_REGION", str(o["id"]), o["r_source"])
		}
		if str(o["limit_scope"]) != "CHARACTER" || str(o["reset"]) != "BUSINESS_DAY" ||
			str(o["binding"]) != "CHARACTER_ON_PURCHASE" || o["buyback_eligible"] != false {
			t.Errorf("%s: limits/binding %v", str(o["id"]), o)
		}
	}
	if got != len(want) {
		t.Errorf("%d offers on svc_bs_01_shop, want %d", got, len(want))
	}
}
