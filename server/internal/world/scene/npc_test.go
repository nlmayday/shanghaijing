package scene_test

import (
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The fixture NPCs of these tests (values are test data, not configuration):
// a merchant at (26 m, 25 m) with a warehouse (5 m, every state
// requirement), a shop (2.5 m, alive), a buyback (5 m, alive) and a market
// (closed this phase); a courier at (40 m, 25 m) with a transport (3 m).
var (
	merchantAt = geom.Pt{X: 26_000, Y: 25_000}
	courierAt  = geom.Pt{X: 40_000, Y: 25_000}
)

func fixtureStands() []npc.Stand {
	all := []npc.Requirement{npc.OutOfCombat, npc.Alive, npc.NotChanneling, npc.NoOpenAssetTransaction, npc.NotMapTransfer}
	return []npc.Stand{
		{NPC: "npc_fx_merchant", Visual: "CHR_FXMERCHANT_BODY_SPRITE_V001", Pos: merchantAt, Services: []npc.Service{
			{ID: "svc_fx_warehouse", Type: npc.Warehouse, Distance: 5000, Requires: all, NameKey: "loc.wh", ErrorKey: "loc.wh.err"},
			{ID: "svc_fx_shop", Type: npc.Shop, Distance: 2500, Requires: []npc.Requirement{npc.Alive}},
			{ID: "svc_fx_buyback", Type: npc.Buyback, Distance: 5000, Requires: []npc.Requirement{npc.Alive}},
			{ID: "svc_fx_market", Type: npc.Market, Distance: 5000},
		}},
		{NPC: "npc_fx_courier", Visual: "CHR_FXCOURIER_BODY_SPRITE_V001", Pos: courierAt, FacingMdeg: 225_000, Services: []npc.Service{
			{ID: "svc_fx_transport", Type: npc.Transport, Distance: 3000, Requires: []npc.Requirement{npc.OutOfCombat, npc.Alive}},
		}},
	}
}

// requestKernel records every request the gate hands over.
type requestKernel struct {
	mu   sync.Mutex
	reqs []port.AssetRequest
}

func (k *requestKernel) SubmitAsset(req port.AssetRequest, _ func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.reqs = append(k.reqs, req)
	return nil
}

func (k *requestKernel) LoadAssetView(port.AssetRequest, func(port.AssetReply)) error { return nil }

func (k *requestKernel) last() port.AssetRequest {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.reqs[len(k.reqs)-1]
}

// npcRig is a scene with the fixture NPCs, a player, views, sync, combat
// windows and an asset gate.
type npcRig struct {
	t      *testing.T
	sc     *scene.Scene
	fr     *frames
	k      *requestKernel
	gate   *assets.Gate
	pl     *entity.Entity
	n      uint64
	npcIDs map[string]entity.ID
}

func newNPCRig(t *testing.T, at geom.Pt) *npcRig {
	t.Helper()
	r := &npcRig{t: t, fr: &frames{}, k: &requestKernel{}}
	g, err := assets.New(assets.Config{Kernel: r.k, Downlink: r.fr})
	if err != nil {
		t.Fatal(err)
	}
	r.gate = g
	r.sc = newScene(t, flat{}, scene.Config{MapID: "w01", Downlink: r.fr, Assets: g, NPCs: fixtureStands(),
		Session: &session.Rules{PVE: 5000, PVP: 10_000},
		AOI:     aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}},
		Sync:    wsync.Config{MapID: "w01", TickHz: 20}})
	r.npcIDs = map[string]entity.ID{}
	for _, e := range r.sc.Entities().All() {
		if e.Kind == entity.NPC {
			r.npcIDs[e.Profile.NPCID] = e.ID
		}
	}
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(at, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// tick runs one tick with the player's commands and returns its frames.
func (r *npcRig) tick(envs ...*pb.Envelope) []*pb.Envelope {
	r.n++
	tk := zone.Tick{Seq: r.n, At: num.Millis(50 * r.n)}
	for _, env := range envs {
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
	return r.fr.take()
}

// open sends NpcServiceOpen and returns the menu or the error code.
func (r *npcRig) open(id entity.ID) (*pb.NpcServiceMenu, pb.ErrorCode) {
	r.t.Helper()
	env := &pb.Envelope{RequestId: "open-1", Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: uint64(id)}}}
	for _, f := range r.tick(env) {
		if m := f.GetNpcServiceMenu(); m != nil {
			if f.GetRequestId() != "open-1" {
				r.t.Errorf("menu request_id %q", f.GetRequestId())
			}
			return m, 0
		}
		if e := f.GetError(); e != nil && f.GetRequestId() == "open-1" {
			return nil, e.GetCode()
		}
	}
	r.t.Fatal("no answer to NpcServiceOpen")
	return nil, 0
}

