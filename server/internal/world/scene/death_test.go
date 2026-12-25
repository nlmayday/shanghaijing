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
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// respawnFlat is a flat map with respawn points.
type respawnFlat struct {
	flat
	spots []mapdata.Spot
}

func (r respawnFlat) RespawnPoints() []mapdata.Spot { return r.spots }

var (
	nearSpot = mapdata.Spot{ID: "near", Center: geom.Pt{X: start + 10_000, Y: start}, RadiusMM: 2000, NameKey: "loc.respawn.near"}
	farSpot  = mapdata.Spot{ID: "far", Center: geom.Pt{X: start + 300_000, Y: start}, RadiusMM: 2000, NameKey: "loc.respawn.far"}
)

// newDeathRig is a cast rig with the resolver, the combat state and the
// respawn rules (50%) on a map with the given respawn points; the dummy
// is an m101 that can bite (average attack 100) and the swordsman takes
// its hits at K 100 without defense.
func newDeathRig(t *testing.T, spots ...mapdata.Spot) *castRig {
	t.Helper()
	return newDeathRigOn(t, respawnFlat{spots: spots}, nil)
}

// newDeathRigOn is newDeathRig on terr with mut applied to the scene
// configuration.
func newDeathRigOn(t *testing.T, terr move.Terrain, mut func(*scene.Config)) *castRig {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules := testSession
	cfg := scene.Config{MapID: "w01", Resolver: res, Session: &rules, Respawn: &death.Rules{Restore: 5000}}
	if mut != nil {
		mut(&cfg)
	}
	r := newCastRigOn(t, terr, cast.Config{}, cfg)
	r.dummy.Template = "m101"
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	return r
}

type deaths struct {
	public, private []*pb.EntityDied
	respawned       []*pb.EntityRespawned
	left            []*pb.EntityLeft
	results         []*pb.Envelope
	errors          []pb.ErrorCode
	hits            int
}

func (r *castRig) deathsOf(id entity.ID) deaths {
	var d deaths
	for _, env := range r.fr.take() {
		if env.GetRespawnResult() != nil {
			d.results = append(d.results, env)
		}
		if e := env.GetError(); e != nil {
			d.errors = append(d.errors, e.GetCode())
		}
		u := env.GetWorldTickUpdate()
		for _, l := range u.GetLeft() {
			if l.GetEntityId() == uint64(id) {
				d.left = append(d.left, l)
			}
		}
		for _, ev := range u.GetEvents() {
			if x := ev.GetEntityDied(); x != nil && x.GetEntityId() == uint64(id) {
				if x.GetRespawnPointNameKey() != "" {
					d.private = append(d.private, x)
				} else {
					d.public = append(d.public, x)
				}
			}
			if x := ev.GetEntityRespawned(); x != nil && x.GetEntityId() == uint64(id) {
				d.respawned = append(d.respawned, x)
			}
			if x := ev.GetDamageDealt(); x != nil && x.GetTargetEntityId() == uint64(id) && x.GetHpDamage() > 0 {
				d.hits++
			}
		}
	}
	return d
}

// killPlayer lets the dummy bite the swordsman (HP 50) to death.
func (r *castRig) killPlayer(t *testing.T) deaths {
	t.Helper()
	r.pl.Combat.HP = 50
	if r.sc.Cast(r.dummy, "n01_bite", r.pl.ID) != 0 {
		t.Fatal("dummy could not bite")
	}
	for range 8 {
		r.tick()
	}
	return r.deathsOf(r.pl.ID)
}

// At zero HP the player dies once: RESPAWNABLE, its own EntityDied names
// the nearest respawn point, onlookers get it without; afterwards damage,
// moves and skills are refused.
func TestPlayerDeath(t *testing.T) {
	r := newDeathRig(t, farSpot, nearSpot)
	d := r.killPlayer(t)
	if r.pl.Alive || r.pl.Life != entity.LifeRespawnable || r.pl.Combat.HP != 0 {
		t.Fatalf("player alive %v life %d HP %d", r.pl.Alive, r.pl.Life, r.pl.Combat.HP)
	}
	if len(d.private) != 1 || len(d.public) != 1 {
		t.Fatalf("EntityDied private %v public %v", d.private, d.public)
	}
	p := d.private[0]
	if p.GetRespawnPointNameKey() != "loc.respawn.near" || p.GetLifeState() != pb.LifeState_LIFE_STATE_RESPAWNABLE ||
		p.GetKillerEntityId() != uint64(r.dummy.ID) || p.GetRespawnableAtUnixMs() != int64(r.pl.Death.At) || p.GetRootEventId() == 0 {
		t.Fatalf("own EntityDied %v", p)
	}
	snap := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	if s := snap.GetSelf(); s.GetLifeState() != pb.LifeState_LIFE_STATE_RESPAWNABLE || s.GetRespawnPointNameKey() != "loc.respawn.near" {
		t.Fatalf("self state %v %q", s.GetLifeState(), s.GetRespawnPointNameKey())
	}
	at := r.pl.Move.Pos()
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}}, r.submit("qmj_a0", r.dummy.ID))
	r.dummy.BasicReady = 0
	if r.sc.Cast(r.dummy, "n01_bite", r.pl.ID) == 0 {
		t.Fatal("dead player is a valid target")
	}
	for range 10 {
		r.tick()
	}
	d = r.deathsOf(r.pl.ID)
	if r.pl.Move.Pos() != at || len(d.errors) != 1 || d.errors[0] != pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD || d.hits != 0 || r.pl.Combat.HP != 0 {
		t.Fatalf("dead player moved to %v, errors %v, hits %d", r.pl.Move.Pos(), d.errors, d.hits)
	}
}

