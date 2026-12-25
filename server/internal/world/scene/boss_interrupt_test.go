package scene_test

import (
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// ISS-337② extension (总指挥 2026-12-26): a region boss's heavy cast is
// interruptible, and an interrupt does not chain. The control DR (100%,
// 50%, 25%, immune within control_dr.reset_ms) still lets the second and
// third control interrupt, and the halved cooldown after an interrupt
// brings the same windup back within the DR window, so the guard is a
// skill column: interrupt_guard_next_cast makes the next windup of an
// interrupted skill take no interrupt; the windup after that is open again.

// bossHeavy is w01_fan_m108 configured as an interruptible heavy cast; guard
// adds the interrupt guard.
func bossHeavy(guard bool) map[string]map[string]any {
	// The guard is set either way: the formal row carries it since
	// 总指挥 2026-12-26, so the unguarded case must switch it off.
	cols := map[string]any{"interruptible": true, "tags": []any{"feel.hit_heavy"}, "interrupt_guard_next_cast": guard}
	return map[string]map[string]any{"w01_fan_m108": cols}
}

// untilReady ticks until the dummy can cast skill again.
func (r *mechanicRig) untilReady(t *testing.T, skill build.SkillID) {
	t.Helper()
	for range 600 {
		cd, ok := r.dummy.Combat.CooldownOf(string(skill))
		if !r.dummy.Cast.Active && (!ok || cd.ReadyAt <= r.at()) && !r.dummy.Combat.CC.Hard {
			return
		}
		r.tick()
	}
	t.Fatalf("%s never ready", skill)
}

// interruptOnce winds the boss skill up and stuns it out of the windup.
func (r *mechanicRig) interruptOnce(t *testing.T, skill build.SkillID) {
	t.Helper()
	r.windup(t, skill)
	r.apply(t, r.pl, r.dummy, "t_stun")
	if r.dummy.Cast.Active {
		t.Fatalf("the stun did not interrupt the %s windup", skill)
	}
	r.untilGone(t, r.dummy, "stun")
	r.untilReady(t, skill)
}

func TestInterruptGuardNextWindup(t *testing.T) {
	r := newMechanicRigWith(t, "m108", bossHeavy(true))
	r.interruptOnce(t, "w01_fan_m108")
	if q := r.controller(t); !q.MechanicMark || q.Mechanic != 1 {
		t.Fatalf("controller %+v, want the mechanic mark and one mechanic action", q)
	}
	// Second windup: guarded, told as not interruptible, the stun lands
	// (DR step 2) but the cast goes on.
	r.tick()
	if code := r.sc.Cast(r.dummy, "w01_fan_m108", r.pl.ID); code != 0 {
		t.Fatalf("second cast: %v", code)
	}
	if !r.dummy.Cast.Active || r.dummy.Cast.Interruptible {
		t.Fatalf("second windup active %v interruptible %v, want a guarded windup", r.dummy.Cast.Active, r.dummy.Cast.Interruptible)
	}
	r.apply(t, r.pl, r.dummy, "t_stun")
	if !r.dummy.Cast.Active {
		t.Fatal("the guarded windup was interrupted")
	}
	if q := r.controller(t); q.Mechanic != 1 {
		t.Fatalf("controller %+v, want still one mechanic action", q)
	}
	// Third windup: the guard was spent on the second one.
	r.untilGone(t, r.dummy, "stun")
	r.untilReady(t, "w01_fan_m108")
	r.windup(t, "w01_fan_m108")
	r.apply(t, r.pl, r.dummy, "t_stun")
	if r.dummy.Cast.Active {
		t.Fatal("the third windup took no interrupt")
	}
}

// Without the column the existing mechanisms let the same windup be
// interrupted twice in a row: the guard is what stops the chain.
func TestNoGuardSecondWindupInterruptible(t *testing.T) {
	r := newMechanicRigWith(t, "m108", bossHeavy(false))
	r.interruptOnce(t, "w01_fan_m108")
	r.windup(t, "w01_fan_m108")
	r.apply(t, r.pl, r.dummy, "t_stun") // DR step 2: still interrupts
	if r.dummy.Cast.Active {
		t.Fatal("the second windup was not interrupted without the guard")
	}
}

// The formal configuration: normal and elite monster skills stay
// non-interruptible; a region boss skill is interruptible only when it is a
// heavy cast (gamedata.HeavyTags), and then it carries the guard.
func TestMonsterInterruptibleConfig(t *testing.T) {
	bk, _, _ := combatKit(t)
	rank := map[string]string{}
	for _, r := range formalCombat.snap.ActiveRows("monster/monster_templates") {
		rank[fmt.Sprint(r["monster_id"])] = fmt.Sprint(r["rank"])
	}
	checked := 0
	for _, r := range formalCombat.snap.ActiveRows("skill/skills") {
		owner, ok := r["monster_owner"].(string)
		if !ok || owner == "" {
			continue
		}
		checked++
		if r["interruptible"] != true {
			continue
		}
		id := fmt.Sprint(r["skill_id"])
		en, _ := bk.Entry(build.SkillID(id))
		switch {
		case rank[owner] != "REGION_BOSS":
			t.Errorf("%s of %s (%s) is interruptible", id, owner, rank[owner])
		case en == nil || !en.HeavyCast:
			t.Errorf("region boss skill %s is interruptible but not a heavy cast", id)
		case !en.InterruptGuard:
			t.Errorf("region boss skill %s is interruptible without interrupt_guard_next_cast", id)
		}
	}
	if checked == 0 {
		t.Fatal("no monster skill rows")
	}
}

// 总指挥 2026-12-26: the heavy casts of the region bosses are w01_fan_m108
// and w02_tide_m208, on the formal configuration with no column overlay: an
// interrupt sets the mechanic mark, the next windup is guarded.
func TestRegionBossHeavyCastsFormal(t *testing.T) {
	for _, c := range []struct{ mob, skill string }{{"m108", "w01_fan_m108"}, {"m208", "w02_tide_m208"}} {
		t.Run(c.skill, func(t *testing.T) {
			r := newMechanicRigWith(t, c.mob, nil)
			sk := build.SkillID(c.skill)
			r.interruptOnce(t, sk)
			if q := r.controller(t); !q.MechanicMark || q.Mechanic != 1 {
				t.Fatalf("controller %+v, want the mechanic mark", q)
			}
			r.tick()
			if code := r.sc.Cast(r.dummy, sk, r.pl.ID); code != 0 {
				t.Fatalf("second cast: %v", code)
			}
			r.apply(t, r.pl, r.dummy, "t_stun")
			if !r.dummy.Cast.Active {
				t.Fatal("the second windup was interrupted")
			}
		})
	}
}
