package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Fixture routes from w01: one to a pad on this map, one to w02.
var (
	padHere = geom.Pt{X: 60_000, Y: 25_000}
	padFar  = geom.Pt{X: 7_000, Y: 9_000}
)

type teleRig struct {
	t      *testing.T
	sc     *scene.Scene
	fr     *frames
	k      *useKernel
	gate   *assets.Gate
	pl     *entity.Entity
	n      uint64
	exits  []scene.ExitRequest
	npcIDs map[string]entity.ID
}

// newTeleRig: the fixture NPCs, a player 1 m from the courier (transport
// service, 3 m, out of combat and alive), recall rules, a camp respawn
// point and the two fixture routes.
func newTeleRig(t *testing.T) *teleRig {
	t.Helper()
	return newTeleRigWith(t, nil)
}

// newTeleRigWith is newTeleRig with mut applied to the scene
// configuration.
func newTeleRigWith(t *testing.T, mut func(*scene.Config)) *teleRig {
	t.Helper()
	r := &teleRig{t: t, fr: &frames{}, k: &useKernel{}}
	g, err := assets.New(assets.Config{Kernel: r.k, Downlink: r.fr})
	if err != nil {
		t.Fatal(err)
	}
	r.gate = g
	camp := mapdata.Spot{ID: "camp", Center: geom.Pt{X: 20_000, Y: 20_000}, RadiusMM: 2000}
	cfg := scene.Config{MapID: "w01", Downlink: r.fr, Assets: g,
		NPCs: fixtureStands(), Session: &session.Rules{PVE: 5000, PVP: 10_000}, Recall: fixtureRecall(),
		AOI:  aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}},
		Sync: wsync.Config{MapID: "w01", TickHz: 20},
		Teleports: map[string]scene.Destination{
			"route_here": {Route: "route_here", Map: "w01", Arrival: padHere, Here: true, Runs: true},
			"route_far":  {Route: "route_far", Map: "w02", Arrival: padFar, Runs: true},
			"route_down": {Route: "route_down", Map: "w09", Arrival: padFar},
			"route_shut": {Route: "route_shut", Map: "w02", Arrival: padFar, Runs: true, Closed: true},
		},
		ExitTo: func(x scene.ExitRequest) { r.exits = append(r.exits, x) }}
	if mut != nil {
		mut(&cfg)
	}
	r.sc = newScene(t, respawnFlat{spots: []mapdata.Spot{camp}}, cfg)
	r.npcIDs = map[string]entity.ID{}
	for _, e := range r.sc.Entities().All() {
		if e.Kind == entity.NPC {
			r.npcIDs[e.Profile.NPCID] = e.ID
		}
	}
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: courierAt.X - 1000, Y: courierAt.Y}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	g.Track(9, "c9")
	r.tick()
	return r
}

func (r *teleRig) at() num.Millis { return num.Millis(50 * r.n) }

func (r *teleRig) tick(envs ...*pb.Envelope) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	for _, env := range envs {
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", ReceivedUnixMs: int64(tk.At), Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

func (r *teleRig) teleport(req, route string) {
	r.tick(&pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
		Body: &pb.AssetCommand_Teleport{Teleport: &pb.Teleport{DestinationId: route, ExpectedPrice: 50,
			CurrencyId: "spirit_stone", NpcEntityId: uint64(r.npcIDs["npc_fx_courier"])}}}}})
}

func (r *teleRig) answer(result pb.AssetResult, code pb.ErrorCode) {
	req, done := r.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: req.Command.GetOperation(),
		Result: result, ErrorCode: code, CommittedAtUnixMs: int64(r.at())}})
	r.tick()
}

func (r *teleRig) refused(req string, want pb.ErrorCode) {
	r.t.Helper()
	got, _ := r.k.last()
	if got.RequestID != req || got.Refused != want {
		r.t.Fatalf("%s: kernel got %s refused %v, want %v", req, got.RequestID, got.Refused, want)
	}
	if want != 0 && r.gate.PendingCount(9) != 0 {
		r.t.Fatalf("%s: marked pending", req)
	}
}

