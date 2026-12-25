package world

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
)

// 开发机 6b51d41e 试玩报告（2026-12-17）：山海城东南门 gate_sh_qh 走进去后切到青丘外围，客户端显示的
// 位置仍是门口坐标 (149.65, 20.35)，应为 portal_sh_qh 的落点（原为 spawn_qh，ISS-313 后是西北驿路口内的 qh_arr_sh）。用仓库的正式地图与配置
// 逐个走六个区域出口，断言落点在服务端实体、MAP_CHANGE 快照的 self.position 和存档三处都是
// 出口配置的 arrival_point_id。

type gateCase struct {
	portal, gate, arrival string
	from, to              port.MapID
}

var formalGates = []gateCase{
	{"portal_sh_qh", "gate_sh_qh", "qh_arr_sh", "town01", "w01"},
	{"portal_qh_city", "gate_qh_city", "town_arr_qh", "w01", "town01"},
	{"portal_qh_bs", "gate_qh_bs", "bs_arr_qh", "w01", "w02"},
	{"portal_bs_qh", "gate_bs_qh", "qh_arr_bs", "w02", "w01"},
	{"portal_bs_city", "gate_bs_city", "town_arr_bs", "w02", "town01"},
	{"portal_sh_bs", "gate_sh_bs", "bs_arr_city", "town01", "w02"},
	{"portal_cy_city", "gate_cy_city", "town_arr_cy", "w03", "town01"},
	{"portal_sh_cy", "gate_sh_cy", "cy_arr_city", "town01", "w03"},
}

// regionHarness runs w01, w02 and town01 from the repository with
// character 9 joined on from at start.
func regionHarness(t *testing.T, from port.MapID, start geom.Pt) *handoffRig {
	t.Helper()
	rt, _ := regionRuntime(t)
	r := &handoffRig{reloc: &fakeRelocator{}, kernel: &heldKernel{}}
	r.harness = &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	var err error
	r.s, err = NewService(Deps{Clock: r.clk, Downlink: r.dl, Store: r.store, Telemetry: r.ev, Runtime: rt,
		Assets: r.kernel, Relocator: r.reloc})
	if err != nil {
		t.Fatal(err)
	}
	r.store.rows[9] = port.CharacterState{Character: 9, Map: from, PosXMM: int32(start.X), PosYMM: int32(start.Y),
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(9, "c-9"); err != nil {
		t.Fatal(err)
	}
	r.dl.take("c-9")
	return r
}

// send delivers env from character 9 on its current connection.
func (r *handoffRig) send(env *pb.Envelope) {
	r.t.Helper()
	if err := r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: env}); err != nil {
		r.t.Fatal(err)
	}
}

// resend delivers env like a client's timed resend: a refusal while the
// character is between maps is dropped, as the gateway drops it.
func (r *handoffRig) resend(env *pb.Envelope) {
	_ = r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: env})
}

// mapChangeSelf is the own position in the first MAP_CHANGE snapshot of
// list.
func mapChangeSelf(list []*pb.Envelope) (*pb.WorldSnapshot, bool) {
	for _, env := range list {
		if s := env.GetWorldSnapshot(); s != nil && s.GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE {
			return s, true
		}
	}
	return nil, false
}

