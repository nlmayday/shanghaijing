package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-411② (总指挥 2026-12-31): a regular player's kill of a GM-spawned
// monster hands the kernel a plan marked GM-spawned, and the settlement's
// roll events carry the test mark although the killer is no test account.
func TestGMSpawnedKillPlanIsMarked(t *testing.T) {
	r := newLootRig(t)
	r.dummy.GMSpawned = true
	r.killDummy(t)
	if len(r.plans) != 1 || !r.plans[0].Source.GMSpawned {
		t.Fatalf("plans %+v, want one GM-spawned", r.plans)
	}
	p := r.plans[0]
	r.sc.KillSettled(zone.Tick{Seq: 999, At: r.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
	if len(r.settled) != 1 || !r.settled[0].TestMarked {
		t.Fatalf("settled %+v, want test-marked", r.settled)
	}
	for _, ev := range r.ev.named(loot.EventRollStarted) {
		if !ev.TestMarked {
			t.Fatalf("roll event %+v not test-marked", ev)
		}
	}
}

// A natural monster's plan is not GM-spawned.
func TestNaturalKillPlanUnmarked(t *testing.T) {
	r := newLootRig(t)
	r.killDummy(t)
	if len(r.plans) != 1 || r.plans[0].Source.GMSpawned {
		t.Fatalf("plans %+v", r.plans)
	}
}

// gmMonster adds a monster through AddGM next to the dummy.
func (r *lootRig) gmMonster(t *testing.T, session string) *entity.Entity {
	t.Helper()
	r.n++
	e, err := r.sc.AddGM(zone.Tick{Seq: r.n, At: r.at()}, entity.Entity{Kind: entity.Monster, Template: "m101", Alive: true,
		Profile: entity.Profile{Rank: "NORMAL_MELEE"}, Move: move.NewMover(geom.Pt{X: start + 2000, Y: start + 1000}, 0, 0)}, session)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// AddGM marks the entity GM-spawned for good: ending the GM session clears
// its debug state but not the mark.
func TestAddGMMarksSpawnedPermanently(t *testing.T) {
	r := newLootRig(t)
	e := r.gmMonster(t, "gm-x")
	if !e.GMSpawned || e.GMDebug != "gm-x" {
		t.Fatalf("spawned %+v", e)
	}
	r.n++
	r.sc.EndGMSession(zone.Tick{Seq: r.n, At: r.at()}, "gm-x")
	if !e.GMSpawned || e.GMDebug != "" {
		t.Fatalf("after session end: GMSpawned %v GMDebug %q", e.GMSpawned, e.GMDebug)
	}
}

// ISS-411①: DespawnGM takes a GM-spawned monster off the map with no
// settlement (no plan, no death); everyone sees it leave as DESPAWNED. A
// natural monster or a player is refused and stays.
func TestDespawnGM(t *testing.T) {
	r := newLootRig(t)
	e := r.gmMonster(t, "gm-x")
	id := e.ID
	r.tick()
	r.fr.take()
	if code := r.sc.DespawnGM(r.next(), e); code != 0 { // a GM task runs within the next tick
		t.Fatalf("despawn: %v", code)
	}
	r.tick()
	for range 5 {
		r.tick()
	}
	if _, ok := r.sc.Entities().Get(id); ok {
		t.Fatal("despawned monster still on the map")
	}
	if len(r.plans) != 0 {
		t.Fatalf("despawn settled: %+v", r.plans)
	}
	d := r.deathsOf(id)
	if len(d.public) != 0 {
		t.Fatalf("despawn announced a death: %+v", d.public)
	}
	for _, x := range []*entity.Entity{r.dummy, r.pl} {
		r.n++
		if code := r.sc.DespawnGM(zone.Tick{Seq: r.n, At: r.at()}, x); code != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
			t.Errorf("despawn of %v: %v, want PERMISSION_DENIED", x.Kind, code)
		}
		if _, ok := r.sc.Entities().Get(x.ID); !ok {
			t.Errorf("refused despawn removed %v", x.Kind)
		}
	}
}

// The leave reason of a despawn is DESPAWNED.
func TestDespawnGMLeaveReason(t *testing.T) {
	r := newLootRig(t)
	e := r.gmMonster(t, "gm-x")
	id := e.ID
	r.tick()
	r.fr.take()
	if code := r.sc.DespawnGM(r.next(), e); code != 0 { // a GM task runs within the next tick
		t.Fatalf("despawn: %v", code)
	}
	r.tick()
	d := r.deathsOf(id)
	if len(d.left) == 0 || d.left[0].GetReason() != pb.LeaveReason_LEAVE_REASON_DESPAWNED {
		t.Fatalf("left %+v, want DESPAWNED", d.left)
	}
}
