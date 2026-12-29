package world

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A14 test fixture (testdata/handoff): test_city stands in for 山海城
// and test_marsh for 黑水泽 until P2-D05 delivers the formal maps.
const (
	cityMap  port.MapID = "test_city"
	marshMap port.MapID = "test_marsh"
)

var (
	cityArrival  = geom.Pt{X: 30_000, Y: 20_000}
	marshArrival = geom.Pt{X: 8_000, Y: 50_000}
	cityGate     = geom.Pt{X: 36_000, Y: 20_000}
	marshGate    = geom.Pt{X: 3_000, Y: 56_000}
	voidGate     = geom.Pt{X: 55_000, Y: 5_000}
)

// fixtureSource is the repository configuration with extra rows on top.
type fixtureSource struct {
	*gamedata.Snapshot
	extra map[string][]map[string]any
}

func (s fixtureSource) ActiveRows(table string) []map[string]any {
	base := s.Snapshot.ActiveRows(table)
	if x, ok := s.extra[table]; ok {
		return append(append([]map[string]any(nil), base...), x...)
	}
	return base
}

func handoffFixture(t testing.TB) (fixtureSource, []MapInput) {
	t.Helper()
	snap, w01 := formalWorld(t)
	raw, err := os.ReadFile(filepath.Join("testdata", "handoff", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	src := fixtureSource{Snapshot: snap, extra: map[string][]map[string]any{}}
	for table, rows := range doc.(map[string]any) {
		for _, r := range rows.([]any) {
			src.extra[table] = append(src.extra[table], r.(map[string]any))
		}
	}
	maps := []MapInput{{Map: w01, ContentHash: "w01-hash"}}
	for _, id := range []port.MapID{cityMap, marshMap} {
		yml, err := os.ReadFile(filepath.Join("testdata", "handoff", string(id)+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		res, err := mapbake.Bake(yml, mapbake.Rules{})
		if err != nil {
			t.Fatal(err)
		}
		sc, err := mapdata.SceneOf(src, string(id))
		if err != nil {
			t.Fatal(err)
		}
		m, err := mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: yml})
		if err != nil {
			t.Fatal(err)
		}
		maps = append(maps, MapInput{Map: m, ContentHash: string(id) + "-hash"})
	}
	return src, maps
}

// fakeRelocator is the B line's position transaction (P2-S04): it records
// each relocation and the maps each character has reached.
type fakeRelocator struct {
	mu      sync.Mutex
	calls   []port.Relocation
	reached map[port.CharacterID]map[port.MapID]bool
	fail    error
	// hook runs on each relocation before it answers (on the handoff
	// goroutine); failWhen refuses the relocations it returns an error for.
	hook     func(port.Relocation)
	failWhen func(port.Relocation) error
}

func (f *fakeRelocator) Relocate(_ context.Context, r port.Relocation) (port.RelocationResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r)
	if f.hook != nil {
		f.hook(r)
	}
	if f.fail != nil {
		return port.RelocationResult{}, f.fail
	}
	if f.failWhen != nil {
		if err := f.failWhen(r); err != nil {
			return port.RelocationResult{}, err
		}
	}
	if f.reached == nil {
		f.reached = map[port.CharacterID]map[port.MapID]bool{}
	}
	if f.reached[r.Character] == nil {
		f.reached[r.Character] = map[port.MapID]bool{}
	}
	first := !f.reached[r.Character][r.To]
	f.reached[r.Character][r.To] = true
	return port.RelocationResult{FirstArrival: first}, nil
}

func (f *fakeRelocator) list() []port.Relocation {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]port.Relocation(nil), f.calls...)
}

// heldKernel is an asset kernel that keeps every command pending until the
// test releases it; views are counted.
type heldKernel struct {
	mu    sync.Mutex
	held  []func(port.AssetReply)
	reqs  []port.AssetRequest
	views []port.AssetRequest
}

func (k *heldKernel) SubmitAsset(req port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.reqs, k.held = append(k.reqs, req), append(k.held, done)
	return nil
}

func (k *heldKernel) LoadAssetView(req port.AssetRequest, _ func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.views = append(k.views, req)
	return nil
}

