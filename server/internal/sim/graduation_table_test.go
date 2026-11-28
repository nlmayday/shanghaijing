package sim

import (
	"math"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// The exact outcome table of one equipment draw agrees with
// loot.ResolveDeath sampled at a fixed seed: per slot, per grade, set and
// unique replacement (the table is built from loot.Params and must follow
// the rule, 10 §10.3, 21 §6, §7).
func TestOutcomeTableMatchesResolveDeath(t *testing.T) {
	p := formalBundle(t).Loot.Params
	cases := []loot.DeathEvent{
		{MonsterID: "m304", Tier: "ELITE", Node: 9, Eligible: 1},
		{MonsterID: "m508", Tier: "REGION_BOSS", Node: 18, Eligible: 1},
	}
	const n = 60_000
	for _, ev := range cases {
		tab, err := outcomeDistribution(p, ev)
		if err != nil {
			t.Fatal(err)
		}
		tp, _ := tierProfile(p, ev.Tier)
		want := map[string]float64{}
		for o, pr := range tab {
			for _, k := range outcomeKeys(p, o) {
				want[k] += pr * float64(tp.EquipRolls) * tp.EquipChance.Float64()
			}
		}
		got := map[string]float64{}
		for i := range n {
			ev.EventID = uint64(i) + 1
			ev.GenEventIDs = []uint64{ev.EventID * 16, ev.EventID*16 + 1, ev.EventID*16 + 2, ev.EventID*16 + 3, ev.EventID*16 + 4}
			r, err := loot.ResolveDeath(p, ev, contract.PlatformStreams{})
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range r.Equipment {
				o := outcomeOf(p, e.Slot, e.Template, e.Grade, e.SetID, e.UniqueID)
				for _, k := range outcomeKeys(p, o) {
					got[k]++
				}
			}
		}
		for k, w := range want {
			mean := w * n
			if sd := math.Sqrt(mean); math.Abs(got[k]-mean) > 5*sd+3 {
				t.Errorf("%s %s: sampled %v, table %.1f", ev.MonsterID, k, got[k], mean)
			}
		}
	}
}
