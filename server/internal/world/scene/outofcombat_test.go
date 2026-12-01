package scene_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// When a player's combat session ends (combat.session.ended), the school
// resources it holds and those it put on others go (破绽 on the dummy,
// 剑气 on itself); a handler instance of such a status gets OnExpire
// OUT_OF_COMBAT. Another source's 破绽 on the same target stays.
func TestSchoolResourcesEndOutOfCombat(t *testing.T) {
	var calls []string
	put := false
	setup := probe{name: "setup", calls: &[]string{}, commit: func(ctx api.Context, c api.Cast) error {
		if put {
			return nil
		}
		put = true
		if _, err := ctx.AddSchoolResource(3, "flaw", 1); err != nil {
			return err
		}
		if _, err := ctx.AddSchoolResource(c.Caster, "sword_qi", 2); err != nil {
			return err
		}
		return ctx.ApplyEffect(api.EffectSpec{Target: c.Caster, Effect: "probe_res"})
	}}
	row := probeRow("probe_res", nil)
	row["status_id"] = "sword_qi"
	reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"setup": setup},
		map[api.HandlerID]api.EffectHandler{"probe_res": recorder{id: "probe_res", calls: &calls}})
	r := newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "setup"}, effects: []map[string]any{row}})
	if err := r.sc.ApplyStatus(r.cur(), r.peer, r.dummy, "flaw", 1, 0); err != nil {
		t.Fatal(err)
	}
	r.castFully("qmj_a1")
	if !r.sc.InCombat(r.pl) || r.sc.Stacks(r.pl, r.dummy, "flaw") != 1 || r.sc.Stacks(nil, r.pl, "sword_qi") == 0 {
		t.Fatalf("setup: in combat %v, flaw %d, sword qi %d", r.sc.InCombat(r.pl), r.sc.Stacks(r.pl, r.dummy, "flaw"),
			r.sc.Stacks(nil, r.pl, "sword_qi"))
	}
	r.ticks(120) // 6 s: the PVE window (5 s) has passed
	if r.sc.InCombat(r.pl) || len(r.ev.named("combat.session.ended")) != 1 {
		t.Fatal("the session did not end")
	}
	if n := r.sc.Stacks(r.pl, r.dummy, "flaw"); n != 0 {
		t.Fatalf("the player's 破绽 on the dummy: %d layers", n)
	}
	if n := r.sc.Stacks(r.peer, r.dummy, "flaw"); n != 1 {
		t.Fatalf("another source's 破绽: %d layers", n)
	}
	if n := r.sc.Stacks(nil, r.pl, "sword_qi"); n != 0 {
		t.Fatalf("剑气 after leaving combat: %d layers", n)
	}
	if count(calls, fmt.Sprintf("probe_res expire %d %s", r.pl.ID, api.EndOutOfCombat)) != 1 {
		t.Fatalf("handler calls %q", calls)
	}
}