func (k *heldKernel) release() {
	k.mu.Lock()
	held, reqs := k.held, k.reqs
	k.held, k.reqs = nil, nil
	k.mu.Unlock()
	for i, done := range held {
		done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: reqs[i].RequestID,
			Result: pb.AssetResult_ASSET_RESULT_SUCCESS}})
	}
}

func (k *heldKernel) viewCount() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.views)
}

type handoffRig struct {
	*harness
	reloc  *fakeRelocator
	kernel *heldKernel
}

// handoffHarness runs w01, test_city and test_marsh; character 9 starts in
// test_city at its arrival point.
func handoffHarness(t *testing.T) *handoffRig {
	t.Helper()
	return handoffHarnessWith(t, Options{}, nil)
}

// handoffHarnessWith is handoffHarness assembled with opt (its Maps are the
// fixture's) after patch edited the fixture rows (nil: none).
func handoffHarnessWith(t *testing.T, opt Options, patch func(fixtureSource)) *handoffRig {
	t.Helper()
	return handoffHarnessDeps(t, opt, patch, nil)
}

// groundHarness is handoffHarness with f as the ground drop port, wired
// before any loop runs (a loop asks for its live drops on its first tick).
func groundHarness(t *testing.T, f *fakeGround) *handoffRig {
	t.Helper()
	return handoffHarnessDeps(t, Options{}, nil, func(d *Deps) { d.Ground = f })
}

// handoffHarnessDeps is handoffHarnessWith whose service dependencies dep
// edits (nil: none) before the service is made.
func handoffHarnessDeps(t *testing.T, opt Options, patch func(fixtureSource), dep func(*Deps)) *handoffRig {
	t.Helper()
	src, maps := handoffFixture(t)
	if patch != nil {
		patch(src)
	}
	opt.Maps = maps
	rt, err := Assemble(src, opt)
	if err != nil {
		t.Fatal(err)
	}
	r := &handoffRig{reloc: &fakeRelocator{}, kernel: &heldKernel{}}
	r.harness = &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{}, rt: rt}
	deps := Deps{Clock: r.clk, Downlink: r.dl, Store: r.store, Telemetry: r.ev, Runtime: rt,
		Assets: r.kernel, Relocator: r.reloc}
	if dep != nil {
		dep(&deps)
	}
	r.s, err = NewService(deps)
	if err != nil {
		t.Fatal(err)
	}
	r.store.rows[9] = port.CharacterState{Character: 9, Map: cityMap, PosXMM: int32(cityArrival.X), PosYMM: int32(cityArrival.Y),
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(9, "c-9"); err != nil {
		t.Fatal(err)
	}
	r.dl.take("c-9")
	return r
}

// mapOf is the map character c is in ("" in none).
func (h *harness) mapOf(c port.CharacterID) port.MapID {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	if p, ok := h.s.present[c]; ok && p.in != nil {
		return p.in.mapID
	}
	return ""
}

// onMap runs fn on map m's loop and waits for it.
func (h *harness) onMap(m port.MapID, fn func(zone.Tick, *scene.Scene)) {
	h.t.Helper()
	in := h.s.instances[m]
	done := make(chan struct{})
	if err := in.z.Exec(func(t zone.Tick) { fn(t, in.sc); close(done) }); err != nil {
		h.t.Fatal(err)
	}
	for {
		select {
		case <-done:
			return
		default:
			h.step()
		}
	}
}

// playerOn reads character c's entity on map m (a copy; ok false when
// absent).
func (h *harness) playerOn(m port.MapID, c port.CharacterID) (entity.Entity, bool) {
	var e entity.Entity
	var ok bool
	h.onMap(m, func(_ zone.Tick, sc *scene.Scene) {
		var p *entity.Entity
		if p, ok = sc.Entities().ByCharacter(c); ok {
			e = *p
		}
	})
	return e, ok
}

// placeAt puts character c at p on map m (server placement).
func (h *harness) placeAt(m port.MapID, c port.CharacterID, p geom.Pt) {
	h.onMap(m, func(_ zone.Tick, sc *scene.Scene) {
		if e, ok := sc.Entities().ByCharacter(c); ok {
			sc.Place(e, p)
		}
	})
}

