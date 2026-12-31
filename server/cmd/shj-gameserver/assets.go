package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/commitpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/domain/loadout"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/requestdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// assetKernel is the asset command executor and its expired-result
// clean-up (P2-B03, P2-B04), on the PostgreSQL result tables. Command
// handlers are registered by their tasks (P2-B05 onward: bag); a command
// without a handler is FAILED_FINAL NOT_IMPLEMENTED.
type assetKernel struct {
	params   tx.Params
	store    *requestdb.Store
	registry *tx.Registry
	exec     *tx.Executor
	cleaner  *tx.Cleaner
	// pool runs the map loops' asset requests (P2-B04); world is its port.
	pool  *commitpool.Pool
	world worldAssets
	// refunds gives a 归营符 back when its position failed (ISS-275①).
	refunds talismanRefunds
	// shops is the world's shop view (P2-B10 他方请求②).
	shops shopViews
	// buyback closes NPC buyback entries past their expiry (P2-B11).
	buyback *shop.Expirer
	// backfill and decorate are shared with the GM test grant (P2-S06).
	backfill *assetinit.Backfill
	decorate func(*pb.AssetViewSync)
	// loot is the kill settlement and ground drops (P2-B06): the world's
	// port.KillSettler and port.GroundLoot once the loop takes them (P2-A12a).
	loot lootPort
	// growth are the realm rules of this environment (P2-B09): the
	// breakthrough handler, the kill settlement's cultivator and the
	// world's progress reader share them.
	growth realm.Rules
	// loadout are the manual and skill bar rules (P2-A09): the commands
	// and the world's reader share them.
	loadout loadout.Rules
	// quests are the quest rules (P2-B13): the quest commands, the kill
	// and pickup hooks and the world's quest book share them.
	quests quest.Rules
	// deliver submits quests without a submit NPC on completion (P2-B14);
	// events is the kernel's emitter with its completion watch, which the
	// quest book also emits through.
	deliver *reward.Deliverer
	events  telemetry.Emitter
	rewards reward.Rules
	// granter grants tutorial bundles and takes the tutorial weapon claimed
	// with a full bag into the reward stash (PICKUP's overflow, ISS-331).
	granter *reward.Granter
}

// setupQuests binds the quest and reward rules, registers their commands
// and builds the completion deliverer; it returns the emitter the kernel
// emits through (the deliverer watches it for completions) and the late
// executor to set once the executor exists.
func (k *assetKernel) setupQuests(p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter, sl *slog.Logger) (*lateExecutor, error) {
	var err error
	if k.quests, err = bindQuests(p); err != nil {
		return nil, err
	}
	if k.rewards, err = bindRewards(p); err != nil {
		return nil, err
	}
	d, late, err := newDeliverer(pool, k.quests, clk, sl)
	if err != nil {
		return nil, err
	}
	k.deliver, k.events = d, d.Watch(events)
	if err := registerQuest(k.registry, k.quests, k.rewards); err != nil {
		return nil, err
	}
	k.granter, err = registerReward(k.registry, p, pool, clk, ids, k.events, k.rewards, k.quests, k.growth)
	return late, err
}