// P2-A17 NPC 在规定站位刷出：不移动、不可攻击、不进目标资格，不算怪物人口；进入可见范围的玩家收到 NPC
// 实体与外观（种类 NPC、npc_id、art_id）。
func TestNPCStandsStillVisibleAndNeverATarget(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000})
	if len(r.npcIDs) != 2 {
		t.Fatalf("NPC entities %v", r.npcIDs)
	}
	got := r.tick()
	if len(got) != 1 || got[0].GetWorldSnapshot() == nil {
		t.Fatalf("first frames %v", got)
	}
	var app *pb.EntityAppearance
	for _, a := range got[0].GetWorldSnapshot().GetVisible() {
		if a.GetRef().GetEntityId() == uint64(r.npcIDs["npc_fx_merchant"]) {
			app = a
		}
	}
	if app.GetRef().GetKind() != pb.EntityKind_ENTITY_KIND_NPC || app.GetNpcId() != "npc_fx_merchant" ||
		app.GetArtId() != "CHR_FXMERCHANT_BODY_SPRITE_V001" || app.GetLifeState() != pb.LifeState_LIFE_STATE_ALIVE ||
		app.GetMove().GetPosition().GetXMm() != 26_000 {
		t.Fatalf("merchant appearance %v", app)
	}
	for range 40 {
		r.tick()
	}
	m, _ := r.sc.Entities().Get(r.npcIDs["npc_fx_merchant"])
	if m.Move.Pos() != merchantAt || !m.Alive {
		t.Fatalf("merchant moved or died: %v alive %v", m.Move.Pos(), m.Alive)
	}
	if hit.Hostile(r.pl, m) || hit.Hostile(m, r.pl) {
		t.Error("an NPC is attackable or attacks")
	}
	mob := &entity.Entity{ID: 99, Kind: entity.Monster, Alive: true}
	if hit.Hostile(mob, m) || hit.Hostile(m, mob) {
		t.Error("monsters and NPCs are enemies")
	}
	if players, monsters := r.sc.Population(); players != 1 || monsters != 0 {
		t.Errorf("population %d players %d monsters", players, monsters)
	}
}

// P2-A17 打开服务：距离在服务的 distance 以内且满足状态要求时返回菜单；本阶段未开放的服务标“未开放”；
// 某项服务距离不够时该项标 1060；一项都够不着时回 1060；不是 NPC 回 WORLD_TARGET_NOT_FOUND。
func TestOpenServicesChecksDistanceAndPhase(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000}) // 2 m from the merchant
	menu, code := r.open(r.npcIDs["npc_fx_merchant"])
	if code != 0 || menu.GetNpcId() != "npc_fx_merchant" || menu.GetNpcEntityId() != uint64(r.npcIDs["npc_fx_merchant"]) {
		t.Fatalf("menu %v code %v", menu, code)
	}
	want := []struct {
		id     string
		typ    pb.NpcServiceType
		open   bool
		reason pb.NpcServiceClosedReason
	}{
		{"svc_fx_warehouse", pb.NpcServiceType_NPC_SERVICE_TYPE_WAREHOUSE, true, 0},
		{"svc_fx_shop", pb.NpcServiceType_NPC_SERVICE_TYPE_SHOP, true, 0},
		{"svc_fx_buyback", pb.NpcServiceType_NPC_SERVICE_TYPE_BUYBACK, true, 0},
		{"svc_fx_market", pb.NpcServiceType_NPC_SERVICE_TYPE_MARKET, false, pb.NpcServiceClosedReason_NPC_SERVICE_CLOSED_REASON_NOT_OPEN},
	}
	if len(menu.GetServices()) != len(want) {
		t.Fatalf("services %v", menu.GetServices())
	}
	for i, w := range want {
		s := menu.GetServices()[i]
		if s.GetServiceId() != w.id || s.GetType() != w.typ || s.GetOpen() != w.open || s.GetClosedReason() != w.reason {
			t.Errorf("service %d: %v", i, s)
		}
	}
	if s := menu.GetServices()[0]; s.GetNameKey() != "loc.wh" || s.GetErrorTextKey() != "loc.wh.err" {
		t.Errorf("text keys %v", s)
	}
	r.sc.Place(r.pl, geom.Pt{X: 23_000, Y: 25_000}) // 3 m: past the shop's 2.5 m
	menu, _ = r.open(r.npcIDs["npc_fx_merchant"])
	if s := menu.GetServices()[1]; s.GetOpen() || s.GetClosedReason() != pb.NpcServiceClosedReason_NPC_SERVICE_CLOSED_REASON_BLOCKED ||
		s.GetBlockCode() != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Errorf("shop at 3 m: %v", s)
	}
	if !menu.GetServices()[0].GetOpen() {
		t.Error("warehouse at 3 m closed")
	}
	r.sc.Place(r.pl, geom.Pt{X: 20_000, Y: 25_000}) // 6 m: out of every service
	if _, code := r.open(r.npcIDs["npc_fx_merchant"]); code != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Errorf("6 m: %v", code)
	}
	if _, code := r.open(r.pl.ID); code != pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND {
		t.Errorf("a player as NPC: %v", code)
	}
	if _, code := r.open(404); code != pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND {
		t.Errorf("no entity: %v", code)
	}
}