func TestFormalGatesLandAtTheArrivalPoint(t *testing.T) {
	_, maps := regionRuntime(t)
	for _, c := range formalGates {
		t.Run(c.portal, func(t *testing.T) {
			src, dst := maps[string(c.from)], maps[string(c.to)]
			gate, ok := src.Marker(c.gate)
			if !ok {
				t.Fatalf("%s has no %s", c.from, c.gate)
			}
			want, ok := dst.SpawnPoint(c.arrival)
			if !ok {
				t.Fatalf("%s has no %s", c.to, c.arrival)
			}
			// Start on the source map's first spawn point, then walk into the gate.
			r := regionHarness(t, c.from, src.SpawnPoints()[0].Center)
			r.placeAt(c.from, 9, gate.Center)
			if !r.waitMap(9, c.to, 400) {
				t.Fatalf("still on %s", r.mapOf(9))
			}
			r.settle(5)
			e, ok := r.playerOn(c.to, 9)
			if !ok || e.Move.Pos() != want.Center {
				t.Errorf("entity at %v (%v), want %s %v (gate %v)", e.Move.Pos(), ok, c.arrival, want.Center, gate.Center)
			}
			snap, ok := mapChangeSelf(r.dl.take("c-9"))
			if !ok {
				t.Fatal("no MAP_CHANGE snapshot")
			}
			p := snap.GetSelf().GetPosition()
			if snap.GetMapId() != string(c.to) || int64(p.GetXMm()) != want.Center.X || int64(p.GetYMm()) != want.Center.Y {
				t.Errorf("MAP_CHANGE snapshot map %s self at (%d,%d), want %s %v", snap.GetMapId(), p.GetXMm(), p.GetYMm(), c.to, want.Center)
			}
			st, ok := r.store.row(9)
			if !ok || st.Map != c.to || int64(st.PosXMM) != want.Center.X || int64(st.PosYMM) != want.Center.Y {
				t.Errorf("saved %s (%d,%d), want %s %v", st.Map, st.PosXMM, st.PosYMM, c.to, want.Center)
			}
			// The landing is outside every gate circle of the destination:
			// standing there for a second does not cross back.
			r.settle(20)
			if m := r.mapOf(9); m != c.to {
				t.Errorf("1 s after landing at %s the character is on %s, want %s", c.arrival, m, c.to)
			}
			calls := r.reloc.list()
			if len(calls) != 1 || calls[0].PortalID != c.portal || int64(calls[0].PosXMM) != want.Center.X || int64(calls[0].PosYMM) != want.Center.Y {
				t.Errorf("position transactions %+v", calls)
			}
		})
	}
}

// pathIntent is a click-to-move (re)send: the remaining path and the
// client's predicted position.
func pathIntent(seq uint32, at geom.Pt, wps ...geom.Pt) *pb.Envelope {
	list := make([]*pb.Vec2, 0, len(wps))
	for _, w := range wps {
		list = append(list, &pb.Vec2{XMm: int32(w.X), YMm: int32(w.Y)})
	}
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: seq,
		Mode: &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: list}}, ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

// 开发机复现（2026-12-17）：山海城里点地走向东南门 gate_sh_qh，客户端每 ~200 ms 重发剩余路径。
// 过门后旧的世界会话要等新图烘焙载完才换掉，这段时间里它照旧用山海城坐标重发路径与 reported_position；
// 这些意图到了青丘外围的新实体上不能执行，否则服务端会沿山海城的路点在 w01 上把角色走到
// (149.65, 20.35) 并存档（实测重登就在那里）。
func TestStaleClickToMoveAfterGateDoesNotWalkOnTheNewMap(t *testing.T) {
	_, maps := regionRuntime(t)
	town, w01 := maps["town01"], maps["w01"]
	start, _ := town.SpawnPoint("town_arr_qh")
	land, _ := w01.SpawnPoint("qh_arr_sh")
	end := geom.Pt{X: 149_650, Y: 20_350}
	r := regionHarness(t, "town01", start.Center)
	var seq uint32
	at := start.Center
	for i := 0; i < 400 && r.mapOf(9) != "w01"; i++ {
		if i%4 == 0 {
			seq++
			r.resend(pathIntent(seq, at, end))
		}
		r.step()
		time.Sleep(time.Millisecond)
		if e, ok := r.playerOn("town01", 9); ok {
			at = e.Move.Pos()
		}
	}
	if !r.waitMap(9, "w01", 400) {
		t.Fatalf("never crossed; on %s at %v", r.mapOf(9), at)
	}
	// The old session keeps resending for 2 s before the rebuild replaces it.
	for i := 0; i < 40; i++ {
		if i%4 == 0 {
			seq++
			r.resend(pathIntent(seq, at, end))
		}
		r.step()
	}
	r.settle(400) // 20 s
	e, _ := r.playerOn("w01", 9)
	if e.Move.Pos() != land.Center {
		t.Errorf("on w01 at %v after the old session's resends, want the arrival %v", e.Move.Pos(), land.Center)
	}
	if _, err := r.leave(9, "c-9", port.LeaveLogout); err != nil {
		t.Fatal(err)
	}
	st, _ := r.store.row(9)
	if st.Map != "w01" || int64(st.PosXMM) != land.Center.X || int64(st.PosYMM) != land.Center.Y {
		t.Errorf("saved %s (%d,%d), want w01 %v", st.Map, st.PosXMM, st.PosYMM, land.Center)
	}
	res, err := r.join(9, "c-10")
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Snapshot.GetSelf().GetPosition(); int64(p.GetXMm()) != land.Center.X || int64(p.GetYMm()) != land.Center.Y {
		t.Errorf("re-login at (%d,%d), want %v", p.GetXMm(), p.GetYMm(), land.Center)
	}
}

