package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Trial play on a3ae9dbe: after a respawn the HP bar did not rise for a
// long time. The player is among the receivers of its own HP changes that
// no hit carries (6a37cde's observedHP): after the respawn, any later rise
// of its HP (a heal, or a regeneration once the design gives one, see
// ISSUES) reaches its own connection as a ResourceSync with its entity ID
// in the same tick. A tick without a change sends none.
func TestRespawnedPlayerHearsOwnHPRiseTrialPlay(t *testing.T) {
	r := newDeathRig(t, nearSpot)
	r.killPlayer(t)
	r.tick(&pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{
		Choice: pb.RespawnChoice_RESPAWN_CHOICE_NEAREST_POINT}}})
	r.ticks(2)
	r.fr.take()
	r.pl.Combat.HP += 10_000 // a rise no hit carries
	r.tick()
	var got []*pb.ResourceSync
	for _, rs := range resourceSyncs(r.fr.takeFor("c9")) {
		if rs.GetEntityId() == uint64(r.pl.ID) && rs.GetHp() != 0 {
			got = append(got, rs)
		}
	}
	if len(got) != 1 || got[0].GetHp() != 510_000 || got[0].GetHpMax() != 1_000_000 {
		t.Fatalf("own connection got HP syncs %v, want one with 510000/1000000", got)
	}
	r.tick()
	for _, rs := range resourceSyncs(r.fr.takeFor("c9")) {
		if rs.GetEntityId() == uint64(r.pl.ID) && rs.GetHp() != 0 {
			t.Fatalf("HP sync without a change: %v", rs)
		}
	}
}