// Two lethal hits in one tick make one death.
func TestOneDeathPerTick(t *testing.T) {
	r := newDeathRig(t, nearSpot)
	m2 := r.monster(t, geom.Pt{X: start - 2000, Y: start})
	m2.Template = "m101"
	setStat(m2, attr.StatAtkMin, 100)
	setStat(m2, attr.StatAtkMax, 100)
	r.pl.Combat.HP = 50
	if r.sc.Cast(r.dummy, "n01_bite", r.pl.ID) != 0 || r.sc.Cast(m2, "n01_bite", r.pl.ID) != 0 {
		t.Fatal("bites not started")
	}
	for range 8 {
		r.tick()
	}
	d := r.deathsOf(r.pl.ID)
	if len(d.private) != 1 || len(d.public) != 1 || d.hits != 2 { // the caster's and the onlooker's copy of one hit
		t.Fatalf("deaths private %d public %d, hit events %d", len(d.private), len(d.public), d.hits)
	}
}

// A respawn request puts the player on the nearest respawn point with 50%
// HP and MP; the result goes to the player only, onlookers who still see
// it get EntityRespawned.
func TestRespawn(t *testing.T) {
	r := newDeathRig(t, farSpot, nearSpot)
	r.killPlayer(t)
	req := &pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{Choice: pb.RespawnChoice_RESPAWN_CHOICE_NEAREST_POINT}}}
	r.tick(req)
	d := r.deathsOf(r.pl.ID)
	if len(d.results) != 1 {
		t.Fatalf("respawn results %v (errors %v)", d.results, d.errors)
	}
	env := d.results[0]
	res := env.GetRespawnResult()
	if env.GetRequestId() != "rs" || res.GetPosition().GetXMm() != int32(nearSpot.Center.X) || res.GetPosition().GetYMm() != int32(nearSpot.Center.Y) ||
		res.GetHp() != 500_000 || res.GetHpMax() != 1_000_000 || res.GetMp() != 45 || res.GetMpMax() != 90 ||
		res.GetLifeState() != pb.LifeState_LIFE_STATE_ALIVE {
		t.Fatalf("respawn result %v", env)
	}
	if !r.pl.Alive || r.pl.Life != entity.LifeAlive || r.pl.Move.Pos() != nearSpot.Center || r.pl.Combat.HP != 500_000 {
		t.Fatalf("player after respawn alive %v at %v HP %d", r.pl.Alive, r.pl.Move.Pos(), r.pl.Combat.HP)
	}
	if len(d.respawned) != 1 || d.respawned[0].GetHp() != 500_000 {
		t.Fatalf("onlooker EntityRespawned %v", d.respawned)
	}

	// A respawn point outside the onlooker's view: it sees the player
	// leave instead.
	f := newDeathRig(t, farSpot)
	f.killPlayer(t)
	f.tick(req)
	fd := f.deathsOf(f.pl.ID)
	if len(fd.results) != 1 || len(fd.respawned) != 0 || len(fd.left) != 1 {
		t.Fatalf("far respawn: results %d respawned %d left %d", len(fd.results), len(fd.respawned), len(fd.left))
	}
}

// A living player's respawn request is refused.
func TestRespawnNotDead(t *testing.T) {
	r := newDeathRig(t, nearSpot)
	r.tick(&pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{}}})
	d := r.deathsOf(r.pl.ID)
	if len(d.results) != 0 || len(d.errors) != 1 || d.errors[0] != pb.ErrorCode_ERROR_CODE_RESPAWN_NOT_DEAD {
		t.Fatalf("results %v errors %v", d.results, d.errors)
	}
}

// A monster that dies leaves its onlookers' view (reason DIED) after
// EntityDied, and leaves the entity table for its spawn pool.
func TestMonsterDeath(t *testing.T) {
	r := newDeathRig(t, nearSpot)
	r.dummy.Combat.HP = 1
	id := r.dummy.ID
	r.tick(r.submit("qmj_a0", id))
	r.ticks(2) // the 100 ms windup (DEC-2026-148⑥)
	d := r.deathsOf(id)
	if _, ok := r.sc.Entities().Get(id); ok {
		t.Fatal("dead monster still in the table")
	}
	if len(d.public) != 2 || d.public[0].GetLifeState() != pb.LifeState_LIFE_STATE_DEATH_COMMITTED || d.public[0].GetKillerEntityId() != uint64(r.pl.ID) {
		t.Fatalf("monster EntityDied %v", d.public)
	}
	if len(d.left) != 2 || d.left[0].GetReason() != pb.LeaveReason_LEAVE_REASON_DIED {
		t.Fatalf("monster left %v", d.left)
	}
}