// waitMap steps until c is on map want, at most n steps.
func (h *harness) waitMap(c port.CharacterID, want port.MapID, n int) bool {
	for range n {
		if h.mapOf(c) == want {
			return true
		}
		h.step()
		time.Sleep(time.Millisecond)
	}
	return h.mapOf(c) == want
}

// settle steps n times, giving handoff goroutines time to run.
func (h *harness) settle(n int) {
	for range n {
		h.step()
		time.Sleep(time.Millisecond)
	}
}

func errorCodes(list []*pb.Envelope) []pb.ErrorCode {
	var out []pb.ErrorCode
	for _, env := range list {
		if e := env.GetError(); e != nil {
			out = append(out, e.GetCode())
		}
	}
	return out
}

// 三张地图各一个循环，互不共享内存：each map is its own instance with its own
// zone loop, scene and entity table.
func TestEveryMapRunsItsOwnLoop(t *testing.T) {
	r := handoffHarness(t)
	if got := len(r.s.LoopMetrics()); got != 3 {
		t.Fatalf("%d loops, want 3", got)
	}
	seen := map[*zone.Zone]bool{}
	tables := map[*entity.Table]bool{}
	for id, in := range r.s.instances {
		if seen[in.z] || tables[in.sc.Entities()] {
			t.Fatalf("map %s shares a loop or an entity table", id)
		}
		seen[in.z], tables[in.sc.Entities()] = true, true
	}
	if _, ok := r.playerOn(cityMap, 9); !ok {
		t.Fatal("character 9 not in test_city")
	}
	if _, ok := r.playerOn(marshMap, 9); ok {
		t.Fatal("character 9 also in test_marsh")
	}
}

// 走进区域出口圆：在对端出口落地；成对出口两端都存在。The client gets
// MapTransferNotice (REGION_EXIT) then the MAP_CHANGE snapshot; commands
// now reach the new map's loop.
func TestWalkIntoExitLandsAtTheOtherEnd(t *testing.T) {
	r := handoffHarness(t)
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s", r.mapOf(9))
	}
	e, ok := r.playerOn(marshMap, 9)
	if !ok || e.Move.Pos() != marshArrival {
		t.Fatalf("landed at %v (%v), want %v", e.Move.Pos(), ok, marshArrival)
	}
	if _, ok := r.playerOn(cityMap, 9); ok {
		t.Fatal("character left behind in test_city")
	}
	assertTransferFrames(t, r.dl.take("c-9"), marshMap)
	calls := r.reloc.list()
	if len(calls) != 1 || calls[0].From != cityMap || calls[0].To != marshMap || calls[0].PortalID != "p_city_marsh" ||
		calls[0].PosXMM != int32(marshArrival.X) || calls[0].PosYMM != int32(marshArrival.Y) ||
		calls[0].Reason != pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT || calls[0].RequestID == "" {
		t.Fatalf("position transactions %+v", calls)
	}
	r.placeAt(marshMap, 9, marshGate) // the paired exit takes it back
	if !r.waitMap(9, cityMap, 400) {
		t.Fatal("the paired exit did not take the character back")
	}
	if e, _ := r.playerOn(cityMap, 9); e.Move.Pos() != cityArrival {
		t.Fatalf("back at %v, want %v", e.Move.Pos(), cityArrival)
	}
}

func assertTransferFrames(t *testing.T, list []*pb.Envelope, to port.MapID) {
	t.Helper()
	notice, snap := -1, -1
	for i, env := range list {
		if n := env.GetMapTransferNotice(); n != nil && notice < 0 {
			if n.GetReason() != pb.MapTransferReason_MAP_TRANSFER_REASON_REGION_EXIT || n.GetTargetMapId() != string(to) {
				t.Fatalf("notice %+v", n)
			}
			notice = i
		}
		if s := env.GetWorldSnapshot(); s != nil && snap < 0 && s.GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE {
			snap = i
		}
	}
	if notice < 0 || snap < notice {
		t.Fatalf("notice at %d, MAP_CHANGE snapshot at %d", notice, snap)
	}
}

