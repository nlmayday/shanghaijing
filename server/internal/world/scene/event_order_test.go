package scene_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// orderRig is a behave rig on the formal rows whose dummy bites with
// average attack 100 and whose player can take damage and heal.
func orderRig(t *testing.T) *behaveRig {
	t.Helper()
	r := newBehaveRig(t, behaveOpts{})
	setStat(r.dummy, attr.StatAtkMin, 100)
	setStat(r.dummy, attr.StatAtkMax, 100)
	setStat(r.dummy, attr.StatCritMult, 15000)
	setStat(r.pl, attr.StatDef, 60)
	r.pl.Attrs.SetAnchors(attr.NodeAnchors{Node: 1, K: 100})
	return r
}

// sameInstant puts on the player, in this order, a timed heal
// (potion_hp_regen) from itself, a damage over time (n02_venom_dot) from
// the dummy and a status (mark) from the dummy lasting one interval, all
// at now: the first heal tick, the first DOT tick and the status expiry
// fall due at the same instant.
func sameInstant(t *testing.T, r *behaveRig, hp int64) {
	t.Helper()
	r.apply(t, r.pl, r.pl, "potion_hp_regen")
	r.apply(t, r.dummy, r.pl, "n02_venom_dot")
	if err := r.sc.ApplyStatus(r.now(), r.dummy, r.pl, "mark", 1, 1000); err != nil {
		t.Fatal(err)
	}
	r.pl.Combat.HP = hp
}

// dotTick is one n02_venom_dot tick's HP damage on the player.
func dotTick(t *testing.T) int64 {
	t.Helper()
	r := orderRig(t)
	r.apply(t, r.dummy, r.pl, "n02_venom_dot")
	r.ticks(21)
	if len(*r.log) == 0 {
		t.Fatal("no DOT tick")
	}
	return (*r.log)[0].Applied.HPDamage
}

// TC-ORDER-001 on the runtime path: a status expiry, a heal tick and a
// lethal damage tick due at the same instant settle in the fixed order
// (time, class: expiry, damage, heal; entity; event sequence), whatever
// order they were applied in: the lethal tick lands before the heal, the
// player dies and is not healed; a replay gives the same events.
func TestEffectPhaseOrderTCORDER001(t *testing.T) {
	d := dotTick(t)
	run := func() ([]string, *behaveRig) {
		r := orderRig(t)
		sameInstant(t, r, d)
		r.ticks(21)
		var trace []string
		for _, ev := range r.ev.list {
			switch ev.Name {
			case "combat.damage.applied", eventHeal:
				trace = append(trace, fmt.Sprintf("%d %s", ev.ServerTick, ev.Name))
			}
		}
		return trace, r
	}
	trace, r := run()
	if r.pl.Alive || r.pl.Life == entity.LifeAlive {
		t.Fatalf("player alive with %d HP: the heal tick landed before the lethal tick (%q)", r.pl.Combat.HP, trace)
	}
	if r.sc.Stacks(nil, r.pl, "mark") != 0 {
		t.Fatal("the status outlived its expiry")
	}
	if len(r.ev.named(eventHeal)) != 0 {
		t.Fatalf("a heal settled on the dying player: %q", trace)
	}
	if again, _ := run(); !slices.Equal(again, trace) {
		t.Fatalf("replay %q, first %q", again, trace)
	}
}
