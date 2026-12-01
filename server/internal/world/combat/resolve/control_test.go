package resolve_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
)

func ctlHit(ev uint64, crit int64) resolve.Input {
	return resolve.Input{EventID: ev, HitSeq: 1, Attacker: tcAttacker(map[attr.StatID]int64{attr.StatCritChance: crit,
		attr.StatAtkMin: 80, attr.StatAtkMax: 120}), Target: ent(2, 100, map[attr.StatID]int64{attr.StatDef: 60}), Contract: &tcSkill,
		Scene: combat.ScenePVE}
}

// Without a control nothing is forced and the streams are seeded by the
// cast's event; forced crit, forced no-crit and a fixed seed change the
// outcome as asked and mark the detail (TR-21, P1-A20).
func TestResolveRandomControl(t *testing.T) {
	r := newResolver(t, nil)
	for ev := uint64(1); ev <= 30; ev++ {
		d := mustResolve(t, r, ctlHit(ev, 5000))
		if d.Forced || d.RNGEvent != ev || d.In.EventID != ev {
			t.Fatalf("uncontrolled event %d: forced %v rng event %d input %d", ev, d.Forced, d.RNGEvent, d.In.EventID)
		}
	}
	r.SetControl(resolve.Control{Crit: resolve.CritAlways})
	for ev := uint64(1); ev <= 30; ev++ {
		d := mustResolve(t, r, ctlHit(ev, 0))
		if !d.Hit.Critical || !d.Forced || d.Control.Crit != resolve.CritAlways {
			t.Fatalf("forced crit event %d: crit %v forced %v control %+v", ev, d.Hit.Critical, d.Forced, d.Control)
		}
	}
	noCrit := ctlHit(1, 5000)
	noCrit.NoCrit = true
	if d := mustResolve(t, r, noCrit); d.Hit.Critical {
		t.Fatal("forced crit on a hit that cannot crit")
	}
	r.SetControl(resolve.Control{Crit: resolve.CritNever})
	for ev := uint64(1); ev <= 30; ev++ {
		if d := mustResolve(t, r, ctlHit(ev, 10_000)); d.Hit.Critical || !d.Forced {
			t.Fatalf("forced no-crit event %d: crit %v forced %v", ev, d.Hit.Critical, d.Forced)
		}
	}
	r.SetControl(resolve.Control{Seed: 777})
	a := mustResolve(t, r, ctlHit(5, 5000)).Clone()
	b := mustResolve(t, r, ctlHit(9, 5000)).Clone()
	if a.Hit.AttackSample != b.Hit.AttackSample || a.Hit.Critical != b.Hit.Critical || a.RNGEvent != 777 || !a.Forced || a.In.EventID != 777 {
		t.Fatalf("fixed seed: samples %v/%v rng event %d forced %v", a.Hit.AttackSample, b.Hit.AttackSample, a.RNGEvent, a.Forced)
	}
	if a.EventID != 5 || b.EventID != 9 {
		t.Fatalf("fixed seed changed the cast events: %d %d", a.EventID, b.EventID)
	}
	r.SetControl(resolve.Control{})
	if d := mustResolve(t, r, ctlHit(5, 5000)); d.Forced || d.RNGEvent != 5 {
		t.Fatalf("cleared control: forced %v rng event %d", d.Forced, d.RNGEvent)
	}
}
