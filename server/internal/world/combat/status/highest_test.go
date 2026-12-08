package status_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/status"
)

// ISS-273② (总指挥裁决 2026-12-08): HIGHEST statuses keep one instance per
// source; the effective one (in Effects) is the strongest still running,
// the others wait in Held and the next strongest takes over when the
// strongest ends.

// zoneSlow is a slow zone's slow on holder: no expiry, from the holder
// itself, no skill (scene keepHazard).
func zoneSlow(holder status.EntityID, value int64) status.Instance {
	return status.Instance{Effect: "zone_slow", Status: "slow", Source: holder, Stacks: 1, Value: value}
}

// effective is the effective instance of st (nil without one).
func effective(c *status.Container, st string) *status.Instance {
	for i := range c.Effects {
		if c.Effects[i].Status == st {
			return &c.Effects[i]
		}
	}
	return nil
}

func TestHighestKeepsTheWeakerSourceHeld(t *testing.T) {
	p := params(t)
	for _, st := range []string{"slow", "anti_heal"} {
		var c status.Container
		add(t, &c, p, inst(st, st+"_a", srcA, 0, 5000, 3000))
		_, after := add(t, &c, p, inst(st, st+"_b", srcB, 100, 3000, 2000))
		if x := effective(&c, st); x == nil || x.Source != srcA || len(c.Effects) != 1 {
			t.Fatalf("%s: effective %+v, want srcA's 3000", st, c.Effects)
		}
		if len(c.Held) != 1 || c.Held[0].Source != srcB || c.Held[0].ExpiresAt != 3100 || after != 1 {
			t.Fatalf("%s: weaker source not held: held %+v after %d", st, c.Held, after)
		}
		// A weaker source arriving first is held when a stronger one comes.
		var d status.Container
		add(t, &d, p, inst(st, st+"_b", srcB, 0, 9000, 2000))
		add(t, &d, p, inst(st, st+"_a", srcA, 100, 1000, 3000))
		if x := effective(&d, st); x == nil || x.Source != srcA || len(d.Held) != 1 || d.Held[0].Source != srcB || d.Held[0].ExpiresAt != 9000 {
			t.Fatalf("%s: effective %+v held %+v", st, d.Effects, d.Held)
		}
	}
}

func TestHighestNextStrongestTakesOverAtExpiry(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, zoneSlow(srcA, 1500))
	add(t, &c, p, inst("slow", "skill_slow", srcB, 0, 4000, 3000))
	if x := effective(&c, "slow"); x == nil || x.Value != 3000 || len(c.Held) != 1 || c.Held[0].Value != 1500 {
		t.Fatalf("effective %+v held %+v", c.Effects, c.Held)
	}
	var due status.Due
	if c.Update(3999, &due) {
		t.Fatal("changed before the skill slow ended")
	}
	if !c.Update(4000, &due) || len(due.Ended) != 1 || due.Ended[0].Value != 3000 {
		t.Fatalf("skill slow did not end: %+v", due.Ended)
	}
	if x := effective(&c, "slow"); x == nil || x.Value != 1500 || x.Effect != "zone_slow" || len(c.Held) != 0 {
		t.Fatalf("zone slow did not take over: effective %+v held %+v", c.Effects, c.Held)
	}
}

func TestHighestHeldInstanceExpiresOnItsOwn(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, inst("slow", "a", srcA, 0, 9000, 3000))
	add(t, &c, p, inst("slow", "b", srcB, 0, 2000, 1000))
	var due status.Due
	c.Update(2000, &due)
	if len(c.Held) != 0 || len(due.Ended) != 0 {
		t.Fatalf("held one stayed or was reported as ended: held %+v ended %+v", c.Held, due.Ended)
	}
	c.Update(9000, &due)
	if len(c.Effects) != 0 {
		t.Fatalf("expired held instance came back: %+v", c.Effects)
	}
}

