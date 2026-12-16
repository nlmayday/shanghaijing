package npc_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
)

// fixture reads testdata/fixture.yaml: the npc/npcs rows, the npc/shops
// rows and the stand markers.
func fixture(t *testing.T) (defs, services, markers []map[string]any) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "fixture.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	m := doc.(map[string]any)
	rows := func(k string) []map[string]any {
		var out []map[string]any
		for _, r := range m[k].([]any) {
			out = append(out, r.(map[string]any))
		}
		return out
	}
	return rows("npcs"), rows("shops"), rows("markers")
}

// space is a map with marker points and one blocked point.
type space struct {
	markers map[string]mapdata.Marker
	blocked geom.Pt
}

func (s space) Marker(id string) (mapdata.Marker, bool) {
	mk, ok := s.markers[id]
	return mk, ok
}

func (s space) Standable(p geom.Pt) bool {
	return p != s.blocked && p.X >= 0 && p.Y >= 0 && p.X <= 220_000 && p.Y <= 220_000
}

func fixtureSpace() space {
	return space{markers: map[string]mapdata.Marker{
		"npc_fx_merchant_stand": {ID: "npc_fx_merchant_stand", Type: "NPC", Center: geom.Pt{X: 26_000, Y: 25_000}, Enabled: true},
		"npc_fx_courier_stand":  {ID: "npc_fx_courier_stand", Type: "NPC", Center: geom.Pt{X: 40_000, Y: 25_000}, Enabled: true, FacingMdeg: 225_000},
		"gate_qh_city":          {ID: "gate_qh_city", Type: "GATE", Center: geom.Pt{X: 14_000, Y: 38_000}, Enabled: true},
	}, blocked: geom.Pt{X: -1, Y: -1}}
}

// P2-A17 地图加载时按 npc_definition 在规定站位刷出 NPC：目录读 npc_definition 与 npc_service，
// 距离（米，可带 .5）换成毫米，状态要求按配置原样带上；站位取地图上 NPC 类标记的点。
func TestCatalogPlacesNPCsOnTheirStandMarkers(t *testing.T) {
	defs, services, _ := fixture(t)
	cat, err := npc.CatalogFrom(defs, services)
	if err != nil {
		t.Fatal(err)
	}
	stands, err := cat.Stands("w01", fixtureSpace())
	if err != nil {
		t.Fatal(err)
	}
	if len(stands) != 2 || stands[0].NPC != "npc_fx_merchant" || stands[1].NPC != "npc_fx_courier" {
		t.Fatalf("stands %+v", stands)
	}
	m := stands[0]
	if m.Pos != (geom.Pt{X: 26_000, Y: 25_000}) || m.Visual != "CHR_FXMERCHANT_BODY_SPRITE_V001" || len(m.Services) != 4 {
		t.Fatalf("merchant %+v", m)
	}
	shop := m.Services[1]
	if shop.ID != "svc_fx_shop" || shop.Type != npc.Shop || shop.Distance != num.Millimetres(2500) ||
		len(shop.Requires) != 1 || shop.Requires[0] != npc.Alive || shop.NameKey != "loc.npc.svc.fx_shop" ||
		shop.ErrorKey != "loc.npc.error.fx_shop" {
		t.Fatalf("shop service %+v", shop)
	}
	if wh := m.Services[0]; wh.Distance != 5000 || len(wh.Requires) != 5 {
		t.Fatalf("warehouse service %+v", wh)
	}
	if other, err := cat.Stands("w02", fixtureSpace()); err != nil || len(other) != 0 {
		t.Fatalf("another map got %v, %v", other, err)
	}
}

// P2-A17 裁决⑦（总指挥 2026-12-08）：站位标记 enabled=false 的 NPC 不刷出，其余照常。
func TestDisabledStandMarkerSpawnsNoNPC(t *testing.T) {
	defs, services, _ := fixture(t)
	cat, err := npc.CatalogFrom(defs, services)
	if err != nil {
		t.Fatal(err)
	}
	sp := fixtureSpace()
	mk := sp.markers["npc_fx_courier_stand"]
	mk.Enabled = false
	sp.markers["npc_fx_courier_stand"] = mk
	stands, err := cat.Stands("w01", sp)
	if err != nil {
		t.Fatal(err)
	}
	if len(stands) != 1 || stands[0].NPC != "npc_fx_merchant" {
		t.Fatalf("stands %+v", stands)
	}
}

