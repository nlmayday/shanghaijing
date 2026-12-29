// Package world is the world runtime's entry point (A line). Service owns
// the map loops (P1-A01), the enter and leave orchestration and the world
// state save workers (P1-A16).
//
// Service implements, without importing their packages (AGENTS.md §5):
//
//   - gateway.CommandRouter and gateway.WorldSessions (P1-B08–B11);
//   - gmapi.WorldDebugger (P1-D07), every call queued on a map loop.
//
// It uses port.Downlink (gateway), port.StateStore (persist) and
// telemetry.Emitter (telemetry). The compile-time checks that Service
// satisfies the gateway and gmapi interfaces live in those packages' tests,
// since world may not import them.
package world

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Engineering sizes of the save path (not gameplay values).
const (
	// saveQueueCap bounds the exported snapshots waiting for a save worker;
	// a full queue drops the snapshot (counted) and the next interval
	// exports again.
	saveQueueCap = 4096
	// saveWorkers is the number of save worker goroutines.
	saveWorkers = 2
)

// Deps are Service's collaborators, wired by cmd/shj-gameserver (P1-D11).
type Deps struct {
	Clock    clock.Clock
	Downlink port.Downlink
	// Store reads and writes world state; the save workers and leaves use
	// it, so production wraps it in persist.RetryingStateStore (P1-B09).
	Store     port.StateStore
	Telemetry telemetry.Emitter
	// Log receives save failures (alerts) and loop errors; nil discards.
	Log log.Logger
	// Behaviors holds the content modules (P1-S06); the world reaches
	// content only through it.
	Behaviors *api.Registry
	// Runtime is the formally wired configuration (Assemble); nil runs no
	// map, so every join is WORLD_MAP_UNAVAILABLE.
	Runtime *Runtime
	// Assets is the asset kernel (P2-S04, P2-B04): open maps hand asset
	// commands, pickups, result queries and view loads to it. nil ignores
	// asset payloads.
	Assets port.AssetKernel
	// Relocator is the B line's position transaction (P2-S04): a handoff
	// through a region exit commits the new map and landing point through
	// it before the character leaves (P2-A14). nil skips the transaction
	// (the arrival state is saved through Store as on a leave).
	Relocator port.Relocator
	// Waystones is the B line's waystone activation (P2-A15, P2-B12): a
	// player's first walk-in to a camp waystone activates it through it.
	// nil activates nothing.
	Waystones port.WaystoneActivator
	// ActiveWaystones lists a character's activated waystones (P2-S07h),
	// read before a join (waystone_active of the waystone entities, the
	// map view). nil: a character joins with none listed.
	ActiveWaystones port.WaystoneReader
	// Discoveries is the per-character record of the maps entered
	// (ISS-321, discovery.go): read before a join, written on its own
	// goroutine after every arrival. nil persists nothing (snapshots still
	// carry the current map's region).
	Discoveries port.MapDiscoveries
	// Refunds is the B line's 归营符 refund (ISS-275①): a talisman whose
	// use committed but whose position transaction failed is given back
	// through it. nil refunds nothing and only logs the miss.
	Refunds port.TalismanRefunder
	// Teleports is the B line's teleport destination list (P2-B12 他方请求
	// ②): a TeleportDestinationsRequest at a transport NPC is answered
	// through it, outside the loop. nil answers NOT_IMPLEMENTED.
	Teleports port.TeleportLister
	// Shops is the B line's shop view (P2-B10 他方请求②): a ShopViewRequest
	// at the NPC owning the shop is answered through it, outside the loop.
	// nil uses port.UnavailableShops (every view UNAVAILABLE).
	Shops port.ShopViewer
	// SellPreviews is the B line's sell preview (P2-B11 他方请求): a
	// ShopSellPreviewRequest at a buyback NPC is answered through it,
	// outside the loop. nil uses port.UnavailableSellPreviews.
	SellPreviews port.SellPreviewer
	// Equipment is the B line's worn gear and piece reader (P2-B07): read
	// before a join, after a committed equip change and for an item
	// comparison, outside the loop. nil uses port.NoEquipment (nothing
	// worn, comparisons UNAVAILABLE).
	Equipment port.Equipment
	// Growth is the B line's realm growth reader (P2-B09): read before a
	// join and after a committed cultivation entry or breakthrough, outside
	// the loop. nil uses port.NoGrowth (everyone at the initial node).
	Growth port.Growth
	// Loadouts is the committed manual, skill bar and switch record reader
	// (P2-A09): read before a join and after a committed SKILL_LOADOUT_SET
	// or MANUAL_SWITCH, outside the loop. nil uses port.NoLoadouts (the
	// class's first manual, a filled bar).
	Loadouts port.Loadouts
	// Quests is the B line's quest book (P2-B13): the log is read before a
	// join and after a committed change an objective waited for; world
	// events no asset transaction carries are recorded through it. All
	// outside the loop. nil uses port.NoQuests (empty logs).
	Quests port.Quests
	// Tutorials is the B line's tutorial progress (P2-B15): started and
	// read before a join, moved by the facts the loops report and by the
	// skip, replay and help requests, all outside the loop. nil runs no
	// tutorial (the requests answer NOT_IMPLEMENTED).
	Tutorials port.Tutorials
	// Kills is the B line's kill settlement transaction (P2-S05, P2-B06):
	// a monster death's plan is committed through it outside the loop.
	// nil settles against loot.Unavailable (every plan refused).
	Kills port.KillSettler
	// LootIDs is the platform/id generator kill settlements take their
	// death event, drop, item and generation event IDs from (CONTRACT.md
	// §1). nil runs no kill settlement.
	LootIDs loot.IDSource
	// Ground is the B line's ground drop transactions (P2-B06): pickups,
	// expiries and the live drops a starting loop restores (P2-A13). nil
	// uses loot.Unavailable (pickups refused UNAVAILABLE, nothing restored).
	Ground port.GroundLoot
	// TestMarks reads a character's account test mark by character ID
	// (ISS-285): service-level events about a character that left the
	// world look it up through it. nil knows only present characters.
	TestMarks port.TestMarks
}

