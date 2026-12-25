package world

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
)

// noEnv: no pending asset commands, no test accounts.
type noEnv struct{}

func (noEnv) Pending(int64) bool     { return false }
func (noEnv) TestAccount(int64) bool { return false }

// The game server's kill settlement book registers CONTRIBUTION
// (P2-A12b): a W01 region boss death is planned with the contribution
// attribution, the shared pool to the qualified only (CONTRACT.md §6).
func TestLootBookPlansRegionBoss(t *testing.T) {
	rt := formalRuntime(t, Options{})
	b := rt.lootBook(id.NewSequence(1))
	if b == nil {
		t.Fatal("no kill settlement book")
	}
	const boss = 70
	b.Fights().Damaged(boss, 100, 0, 9950, 1000, 0)
	b.Fights().Damaged(boss, 200, 0, 50, 2000, 0) // the last hit only
	if !b.Died(loot.Corpse{MonsterEntityID: boss, Template: "m108", MapID: "w01", MapInstance: "w01", Region: "qingqiu",
		Node: 1, KilledAtUnixMs: 2000}) {
		t.Fatal("boss death not booked")
	}
	plans, errs := b.Step(3000, noEnv{})
	if len(errs) != 0 || len(plans) != 1 {
		t.Fatalf("plans %d, errors %v", len(plans), errs)
	}
	a := plans[0].Attribution
	if a.Rule != lootplan.RuleContribution || len(a.Eligible) != 1 || a.Eligible[0] != 100 {
		t.Fatalf("attribution %+v", a)
	}
	for _, g := range plans[0].Grants {
		if g.CharacterID != 100 {
			t.Fatalf("grant %+v", g)
		}
	}
}
