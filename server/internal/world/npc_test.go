package world

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// npcSource is the repository configuration with the P2-A17 test fixture's
// npc/npcs and npc/shops rows (world/npc/testdata/fixture.yaml) in place
// of the repository's own.
type npcSource struct {
	*gamedata.Snapshot
	rows map[string][]map[string]any
}

func (s npcSource) ActiveRows(table string) []map[string]any {
	if r, ok := s.rows[table]; ok {
		return r
	}
	return s.Snapshot.ActiveRows(table)
}

// npcFixture reads the fixture and returns the configuration with its NPC
// rows and w01 baked with its stand markers.
func npcFixture(t testing.TB) (npcSource, *mapdata.Map) {
	t.Helper()
	snap, _ := formalWorld(t)
	raw, err := os.ReadFile(filepath.Join("npc", "testdata", "fixture.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	fx := doc.(map[string]any)
	rows := func(k string) []map[string]any {
		var out []map[string]any
		for _, r := range fx[k].([]any) {
			out = append(out, r.(map[string]any))
		}
		return out
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "maps", "w01", "map.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var lines bytes.Buffer
	for _, m := range rows("markers") {
		lines.WriteString("  - {id: " + m["id"].(string) + ", marker_type: NPC, x_m: " + itoa(m["x_m"]) + ", y_m: " +
			itoa(m["y_m"]) + ", radius_m: 1, enabled: true}\n")
	}
	src = bytes.Replace(src, []byte("markers:\n"), append([]byte("markers:\n"), lines.Bytes()...), 1)
	res, err := mapbake.Bake(src, mapbake.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	sc, err := mapdata.SceneOf(snap, "w01")
	if err != nil {
		t.Fatal(err)
	}
	m, err := mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: src})
	if err != nil {
		t.Fatal(err)
	}
	return npcSource{Snapshot: snap, rows: map[string][]map[string]any{"npc/npcs": rows("npcs"), "npc/shops": rows("shops")}}, m
}

func itoa(v any) string {
	n, _ := v.(int64)
	return strconv.FormatInt(n, 10)
}

// npcHarness is a world on the fixture map with an asset kernel.
func npcHarness(t *testing.T) (*harness, *kernelCalls) {
	t.Helper()
	src, w01 := npcFixture(t)
	rt, err := Assemble(src, Options{Maps: []MapInput{{Map: w01, ContentHash: "w01-npc"}}})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	k := &kernelCalls{}
	if h.s, err = NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: rt, Assets: k}); err != nil {
		t.Fatal(err)
	}
	return h, k
}

// P2-A17 地图加载时按 npc_definition 在规定站位刷出 NPC；角色进图时 NPC 在可见范围内，快照带 NPC 实体与外观；
// 对它打开服务拿到菜单。
func TestMapLoadSpawnsConfiguredNPCs(t *testing.T) {
	h, _ := npcHarness(t)
	res, err := h.join(9, "c-9")
	if err != nil {
		t.Fatal(err)
	}
	var merchant *pb.EntityAppearance
	for _, a := range res.Snapshot.GetVisible() {
		if a.GetNpcId() == "npc_fx_merchant" {
			merchant = a
		}
	}
	if merchant.GetRef().GetKind() != pb.EntityKind_ENTITY_KIND_NPC || merchant.GetMove().GetPosition().GetXMm() != 26_000 ||
		merchant.GetMove().GetPosition().GetYMm() != 25_000 || merchant.GetArtId() != "CHR_FXMERCHANT_BODY_SPRITE_V001" {
		t.Fatalf("merchant in the join snapshot: %v (visible %v)", merchant, res.Snapshot.GetVisible())
	}
	h.dl.take("c-9")
	err = h.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "o-1",
		Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: merchant.GetRef().GetEntityId()}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.steps(2)
	var menu *pb.NpcServiceMenu
	for _, f := range h.dl.take("c-9") {
		if m := f.GetNpcServiceMenu(); m != nil {
			menu = m
		}
	}
	if menu.GetNpcId() != "npc_fx_merchant" || len(menu.GetServices()) != 4 || !menu.GetServices()[0].GetOpen() {
		t.Fatalf("menu %v", menu)
	}
}

// P2-A17 资产命令经地图循环的前置检查：带本图仓库 NPC 的存入照常提交，npc_entity_id 为 0 按 1060 拒绝。
func TestWarehouseCommandNeedsTheNPCThroughTheLoop(t *testing.T) {
	h, k := npcHarness(t)
	if _, err := h.join(9, "c-9"); err != nil {
		t.Fatal(err)
	}
	var merchant entity.ID
	h.onLoop(9, func(zone.Tick) {
		for _, e := range h.s.instances[h.rt.spawnMap].sc.Entities().All() {
			if e.Kind == entity.NPC && e.Profile.NPCID == "npc_fx_merchant" {
				merchant = e.ID
			}
		}
	})
	send := func(req string, npcID entity.ID) {
		err := h.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: req,
			Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
				Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT, TargetIds: []string{"i-" + req},
				Body: &pb.AssetCommand_WarehouseDeposit{WarehouseDeposit: &pb.WarehouseDeposit{
					Warehouse: pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, NpcEntityId: uint64(npcID),
					Items: []*pb.ItemAmount{{ItemId: "i-" + req, Amount: 1}}}}}}}})
		if err != nil {
			t.Fatal(err)
		}
		h.steps(2)
	}
	send("remote", 0)
	send("near", merchant)
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.subs) != 2 || k.subs[0].Refused != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE || k.subs[1].Refused != 0 {
		t.Fatalf("kernel got %+v", k.subs)
	}
}