// instance is one running map loop and its scene.
type instance struct {
	id    port.MapInstanceID
	mapID port.MapID
	z     *zone.Zone
	sc    *scene.Scene
	// logs are the combat log subscribers of this instance (P1-D07).
	logs *logHub
	// rng is set on a private test range (P1-A19), nil on an open map.
	rng *rangeInfo
	// rec and events are a test range's input record and combat event
	// stream (P1-A20); nil on an open map.
	rec    *recorder
	events *eventHub
}

// presence is a character between Join and Leave.
type presence struct {
	in       *instance
	entity   entity.ID
	joinedAt int64 // server Unix ms
	// ret is where a character inside a test range returns to (P1-A19);
	// nil outside ranges. Guarded by Service.mu.
	ret *returnPoint
	// account is the character's account (the join's profile).
	account port.AccountID
	// test is the account-level test mark of the join (port.Profile.IsTest,
	// P2-B17): the character's service-level events are test-marked.
	test bool
}

// testCharacter reports c's account test mark (ISS-285): the join's while
// c is present (the mark of a character never changes), else read by
// character ID through TestMarks. An unreadable mark is logged and reported
// false. Off the map loops only: the read may reach the database.
func (s *Service) testCharacter(ctx context.Context, c port.CharacterID) bool {
	s.mu.Lock()
	p, ok := s.present[c]
	s.mu.Unlock()
	if ok {
		return p.test
	}
	if s.deps.TestMarks == nil {
		return false
	}
	ctx, cancel := s.commitCtx(ctx) // bounded like the other reads off the loops
	defer cancel()
	test, err := s.deps.TestMarks.TestCharacter(ctx, c)
	if err != nil {
		s.deps.Log.Error(ctx, "test mark not read; event emitted unmarked", slog.Int64("character_id", int64(c)),
			slog.String("error", err.Error()))
		return false
	}
	return test
}

