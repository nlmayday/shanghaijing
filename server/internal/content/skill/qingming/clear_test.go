package qingming_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 破绽 goes with its holder's death (status death_map_change REMOVE).
func TestFlawClearedOnDeath(t *testing.T) {
	need := int(configRow(t, "qmj_sha_lianqi").i64(t, "flat_value"))
	// The same script on a dummy that cannot die measures the damage of the
	// node's hits; the second run's dummy has exactly one HP more, so it
	// carries 破绽 and dies on the next hit (same seed, same draws).
	script := func(hp int64) (combattest.Fixture, api.EntityID, api.EntityID) {
		f := fixture(t, nil)
		me := caster(f, manualSha)
		d := f.Dummy(combattest.DummySpec{HPMax: hp, At: east(2000)})
		for range need {
			basicHit(t, f, me, d)
		}
		return f, me, d
	}
	f, me, _ := script(bigHP)
	var dealt int64
	for _, h := range hitsBy(f, me, "qmj_a0") {
		dealt += h.Report.Applied.HPDamage
	}
	f, me, d := script(dealt + 1)
	if f.HP(d) != 1 || f.Stacks(d, statusFlaw) != 1 {
		t.Fatalf("before the kill: HP %d, 破绽 %d", f.HP(d), f.Stacks(d, statusFlaw))
	}
	basicHit(t, f, me, d)
	if f.HP(d) > 0 {
		t.Fatal("the dummy survived")
	}
	if f.Stacks(d, statusFlaw) != 0 {
		t.Fatal("破绽 stayed on a dead target")
	}
}

// Leaving combat ends the hit count toward the next 破绽: after the
// swordsman leaves combat the node's count starts again.
func TestFlawCountClearedOnCombatEnd(t *testing.T) {
	f := fixture(t, nil)
	me := caster(f, manualSha)
	need := int(configRow(t, "qmj_sha_lianqi").i64(t, "flat_value"))
	d := dummy(f, east(2000))
	for range need - 1 {
		basicHit(t, f, me, d)
	}
	f.Advance(pveWindow(t) + tick(t))
	basicHit(t, f, me, d)
	if f.Stacks(d, statusFlaw) != 0 {
		t.Fatal("hits from before leaving combat still counted toward 破绽")
	}
}
