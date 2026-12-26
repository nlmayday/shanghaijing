package main

import (
	"context"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Realm growth (P2-B09): the rules bound for this environment (the
// temporary breakthrough switch is open only in dev and test), the
// REALM_BREAKTHROUGH handler, the cultivator the kill settlement posts
// through, and the world's progress reader.

// bindGrowth binds the realm rules; the realm package must bind.
func bindGrowth(p *prepared) (realm.Rules, error) {
	b := bind.Bind(p.snap)
	if !b.Realm.OK() {
		return realm.Rules{}, fmt.Errorf("realm: realm package did not bind: %w", b.Realm.Err)
	}
	return realm.BindRules(p.snap, b.Realm.Params, string(p.s.env))
}

// registerRealm registers REALM_BREAKTHROUGH with the P2 eligibility (full
// cultivation), the inventory capacities and the account test marks (the
// arrival events carry them, ISS-285).
func registerRealm(reg *tx.Registry, rules realm.Rules, p *prepared, tests realm.TestAccounts) error {
	return realm.Register(reg, realm.Deps{Rules: rules, Capacities: p.inventory, Tests: tests})
}

// realmCultivator is loot.Cultivator over domain/realm: the kill
// settlement's cultivation moves the realm node in its transaction.
type realmCultivator struct{ rules realm.Rules }

var _ loot.Cultivator = realmCultivator{}

// Credit implements loot.Cultivator.
func (c realmCultivator) Credit(ctx context.Context, q tx.Querier, e lootdb.Cultivation) (lootdb.Posted, []telemetry.Event, error) {
	p, err := c.rules.Credit(ctx, q, realm.Entry{EntryID: e.EntryID, CharacterID: e.CharacterID, Amount: e.Amount,
		BaseAmount: e.BaseAmount, Multipliers: e.Multipliers, Source: rrealm.CultivationSource(e.Source),
		BusinessType: e.BusinessType, BusinessID: e.BusinessID, Leg: e.Leg, SourceClass: e.SourceClass,
		RequestID: e.RequestID, RootEventID: e.RootEventID, ConfigHash: e.ConfigHash, CreatedAt: e.CreatedAt})
	if err != nil {
		return lootdb.Posted{}, nil, err
	}
	posted := e
	posted.Amount = p.Amount // what reached the character (P2-B09c)
	return lootdb.Posted{Cultivation: posted, Before: p.Before, After: p.After, NodeBefore: int(p.NodeBefore),
		NodeAfter: int(p.NodeAfter)}, p.Events, nil
}

// progressReader is the world's port.Growth over realm.Reader.
type progressReader struct {
	rd interface {
		State(ctx context.Context, character int64) (realm.State, error)
	}
}

var _ port.Growth = progressReader{}

// Progress implements port.Growth.
func (r progressReader) Progress(ctx context.Context, c port.CharacterID) (port.Progress, error) {
	st, err := r.rd.State(ctx, int64(c))
	if err != nil {
		return port.Progress{}, fmt.Errorf("progress of %d: %w", c, err)
	}
	return port.Progress{Version: uint64(max(st.Version, 0)), Node: st.Node, Cultivation: st.Cultivation,
		Required: st.Required, Next: st.Next, Ready: st.Ready, Enabled: st.Enabled, Full: st.Full, NameKey: st.NameKey}, nil
}