// The rebuilt session claims from the MAP_CHANGE snapshot's position: its
// intents move the character as usual, after stale ones and with a
// numbering that may restart.
func TestNewSessionWalksAfterTheGate(t *testing.T) {
	_, maps := regionRuntime(t)
	town, w01 := maps["town01"], maps["w01"]
	gate, _ := town.Marker("gate_sh_qh")
	land, _ := w01.SpawnPoint("qh_arr_sh")
	r := regionHarness(t, "town01", town.SpawnPoints()[0].Center)
	r.placeAt("town01", 9, gate.Center)
	if !r.waitMap(9, "w01", 400) {
		t.Fatal("never crossed")
	}
	r.send(pathIntent(900, gate.Center, geom.Pt{X: 149_650, Y: 20_350})) // stale, from the old map
	r.steps(4)
	to := geom.Pt{X: land.Center.X + 3_000, Y: land.Center.Y}
	r.send(pathIntent(1, land.Center, to))
	r.settle(60)
	if e, _ := r.playerOn("w01", 9); e.Move.Pos() != to {
		t.Errorf("new session's walk ended at %v, want %v", e.Move.Pos(), to)
	}
}

// 开发机 2026-12-17：p1-jia 被旧会话的点地意图带到山海城 (102.002, 28.802)——阻挡 blk_sh_2 上沿
// (88,26)-(108,30) 上——并存档；重登落在那里，60 秒 WASD 一步都走不动。存档点在阻挡边上时，
// 登录要么让角色能走开，要么换到最近的复活点，不能把人冻在原地。
func TestLoginOnABlockerEdgeCanWalkAway(t *testing.T) {
	saved := geom.Pt{X: 102_002, Y: 28_802}
	for _, angle := range []uint32{0, 90_000, 180_000, 270_000} {
		r := regionHarness(t, "town01", saved)
		e, _ := r.playerOn("town01", 9)
		from := e.Move.Pos()
		r.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: 1,
			Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: angle}},
			ReportedPosition: &pb.Vec2{XMm: int32(from.X), YMm: int32(from.Y)}}}})
		r.steps(20)
		e, _ = r.playerOn("town01", 9)
		t.Logf("angle %d: joined at %v, after 1 s at %v", angle, from, e.Move.Pos())
		if angle == 90_000 && e.Move.Pos() == from { // away from the blocker (north, +y) must move
			t.Errorf("joined at %v (saved %v): walking north for 1 s left it at %v", from, saved, e.Move.Pos())
		}
	}
}

// patchedSource is the repository configuration with one column of one
// row replaced.
type patchedSource struct {
	*gamedata.Snapshot
	table, key, id, col string
	val                 any
}

func (s patchedSource) ActiveRows(table string) []map[string]any {
	rows := s.Snapshot.ActiveRows(table)
	if table != s.table {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if r[s.key] == s.id {
			c := maps.Clone(r)
			c[s.col] = s.val
			r = c
		}
		out = append(out, r)
	}
	return out
}

// 前端加固请求（2026-12-17）：目的地图的落点解析不出来时绝不沿用源坐标。出口与传送路线的落点在装配时
// 解析，落点不存在则装配失败（配置不能上线），运行时不会出现“有目的地图、没有落点”的出口。
func TestUnresolvedArrivalPointFailsAssembly(t *testing.T) {
	snap, _ := formalWorld(t)
	regions := formalRegionMaps(t)
	var in []MapInput
	for _, id := range []string{"w01", "w02", "town01"} {
		in = append(in, MapInput{Map: regions[id], ContentHash: id + "-hash"})
	}
	for _, p := range []patchedSource{
		{table: portalsTable, key: "portal_id", id: "portal_sh_qh", col: "arrival_point_id", val: "no_such_point"},
		{table: travel.RoutesTable, key: "id", id: "route_city_qh", col: "spawn_id", val: "no_such_point"},
	} {
		p.Snapshot = snap
		if _, err := Assemble(p, Options{Maps: in}); err == nil || !strings.Contains(err.Error(), "no_such_point") {
			t.Errorf("%s %s with an unknown arrival: assembly error %v, want one naming the point", p.table, p.id, err)
		}
	}
}
