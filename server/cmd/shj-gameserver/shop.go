package main

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// registerShop adds the SHOP_BUY, SHOP_BUY_UNDO (P2-B10), SHOP_SELL and
// SHOP_BUYBACK (P2-B11) asset commands and returns the world's shop view
// over the same dependencies (P2-B10 他方请求②) and the buyback expiry
// sweep (P2-B11), which runs at the asset kernel's clean-up cadence
// (ASSET-TX-V1). Limits reset on the business day of the documented
// default zone (clock.DefaultZone, 05:00).
func registerShop(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter, sl *slog.Logger) (shopViews, *shop.Expirer, error) {
	ledger, _, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return shopViews{}, nil, err
	}
	cal, err := clock.LoadCalendar(clock.DefaultZone)
	if err != nil {
		return shopViews{}, nil, err
	}
	shops, buyback, hash := p.shops, p.buyback, p.configHash
	deps := shop.Deps{Catalog: func() shop.Catalog { return shops }, Ledger: ledger,
		Tests: accountdb.New(pool), Calendar: cal, Buyback: func() bind.Buyback { return buyback }}
	if err := shop.Register(reg, deps); err != nil {
		return shopViews{}, nil, err
	}
	viewer, err := shop.NewViewer(deps, pool, clk, func() string { return hash })
	if err != nil {
		return shopViews{}, nil, err
	}
	expirer, err := shop.NewExpirer(shop.ExpirerDeps{Pool: pool, Clock: clk, IDs: ids, Events: events,
		ConfigHash: func() string { return hash }, Batch: p.assetTx.CleanupBatch, Interval: p.assetTx.CleanupInterval,
		Log: sl})
	if err != nil {
		return shopViews{}, nil, err
	}
	accounts := itemdb.New(pool)
	return shopViews{accounts: accounts, viewer: viewer,
		sells: sellPreviews{accounts: accounts, previews: viewer}}, expirer, nil
}
