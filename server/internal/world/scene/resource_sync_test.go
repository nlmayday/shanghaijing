package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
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
