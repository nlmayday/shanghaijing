package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/loadout"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Manual and skill bar (P2-A09): SKILL_LOADOUT_SET and MANUAL_SWITCH on
// the asset kernel (the fee on the wallet ledger), and the world's reader
// of the committed loadout.

// bindLoadout binds the loadout rules; the skill and realm packages must
// bind.
func bindLoadout(p *prepared) (loadout.Rules, error) {
	b := bind.Bind(p.snap)
	if !b.Skill.OK() {
		return loadout.Rules{}, fmt.Errorf("loadout: skill package did not bind: %w", b.Skill.Err)
	}
	if !b.Realm.OK() {
		return loadout.Rules{}, fmt.Errorf("loadout: realm package did not bind: %w", b.Realm.Err)
	}
	return loadout.BindRules(p.snap, b.Skill.Params, b.Realm.Params)
}

// registerLoadout binds the loadout rules and registers SKILL_LOADOUT_SET
// and MANUAL_SWITCH with them.
func registerLoadout(reg *tx.Registry, p *prepared, pool *pgxpool.Pool, clk clock.Clock,
	ids id.Generator, events telemetry.Emitter) (loadout.Rules, error) {
	rules, err := bindLoadout(p)
	if err != nil {
		return loadout.Rules{}, err
	}
	ledger, _, err := newLedger(p, pool, clk, ids, events)
	if err != nil {
		return loadout.Rules{}, err
	}
	return rules, loadout.Register(reg, loadout.Deps{Rules: rules, Ledger: ledger, Tests: accountdb.New(pool)})
}

// loadoutReader is the world's port.Loadouts over loadout.Reader.
type loadoutReader struct {
	rd interface {
		Read(ctx context.Context, character int64) (loadout.Saved, error)
	}
}

var _ port.Loadouts = loadoutReader{}

// Loadout implements port.Loadouts.
func (r loadoutReader) Loadout(ctx context.Context, c port.CharacterID) (port.SavedLoadout, error) {
	s, err := r.rd.Read(ctx, int64(c))
	if err != nil {
		return port.SavedLoadout{}, fmt.Errorf("skill loadout of %d: %w", c, err)
	}
	return port.SavedLoadout{Version: uint64(max(s.Version, 0)), Found: s.Found, Manual: s.Manual,
		Bar: s.Bar, Switch: s.Switch}, nil
}
