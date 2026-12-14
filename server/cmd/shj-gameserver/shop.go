package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// registerShop adds the SHOP_BUY and SHOP_BUY_UNDO asset commands
// (P2-B10). Limits reset on the business day of the documented default
// zone (clock.DefaultZone, 05:00).
func registerShop(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter) error {
	ledger, _, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return err
	}
	cal, err := clock.LoadCalendar(clock.DefaultZone)
	if err != nil {
		return err
	}
	shops := p.shops
	return shop.Register(reg, shop.Deps{Catalog: func() shop.Catalog { return shops }, Ledger: ledger,
		Tests: accountdb.New(pool), Calendar: cal})
}