// ISS-373：每个服务条目带上配置的服务距离（毫米），开着和关着的条目都带，客户端据此在角色走远时关窗。
func TestOpenServicesCarryTheirDistance(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000}) // 2 m from the merchant
	menu, code := r.open(r.npcIDs["npc_fx_merchant"])
	if code != 0 {
		t.Fatalf("open: %v", code)
	}
	want := map[string]uint32{"svc_fx_warehouse": 5000, "svc_fx_shop": 2500, "svc_fx_buyback": 5000, "svc_fx_market": 5000}
	for _, s := range menu.GetServices() {
		if got, w := s.GetDistanceMm(), want[s.GetServiceId()]; got != w {
			t.Errorf("%s distance_mm %d, want %d", s.GetServiceId(), got, w)
		}
	}
	r.sc.Place(r.pl, geom.Pt{X: 23_000, Y: 25_000}) // 3 m: the shop is out of reach but still reports its distance
	menu, _ = r.open(r.npcIDs["npc_fx_merchant"])
	if s := menu.GetServices()[1]; s.GetOpen() || s.GetDistanceMm() != 2500 {
		t.Errorf("out-of-reach shop: %v", s)
	}
}

// P2-A17 状态要求：战斗中、死亡、有未完成的资产事务时，要求该状态的服务标出挡住它的错误码；
// 在距离内的已开放服务全部被挡住时回该错误码。
func TestOpenServicesChecksStateRequirements(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000})
	r.tick()
	r.pl.Combat.State = entity.CombatState{Active: true, Since: 50, Last: 50}
	menu, code := r.open(r.npcIDs["npc_fx_merchant"])
	if code != 0 {
		t.Fatalf("in combat: %v", code)
	}
	if s := menu.GetServices()[0]; s.GetOpen() || s.GetBlockCode() != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		t.Errorf("warehouse in combat: %v", s)
	}
	if !menu.GetServices()[1].GetOpen() {
		t.Error("the shop needs no out-of-combat state")
	}
	r.sc.Place(r.pl, geom.Pt{X: 38_000, Y: 25_000})
	if _, code := r.open(r.npcIDs["npc_fx_courier"]); code != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		t.Errorf("transport in combat: %v", code)
	}
	r.pl.Combat.State = entity.CombatState{}
	r.sc.Place(r.pl, geom.Pt{X: 24_000, Y: 25_000})
	r.tick(depositCmd("busy-1", 0, r.npcIDs["npc_fx_merchant"]))
	if r.gate.PendingCount(9) != 1 {
		t.Fatalf("pending %d", r.gate.PendingCount(9))
	}
	menu, _ = r.open(r.npcIDs["npc_fx_merchant"])
	if s := menu.GetServices()[0]; s.GetOpen() || s.GetBlockCode() != pb.ErrorCode_ERROR_CODE_ASSET_PENDING {
		t.Errorf("warehouse with a transaction open: %v", s)
	}
	r.pl.Alive, r.pl.Life = false, entity.LifeRespawnable
	if _, code := r.open(r.npcIDs["npc_fx_merchant"]); code != pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD {
		t.Errorf("dead: %v", code)
	}
}

