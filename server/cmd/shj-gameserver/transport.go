package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/transport"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/relocdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// currenciesTable is eco/currencies (06_data/04 §10.1).
const currenciesTable = "eco/currencies"

// mapLandings resolves a route's spawn point on the baked maps run by this
// process (transport.Landings): a route to a map not loaded here answers
// false, and the world refuses it before the fee anyway (P2-A15).
type mapLandings map[string]*mapdata.Map

// Landing implements transport.Landings.
func (m mapLandings) Landing(mapID, spawnID string) (int32, int32, bool) {
	mp, ok := m[mapID]
	if !ok {
		return 0, 0, false
	}
	sp, ok := mp.SpawnPoint(spawnID)
	if !ok {
		return 0, 0, false
	}
	return int32(sp.Center.X), int32(sp.Center.Y), true
}

// registerTransport adds the TELEPORT asset command (P2-B12).
func registerTransport(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter) error {
	ledger, _, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return err
	}
	tests := accountdb.New(pool)
	return transport.Register(reg, transport.Deps{Routes: p.transport, Landings: p.landings, Ledger: ledger, Tests: tests,
		Mover: relocdb.Mover{}})
}

// newLedger is the wallet ledger on eco/currencies (shared by TELEPORT and
// the kill settlement).
func newLedger(p *prepared, pool *pgxpool.Pool, clk clock.Clock, ids id.Generator,
	events telemetry.Emitter) (*wallet.Ledger, wallet.Currencies, error) {
	cur, err := wallet.CurrenciesFromRows(p.snap.ActiveRows(currenciesTable))
	if err != nil {
		return nil, wallet.Currencies{}, err
	}
	ledger, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(pool), Clock: clk, IDs: ids, Currencies: cur,
		TestAccounts: accountdb.New(pool), Events: events})
	if err != nil {
		return nil, wallet.Currencies{}, err
	}
	return ledger, cur, nil
}