// route is where Deliver sends a character's commands; rng (test ranges)
// gets its idle time pushed back by each command.
type route struct {
	z   *zone.Zone
	rng *rangeInfo
}

// Metrics are the save path counters.
type Metrics struct {
	// SnapshotsDropped counts periodic snapshots refused by a full save
	// queue.
	SnapshotsDropped int64
	// Saved counts successful saves; SaveFailures saves that failed after
	// the store's retries (alerted in the log).
	Saved        int64
	SaveFailures int64
	// AssetOutcomesLost counts outcomes of asset, drop or position work (a
	// kill settlement, a pickup, an expiry, a live drop load or placement,
	// a handoff's end or a recall's landing) the map loop's task queue
	// refused (ISS-394, ISS-395); the loop asks for that work again after
	// asset_tx.loop_outcome_timeout_ms. NoticesLost counts
	// refused presentation notices (answers, reloads, view refreshes),
	// which change no facts and are not resent.
	AssetOutcomesLost int64
	NoticesLost       int64
}

// Service is the world runtime facade.
type Service struct {
	deps Deps
	// routes maps a character to the loop of the map it is in. Join and
	// Leave bind and unbind; Deliver only reads.
	routes    sync.Map // port.CharacterID -> route
	instances map[port.MapID]*instance
	// byID holds every running instance, open maps and test ranges; rmu
	// guards it and ranges (ranges open and close at run time, P1-A19).
	rmu     sync.RWMutex
	byID    map[port.MapInstanceID]*instance
	ranges  rangeBook
	mu      sync.Mutex
	present map[port.CharacterID]*presence
	saves   chan port.CharacterState
	// runCtx and loopsWG run the loops of ranges opened while Run runs
	// (guarded by rmu).
	runCtx   context.Context
	loopsWG  sync.WaitGroup
	dropped  atomic.Int64
	saved    atomic.Int64
	failures atomic.Int64
	// outcomesLost and noticesLost count outcomes the loops' task queues
	// refused (Metrics; outcome_lost.go).
	outcomesLost atomic.Int64
	noticesLost  atomic.Int64
	// runMu guards runs, the handoff runs by character (handoff_wait.go).
	runMu sync.Mutex
	runs  map[port.CharacterID]*handoffRun
	// handoffCtx bounds one handoff run (cross-map handoff, teleport,
	// recall landing) by asset_tx.handoff_run_timeout_ms (handoff_bound.go;
	// tests end it by signal).
	handoffCtx func(context.Context) (context.Context, context.CancelFunc)
	// pause waits between resends of a position transaction whose outcome
	// is unknown (relocate_retry.go; tests replace it before any handoff).
	pause func(context.Context, num.Millis) error
}

// NewService builds one instance per map of deps.Runtime.
func NewService(deps Deps) (*Service, error) {
	if deps.Telemetry == nil {
		deps.Telemetry = telemetry.Nop{}
	}
	if deps.Log == nil {
		deps.Log = log.Discard()
	}
	s := &Service{deps: deps, instances: map[port.MapID]*instance{}, byID: map[port.MapInstanceID]*instance{},
		present: map[port.CharacterID]*presence{}, saves: make(chan port.CharacterState, saveQueueCap), pause: pauseFor}
	s.handoffCtx = s.handoffDeadline
	if deps.Runtime == nil {
		return s, nil
	}
	if deps.Clock == nil || deps.Downlink == nil {
		return nil, errors.New("world: service: nil clock or downlink")
	}
	for i, id := range deps.Runtime.order {
		if err := s.addInstance(id, uint64(i+1)); err != nil {
			return nil, err
		}
		if deps.Runtime.camps[id].modeMissing { // ISS-279①: the interim until D05 fills every map
			deps.Log.Warn(context.Background(), "world/maps recall_mode missing; recall treated as CAMP",
				slog.String("map_id", string(id)))
		}
	}
	return s, nil
}

