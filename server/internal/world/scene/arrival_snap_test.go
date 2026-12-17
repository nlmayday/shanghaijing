package scene_test

import (
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 落点吸附（开发机 2026-12-17：p1-jia 存档在阻挡 blk_sh_2 上沿外 1.6 mm）：登录、换图、复活、回城的
// 落点在阻挡里或离阻挡边不到一个身体半径时，挪到最近的离开半径的可站点；附近找不到就去地图出生点。

// testBodyRadius is the fixture body radius (mm).
const testBodyRadius = 500

// boxTerrain is a flat map with one square blocker [lo, hi] (closed), its
// respawn points and spawn points.
type boxTerrain struct {
	lo, hi  geom.Pt
	respawn []mapdata.Spot
	spawn   []mapdata.Spot
}

func (b boxTerrain) Size() geom.Pt { return geom.Pt{X: 1_000_000_000, Y: 1_000_000_000} }
func (b boxTerrain) Standable(p geom.Pt) bool {
	return !geom.InBox(p, b.lo, b.hi)
}
func (b boxTerrain) SegmentBlocked(p, q geom.Pt) bool { return !b.Standable(p) || !b.Standable(q) }
func (b boxTerrain) RespawnPoints() []mapdata.Spot    { return b.respawn }
func (b boxTerrain) SpawnPoints() []mapdata.Spot      { return b.spawn }
func (b boxTerrain) Clear(p geom.Pt, r int64) bool    { return b.dist2(p) >= r*r && b.Standable(p) }
func (b boxTerrain) dist2(p geom.Pt) int64 {
	dx, dy := gap(p.X, b.lo.X, b.hi.X), gap(p.Y, b.lo.Y, b.hi.Y)
	return dx*dx + dy*dy
}
func gap(v, lo, hi int64) int64 { return max(lo-v, 0, v-hi) }
func withRadius(logs *logSink) func(*scene.Config) {
	return func(c *scene.Config) { c.BodyRadius, c.Log = testBodyRadius, logs }
}

// A box whose west edge is 100 mm east of nearSpot: the respawn and camp
// point is standable but inside the body radius; the nearest clear point
// on the 100 mm search lattice is 400 mm west of it.
var (
	edgeBox      = boxTerrain{lo: geom.Pt{X: nearSpot.Center.X + 100, Y: start - 10_000}, hi: geom.Pt{X: nearSpot.Center.X + 20_000, Y: start + 10_000}}
	clearOfEdge  = geom.Pt{X: nearSpot.Center.X - 400, Y: nearSpot.Center.Y}
	testMapSpawn = mapdata.Spot{ID: "spawn_fx", Center: geom.Pt{X: 20_000, Y: 20_000}, RadiusMM: 2000}
)

func edgeTerrain() boxTerrain {
	b := edgeBox
	b.respawn = []mapdata.Spot{nearSpot}
	b.spawn = []mapdata.Spot{testMapSpawn}
	return b
}

func TestRespawnBesideABlockerSnapsClear(t *testing.T) {
	logs := &logSink{}
	r := newDeathRigOn(t, edgeTerrain(), withRadius(logs))
	r.killPlayer(t)
	r.tick(&pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{
		Choice: pb.RespawnChoice_RESPAWN_CHOICE_NEAREST_POINT}}})
	if !r.pl.Alive || r.pl.Move.Pos() != clearOfEdge {
		t.Fatalf("respawned (alive %v) at %v, want %v clear of the blocker", r.pl.Alive, r.pl.Move.Pos(), clearOfEdge)
	}
	d := r.deathsOf(r.pl.ID)
	if len(d.results) != 1 || d.results[0].GetRespawnResult().GetPosition().GetXMm() != int32(clearOfEdge.X) {
		t.Fatalf("respawn result %v", d.results)
	}
	wantWarn(t, logs, "reason=respawn")
}