func depositCmd(req string, _ int, npcID entity.ID) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_WAREHOUSE_DEPOSIT, TargetIds: []string{"it-" + req},
		Body: &pb.AssetCommand_WarehouseDeposit{WarehouseDeposit: &pb.WarehouseDeposit{
			Warehouse: pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, NpcEntityId: uint64(npcID),
			Items: []*pb.ItemAmount{{ItemId: "it-" + req, Amount: 1}}}}}}}
}

// P2-A17 需要 NPC 的资产命令在前置检查里校验 npc_entity_id：本图里提供该类服务的 NPC 且在距离内才提交；
// 为 0、不存在、不是 NPC、服务不符、距离不够一律按 1060 拒绝，不打待处理标记（不做远程存取）。
func TestAssetCommandsNeedTheirNPCInRange(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 23_000, Y: 25_000}) // 3 m from the merchant
	r.tick()
	merchant := r.npcIDs["npc_fx_merchant"]
	refused := map[string]*pb.Envelope{
		"zero":        depositCmd("zero", 0, 0),
		"missing":     depositCmd("missing", 0, 404),
		"not an NPC":  depositCmd("player", 0, r.pl.ID),
		"wrong kind":  teleportCmd("tp", merchant),
		"too far":     buyCmd("buy-far", merchant), // the shop reaches 2.5 m
		"other's NPC": depositCmd("courier", 0, r.npcIDs["npc_fx_courier"]),
	}
	for name, env := range refused {
		r.tick(env)
		req := r.k.last()
		if req.RequestID != env.GetRequestId() || req.Refused != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
			t.Errorf("%s: kernel got %+v", name, req)
		}
		if r.gate.PendingCount(9) != 0 {
			t.Fatalf("%s: marked pending", name)
		}
	}
	r.tick(depositCmd("ok", 0, merchant))
	if req := r.k.last(); req.RequestID != "ok" || req.Refused != 0 || r.gate.PendingCount(9) != 1 {
		t.Errorf("warehouse at 3 m: %+v pending %d", req, r.gate.PendingCount(9))
	}
	r.sc.Place(r.pl, geom.Pt{X: 24_000, Y: 25_000})
	r.tick(buyCmd("buy-near", merchant))
	if req := r.k.last(); req.RequestID != "buy-near" || req.Refused != 0 {
		t.Errorf("shop at 2 m: %+v", req)
	}
	move := &pb.Envelope{RequestId: "mv", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "mv",
		Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"x"},
		Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{ItemId: "x"}}}}}
	r.tick(move)
	if req := r.k.last(); req.RequestID != "mv" || req.Refused != 0 {
		t.Errorf("a command without an NPC: %+v", req)
	}
}

// ISS-306⑤：命令交给内核时带上它所指 NPC 的配置 npc_id（业务埋点填它）；不指 NPC 的命令为空。
func TestAssetCommandsCarryTheNPCsConfigID(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000})
	r.tick()
	merchant := r.npcIDs["npc_fx_merchant"]
	r.tick(buyCmd("buy-near", merchant))
	if req := r.k.last(); req.RequestID != "buy-near" || req.Refused != 0 || req.NPC != "npc_fx_merchant" {
		t.Errorf("shop purchase: %+v", req)
	}
	move := &pb.Envelope{RequestId: "mv", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "mv",
		Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"x"},
		Body: &pb.AssetCommand_ItemMove{ItemMove: &pb.ItemMove{ItemId: "x"}}}}}
	r.tick(move)
	if req := r.k.last(); req.RequestID != "mv" || req.NPC != "" {
		t.Errorf("a command without an NPC: %+v", req)
	}
}