func (s *Service) addInstance(id port.MapID, seed uint64) error {
	in := &instance{id: instanceID(id), mapID: id, logs: newLogHub()}
	out := sceneOutputs{telemetry: s.deps.Telemetry, downlink: s.deps.Downlink,
		snapshots: s.queueSnapshot, combatLog: in.logs.publisher(), behaviors: s.deps.Behaviors, log: s.deps.Log,
		assets: s.deps.Assets, exitTo: func(r scene.ExitRequest) { go s.handoff(in, r) },
		recallTo:       func(q scene.RecallRequest) { go s.recallCommit(in, q) },
		refundTalisman: func(q scene.TalismanRefund) { go s.refundTalisman(in, q) }}
	if s.deps.Teleports != nil {
		out.listTeleports = func(q scene.TeleportListRequest) { go s.listTeleports(in, q) }
	}
	shops := s.deps.Shops
	if shops == nil {
		shops = port.UnavailableShops{}
	}
	out.viewShop = func(q scene.ShopViewRequest) { go s.viewShop(in, shops, q) }
	sales := s.deps.SellPreviews
	if sales == nil {
		sales = port.UnavailableSellPreviews{}
	}
	out.previewSale = func(q scene.SellPreviewRequest) { go s.previewSale(in, sales, q) }
	out.reloadGear = s.reloadGear
	out.reloadProgress = s.reloadProgress
	out.reloadLoadout = s.reloadLoadout
	out.reloadQuests = s.reloadQuests
	out.interact = func(q scene.InteractRequest) { go s.interact(in, q) }
	out.questFact = func(f scene.QuestFact) { go s.recordFact(f) }
	out.tutorials = s.tutorialWiring(in)
	out.compareItem = func(q scene.CompareRequest) { go s.compareItem(in, q) }
	if s.deps.LootIDs != nil {
		out.lootIDs = s.deps.LootIDs
		out.settleKill = func(p lootplan.Plan) { go s.settleKill(in, p) }
	}
	out.pickup = func(q scene.PickupRequest) { go s.pickup(in, q) }
	out.expireDrop = func(q lootplan.ExpireRequest) { go s.expireDrop(in, q) }
	out.loadDrops = func(gen uint64) { go s.loadDrops(in, gen) }
	out.handoffStale = func(q scene.HandoffQuery) { go s.resolveHandoff(in, q) }
	if s.deps.Waystones != nil {
		out.discover = func(d scene.DiscoverRequest) { go s.activate(in, d) }
	}
	sc, err := s.deps.Runtime.newScene(id, seed, out)
	if err != nil {
		return fmt.Errorf("world: map %s: %w", id, err)
	}
	z, err := zone.New(s.deps.Runtime.zoneConfig(), s.deps.Clock, sc)
	if err != nil {
		return fmt.Errorf("world: map %s: %w", id, err)
	}
	in.sc, in.z = sc, z
	s.instances[id], s.byID[in.id] = in, in
	return nil
}

