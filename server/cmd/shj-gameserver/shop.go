package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// registerShop adds the SHOP_BUY and SHOP_BUY_UNDO asset commands
// (P2-B10) and returns the world's shop view over the same dependencies
// (P2-B10 他方请求②). Limits reset on the business day of the documented
// default zone (clock.DefaultZone, 05:00).
func registerShop(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter) (shopViews, error) {
	ledger, _, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return shopViews{}, err
	}
	cal, err := clock.LoadCalendar(clock.DefaultZone)
	if err != nil {
		return shopViews{}, err
	}
	shops, hash := p.shops, p.configHash
	deps := shop.Deps{Catalog: func() shop.Catalog { return shops }, Ledger: ledger,
		Tests: accountdb.New(pool), Calendar: cal}
	if err := shop.Register(reg, deps); err != nil {
		return shopViews{}, err
	}
	viewer, err := shop.NewViewer(deps, pool, clk, func() string { return hash })
	if err != nil {
		return shopViews{}, err
	}
	return shopViews{accounts: itemdb.New(pool), viewer: viewer}, nil
}