func TestRecallBesideABlockerSnapsClear(t *testing.T) {
	logs := &logSink{}
	r := newRecallRigOn(t, edgeTerrain(), withRadius(logs))
	r.tick(recallStart("rc1"))
	from := r.pl.Move.Pos()
	for i := 0; i < 400 && r.pl.Move.Pos() == from; i++ {
		r.tick()
	}
	if r.pl.Move.Pos() != clearOfEdge {
		t.Fatalf("recalled to %v, want %v clear of the blocker", r.pl.Move.Pos(), clearOfEdge)
	}
	wantWarn(t, logs, "reason=recall")
}

// A saved position deep inside a blocker with no clear point within the
// search reach goes to the map's spawn point.
func TestJoinWithNoClearPointNearbyGoesToSpawn(t *testing.T) {
	logs := &logSink{}
	terr := boxTerrain{lo: geom.Pt{X: 0, Y: 0}, hi: geom.Pt{X: 200_000, Y: 200_000}, spawn: []mapdata.Spot{{ID: "spawn_out",
		Center: geom.Pt{X: 300_000, Y: 300_000}}}}
	r := newDeathRigOn(t, terr, withRadius(logs))
	for _, reason := range []pb.SnapshotReason{pb.SnapshotReason_SNAPSHOT_REASON_ENTER, pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE} {
		st := port.CharacterState{Character: 30, Map: "w01", PosXMM: 100_000, PosYMM: 100_000, HP: 10, MP: 10}
		j, err := r.sc.Join(zone.Tick{Seq: r.n + 1, At: r.at() + 50}, scene.Arrival{Character: 30, Conn: "c30", Saved: &st, Reason: reason})
		if err != nil {
			t.Fatal(err)
		}
		if got := j.Entity.Move.Pos(); got != (geom.Pt{X: 300_000, Y: 300_000}) {
			t.Errorf("%v: joined at %v, want the map spawn point", reason, got)
		}
		p := j.Snapshot.GetSelf().GetPosition()
		if p.GetXMm() != 300_000 || p.GetYMm() != 300_000 {
			t.Errorf("%v: snapshot self at %v", reason, p)
		}
		r.sc.Leave(zone.Tick{Seq: r.n + 1, At: r.at() + 50}, 30, "c30", true)
	}
	wantWarn(t, logs, "to=300000,300000")
}

// A login beside the box snaps clear; a clear one is left alone.
func TestJoinBesideABlockerSnapsClear(t *testing.T) {
	logs := &logSink{}
	r := newDeathRigOn(t, edgeTerrain(), withRadius(logs))
	for _, c := range []struct{ saved, want geom.Pt }{
		{nearSpot.Center, clearOfEdge},
		{geom.Pt{X: nearSpot.Center.X - 2_000, Y: nearSpot.Center.Y}, geom.Pt{X: nearSpot.Center.X - 2_000, Y: nearSpot.Center.Y}},
	} {
		st := port.CharacterState{Character: 30, Map: "w01", PosXMM: int32(c.saved.X), PosYMM: int32(c.saved.Y), HP: 10, MP: 10}
		j, err := r.sc.Join(zone.Tick{Seq: r.n + 1, At: r.at() + 50}, scene.Arrival{Character: 30, Conn: "c30", Saved: &st})
		if err != nil {
			t.Fatal(err)
		}
		if got := j.Entity.Move.Pos(); got != c.want {
			t.Errorf("saved %v: joined at %v, want %v", c.saved, got, c.want)
		}
		r.sc.Leave(zone.Tick{Seq: r.n + 1, At: r.at() + 50}, 30, "c30", true)
	}
	if len(logs.warns) != 1 {
		t.Errorf("warnings %q, want one (the snapped login only)", logs.warns)
	}
}

func wantWarn(t *testing.T, logs *logSink, part string) {
	t.Helper()
	for _, w := range logs.warns {
		if strings.Contains(w, part) && strings.Contains(w, "character_id=") && strings.Contains(w, "map_id=") &&
			strings.Contains(w, "from=") && strings.Contains(w, "to=") {
			return
		}
	}
	t.Errorf("no structured warning with %q: %q", part, logs.warns)
}