// P2-A17 裁决③（总指挥 2026-12-08）：资产命令也套用该服务的 state_requirements，被挡时回该状态的错误码、
// 不打待处理标记（战斗中不能存取仓库，15§7；死亡不能买）；NO_OPEN_ASSET_TRANSACTION 只用于打开服务，
// 同一 NPC 处在途时的第二笔命令照常受理（命令之间靠待处理标记串行）。
func TestAssetCommandsMeetTheServicesStateRequirements(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000})
	r.tick()
	merchant := r.npcIDs["npc_fx_merchant"]
	r.pl.Combat.State = entity.CombatState{Active: true, Since: 50, Last: 50}
	r.tick(depositCmd("fight", 0, merchant))
	if req := r.k.last(); req.RequestID != "fight" || req.Refused != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT || r.gate.PendingCount(9) != 0 {
		t.Fatalf("deposit in combat: %+v pending %d", req, r.gate.PendingCount(9))
	}
	r.tick(buyCmd("fight-buy", merchant)) // the shop asks only ALIVE
	if req := r.k.last(); req.RequestID != "fight-buy" || req.Refused != 0 {
		t.Fatalf("purchase in combat: %+v", req)
	}
	r.pl.Combat.State = entity.CombatState{}
	r.tick(depositCmd("first", 0, merchant))
	r.tick(depositCmd("second", 0, merchant))
	if req := r.k.last(); req.RequestID != "second" || req.Refused != 0 || r.gate.PendingCount(9) != 3 {
		t.Fatalf("second deposit while one is in flight: %+v pending %d", req, r.gate.PendingCount(9))
	}
	r.pl.Alive, r.pl.Life = false, entity.LifeRespawnable
	r.tick(buyCmd("dead-buy", merchant))
	if req := r.k.last(); req.RequestID != "dead-buy" || req.Refused != pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD || r.gate.PendingCount(9) != 3 {
		t.Fatalf("purchase while dead: %+v pending %d", req, r.gate.PendingCount(9))
	}
}

// P2-B10 他方请求①：SHOP_BUY 的 shop_id 必须是 npc_entity_id 那名 NPC 在距离内的某个 SHOP 服务；站在
// 本店商人旁提交别家商店的 shop_id（远程购买）按 1060 拒绝、不打待处理标记；本店的 shop_id 照常提交。
// 撤销（ShopBuyUndo）不带 shop_id，只查 SHOP 服务与距离。
func TestShopBuyNeedsTheNPCsOwnShop(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000}) // 2 m from the merchant
	r.tick()
	merchant := r.npcIDs["npc_fx_merchant"]
	for _, other := range []string{"svc_kunlun_shop", "svc_fx_buyback", "svc_fx_transport", ""} {
		env := shopBuyCmd("other-"+other, other, merchant)
		r.tick(env)
		req := r.k.last()
		if req.RequestID != env.GetRequestId() || req.Refused != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
			t.Errorf("shop_id %q at the merchant: kernel got %+v", other, req)
		}
		if r.gate.PendingCount(9) != 0 {
			t.Fatalf("shop_id %q: marked pending", other)
		}
	}
	r.tick(shopBuyCmd("own", "svc_fx_shop", merchant))
	if req := r.k.last(); req.RequestID != "own" || req.Refused != 0 || r.gate.PendingCount(9) != 1 {
		t.Fatalf("own shop: %+v pending %d", req, r.gate.PendingCount(9))
	}
	undo := &pb.Envelope{RequestId: "undo", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "undo",
		Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY_UNDO,
		Body:      &pb.AssetCommand_ShopBuyUndo{ShopBuyUndo: &pb.ShopBuyUndo{NpcEntityId: uint64(merchant)}}}}}
	r.tick(undo)
	if req := r.k.last(); req.RequestID != "undo" || req.Refused != 0 {
		t.Fatalf("undo at the merchant: %+v", req)
	}
}

func shopBuyCmd(req, shopID string, npcID entity.ID) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY,
		Body: &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{ShopId: shopID, OfferId: "o", Quantity: 1,
			NpcEntityId: uint64(npcID)}}}}}
}

func teleportCmd(req string, npcID entity.ID) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
		Body:      &pb.AssetCommand_Teleport{Teleport: &pb.Teleport{DestinationId: "d", NpcEntityId: uint64(npcID)}}}}}
}

func buyCmd(req string, npcID entity.ID) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUY,
		Body: &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{ShopId: "svc_fx_shop", OfferId: "o", Quantity: 1,
			NpcEntityId: uint64(npcID)}}}}}
}

// NPC 出生时按站位朝向摆好（DEC-173 w01 v3：facing_deg → 毫度），没有朝向的朝东。
func TestNPCSpawnsFacingItsStand(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000})
	c, _ := r.sc.Entities().Get(r.npcIDs["npc_fx_courier"])
	m, _ := r.sc.Entities().Get(r.npcIDs["npc_fx_merchant"])
	if c.Move.Facing() != 225_000 || m.Move.Facing() != 0 {
		t.Fatalf("courier facing %d, merchant %d, want 225000, 0", c.Move.Facing(), m.Move.Facing())
	}
}
