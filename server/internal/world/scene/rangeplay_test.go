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
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// newRangeRig is the death rig as a private test range (P1-A19): test
// marks, dummies reset, respawn in place; the flat ground has no respawn
// point.
func newRangeRig(t *testing.T, reset bool) *castRig {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules := testSession
	r := newCastRigOn(t, flat{}, cast.Config{}, scene.Config{MapID: "test_range", Resolver: res, Session: &rules,
		Respawn: &death.Rules{Restore: 5000}, TestRange: true, ResetDummies: reset})
	r.dummy.Template = "m101"
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	return r
}

// addDummy puts a training dummy (HP 1 of 5000) next to the swordsman.
func (r *castRig) addDummy(t *testing.T) *entity.Entity {
	t.Helper()
	d, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Dummy, Template: "gm_dummy", Alive: true,
		Move: move.NewMover(geom.Pt{X: start + 1000, Y: start}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	setStat(d, attr.StatHPMax, 5000)
	d.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	d.Combat.HP = 1
	r.tick()
	r.fr.take()
	return d
}

// In a test range a killed dummy stands up again on the next tick with
// full HP where it stood, and onlookers get EntityRespawned; elsewhere it
// stays dead (P1-A15 ①).
func TestRangeDummyResets(t *testing.T) {
	r := newRangeRig(t, true)
	d := r.addDummy(t)
	at := d.Move.Pos()
	r.tick(r.submit("qmj_a0", d.ID))
	for range 6 {
		if !d.Alive {
			break
		}
		r.tick()
	}
	if d.Alive || d.Life != entity.LifeDeathCommitted {
		t.Fatalf("dummy not killed: alive %v life %d HP %d", d.Alive, d.Life, d.Combat.HP)
	}
	r.tick()
	got := r.deathsOf(d.ID)
	if !d.Alive || d.Life != entity.LifeAlive || d.Combat.HP != 5000 || d.Move.Pos() != at {
		t.Fatalf("dummy after reset alive %v life %d HP %d at %v", d.Alive, d.Life, d.Combat.HP, d.Move.Pos())
	}
	if len(got.public) == 0 || len(got.respawned) == 0 || got.respawned[0].GetHp() != 5000 {
		t.Fatalf("died %v respawned %v", got.public, got.respawned)
	}

	o := newRangeRig(t, false)
	od := o.addDummy(t)
	o.tick(o.submit("qmj_a0", od.ID))
	for range 10 {
		o.tick()
	}
	if od.Alive || od.Life != entity.LifeDeathCommitted {
		t.Fatalf("dummy without reset: alive %v life %d", od.Alive, od.Life)
	}
}

// A dev training spot dummy (Revives) stands up again on an open map too,
// where test range resets are off; other dummies there stay dead.
func TestTrainingDummyRevivesOnOpenMap(t *testing.T) {
	r := newRangeRig(t, false)
	d := r.addDummy(t)
	d.Revives = true
	r.tick(r.submit("qmj_a0", d.ID))
	for range 6 {
		if !d.Alive {
			break
		}
		r.tick()
	}
	if d.Alive {
		t.Fatalf("dummy not killed: HP %d", d.Combat.HP)
	}
	r.tick()
	if !d.Alive || d.Combat.HP != 5000 {
		t.Fatalf("training dummy after death: alive %v HP %d", d.Alive, d.Combat.HP)
	}
}

// A test range death costs nothing: the player stands up where it fell
// with full HP and MP (no respawn point needed).
func TestRangeRespawnInPlaceFull(t *testing.T) {
	r := newRangeRig(t, true)
	r.killPlayer(t)
	if r.pl.Alive {
		t.Fatal("player not killed")
	}
	at := r.pl.Move.Pos()
	r.tick(&pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{}}})
	d := r.deathsOf(r.pl.ID)
	if len(d.results) != 1 {
		t.Fatalf("respawn results %v errors %v", d.results, d.errors)
	}
	res := d.results[0].GetRespawnResult()
	if res.GetPosition().GetXMm() != int32(at.X) || res.GetHp() != 1_000_000 || res.GetMp() != 90 ||
		!r.pl.Alive || r.pl.Move.Pos() != at || r.pl.Combat.HP != 1_000_000 {
		t.Fatalf("range respawn %v; player at %v HP %d", res, r.pl.Move.Pos(), r.pl.Combat.HP)
	}
}

// Every combat telemetry event of a test range (casts, damage, combat
// sessions) carries the test mark.
func TestRangeTelemetryMarked(t *testing.T) {
	r := newRangeRig(t, true)
	r.killPlayer(t)
	got := r.ev.list
	if len(got) == 0 {
		t.Fatal("no telemetry")
	}
	for _, ev := range got {
		if !ev.TestMarked {
			t.Errorf("unmarked %s", ev.Name)
		}
	}
}
