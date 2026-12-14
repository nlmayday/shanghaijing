package loot_test

import (
	"context"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// fakeCultivator stands in for domain/realm (P2-B09): it records the
// entries it got inside the settlement transaction, writes nothing, says
// the character reached node 2 and returns one node event.
type fakeCultivator struct {
	mu    sync.Mutex
	calls []lootdb.Cultivation
}

func (f *fakeCultivator) Credit(_ context.Context, _ tx.Querier, c lootdb.Cultivation) (lootdb.Posted, []telemetry.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
	ev := telemetry.Event{Name: "progress.node.reached", Class: telemetry.ClassBusiness, Character: c.CharacterID,
		OccurredUnixMs: c.CreatedAt.UnixMilli(), RequestID: c.RequestID, RootEventID: c.RootEventID,
		Fields: []telemetry.Field{telemetry.Int("node_id", 2), telemetry.String("cause", "CULTIVATION")}}
	return lootdb.Posted{Cultivation: c, After: 0, NodeBefore: 1, NodeAfter: 2}, []telemetry.Event{ev}, nil
}

// The settlement posts cultivation through the injected cultivator
// (domain/realm moves the node) and emits the events it returns after the
// commit, with the recipient's account.
func TestSettleCreditsThroughTheCultivator(t *testing.T) {
	t.Parallel()
	c := &fakeCultivator{}
	v := newEnv(t, func(d *loot.Deps) { d.Cultivator = c })
	v.settle(t, plan(1101, charA))
	c.mu.Lock()
	calls := len(c.calls)
	c.mu.Unlock()
	if calls != 1 || c.calls[0].CharacterID != charA || c.calls[0].Amount != 10 || c.calls[0].Source != "KILL" {
		t.Fatalf("cultivator calls %+v", c.calls)
	}
	nodes := v.events.named("progress.node.reached")
	if len(nodes) != 1 || nodes[0].Account != acctA {
		t.Fatalf("node events %+v", nodes)
	}
	if errs := v.events.refusals(); len(errs) != 0 {
		t.Errorf("events refused: %v", errs)
	}
}
