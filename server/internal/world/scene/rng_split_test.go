package scene_test

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// lootOutcome is what RNG_LOOT and RNG_GEN decided for a plan: draws,
// grants, drop contents and instance generation (times left out).
type lootOutcome struct {
	Death  lootplan.DeathEventID
	GenIDs []uint64
	Grants []lootplan.Grant
	Rolls  []lootplan.RollAudit
	Drops  []lootplan.Drop
}

func outcomeOf(p lootplan.Plan) lootOutcome {
	o := lootOutcome{Death: p.DeathEvent, GenIDs: p.GenEventIDs, Grants: p.Grants, Rolls: p.Rolls}
	for _, d := range p.Drops {
		d.ProtectedUntilUnixMs, d.ExpiresAtUnixMs = 0, 0
		o.Drops = append(o.Drops, d)
	}
	return o
}

// TC-RNG-001 on the runtime path (05 §3.3): the same death, once after
// the killer's combat side drew ten more settlements' worth of RNG_COMBAT,
// plans the same loot and generates the same instances: the three streams
// do not move one another.
func TestLootUnmovedByCombatDrawsTCRNG001(t *testing.T) {
	const extra, gap = 10, 20
	kill := func(strike bool) lootOutcome {
		r := newLootRig(t)
		for range extra {
			if strike {
				r.tick(r.submit("qmj_a0", r.dummy.ID))
			} else {
				r.tick()
			}
			r.ticks(gap)
		}
		r.killDummy(t)
		if hits := len(r.ev.named("combat.damage.applied")); strike && hits != extra+1 || !strike && hits != 1 {
			t.Fatalf("test setup: %d settlements (strike %v)", hits, strike)
		}
		if len(r.plans) != 1 {
			t.Fatalf("%d plans", len(r.plans))
		}
		return outcomeOf(r.plans[0])
	}
	quiet, busy := kill(false), kill(true)
	if len(quiet.Rolls) == 0 {
		t.Fatal("test setup: the death drew nothing")
	}
	if !reflect.DeepEqual(quiet, busy) {
		t.Fatalf("loot moved by combat draws:\nquiet %+v\nbusy  %+v", quiet, busy)
	}
}