func newAssetKernel(p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator, events telemetry.Emitter,
	logger log.Logger) (*assetKernel, error) {
	k := &assetKernel{params: p.assetTx, store: requestdb.New(pool), registry: tx.NewRegistry()}
	sl := slog.New(bridgeHandler{log: logger})
	hash := p.configHash
	// A refund that does not fit the bag goes to the reward stash (总指挥
	// 2026-12-30); the reward rules are bound below (setupQuests) and read
	// when a refund runs.
	stash, err := reward.NewRefundStash(func() reward.Rules { return k.rewards })
	if err != nil {
		return nil, err
	}
	err = inventory.Register(k.registry, inventory.Deps{Stacks: inventory.BindTemplates(p.snap),
		SortKeys: p.inventory.SortKeys, UnlockCooldown: p.inventory.UnlockCooldown, Tests: accountdb.New(pool),
		Stash: stash})
	if err != nil {
		return nil, err
	}
	if err := registerEquip(k.registry, p); err != nil {
		return nil, err
	}
	if k.growth, err = bindGrowth(p); err != nil {
		return nil, err
	}
	if err := registerRealm(k.registry, k.growth, p, accountdb.New(pool)); err != nil {
		return nil, err
	}
	if err := registerGMNode(k.registry, k.growth, p, accountdb.New(pool)); err != nil {
		return nil, err
	}
	if k.loadout, err = registerLoadout(k.registry, p, pool, clk, ids, events); err != nil {
		return nil, err
	}
	late, err := k.setupQuests(p, pool, clk, ids, events, sl)
	if err != nil {
		return nil, err
	}
	events = k.events
	if err := registerGrant(k.registry, p, pool, grantKernel{clk: clk, ids: ids, events: events, growth: k.growth}, logger); err != nil {
		return nil, err
	}
	if err := registerGMQuest(k.registry, k.quests, k.rewards, p, accountdb.New(pool)); err != nil {
		return nil, err
	}
	if err := registerGMEquip(k.registry, p, pool); err != nil {
		return nil, err
	}
	if err := registerTransport(k.registry, p, pool, clk, ids, events); err != nil {
		return nil, err
	}
	if k.shops, k.buyback, err = registerShop(k.registry, p, pool, clk, ids, events, sl); err != nil {
		return nil, err
	}
	if err := registerLoot(k.registry, p, k.granter, questPickupHook{}); err != nil {
		return nil, err
	}
	kits, err := registerStarter(k.registry, p, stash)
	if err != nil {
		return nil, err
	}
	prefDeps, err := registerPrefs(k.registry, p)
	if err != nil {
		return nil, err
	}
	if k.exec, err = tx.NewExecutor(tx.Deps{Store: k.store, Registry: k.registry, Clock: clk, IDs: ids,
		ConfigHash: func() string { return hash }, Events: events, Log: sl, Config: p.assetTx.Config}); err != nil {
		return nil, err
	}
	late.e = k.exec
	// The view decorator is bound below; pickups run only once the server
	// serves, after assembly (ISS-410).
	decorate := func(v *pb.AssetViewSync) {
		if k.decorate != nil {
			k.decorate(v)
		}
	}
	// Ground pickups run outside the commit pool; their stage latencies
	// are listed beside the pool's as LOOT_PICKUP (总指挥 2026-12-31).
	pickups := &commitpool.StageRecorder{}
	if k.loot, err = newLootPort(p, pool, k.exec, clk, ids, events, logger, realmCultivator{rules: k.growth},
		questKillHook{}, decorate, pickups); err != nil {
		return nil, err
	}
	if k.cleaner, err = tx.NewCleaner(k.store, clk, p.assetTx.CleanupBatch, p.assetTx.CleanupInterval, sl); err != nil {
		return nil, err
	}
	pc := p.assetTx
	k.backfill = assetinit.NewBackfill(pool, ids, clk, backfillSpec(p.inventory.InitialAssets()))
	catalog, err := inventory.BindCatalog(p.snap, p.inventory)
	if err != nil {
		return nil, fmt.Errorf("inventory catalog: %w", err)
	}
	if b := bind.Bind(p.snap); b.Item.OK() {
		catalog = catalog.WithItems(b.Item.Params)
	} else {
		logger.Warn(context.Background(), "asset view: item package did not bind; no display stats",
			slog.String("err", b.Item.Err.Error()))
	}
	k.decorate = decorator(catalog, logger, poolBaseShares(pool))
	// ISS-305①: the first view or command of a character in this process
	// back-fills its containers, then grants the starter weapon.
	ensurer, err := newStarterEnsurer(k.backfill, kits, k.exec, pool, clk, logger)
	if err != nil {
		return nil, err
	}
	if k.pool, err = commitpool.New(commitpool.Config{Workers: pc.Workers, QueueCap: pc.QueueCap, UnknownAttempts: pc.UnknownAttempts,
		UnknownBackoff: pc.UnknownBackoff}, commitpool.Deps{Executor: k.exec, Accounts: itemdb.New(pool),
		Views: assetViews(pool, prefDeps, k.rewards), Scopes: k.registry, Clock: clk, Ensurer: ensurer, Decorate: k.decorate,
		Paths: map[string]*commitpool.StageRecorder{pickupPath: pickups}}); err != nil {
		return nil, err
	}
	k.world = worldAssets{pool: k.pool}
	refunder, err := inventory.NewRefunder(k.exec, clk)
	if err != nil {
		return nil, err
	}
	k.refunds = talismanRefunds{accounts: itemdb.New(pool), refunder: refunder}
	return k, nil
}

