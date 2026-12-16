package bind

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// transportSource is a test fixture of npc/transport with the tables it
// reads: two camps (青丘 lianqi, 昆仑 huashen) and the city hub.
func transportSource() *fakeSource {
	src := emptySource()
	src.tables[TransportTable] = []map[string]any{
		route("to_kunlun", "city", "w05", true, "lm_kunlun", "DESTINATION_REGION", "field"),
		route("to_qingqiu", "city", "w01", true, "lm_qingqiu", "DESTINATION_REGION", "field"),
		route("qq_city", "w01", "city", false, "", "FIXED_ONE", "safe"),
		route("kl_city", "w05", "city", false, "", "FIXED_ONE", "safe"),
	}
	src.tables["world/maps"] = []map[string]any{
		{"id": "w01", "map_id": "w01", "region_id": "qingqiu"},
		{"id": "w05", "map_id": "w05", "region_id": "kunlun"},
		{"id": "city", "map_id": "city", "region_id": "hub"},
	}
	// ISS-300③: the city is in the neutral hub region, which has no realm.
	src.tables["world/regions"] = []map[string]any{
		{"id": "qingqiu", "region_realm": "lianqi"}, {"id": "kunlun", "region_realm": "huashen"},
		{"id": "hub", "hub": true},
	}
	src.tables["realm/realms"] = []map[string]any{
		{"id": "lianqi", "realm_id": "lianqi", "realm_order": int64(1), "r_ratio_fp": int64(1000000)},
		{"id": "huashen", "realm_id": "huashen", "realm_order": int64(5), "r_ratio_fp": int64(4000000)},
	}
	src.tables[RiskLevelsTable] = []map[string]any{{"id": "safe"}, {"id": "field"}}
	src.tables[ServicesTable] = []map[string]any{
		service("svc_city_tp", "to_qingqiu", "to_kunlun"), service("svc_kl_tp", "kl_city"),
		{"id": "svc_shop", "service_id": "svc_shop", "type": "SHOP"},
	}
	src.params["NPC-TRANSPORT-V1"] = gamedata.ParamSet{ID: "NPC-TRANSPORT-V1", Status: "active",
		Params: map[string]gamedata.Param{"base_cost": {Type: "_amount", Value: int64(50)}}}
	return src
}

func route(id, origin, dest string, discovery bool, landmark, rSource, risk string) map[string]any {
	r := map[string]any{"id": id, "display_name_key": "loc.npc.route." + id, "origin": origin, "destination": dest,
		"discovery_required": discovery, "cost": "param:NPC-TRANSPORT-V1/base_cost", "r_source": rSource,
		"currency_id": "spirit_stone", "risk_id": risk, "spawn_id": "sp_" + dest,
		"blocked_states": []any{"IN_COMBAT"}, "fee_waived_for": []any{"RESPAWN"}}
	if landmark != "" {
		r["requires_landmark_id"] = landmark
	}
	return r
}

// service is a TRANSPORT row of npc/shops offering routes, in list order.
func service(id string, routes ...string) map[string]any {
	ids := make([]any, len(routes))
	for i, r := range routes {
		ids[i] = r
	}
	return map[string]any{"id": id, "service_id": id, "type": "TRANSPORT", "route_ids": ids}
}

func TestBindTransport(t *testing.T) {
	tr, err := BindTransport(transportSource())
	if err != nil {
		t.Fatal(err)
	}
	kl, ok := tr.Route("to_kunlun")
	if !ok || kl.Origin != "city" || kl.Destination != "w05" || kl.Region != "kunlun" || kl.Landmark != "lm_kunlun" ||
		!kl.DiscoveryRequired || kl.BaseCost != 50 || kl.Radicand != num.RealmSpiritTransformation ||
		kl.Currency != "spirit_stone" || kl.Risk != "field" || kl.Spawn != "sp_w05" || kl.NameKey != "loc.npc.route.to_kunlun" {
		t.Errorf("to_kunlun = %+v %v", kl, ok)
	}
	// NS-13: back to the city is r = 1 from every camp.
	for _, id := range []string{"qq_city", "kl_city"} {
		if r, _ := tr.Route(id); r.Radicand != num.RealmQiRefining || r.DiscoveryRequired {
			t.Errorf("%s = %+v, want FIXED_ONE r=1 without discovery", id, r)
		}
	}
	// ISS-280⑤: a TRANSPORT service lists its route_ids, in their order.
	city, ok := tr.Service("svc_city_tp")
	if !ok || len(city) != 2 || city[0].ID != "to_qingqiu" || city[1].ID != "to_kunlun" {
		t.Errorf("Service(svc_city_tp) = %+v %v, want route_ids in list order", city, ok)
	}
	if _, ok := tr.Service("svc_shop"); ok {
		t.Error("a SHOP service lists teleport routes")
	}
	if _, ok := tr.Service("svc_none"); ok {
		t.Error("an unknown service lists teleport routes")
	}
}

