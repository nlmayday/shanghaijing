package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/cmd/internal/contentreg"
	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/domain/loadout"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/transport"
	"github.com/nlmayday/shanghaijing/server/internal/domain/tutorial"
	"github.com/nlmayday/shanghaijing/server/internal/gateway"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/announcedb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/authredis"
	"github.com/nlmayday/shanghaijing/server/internal/persist/discoverydb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/relocdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// stores are the opened PostgreSQL pool and Redis client; prefix is the
// Redis key prefix ("shj:<env>:", persist/README.md §6.1).
type stores struct {
	pool   *pgxpool.Pool
	rdb    *redis.Client
	prefix string
}

// app is the assembled process.
type app struct {
	p       *prepared
	log     log.Logger
	clk     clock.Clock
	sink    *telemetry.Sink
	world   *world.Service
	account *account.Service
	gateway *gateway.Gateway
	gm      *gmapi.DebugServer
	tracked *trackedSessions
	health  *health
	assets  *assetKernel
	// notices is the login page's announcement board (P2-B18).
	notices *announce.Board
}

// laterDownlink breaks the gateway / world cycle: the world is built with
// it, the gateway is set once it exists (P1-A16 assembly note ⑦).
type laterDownlink struct {
	mu sync.RWMutex
	gw *gateway.Gateway
}

func (d *laterDownlink) set(g *gateway.Gateway) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gw = g
}

func (d *laterDownlink) get() *gateway.Gateway {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.gw
}

func (d *laterDownlink) Send(c port.ConnID, out port.Outbound) error {
	g := d.get()
	if g == nil {
		return gateway.ErrUnknownConn
	}
	return g.Send(c, out)
}

func (d *laterDownlink) Disconnect(c port.ConnID, code pb.ErrorCode, detail string) {
	if g := d.get(); g != nil {
		g.Disconnect(c, code, detail)
	}
}

// endOlderSessions is the account service's view of the gateway takeover
// (account.ConnectionEnderFunc over gateway.EndOlderSessions, P1-B10).
func (d *laterDownlink) endOlderSessions(ctx context.Context, accountID, version int64, reason pb.TakeoverReason) error {
	g := d.get()
	if g == nil {
		return nil
	}
	return g.EndOlderSessions(ctx, accountID, version, reason)
}

// behaviors registers the content modules (P1-S06, P1-A17; the package
// list is cmd/internal/contentreg); skills without a behavior_id use the
// generic behavior.
func behaviors() (*api.Registry, error) { return contentreg.New() }

// assemble wires telemetry, world, account, gateway and the GM interface.
func assemble(p *prepared, st stores, logger log.Logger) (*app, error) {
	a := &app{p: p, log: logger, clk: clock.System{}}
	ids, err := id.NewSnowflake(a.clk, p.s.idNode, id.DefaultEpoch)
	if err != nil {
		return nil, err
	}
	if a.sink, err = newSink(p, a.clk, ids, logger); err != nil {
		return nil, err
	}
	if err := a.wire(st, ids); err != nil {
		_ = a.sink.Close()
		return nil, err
	}
	return a, nil
}

func newSink(p *prepared, clk clock.Clock, ids id.Generator, logger log.Logger) (*telemetry.Sink, error) {
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		return nil, err
	}
	hash := p.configHash
	return telemetry.NewSink(telemetry.SinkConfig{Dir: p.s.telemetryDir, Registry: reg, Clock: clk, IDs: ids, Log: logger,
		Environment: string(p.s.env), ServerID: p.s.nodeID, RegionID: p.s.regionID, Build: buildinfo.Get().Commit,
		ConfigHash: func() string { return hash }, AnonKey: p.s.anonKey,
		TelemetryQueue: telemetryQueue, CriticalQueue: criticalQueue})
}