// decorator fills views' configuration-derived fields; a template missing
// from the configuration is sent without them and logged once per process
// (a data gap, not a player error). Equipment display stats are computed
// from the base shares shares reads (displayStats).
func decorator(c inventory.Catalog, logger log.Logger, shares baseShareReader) func(*pb.AssetViewSync) {
	var seen sync.Map
	return func(v *pb.AssetViewSync) {
		for _, t := range c.Decorate(v) {
			if _, dup := seen.LoadOrStore(t, true); !dup {
				logger.Warn(context.Background(), "asset view: template not in configuration", slog.String("template_id", t))
			}
		}
		displayStats(c, logger, shares, v)
	}
}

// backfillSpec is the initial asset spec of new characters, for the
// one-time back-fill of characters made before P2-B05.
func backfillSpec(a account.InitialAssets) assetinit.Spec {
	s := assetinit.Spec{Currencies: a.Currencies}
	for _, c := range a.Containers {
		s.Containers = append(s.Containers, assetinit.Container{Kind: c.Kind, Capacity: c.Capacity})
	}
	return s
}

// worldAssets adapts the commit pool to the world's port.AssetKernel.
type worldAssets struct{ pool *commitpool.Pool }

var _ port.AssetKernel = worldAssets{}

// SubmitAsset implements port.AssetKernel.
func (w worldAssets) SubmitAsset(req port.AssetRequest, done func(port.AssetReply)) error {
	return busy(w.pool.Submit(poolRequest(req), replyTo(done)))
}

// LoadAssetView implements port.AssetKernel.
func (w worldAssets) LoadAssetView(req port.AssetRequest, done func(port.AssetReply)) error {
	return busy(w.pool.LoadView(poolRequest(req), replyTo(done)))
}

func poolRequest(r port.AssetRequest) commitpool.Request {
	return commitpool.Request{Character: int64(r.Character), RequestID: r.RequestID, Tick: r.Tick, ReceivedUnixMs: r.ReceivedUnixMs,
		Command: r.Command, Query: r.Query, View: r.View, Reserved: r.Reserved, Refused: r.Refused, NPC: r.NPC}
}

func replyTo(done func(port.AssetReply)) func(commitpool.Reply) {
	return func(r commitpool.Reply) {
		done(port.AssetReply{Result: r.Result, QueryReply: r.QueryReply, View: r.View, Err: r.Err})
	}
}

func busy(err error) error {
	if errors.Is(err, commitpool.ErrBusy) {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_BUSY, "%v", err)
	}
	return err
}

// bridgeHandler lets packages that log through *slog.Logger (asset/tx)
// write to the process logger, which redacts and adds context attributes.
type bridgeHandler struct {
	log   log.Logger
	attrs []slog.Attr
}

func (h bridgeHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h bridgeHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make([]slog.Attr, 0, len(h.attrs)+r.NumAttrs())
	attrs = append(attrs, h.attrs...)
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a)
		return true
	})
	switch {
	case r.Level >= slog.LevelError:
		h.log.Error(ctx, r.Message, attrs...)
	case r.Level >= slog.LevelWarn:
		h.log.Warn(ctx, r.Message, attrs...)
	case r.Level >= slog.LevelInfo:
		h.log.Info(ctx, r.Message, attrs...)
	default:
		h.log.Debug(ctx, r.Message, attrs...)
	}
	return nil
}

func (h bridgeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return bridgeHandler{log: h.log, attrs: append(append([]slog.Attr{}, h.attrs...), attrs...)}
}

// WithGroup is not used by the bridged packages; groups are flattened.
func (h bridgeHandler) WithGroup(string) slog.Handler { return h }