// 离开区域只移除区域那份，技能减速剩余时长照常计。
func TestHighestLeavingTheZoneRemovesOnlyTheZoneSlow(t *testing.T) {
	p := params(t)
	zone := func(x *status.Instance) bool { return x.Effect == "zone_slow" && x.Source == srcA && x.ExpiresAt == 0 }
	// The zone slow is the effective one: the skill slow takes over with
	// its own expiry.
	var c status.Container
	add(t, &c, p, zoneSlow(srcA, 1500))
	add(t, &c, p, inst("slow", "skill_slow", srcB, 100, 4000, 1000))
	c.Effects = dropWhere(c.Effects, zone)
	if !c.Unhold(zone) {
		t.Fatal("no change reported")
	}
	if x := effective(&c, "slow"); x == nil || x.Effect != "skill_slow" || x.ExpiresAt != 4100 || x.AppliedAt != 100 || len(c.Held) != 0 {
		t.Fatalf("skill slow after leaving: effective %+v held %+v", c.Effects, c.Held)
	}
	// The zone slow is held: only it goes, the effective skill slow stays.
	var d status.Container
	add(t, &d, p, zoneSlow(srcA, 1500))
	add(t, &d, p, inst("slow", "skill_slow", srcB, 100, 4000, 3000))
	d.Effects = dropWhere(d.Effects, zone)
	d.Unhold(zone)
	if x := effective(&d, "slow"); x == nil || x.Effect != "skill_slow" || x.ExpiresAt != 4100 || len(d.Held) != 0 || len(d.Effects) != 1 {
		t.Fatalf("after leaving: effective %+v held %+v", d.Effects, d.Held)
	}
}

// A cleanse (every source of the status) leaves nothing held behind.
func TestHighestRemovingEverySourceLeavesNothingHeld(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, inst("slow", "a", srcA, 0, 9000, 3000))
	add(t, &c, p, inst("slow", "b", srcB, 0, 9000, 1000))
	all := func(x *status.Instance) bool { return x.Status == "slow" }
	c.Effects = dropWhere(c.Effects, all)
	c.Unhold(all)
	if len(c.Effects) != 0 || len(c.Held) != 0 {
		t.Fatalf("effective %+v held %+v", c.Effects, c.Held)
	}
}

// Death and map change end held instances by the same dictionary rules.
func TestHighestHeldFollowsDeathAndMapChange(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, inst("slow", "a", srcA, 0, 9000, 3000))
	add(t, &c, p, inst("slow", "b", srcB, 0, 9000, 1000))
	c.ClearOnDeath(p, nil)
	if len(c.Effects) != 0 || len(c.Held) != 0 {
		t.Fatalf("death: effective %+v held %+v", c.Effects, c.Held)
	}
	add(t, &c, p, inst("slow", "a", srcA, 0, 9000, 3000))
	add(t, &c, p, inst("slow", "b", srcB, 0, 9000, 1000))
	c.ClearOnMapChange(p, nil)
	if len(c.Effects) != 0 || len(c.Held) != 0 {
		t.Fatalf("map change: effective %+v held %+v", c.Effects, c.Held)
	}
}

// The same source (entity, skill and effect) still refreshes its one
// instance by the HIGHEST comparison.
func TestHighestSameSourceKeepsOneInstance(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, inst("slow", "a", srcA, 0, 1000, 3000))
	add(t, &c, p, inst("slow", "a", srcA, 500, 1000, 3000))
	if len(c.Effects) != 1 || len(c.Held) != 0 || c.Effects[0].ExpiresAt != 1500 {
		t.Fatalf("effective %+v held %+v", c.Effects, c.Held)
	}
}

// A held instance is not applied yet: Holds reports it by its creation
// event. Taking over reports it once through TakePromoted, with its own
// expiry; an instance taking effect on arrival is not reported there.
func TestHighestPromotionIsReportedOnce(t *testing.T) {
	p := params(t)
	var c status.Container
	strong := inst("slow", "a", srcA, 0, 4000, 3000)
	strong.Created = 1
	weak := inst("slow", "b", srcB, 0, 9000, 1000)
	weak.Created = 2
	add(t, &c, p, strong)
	add(t, &c, p, weak)
	if c.Holds(1) || !c.Holds(2) {
		t.Fatalf("held %+v", c.Held)
	}
	if got := c.TakePromoted(nil); len(got) != 0 {
		t.Fatalf("promoted on arrival: %+v", got)
	}
	var due status.Due
	c.Update(4000, &due)
	got := c.TakePromoted(nil)
	if len(got) != 1 || got[0].Created != 2 || got[0].ExpiresAt != 9000 || c.Holds(2) {
		t.Fatalf("promoted %+v", got)
	}
	if again := c.TakePromoted(nil); len(again) != 0 {
		t.Fatalf("reported twice: %+v", again)
	}
}

func dropWhere(xs []status.Instance, pred func(*status.Instance) bool) []status.Instance {
	kept := xs[:0]
	for i := range xs {
		if !pred(&xs[i]) {
			kept = append(kept, xs[i])
		}
	}
	return kept
}
