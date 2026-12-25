package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// 10 §4, §7 (P2-A10): a monster that gives up its fight (the AI's leash
// reset, ai.Host.GaveUp) loses its effective first-hit ownership at once.
func TestLeashResetClearsFirstHit(t *testing.T) {
	r := newLootRig(t)
	r.dummy.Combat.HP = 1_000_000
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	for range 20 {
		r.tick()
	}
	f := r.book.Fights()
	now := int64(r.at())
	release := r.book.ReleaseOf(r.dummy.Template)
	if got := f.Owner(uint64(r.dummy.ID), now, release); got.Kind != lootplan.OwnerCharacter {
		t.Fatalf("owner after the hit %+v, want the attacker", got)
	}
	r.sc.GaveUp(r.dummy)
	if got := f.Owner(uint64(r.dummy.ID), now, release); got.Kind != lootplan.OwnerNone {
		t.Fatalf("owner after the leash reset %+v, want none", got)
	}
}

// 10 §6 末段 (P2-A10): an affix changes the fight, not the drop: an
// affixed monster's death plan rolls exactly what the plain one's does.
func TestAffixAddsNoLootRolls(t *testing.T) {
	plain := newLootRig(t)
	plain.killDummy(t)
	rich := newLootRig(t)
	set, err := affix.SetFrom([]map[string]any{{"affix_id": "hard_shell", "extra_loot_rolls": int64(0), "modifiers": []any{
		map[string]any{"kind": "STAT_RATIO", "stat_id": "DEF", "value_bps": int64(2000)}}}})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := set.Get("hard_shell")
	if err := spawn.Affixed(rich.dummy, a); err != nil {
		t.Fatal(err)
	}
	rich.killDummy(t)
	if len(plain.plans) != 1 || len(rich.plans) != 1 {
		t.Fatalf("plans %d and %d", len(plain.plans), len(rich.plans))
	}
	p, q := plain.plans[0], rich.plans[0]
	if len(p.Rolls) != len(q.Rolls) || len(p.GenEventIDs) != len(q.GenEventIDs) || len(p.Drops) != len(q.Drops) {
		t.Fatalf("plain rolls %d gen %d drops %d, affixed %d %d %d", len(p.Rolls), len(p.GenEventIDs), len(p.Drops),
			len(q.Rolls), len(q.GenEventIDs), len(q.Drops))
	}
}
