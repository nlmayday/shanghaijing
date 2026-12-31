package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// registerLoot adds the server-built PICKUP command (P2-B06) with its
// pickup hooks (P2-B13: collect objectives) and the overflow that takes
// the tutorial weapon claimed with a full bag into the reward stash
// (ISS-331).
func registerLoot(reg *tx.Registry, p *prepared, overflow loot.Overflow, hooks ...loot.PickupHook) error {
	return loot.Register(reg, inventory.BindTemplates(p.snap), overflow, hooks...)
}

// newLootPort builds the kill settlement and ground drop transactions
// (P2-B06) behind the world's loot ports, replacing world/loot.Unavailable.
// A loot package that did not bind refuses every plan (logged once here).
// decorate fills the pickup answers' view fields like the commit pool's
// (ISS-410). timer records the pickups' stage latencies (pickupPath).
func newLootPort(p *prepared, pool *pgxpool.Pool, exec *tx.Executor, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter, logger log.Logger, cult loot.Cultivator, kills loot.KillHook,
	decorate func(*pb.AssetViewSync), timer loot.PickupTimer) (lootPort, error) {
	ledger, cur, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return lootPort{}, err
	}
	stacks := inventory.BindTemplates(p.snap)
	var catalog loot.Catalog = unboundCatalog{}
	if b := bind.Bind(p.snap); b.Loot.OK() {
		catalog = loot.ConfigCatalog{Loot: b.Loot.Params, Stacks: stacks, Currencies: cur}
	} else {
		catalog = unboundCatalog{reason: b.Loot.Err}
		logger.Warn(context.Background(), "loot: loot package did not bind; kill settlements are refused",
			slog.String("err", b.Loot.Err.Error()))
	}
	svc, err := loot.New(loot.Deps{Pool: pool, Exec: exec, Accounts: itemdb.New(pool), Ledger: ledger,
		Tests: accountdb.New(pool), Catalog: catalog, Clock: clk, IDs: ids, Events: events,
		Log: slog.New(bridgeHandler{log: logger}), CommitTimeout: p.assetTx.Config.CommitTimeout, Cultivator: cult,
		KillHook: kills, Decorate: decorate, Timer: timer})
	if err != nil {
		return lootPort{}, err
	}
	return lootPort{svc: svc}, nil
}

// pickupPath is the ground pickups' name on the asset metrics endpoint
// (gmapi README "资产命令分阶段耗时").
const pickupPath = "LOOT_PICKUP"

// unboundCatalog refuses every plan: the configuration's loot package did
// not bind, so no pool or grade can be checked.
type unboundCatalog struct{ reason error }

// CheckPlan implements loot.Catalog.
func (c unboundCatalog) CheckPlan(lootplan.Plan) error {
	return fmt.Errorf("%w: loot package not bound: %v", loot.ErrNotAllowed, c.reason)
}

// lootService is asset/loot.Service as the adapter uses it.
type lootService interface {
	SettleKill(ctx context.Context, p lootplan.Plan) (lootplan.SettleResult, error)
	Pickup(ctx context.Context, r lootplan.PickupRequest) (*pb.AssetCommandResult, error)
	Expire(ctx context.Context, r lootplan.ExpireRequest) (lootplan.ExpireResult, error)
	LiveDrops(ctx context.Context, mapInstance string) ([]lootplan.GroundDropRecord, error)
}

// lootPort adapts asset/loot to port.KillSettler and port.GroundLoot (asset
// may not import world): a *loot.Refusal is a definite *port.Error, any
// other error an unknown outcome.
type lootPort struct{ svc lootService }

var (
	_ port.KillSettler = lootPort{}
	_ port.GroundLoot  = lootPort{}
)

// SettleKill implements port.KillSettler.
func (a lootPort) SettleKill(ctx context.Context, p lootplan.Plan) (lootplan.SettleResult, error) {
	r, err := a.svc.SettleKill(ctx, p)
	return r, portErr(err)
}

// Pickup implements port.GroundLoot.
func (a lootPort) Pickup(ctx context.Context, r lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
	res, err := a.svc.Pickup(ctx, r)
	return res, portErr(err)
}

// Expire implements port.GroundLoot.
func (a lootPort) Expire(ctx context.Context, r lootplan.ExpireRequest) (lootplan.ExpireResult, error) {
	res, err := a.svc.Expire(ctx, r)
	return res, portErr(err)
}

// LiveDrops implements port.GroundLoot.
func (a lootPort) LiveDrops(ctx context.Context, m port.MapInstanceID) ([]lootplan.GroundDropRecord, error) {
	res, err := a.svc.LiveDrops(ctx, string(m))
	return res, portErr(err)
}

func portErr(err error) error {
	var r *loot.Refusal
	if errors.As(err, &r) {
		return port.Errorf(r.Code, "%s", r.Detail)
	}
	return err
}
