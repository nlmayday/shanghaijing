package loot_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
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

// cappingCultivator stands in for domain/realm at a boundary (P2-B09c):
// it writes the entry with cut off the offer (amount = offer − cut, at
// least 0) and offered_amount = the offer, as domain/realm.Credit does.
type cappingCultivator struct{ cut int64 }

func (f cappingCultivator) Credit(ctx context.Context, q tx.Querier, c lootdb.Cultivation) (lootdb.Posted, []telemetry.Event, error) {
	amount := max(c.Amount-f.cut, 0)
	_, err := q.Exec(ctx, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
		multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class, request_id,
		root_event_id, config_hash, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, 0, $3, 1, 1, $7, $8, $9, $10, $11, $12, $13, $14)`,
		c.EntryID, c.CharacterID, amount, c.Amount, c.BaseAmount, c.Multipliers, c.BusinessType, c.BusinessID, c.Leg,
		c.SourceClass, c.RequestID, c.RootEventID, c.ConfigHash, c.CreatedAt)
	if err != nil {
		return lootdb.Posted{}, nil, err
	}
	posted := c
	posted.Amount = amount
	return lootdb.Posted{Cultivation: posted, After: amount, NodeBefore: 1, NodeAfter: 1}, nil, nil
}

// The settlement result carries each recipient's committed cultivation
// (what reached it and the offer, P2-B09c), and a replay reads the same
// back from cultivation_entries: the world tells the player the real
// amount and the cut, never the plan's grant.
func TestSettleResultCarriesCommittedCultivation(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		death uint64
		cut   int64
		want  lootplan.CultivationCredit
	}{
		{"whole", 1111, 0, lootplan.CultivationCredit{CharacterID: charA, Amount: 10, Offered: 10}},
		{"partly cut", 1112, 6, lootplan.CultivationCredit{CharacterID: charA, Amount: 4, Offered: 10}},
		{"wholly cut", 1113, 10, lootplan.CultivationCredit{CharacterID: charA, Amount: 0, Offered: 10}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := newEnv(t, func(d *loot.Deps) { d.Cultivator = cappingCultivator{cut: c.cut} })
			p := plan(c.death, charA)
			first := v.settle(t, p)
			if !slices.Equal(first.Cultivation, []lootplan.CultivationCredit{c.want}) {
				t.Fatalf("committed result cultivation %+v, want %+v", first.Cultivation, c.want)
			}
			again := v.settle(t, p)
			if !again.Replayed || !slices.Equal(again.Cultivation, []lootplan.CultivationCredit{c.want}) {
				t.Fatalf("replayed %v cultivation %+v, want %+v", again.Replayed, again.Cultivation, c.want)
			}
		})
	}
}

// Without the cultivator (no cap) the whole grant arrives.
func TestSettleResultCultivationWithoutCultivator(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	res := v.settle(t, plan(1114, charA))
	want := []lootplan.CultivationCredit{{CharacterID: charA, Amount: 10, Offered: 10}}
	if !slices.Equal(res.Cultivation, want) {
		t.Fatalf("cultivation %+v, want %+v", res.Cultivation, want)
	}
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