// 跨图前先等该角色全部待处理的资产命令出结果，再离开源地图；目标地图从数据库加载资产
// 视图，不接收源地图内存里的视图（the new loop starts with no pending mark
// and asks the kernel for the view).
func TestHandoffWaitsForPendingAssetsThenLoadsTheViewFromTheDatabase(t *testing.T) {
	r := handoffHarness(t)
	err := r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "r-1",
		Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "r-1",
			Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"1"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	r.step()
	views := r.kernel.viewCount()
	r.placeAt(cityMap, 9, cityGate)
	r.settle(40)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("left for %s with a command pending", got)
	}
	r.kernel.release()
	if !r.waitMap(9, marshMap, 400) {
		t.Fatal("no handoff once the command settled")
	}
	r.settle(2)
	if r.kernel.viewCount() != views+1 {
		t.Fatalf("view loads %d → %d, want the new map to load it once", views, r.kernel.viewCount())
	}
	var pending int
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) { pending = sc.PendingAssets(9) })
	if pending != 0 {
		t.Fatalf("%d pending marks carried to the new map", pending)
	}
}

// The wait has an upper bound (asset_tx.commit_timeout_ms): past it the
// handoff fails, the character stays and is told to retry.
func TestHandoffGivesUpAfterTheCommitTimeout(t *testing.T) {
	r := handoffHarness(t)
	_ = r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "r-1",
		Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "r-1",
			Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE, TargetIds: []string{"1"}}}}})
	r.step()
	r.dl.take("c-9")
	r.placeAt(cityMap, 9, cityGate)
	r.settle(5000/50 + 40)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %s, want to stay", got)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_WORLD_BUSY {
		t.Fatalf("errors %v, want WORLD_BUSY", codes)
	}
	if len(r.reloc.list()) != 0 {
		t.Fatal("position transaction submitted although the handoff gave up")
	}
}

// 跨图不刷新冷却；状态按各自的“换图处理”保留或清除：a skill cooldown and the
// potion group cooldown keep their absolute expiries, a REMOVE status ends.
func TestHandoffKeepsCooldownsAndEndsRemoveStatuses(t *testing.T) {
	r := handoffHarness(t)
	var ready, potion int64
	r.onMap(cityMap, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		e.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_a1", ReadyAt: tk.At + 60_000, Total: 60_000})
		e.Combat.SetCooldown(entity.Cooldown{Skill: scene.CooldownGroupPrefix + "CONSUMABLE", ReadyAt: tk.At + 30_000, Total: 30_000})
		ready, potion = int64(tk.At+60_000), int64(tk.At+30_000)
		if err := sc.ApplyStatus(tk, e, e, "slow", 1, 60_000); err != nil {
			t.Error(err)
		}
	})
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatal("no handoff")
	}
	e, _ := r.playerOn(marshMap, 9)
	got := map[string]int64{}
	for _, cd := range e.Combat.Cooldowns {
		got[cd.Skill] = int64(cd.ReadyAt)
	}
	if got["qmj_a1"] != ready || got[scene.CooldownGroupPrefix+"CONSUMABLE"] != potion {
		t.Fatalf("cooldowns %v, want qmj_a1 %d and the potion group %d unchanged", got, ready, potion)
	}
	for _, x := range e.Combat.Effects {
		if x.Status == "slow" {
			t.Fatal("slow (on_map_change REMOVE) went along")
		}
	}
}

// 目标地图循环不可用：跨图失败，角色留在源地图并提示；no position transaction.
func TestExitToAMapThatDoesNotRunFails(t *testing.T) {
	r := handoffHarness(t)
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatal("no handoff to test_marsh")
	}
	r.dl.take("c-9")
	before := len(r.reloc.list())
	r.placeAt(marshMap, 9, voidGate)
	r.settle(20)
	if got := r.mapOf(9); got != marshMap {
		t.Fatalf("on %s, want to stay on test_marsh", got)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE {
		t.Fatalf("errors %v, want WORLD_MAP_UNAVAILABLE", codes)
	}
	if len(r.reloc.list()) != before {
		t.Fatal("position transaction for an unavailable map")
	}
	if e, _ := r.playerOn(marshMap, 9); e.Handoff {
		t.Fatal("handoff flag left set")
	}
}

// A refused position transaction keeps the character where it is with
// the transaction's error code.
func TestRefusedPositionTransactionKeepsTheCharacter(t *testing.T) {
	r := handoffHarness(t)
	r.reloc.fail = port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "database down")
	r.placeAt(cityMap, 9, cityGate)
	r.settle(20)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %s, want to stay", got)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("errors %v", codes)
	}
	if e, ok := r.playerOn(cityMap, 9); !ok || e.Handoff {
		t.Fatalf("character %v, handoff flag %v", ok, e.Handoff)
	}
}