func (a *app) wire(st stores, ids id.Generator) error {
	db, rs := accountdb.New(st.pool), authredis.New(st.rdb, st.prefix, a.p.authRate)
	saves, err := persist.NewRetryingStateStore(persist.NewWorldStateStore(st.pool, a.clk), saveRetry, a.log)
	if err != nil {
		return err
	}
	reg, err := behaviors()
	if err != nil {
		return err
	}
	// Every behaviour and handler key this phase can reach must be
	// registered (P1-A17 follow-up ⑥, wired by P1-F02).
	if err := cast.CheckRegistryCreatable(a.p.snap, reg); err != nil {
		return err
	}
	if a.assets, err = newAssetKernel(a.p, st.pool, a.clk, ids, a.sink, a.log); err != nil {
		return err
	}
	dl := &laterDownlink{}
	growth, err := realm.NewReader(realm.ReaderDeps{Pool: st.pool, Rules: a.assets.growth, Clock: a.clk,
		IDs: ids, ConfigHash: a.p.configHash, Tests: db, Events: a.sink, Log: slog.New(bridgeHandler{log: a.log})})
	if err != nil {
		return err
	}
	// The book emits through the kernel's emitter: its completions trigger
	// the delivery of quests without a submit NPC (P2-B14).
	// Exec runs the accept triggers' QUEST_ACCEPT on landmark and region entries (P2-B20).
	quests, err := quest.NewBook(quest.BookDeps{Pool: st.pool, Rules: a.assets.quests, Clock: a.clk, Events: a.assets.events,
		Log: slog.New(bridgeHandler{log: a.log}), Exec: a.assets.exec})
	if err != nil {
		return err
	}
	tr, err := bindTutorial(a.p)
	if err != nil {
		return err
	}
	tutorials, err := tutorial.NewService(tutorial.Deps{Pool: st.pool, Rules: func() tutorial.Rules { return tr },
		Previews: a.assets.rewards.Preview, Exec: a.assets.exec, Clock: a.clk, Events: a.assets.events,
		Log: slog.New(bridgeHandler{log: a.log})})
	if err != nil {
		return err
	}
	if a.world, err = world.NewService(world.Deps{Clock: a.clk, Downlink: dl, Store: saves, Telemetry: a.sink, Log: a.log,
		Behaviors: reg, Runtime: a.p.runtime, Assets: a.assets.world,
		// Position transaction (P2-S04); fees join it with P2-B12 (relocdb.Fees).
		Relocator: relocdb.New(st.pool, a.clk),
		// Waystone activation (P2-A15 他方请求, persist README §8.14).
		Waystones: landmarkdb.New(st.pool, a.clk),
		// Activated waystones read before a join (P2-S07h: waystone entities, map view).
		ActiveWaystones: activeWaystones{q: st.pool},
		// Maps entered per character, the world map's discovered regions (ISS-321, persist README §8.15).
		Discoveries: discoverydb.New(st.pool, a.clk),
		// 归营符 refund when its position fails (ISS-275①).
		Refunds: a.assets.refunds,
		// Kill settlement (P2-A12a plans, P2-B06 commits).
		Kills: a.assets.loot, LootIDs: ids,
		// Ground drop pickups, expiries and restarts (P2-A13 loop, P2-B06 transactions).
		Ground: a.assets.loot,
		// Teleport destination list (P2-B12 他方请求②).
		Teleports: teleportLister{lister: transport.NewLister(a.p.transport, st.pool)},
		// Account test mark by character ID (ISS-285).
		TestMarks: characterTestMarks{store: db},
		// Shop view (P2-B10 他方请求②).
		Shops: a.assets.shops,
		// Sell preview (P2-B11 他方请求).
		SellPreviews: a.assets.shops.sells,
		// Worn gear and item comparison (P2-B07).
		Equipment: newGearReader(st.pool),
		// Realm node and cultivation (P2-B09).
		Growth: progressReader{rd: growth},
		// Manual, skill bar and switch record (P2-A09).
		Loadouts: loadoutReader{rd: loadout.NewReader(st.pool, a.assets.loadout)},
		// Quest log, tracker and NPC quests; landmark discoveries (P2-B13).
		Quests: questPort{book: quests, deliver: a.assets.deliver, log: slog.New(bridgeHandler{log: a.log})},
		// New-player tutorial: progress, skip, replay and help (P2-B15).
		Tutorials: tutorialPort{svc: tutorials}}); err != nil {
		return err
	}
	if a.assets.deliver != nil {
		// Automatic quest submits go through no map's asset gate: the world
		// pushes their cultivation and reloads the views (follow-up to 831cc506).
		a.assets.deliver.OnCommitted(rewardDeliveredWith(a.world, slog.New(bridgeHandler{log: a.log})))
	}
	if a.account, err = account.NewService(a.p.accountCfg, account.Deps{Accounts: db, Characters: db, Limiter: rs,
		Sessions: rs, Leases: rs, Connections: account.ConnectionEnderFunc(dl.endOlderSessions), IDs: ids,
		Clock: a.clk, Log: a.log, Events: accountEvents{out: a.sink, clk: a.clk, log: a.log},
		// Character deletion and restore (P2-B16).
		Lifecycles: db, Reverify: rs}); err != nil {
		return err
	}
	a.tracked = newTrackedSessions(a.world)
	if a.gateway, err = gateway.New(a.gatewayConfig(), gateway.Deps{Tickets: a.account, Router: a.world,
		Sessions: a.tracked, Leases: rs, Characters: db, TestAccounts: db, Telemetry: a.sink, Clock: a.clk, Log: a.log}); err != nil {
		return err
	}
	dl.set(a.gateway)
	grants, err := a.grantsFor(st.pool, a.world)
	if err != nil {
		return err
	}
	nodes, err := a.realmNodesFor(st.pool, a.world)
	if err != nil {
		return err
	}
	d09, err := a.d09HooksFor(st.pool)
	if err != nil {
		return err
	}
	a.notices = announce.NewBoard(a.p.notices, announcedb.New(st.pool), ids, a.clk)
	if err := a.notices.Load(context.Background()); err != nil {
		return err
	}
	a.gm, err = gmapi.NewDebugServer(gmapi.DebugConfig{Token: a.p.s.gmKey, World: a.world, Telemetry: a.sink,
		Clock: a.clk, Log: a.log, SessionIdle: gmSessionIdle, LogRetention: gmLogRetention, Disabled: a.p.gmDisabled,
		Loops: a.world, Assets: a.assets.pool, Profiles: profilesOn(a.p), Bots: botProvisionerFor(a.p.s.env, a.account), Grants: grants, RealmNodes: nodes,
		TestRename:    testRenameFor(a.p.s.env, a.p.testRename, db, rs, a.p.accountCfg.Characters.Names),
		Announcements: a.notices, Loot: d09.loot, Quests: d09.quests, Inspector: d09.inspector, Equips: d09.equips})
	return err
}

func (a *app) gatewayConfig() gateway.Config {
	ac := a.p.antiCheat
	return gateway.Config{AllowedOrigins: a.p.s.origins, Net: a.p.net, CorrectionThreshold: ac.ClientCorrection,
		PathMaxPoints: uint32(ac.PathMaxPoints), SendQueue: sendQueue, WriteTimeout: writeTimeout,
		ServerBuild: buildinfo.Get().Commit, ConfigHash: a.p.configHash, NodeID: a.p.s.nodeID, AntiCheat: ac}
}

// profilesOn reports whether the GM port serves the runtime profiles
// (ISS-170): dev and test only, and only with GM debug on; staging and
// production never (their gmDisabled is the environment's Formal()).
func profilesOn(p *prepared) bool { return !p.s.env.Formal() && !p.gmDisabled }