// P2-A15：传送的世界态前置检查：战斗中、读条中、死亡、交接中被拒，不发起扣费（交内核只记拒绝、不打
// 待处理标记）；目的地图不在本进程运行、路线不存在也在扣费前拒绝。
func TestTeleportWorldPrecheck(t *testing.T) {
	r := newTeleRig(t)
	r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()}
	r.teleport("combat", "route_here")
	r.refused("combat", pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT)
	r.pl.Combat.State = entity.CombatState{}

	r.tick(recallStart("rc"))
	if !r.pl.Channel.Active() {
		t.Fatal("recall did not start")
	}
	r.teleport("channel", "route_here")
	r.refused("channel", pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING)
	r.tick(recallCancel("esc"))

	r.pl.Handoff = true
	r.teleport("handoff", "route_here")
	r.refused("handoff", pb.ErrorCode_ERROR_CODE_WORLD_BUSY)
	r.pl.Handoff = false

	r.teleport("nowhere", "route_nope")
	r.refused("nowhere", pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	r.teleport("down", "route_down")
	r.refused("down", pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE)

	r.pl.Alive, r.pl.Life = false, entity.LifeRespawnable
	r.teleport("dead", "route_here")
	r.refused("dead", pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD)
}

// DEC-173 程鹤传送：目的地未开放的路线（npc/transport.open: false）在扣费前拒绝，回 TELEPORT_NOT_OPEN，
// 角色不动；开放的路线照常交内核。
func TestTeleportRefusesARouteNotOpen(t *testing.T) {
	r := newTeleRig(t)
	from := r.pl.Move.Pos()
	r.teleport("shut", "route_shut")
	r.refused("shut", pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_OPEN)
	if r.pl.Move.Pos() != from || len(r.exits) != 0 {
		t.Fatalf("a refused teleport moved the player: %v %+v", r.pl.Move.Pos(), r.exits)
	}
	r.teleport("far", "route_far")
	r.refused("far", 0)
}

// P2-A15：传送事务成功后落在目的地的指定落点（本图：服务器放置并发 TELEPORT 纠正）；事务失败时角色
// 不动。
func TestTeleportLandsOnlyAfterCommit(t *testing.T) {
	r := newTeleRig(t)
	from := r.pl.Move.Pos()
	r.teleport("t1", "route_here")
	r.refused("t1", 0)
	if r.pl.Move.Pos() != from {
		t.Fatal("moved before the transaction committed")
	}
	r.answer(pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT)
	if r.pl.Move.Pos() != from {
		t.Fatalf("a failed teleport moved the player to %v", r.pl.Move.Pos())
	}
	r.teleport("t2", "route_here")
	r.answer(pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if r.pl.Move.Pos() != padHere {
		t.Fatalf("committed teleport left the player at %v, want %v", r.pl.Move.Pos(), padHere)
	}
	if len(r.exits) != 0 {
		t.Fatalf("a teleport on the map handed off: %+v", r.exits)
	}
}

// P2-A15：去另一张图的传送：事务（扣费与位置同一事务，B 线）提交后交给跨图交接，原因 TELEPORT、
// 已提交位置（不再调位置事务），落点是路线的出生点。
func TestTeleportToAnotherMapHandsOff(t *testing.T) {
	r := newTeleRig(t)
	r.teleport("t1", "route_far")
	r.answer(pb.AssetResult_ASSET_RESULT_SUCCESS, 0)
	if len(r.exits) != 1 {
		t.Fatalf("handoffs %+v", r.exits)
	}
	x := r.exits[0]
	if x.Character != 9 || x.Exit.Destination != "w02" || x.Exit.Arrival != padFar ||
		x.Reason != pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT || !x.Committed {
		t.Fatalf("handoff %+v", x)
	}
	if !r.pl.Handoff {
		t.Fatal("no handoff mark")
	}
}

// P2-A17 待接⑥：读条中与交接中接到 NPC 服务的状态要求 NOT_CHANNELING、NOT_MAP_TRANSFER。
func TestNPCStateRequirementsSeeChannelAndHandoff(t *testing.T) {
	r := newTeleRig(t)
	r.sc.Place(r.pl, geom.Pt{X: merchantAt.X - 1000, Y: merchantAt.Y})
	r.tick(recallStart("rc"))
	open := func() pb.ErrorCode {
		r.tick(&pb.Envelope{RequestId: "open", Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{
			NpcEntityId: uint64(r.npcIDs["npc_fx_merchant"])}}})
		for _, f := range r.fr.take() {
			if m := f.GetNpcServiceMenu(); m != nil {
				return m.GetServices()[0].GetBlockCode()
			}
		}
		return 0
	}
	if code := open(); code != pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING {
		t.Errorf("warehouse while channeling: %v", code)
	}
	r.tick(recallCancel("esc"))
	r.pl.Handoff = true
	if code := open(); code != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Errorf("warehouse while handing off: %v", code)
	}
}