// An exit blocked by a state (IN_COMBAT) refuses with the state's code and
// starts nothing; standing on in the circle does not fire again.
func TestExitRefusedInCombat(t *testing.T) {
	r := handoffHarness(t)
	r.onMap(cityMap, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		e.Combat.State = entity.CombatState{Active: true, Session: 1, Since: tk.At, Last: tk.At, PVP: true}
	})
	r.placeAt(cityMap, 9, cityGate)
	r.settle(20)
	if got := r.mapOf(9); got != cityMap {
		t.Fatalf("on %s, want to stay", got)
	}
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
		t.Fatalf("errors %v, want one WORLD_IN_COMBAT", codes)
	}
	if len(r.reloc.list()) != 0 {
		t.Fatal("position transaction while in combat")
	}
}

// 进入从未到过的地图时记录“已到达”：every handoff asks the position
// transaction to record the destination; the B line answers whether it was
// the first arrival.
func TestHandoffRecordsArrival(t *testing.T) {
	r := handoffHarness(t)
	for i, m := range []port.MapID{marshMap, cityMap, marshMap} {
		gate := cityGate
		if i%2 == 1 {
			gate = marshGate
		}
		r.placeAt(r.mapOf(9), 9, gate)
		if !r.waitMap(9, m, 400) {
			t.Fatalf("hop %d: no handoff to %s", i, m)
		}
	}
	r.reloc.mu.Lock()
	defer r.reloc.mu.Unlock()
	if !r.reloc.reached[9][marshMap] || !r.reloc.reached[9][cityMap] || len(r.reloc.calls) != 3 {
		t.Fatalf("reached %v after %d transactions", r.reloc.reached[9], len(r.reloc.calls))
	}
}

// 山海城全图安全区：不能提交攻击技能，不刷怪。
func TestCityIsSafeEverywhere(t *testing.T) {
	r := handoffHarness(t)
	r.settle(40)
	_ = r.s.Deliver(port.Command{Character: 9, Conn: "c-9", Envelope: &pb.Envelope{RequestId: "s-1",
		Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{CastSeq: 1, SkillId: "qmj_a1",
			Facing: &pb.Direction{AngleMdeg: 0}}}}})
	r.settle(4)
	if codes := errorCodes(r.dl.take("c-9")); len(codes) != 1 || codes[0] != pb.ErrorCode_ERROR_CODE_SKILL_IN_SAFE_ZONE {
		t.Fatalf("errors %v, want SKILL_IN_SAFE_ZONE", codes)
	}
	var monsters int
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) { _, monsters = sc.Population() })
	if monsters != 0 {
		t.Fatalf("%d monsters in the city", monsters)
	}
}

// 黑水泽深泽区：进入后减速，离开恢复；与技能减速取更高值，不相乘。
func TestDeepMarshSlowsAndTakesTheHigherSlow(t *testing.T) {
	r := handoffHarness(t)
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatal("no handoff")
	}
	speed := func() int64 { r.settle(2); e, _ := r.playerOn(marshMap, 9); return e.Speed() }
	base := speed()
	r.placeAt(marshMap, 9, geom.Pt{X: 30_000, Y: 30_000})
	if got, want := speed(), base*8500/10000; got != want {
		t.Fatalf("in the deep marsh %d, want %d (base %d)", got, want, base)
	}
	r.onMap(marshMap, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(9)
		if err := sc.ApplyEffect(tk, e, e, "wly_f1_slow"); err != nil {
			t.Error(err)
		}
	})
	if got, want := speed(), base*7000/10000; got != want {
		t.Fatalf("with the 30%% skill slow %d, want %d (higher slow, not multiplied)", got, want)
	}
	r.settle(4000/50 + 2) // the skill slow runs out; the marsh slow is back
	if got, want := speed(), base*8500/10000; got != want {
		t.Fatalf("after the skill slow %d, want %d", got, want)
	}
	r.placeAt(marshMap, 9, marshArrival)
	if got := speed(); got != base {
		t.Fatalf("out of the marsh %d, want %d", got, base)
	}
}
