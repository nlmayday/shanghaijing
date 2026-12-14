package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// campFlat is a flat map whose respawn point lies in a safe zone (the
// camp), west of safeEdge.
type campFlat struct{ flat }

func (campFlat) InSafeZone(p geom.Pt) bool { return p.X <= safeEdge }
func (campFlat) RespawnPoints() []mapdata.Spot {
	return []mapdata.Spot{{ID: "camp", Center: geom.Pt{X: safeEdge - 5000, Y: start}, RadiusMM: 2000, NameKey: "loc.respawn.camp"}}
}

// newCampRig is newDeathRig on campFlat with the DEC-2026-169 recovery.
func newCampRig(t *testing.T) *castRig {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules, regen := testSession, testHPRegen
	r := newCastRigOn(t, campFlat{}, cast.Config{}, scene.Config{MapID: "w01", Resolver: res, Session: &rules,
		Respawn: &death.Rules{Restore: 5000}, HPRegen: &regen})
	r.dummy.Template = "m101"
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	return r
}

var respawnReq = &pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{Choice: pb.RespawnChoice_RESPAWN_CHOICE_NEAREST_POINT}}}

// ISS-305②: death ends the combat session (one combat.session.ended,
// end_reason DEATH); a player respawned at once starts out of combat, so
// the camp's 5% pulse comes right away instead of 5 s later, and only a
// new hit puts it back in combat.
func TestRespawnLeavesCombat(t *testing.T) {
	r := newCampRig(t)
	r.ticks(120) // the clock is Unix time in play; start the fight well past the 5 s delay from 0
	r.fr.take()
	r.sc.Engaged(r.dummy, r.pl) // in combat, so no recovery tops up the 50 HP before the bite lands
	r.pl.Combat.HPCarry = 77
	r.killPlayer(t)
	if r.pl.Alive {
		t.Fatal("player survived the bite")
	}
	started := r.ev.named("combat.session.started")
	ended := r.ev.named("combat.session.ended")
	if len(started) != 1 || len(ended) != 1 || field(ended[0], "end_reason").Str != "DEATH" ||
		field(ended[0], "combat_id").Int != field(started[0], "combat_id").Int {
		t.Fatalf("death: sessions started %+v ended %+v, want one ended with end_reason DEATH", started, ended)
	}
	if r.sc.InCombat(r.pl) {
		t.Fatal("dead player still in combat")
	}
	r.tick(respawnReq)
	if !r.pl.Alive || r.sc.InCombat(r.pl) {
		t.Fatalf("after respawn alive %v in combat %v", r.pl.Alive, r.sc.InCombat(r.pl))
	}
	r.tick()
	if r.pl.Combat.HP != 550_000 {
		t.Fatalf("HP %d a tick after respawning at 50%% in the camp, want 550000 (first 5%% pulse at once)", r.pl.Combat.HP)
	}
	r.ticks(20)
	if r.pl.Combat.HP != 600_000 {
		t.Fatalf("HP %d a second later, want 600000", r.pl.Combat.HP)
	}
	r.ticks(120)
	if n := len(r.ev.named("combat.session.ended")); n != 1 {
		t.Fatalf("%d combat.session.ended after respawn, want only the death's", n)
	}
	r.sc.Engaged(r.dummy, r.pl)
	if !r.sc.InCombat(r.pl) || len(r.ev.named("combat.session.started")) != 2 {
		t.Fatal("a hit after respawning did not start a new session")
	}
}
