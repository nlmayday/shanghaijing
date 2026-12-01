package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// resourceSyncs are the ResourceSync events among the frames, in send order.
func resourceSyncs(list []*pb.Envelope) []*pb.ResourceSync {
	var out []*pb.ResourceSync
	for _, u := range updates(list) {
		for _, e := range u.GetEvents() {
			if rs := e.GetResourceSync(); rs != nil {
				out = append(out, rs)
			}
		}
	}
	return out
}

// P1-C14 e2e step 11: a cast's mana cost reaches the caster as a
// ResourceSync carrying its own entity ID and the current and maximum MP.
// No other entity's ResourceSync carries that mana.
func TestSceneResourceSyncOnCastCost(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	got := resourceSyncs(r.fr.take())
	for range 14 {
		r.tick()
		got = append(got, resourceSyncs(r.fr.take())...)
	}
	if r.pl.Combat.MP != 80 {
		t.Fatalf("server mp %d, want 80", r.pl.Combat.MP)
	}
	var mine []*pb.ResourceSync
	for _, rs := range got {
		if rs.EntityId == uint64(r.pl.ID) {
			mine = append(mine, rs)
		}
	}
	if len(mine) == 0 {
		t.Fatal("caster got no ResourceSync after the cost was paid")
	}
	if last := mine[len(mine)-1]; last.Mp != 80 || last.MpMax != 90 {
		t.Errorf("last ResourceSync %v, want mp 80/90", last)
	}
}

// Natural regeneration reaches the player as ResourceSync with the raised
// MP, and a tick without any change sends none.
func TestSceneResourceSyncOnRegen(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	i, _ := attr.StatMPRegen.Index()
	r.pl.Stats.Values[i] = 10_000 // 100% of max per second
	r.pl.Combat.MP = 50
	r.tick()
	got := resourceSyncs(r.fr.take())
	if len(got) == 0 {
		t.Fatal("no ResourceSync after regeneration")
	}
	last := got[len(got)-1]
	if last.EntityId != uint64(r.pl.ID) || last.Mp != r.pl.Combat.MP || last.Mp <= 50 || last.MpMax != 90 {
		t.Errorf("ResourceSync %v, server mp %d", last, r.pl.Combat.MP)
	}
	for range 40 { // fill up
		r.tick()
	}
	r.fr.take()
	r.tick()
	if got := resourceSyncs(r.fr.take()); len(got) != 0 {
		t.Errorf("ResourceSync without a change: %v", got)
	}
}

// P1-C14 e2e step 11: mana regeneration does not pause in combat
// (02_requirements/05 §2.1, MP_REGEN "战斗状态可用"): the base 1.5%/s of 90
// MP, 1.35 MP per second, raises 86 within a second and the fraction is
// carried, not lost, while a monster is fighting the player.
func TestSceneRegenRunsInCombat(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	i, _ := attr.StatMPRegen.Index()
	r.pl.Stats.Values[i] = 150
	r.pl.Combat.MP = 86
	r.place(r.pl, -7000, 0) // inside the aggro radius
	r.ticks(21)             // a little over one second
	if r.mob.Mob.State == entity.MobIdle || len(r.mob.Mob.Threat) == 0 {
		t.Fatalf("the monster is not fighting: %+v", r.mob.Mob)
	}
	if r.pl.Combat.MP < 87 {
		t.Fatalf("mp %d after 1 s in combat, want at least 87", r.pl.Combat.MP)
	}
	r.ticks(60) // to 4 s: 86 + 5.4 reaches the cap
	if r.pl.Combat.MP != 90 {
		t.Fatalf("mp %d after 4 s in combat, want 90", r.pl.Combat.MP)
	}
}

// lastSeenHP is the HP of entity id as an observer's client would show it:
// the last of its ResourceSync (hp) and DamageDealt (target_hp_after).
func lastSeenHP(list []*pb.Envelope, id uint64) (hp int64, seen bool) {
	for _, u := range updates(list) {
		for _, e := range u.GetEvents() {
			if rs := e.GetResourceSync(); rs != nil && rs.EntityId == id {
				hp, seen = rs.Hp, true
			}
			if d := e.GetDamageDealt(); d != nil && d.TargetEntityId == id {
				hp, seen = d.TargetHpAfter, true
			}
		}
	}
	return hp, seen
}

// P1-C14 e2e step 12: a player who sees a monster (inside the view, outside
// its aggro) is told when it refills at the end of the chase: the monster's
// HP as the observer last heard it equals the full HP.
func TestSceneObserverSeesMonsterRefill(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -7000, 0)
	r.ticks(2)
	r.place(r.pl, -15_000, 0)
	r.ticks(80)
	r.mob.Combat.HP = 400_000 // hurt: the observer is told in the next frame
	r.tick()
	if hp, ok := lastSeenHP(r.fr.take(), uint64(r.mob.ID)); !ok || hp != 400_000 {
		t.Fatalf("observer saw hp %d (seen %v), want the hurt 400000", hp, ok)
	}
	r.place(r.pl, -21_000, 0)
	r.tick()
	if r.mob.Mob.State != entity.MobReturn {
		t.Fatalf("not returning: %+v", r.mob.Mob)
	}
	r.ticks(5)
	hp, ok := lastSeenHP(r.fr.take(), uint64(r.mob.ID))
	if !ok || hp != 1_000_000 {
		t.Fatalf("observer saw hp %d (seen %v) after the refill, want 1000000", hp, ok)
	}
}