// sceneOutputs are what a scene hands out of the loop.
type sceneOutputs struct {
	telemetry telemetry.Emitter
	downlink  port.Downlink
	snapshots func(port.CharacterState)
	combatLog func(zone.Tick, *resolve.Detail, bool)
	// shieldLog and events are a test range's shield settlements and
	// combat event stream (P1-A20); nil on open maps.
	shieldLog func(zone.Tick, *resolve.ShieldDetail, bool)
	events    func(num.Millis, api.Event)
	// behaviors and log: the content modules and the behaviour failure log
	// (P1-A17).
	behaviors *api.Registry
	log       log.Logger
	// assets is the asset kernel of open maps (P2-B04); test ranges get none
	// (their assets would carry the test mark; DEC-2026-106①).
	assets port.AssetKernel
	// exitTo starts the handoff of a player who walked into a region exit
	// (open maps, P2-A14); it must not block the loop.
	exitTo func(scene.ExitRequest)
	// recallTo commits a completed recall's position (P2-A15); discover
	// activates a waystone (nil without Deps.Waystones). Neither blocks.
	recallTo func(scene.RecallRequest)
	discover func(scene.DiscoverRequest)
	// refundTalisman refunds a spent 归营符 that did not land (ISS-275①
	// 补充); listTeleports answers a destination list (nil without
	// Deps.Teleports). Neither blocks.
	refundTalisman func(scene.TalismanRefund)
	listTeleports  func(scene.TeleportListRequest)
	// viewShop answers a shop view (P2-B10 他方请求②); it does not block.
	viewShop func(scene.ShopViewRequest)
	// previewSale answers a sell preview (P2-B11 他方请求); it does not
	// block.
	previewSale func(scene.SellPreviewRequest)
	// reloadGear reads a character's gear after a committed equip change;
	// compareItem answers an item comparison (P2-B07). Neither blocks.
	reloadGear  func(port.CharacterID)
	compareItem func(scene.CompareRequest)
	// reloadProgress reads a character's growth after a committed
	// cultivation entry or breakthrough (P2-B09); it does not block.
	reloadProgress func(port.CharacterID, scene.GrowthCause)
	// reloadLoadout reads a character's manual and skill bar after a
	// committed change (P2-A09); it does not block.
	reloadLoadout func(port.CharacterID)
	// reloadQuests reads a character's quest log after a committed change
	// an objective waited for (P2-B13); it does not block.
	reloadQuests func(port.CharacterID)
	// interact records an accepted interaction and answers it; questFact
	// records a quest fact of the loop (P2-S07e). Neither blocks.
	interact  func(scene.InteractRequest)
	questFact func(scene.QuestFact)
	// tutorials is the tutorial wiring without the map's markers (P2-B15);
	// nil without Deps.Tutorials. Its callbacks do not block.
	tutorials *scene.TutorialConfig
	// lootIDs and settleKill: the kill settlement IDs and the submission
	// outside the loop (P2-A12a); nil without Deps.LootIDs.
	lootIDs    loot.IDSource
	settleKill func(lootplan.Plan)
	// pickup and expireDrop commit ground drop pickups and expiries outside
	// the loop (P2-A13).
	pickup     func(scene.PickupRequest)
	expireDrop func(lootplan.ExpireRequest)
	// loadDrops answers a loop's live drop load (P2-A13, ISS-394).
	loadDrops func(gen uint64)
	// handoffStale answers a loop asking about a handoff again (ISS-395).
	handoffStale func(scene.HandoffQuery)
}

// Run runs every map loop on a real ticker and the save workers until ctx
// ends.
func (s *Service) Run(ctx context.Context) error {
	s.rmu.Lock()
	s.runCtx = ctx
	for _, in := range s.byID {
		s.startLoop(in)
	}
	s.rmu.Unlock()
	go s.runSweeper(ctx)
	s.runSavers(ctx)
	s.rmu.Lock()
	s.runCtx = nil // no loop starts after this
	s.rmu.Unlock()
	s.loopsWG.Wait()
	return ctx.Err()
}

// startLoop runs in's loop on a real ticker once Run runs (rmu held); a
// test range's loop also stops when the range closes.
func (s *Service) startLoop(in *instance) {
	if s.runCtx == nil {
		return
	}
	ctx := s.runCtx
	if in.rng != nil {
		ctx, in.rng.cancel = context.WithCancel(ctx)
	}
	s.loopsWG.Add(1)
	go func() {
		defer s.loopsWG.Done()
		_ = in.z.RunTicker(ctx)
	}()
}