func TestBindTransportRejects(t *testing.T) {
	cases := map[string]func(*fakeSource){
		"region without realm": func(s *fakeSource) { s.tables["world/regions"][1] = map[string]any{"id": "kunlun"} },
		"unknown risk":         func(s *fakeSource) { s.tables[TransportTable][0]["risk_id"] = "tian9" },
		"no currency":          func(s *fakeSource) { delete(s.tables[TransportTable][0], "currency_id") },
		"no landmark":          func(s *fakeSource) { delete(s.tables[TransportTable][0], "requires_landmark_id") },
		"bad cost":             func(s *fakeSource) { s.tables[TransportTable][0]["cost"] = "param:NPC-TRANSPORT-V1/none" },
		"bad r_source":         func(s *fakeSource) { s.tables[TransportTable][0]["r_source"] = "CHARACTER" },
		"destination unknown":  func(s *fakeSource) { s.tables[TransportTable][0]["destination"] = "w09" },
		// ISS-280①: every region has a realm, routed to or not.
		"unrouted region without realm": func(s *fakeSource) {
			s.tables["world/regions"] = append(s.tables["world/regions"], map[string]any{"id": "heishui"})
		},
		// ISS-280⑤: a TRANSPORT service names its routes; no fallback to all.
		"service without route_ids": func(s *fakeSource) { delete(s.tables[ServicesTable][0], "route_ids") },
		"service empty route_ids":   func(s *fakeSource) { s.tables[ServicesTable][0]["route_ids"] = []any{} },
		"service unknown route":     func(s *fakeSource) { s.tables[ServicesTable][1]["route_ids"] = []any{"kl_w09"} },

		// ISS-300③: the hub has no realm to price a region-priced route.
		"region-priced route to the hub": func(s *fakeSource) {
			s.tables[TransportTable][2]["r_source"] = "DESTINATION_REGION"
		},
	}
	for name, mutate := range cases {
		src := transportSource()
		mutate(src)
		if _, err := BindTransport(src); err == nil || !strings.Contains(err.Error(), "transport") {
			t.Errorf("%s: err = %v, want a transport binding error", name, err)
		}
	}
}

// DEC-173 程鹤传送：路线的 open 开关（占位，设计没有“未开放”的判定依据）缺省开放，写 false 的路线
// 绑定为未开放；非布尔值拒绝。
func TestBindTransportOpenSwitch(t *testing.T) {
	src := transportSource()
	src.tables[TransportTable][0]["open"] = false
	tr, err := BindTransport(src)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := tr.Route("to_kunlun"); r.Open {
		t.Errorf("to_kunlun with open: false bound open: %+v", r)
	}
	if r, _ := tr.Route("to_qingqiu"); !r.Open {
		t.Errorf("to_qingqiu without open bound closed: %+v", r)
	}
	bad := transportSource()
	bad.tables[TransportTable][0]["open"] = "no"
	if _, err := BindTransport(bad); err == nil {
		t.Error("open: \"no\" accepted")
	}
}

// No transport rows (the formal table before P2-D) binds to no routes.
func TestBindTransportEmpty(t *testing.T) {
	tr, err := BindTransport(emptySource())
	if _, ok := tr.Service("svc_city_tp"); err != nil || ok {
		t.Errorf("empty: %v %v", tr, err)
	}
}