// P2-A17 跨表校验：服务引用必须存在，类型与状态要求必须是已知值。
func TestCatalogRefusesBadRows(t *testing.T) {
	defs, services, _ := fixture(t)
	bad := map[string]func(d, s []map[string]any){
		"unknown service": func(d, _ []map[string]any) { d[0]["service_ids"] = []any{"svc_missing"} },
		"unknown type":    func(_, s []map[string]any) { s[0]["type"] = "TAVERN" },
		"unknown state":   func(_, s []map[string]any) { s[0]["state_requirements"] = []any{"SOBER"} },
		"no distance":     func(_, s []map[string]any) { delete(s[0], "distance") },
	}
	for name, mutate := range bad {
		d, s := cloneRows(defs), cloneRows(services)
		mutate(d, s)
		if _, err := npc.CatalogFrom(d, s); !errors.Is(err, npc.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// P2-A17 跨表校验：站位必须是本图里的 NPC 标记，且在地图内、不在阻挡里。
func TestStandsMustBeOnTheMapAndOffBlockers(t *testing.T) {
	defs, services, _ := fixture(t)
	cases := map[string]func(sp *space){
		"missing marker":   func(sp *space) { delete(sp.markers, "npc_fx_courier_stand") },
		"not an NPC point": func(sp *space) { sp.markers["npc_fx_courier_stand"] = sp.markers["gate_qh_city"] },
		"blocked":          func(sp *space) { sp.blocked = geom.Pt{X: 40_000, Y: 25_000} },
		"outside the map": func(sp *space) {
			sp.markers["npc_fx_courier_stand"] = mapdata.Marker{ID: "npc_fx_courier_stand", Type: "NPC", Center: geom.Pt{X: 300_000, Y: 1}, Enabled: true}
		},
	}
	for name, mutate := range cases {
		cat, err := npc.CatalogFrom(cloneRows(defs), cloneRows(services))
		if err != nil {
			t.Fatal(err)
		}
		sp := fixtureSpace()
		mutate(&sp)
		if _, err := cat.Stands("w01", sp); !errors.Is(err, npc.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// P2-A17 本阶段未开放的服务（炼器、市场、兽魂维修）标“未开放”；仓库、商店、出售回购、传送、任务开放。
func TestOnlyThisPhasesServicesAreOpen(t *testing.T) {
	open := []npc.ServiceType{npc.Shop, npc.Warehouse, npc.Buyback, npc.Transport, npc.Quest}
	closed := []npc.ServiceType{npc.Market, npc.Forge, npc.SoulRepair}
	for _, s := range open {
		if !npc.Open(s) {
			t.Errorf("%s closed", s)
		}
	}
	for _, s := range closed {
		if npc.Open(s) {
			t.Errorf("%s open", s)
		}
	}
	if npc.Shop.Proto() != pb.NpcServiceType_NPC_SERVICE_TYPE_SHOP || npc.SoulRepair.Proto() != pb.NpcServiceType_NPC_SERVICE_TYPE_SOUL_REPAIR {
		t.Error("service type to proto")
	}
}

// P2-A17 需要 NPC 的资产命令：按 asset_commands.proto 里带 npc_entity_id 的消息，给出它要的服务类型。
func TestAssetCommandsNameTheServiceTheyNeed(t *testing.T) {
	cases := []struct {
		body any
		want npc.ServiceType
	}{
		{&pb.AssetCommand_WarehouseDeposit{WarehouseDeposit: &pb.WarehouseDeposit{NpcEntityId: 7}}, npc.Warehouse},
		{&pb.AssetCommand_WarehouseWithdraw{WarehouseWithdraw: &pb.WarehouseWithdraw{NpcEntityId: 7}}, npc.Warehouse},
		{&pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{NpcEntityId: 7}}, npc.Shop},
		{&pb.AssetCommand_ShopBuyUndo{ShopBuyUndo: &pb.ShopBuyUndo{NpcEntityId: 7}}, npc.Shop},
		{&pb.AssetCommand_ShopSell{ShopSell: &pb.ShopSell{NpcEntityId: 7}}, npc.Buyback},
		{&pb.AssetCommand_ShopBuyback{ShopBuyback: &pb.ShopBuyback{NpcEntityId: 7}}, npc.Buyback},
		{&pb.AssetCommand_Teleport{Teleport: &pb.Teleport{NpcEntityId: 7}}, npc.Transport},
		{&pb.AssetCommand_QuestAccept{QuestAccept: &pb.QuestAccept{NpcEntityId: 7}}, npc.Quest},
		{&pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{NpcEntityId: 7}}, npc.Quest},
		{&pb.AssetCommand_DialogueChoose{DialogueChoose: &pb.DialogueChoose{NpcEntityId: 7}}, npc.Quest},
	}
	for _, c := range cases {
		ac := &pb.AssetCommand{}
		setBody(ac, c.body)
		id, need, ok := npc.Need(ac)
		if !ok || id != 7 || need != c.want {
			t.Errorf("%T: %d %s %v", c.body, id, need, ok)
		}
	}
	free := &pb.AssetCommand{Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{}}}
	if _, _, ok := npc.Need(free); ok {
		t.Error("ITEM_MOVE needs no NPC")
	}
	zero := &pb.AssetCommand{Body: &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{}}}
	if id, need, ok := npc.Need(zero); !ok || id != 0 || need != npc.Shop {
		t.Error("a shop purchase without npc_entity_id still needs an NPC")
	}
}

// P2-A17 距离读该类服务的配置：一个 NPC 有同类的几项服务时取最远的那项。
func TestStandReachIsTheServicesDistance(t *testing.T) {
	defs, services, _ := fixture(t)
	cat, err := npc.CatalogFrom(defs, services)
	if err != nil {
		t.Fatal(err)
	}
	stands, err := cat.Stands("w01", fixtureSpace())
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := stands[0].Reach(npc.Shop); !ok || d != 2500 {
		t.Errorf("shop reach %d %v", d, ok)
	}
	if _, ok := stands[0].Reach(npc.Transport); ok {
		t.Error("the merchant offers no transport")
	}
}

func setBody(ac *pb.AssetCommand, body any) {
	switch b := body.(type) {
	case *pb.AssetCommand_WarehouseDeposit:
		ac.Body = b
	case *pb.AssetCommand_WarehouseWithdraw:
		ac.Body = b
	case *pb.AssetCommand_ShopBuy:
		ac.Body = b
	case *pb.AssetCommand_ShopBuyUndo:
		ac.Body = b
	case *pb.AssetCommand_ShopSell:
		ac.Body = b
	case *pb.AssetCommand_ShopBuyback:
		ac.Body = b
	case *pb.AssetCommand_Teleport:
		ac.Body = b
	case *pb.AssetCommand_QuestAccept:
		ac.Body = b
	case *pb.AssetCommand_QuestSubmit:
		ac.Body = b
	case *pb.AssetCommand_DialogueChoose:
		ac.Body = b
	}
}

func cloneRows(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		c := make(map[string]any, len(r))
		for k, v := range r {
			c[k] = v
		}
		out[i] = c
	}
	return out
}

// NPC 站位带上站位标记的朝向（毫度），场景按它摆出生朝向（DEC-173 w01 v3）。
func TestStandCarriesTheMarkersFacing(t *testing.T) {
	defs, services, _ := fixture(t)
	cat, err := npc.CatalogFrom(defs, services)
	if err != nil {
		t.Fatal(err)
	}
	stands, err := cat.Stands("w01", fixtureSpace())
	if err != nil || len(stands) != 2 {
		t.Fatalf("stands %+v %v", stands, err)
	}
	if stands[0].FacingMdeg != 0 || stands[1].FacingMdeg != 225_000 {
		t.Fatalf("facings %d, %d, want 0, 225000", stands[0].FacingMdeg, stands[1].FacingMdeg)
	}
}