// runSavers drains exported snapshots into the store until ctx ends.
func (s *Service) runSavers(ctx context.Context) {
	var wg sync.WaitGroup
	for range saveWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case st := <-s.saves:
					_ = s.save(ctx, st)
				}
			}
		}()
	}
	wg.Wait()
}

// queueSnapshot is the scenes' Snapshots output: it never blocks the loop.
func (s *Service) queueSnapshot(st port.CharacterState) {
	select {
	case s.saves <- st:
	default:
		s.dropped.Add(1)
	}
}

// save writes st; a failure after the store's retries is counted and
// logged as an error for alerting (P1-B09 "失败重试并告警").
func (s *Service) save(ctx context.Context, st port.CharacterState) error {
	if s.deps.Store == nil {
		return errors.New("world: no state store")
	}
	if _, err := s.deps.Store.Save(ctx, st); err != nil {
		s.failures.Add(1)
		s.deps.Log.Error(ctx, "world state save failed", slog.Int64("character_id", int64(st.Character)),
			slog.Int64("snapshot_unix_ms", st.SnapshotUnixMs), slog.String("error", err.Error()))
		return err
	}
	s.saved.Add(1)
	return nil
}

// Metrics returns the save path counters. Safe for concurrent use.
func (s *Service) Metrics() Metrics {
	return Metrics{SnapshotsDropped: s.dropped.Load(), Saved: s.saved.Load(), SaveFailures: s.failures.Load(),
		AssetOutcomesLost: s.outcomesLost.Load(), NoticesLost: s.noticesLost.Load()}
}

// LoopMetrics returns every map loop's metrics, by map (P1-D11 /healthz,
// P1-D13 load report; DEC-2026-142④). Safe for concurrent use.
func (s *Service) LoopMetrics() map[port.MapID]zone.Metrics {
	out := make(map[port.MapID]zone.Metrics, len(s.instances))
	for id, in := range s.instances {
		out[id] = in.z.Metrics()
	}
	return out
}

// Deliver queues cmd on the character's map loop (gateway.CommandRouter).
// It never blocks: a full queue is WORLD_BUSY, a character in no map
// WORLD_NOT_IN_MAP.
func (s *Service) Deliver(cmd port.Command) error {
	v, ok := s.routes.Load(cmd.Character)
	if !ok {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", cmd.Character)
	}
	r := v.(route)
	r.rng.touch()
	return r.z.Post(cmd)
}

// bindCharacter routes c's commands to z.
func (s *Service) bindCharacter(c port.CharacterID, z *zone.Zone) { s.routes.Store(c, route{z: z}) }

// bindInstance routes c's commands to in's loop.
func (s *Service) bindInstance(c port.CharacterID, in *instance) {
	s.routes.Store(c, route{z: in.z, rng: in.rng})
}

// unbindCharacter stops routing c to z; a later binding to another loop is
// left alone.
func (s *Service) unbindCharacter(c port.CharacterID, z *zone.Zone) {
	if v, ok := s.routes.Load(c); ok && v.(route).z == z {
		s.routes.CompareAndDelete(c, v)
	}
}

// task states of onLoop.
const (
	taskPending int32 = iota
	taskStarted
	taskAbandoned
)

// onLoop runs fn on z's loop and waits for its result. If ctx ends before
// the loop picked it up, fn never runs; once started, onLoop waits for it
// (one tick at most).
func onLoop[T any](ctx context.Context, z *zone.Zone, fn func(zone.Tick) T) (T, error) {
	var state atomic.Int32
	out := make(chan T, 1)
	err := z.Exec(func(t zone.Tick) {
		if state.CompareAndSwap(taskPending, taskStarted) {
			out <- fn(t)
		}
	})
	var zero T
	if err != nil {
		return zero, err
	}
	select {
	case v := <-out:
		return v, nil
	case <-ctx.Done():
		if state.CompareAndSwap(taskPending, taskAbandoned) {
			return zero, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "map loop did not answer: %v", ctx.Err())
		}
		return <-out, nil
	}
}
