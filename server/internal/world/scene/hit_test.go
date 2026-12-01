package scene_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// safeFlat is a flat map whose safe zone is everything west of x = 0
// (start is far east of it), boundary included.
type safeFlat struct{ flat }

func (safeFlat) InSafeZone(p geom.Pt) bool { return p.X <= safeEdge }

const safeEdge = start - 10_000

func (r *castRig) monster(t *testing.T, at geom.Pt) *entity.Entity {
	t.Helper()
	m, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Template: "M101", Alive: true, Move: move.NewMover(at, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	setStat(m, attr.StatHPMax, 1_000_000)
	m.Combat.HP = 1_000_000
	return m
}

func (r *castRig) cast(id string, target entity.ID, facing uint32) *pb.Envelope {
	env := r.submit(id, target)
	env.GetSkillSubmit().Facing = &pb.Direction{AngleMdeg: facing}
	return env
}

// castEvents returns the caster's CastStarted and SkillResolved seen in
// the frames (the caster's frame comes first each tick).
func castEvents(list []*pb.Envelope) (*pb.CastStarted, *pb.SkillResolved) {
	var cs *pb.CastStarted
	var res *pb.SkillResolved
	for _, u := range updates(list) {
		for _, e := range u.GetEvents() {
			if c := e.GetCastStarted(); c != nil && cs == nil {
				cs = c
			}
			if x := e.GetSkillResolved(); x != nil && res == nil {
				res = x
			}
		}
	}
	return cs, res
}

func hitIDs(res *pb.SkillResolved) []uint64 { return res.GetHitEntityIds() }

// Hits are judged at the commit point on the positions of that moment,
// with exactly the shape the warning showed; a target that left the
// warning during the windup is missed and counts as a dodge
// (combat.counter.performed).
func TestSceneHitAtCommit(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a3"}})
	runner := r.monster(t, geom.Pt{X: start + 3000, Y: start})
	r.tick(r.cast("qmj_a3", 0, 0)) // 破军斩: sector 3.5 m, 90°, 350 ms windup
	cs, _ := castEvents(r.fr.take())
	want := &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_SECTOR, Origin: &pb.Vec2{XMm: start, YMm: start},
		Facing: &pb.Direction{AngleMdeg: 0}, RadiusMm: 3500, AngleMdeg: 90_000,
		CueId: "fx_telegraph_sector"} // telegraph_asset of qmj_a3 (P1-F03)
	if cs == nil || !proto.Equal(cs.Warning, want) {
		t.Fatalf("warning %v, want %v", cs.GetWarning(), want)
	}
	if r.pl.Cast.Warning == nil || !proto.Equal(r.pl.Cast.Warning, cs.Warning) {
		t.Fatalf("cast judges with %v, warning showed %v", r.pl.Cast.Warning, cs.Warning)
	}
	r.sc.Place(runner, geom.Pt{X: start + 3600, Y: start}) // out of the fan before the commit
	var res *pb.SkillResolved
	for range 7 {
		r.tick()
		if _, x := castEvents(r.fr.take()); x != nil {
			res = x
			break
		}
	}
	if res == nil || !slices.Equal(hitIDs(res), []uint64{uint64(r.dummy.ID)}) {
		t.Fatalf("resolved %v, want only the dummy hit", res)
	}
	if rv := r.ev.named("combat.skill.resolved"); len(rv) != 1 || field(rv[0], "hit_count").Int != 1 {
		t.Fatalf("resolved telemetry %+v", rv)
	}
	dodges := r.ev.named("combat.counter.performed")
	if len(dodges) != 1 || field(dodges[0], "telegraph_root_id").Int != int64(cs.RootEventId) ||
		field(dodges[0], "counter_type").Str != "DODGE" || !field(dodges[0], "success").Bool || field(dodges[0], "entity_id").Int != int64(runner.ID) {
		t.Fatalf("dodge %+v", dodges)
	}
}

// A player inside a safe zone cannot cast out of it; attacks do not reach
// targets standing in a safe zone.
func TestSceneSafeZone(t *testing.T) {
	r := newCastRigOn(t, safeFlat{}, cast.Config{}, scene.Config{MapID: "w01"})
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_q1"}})
	sheltered := r.monster(t, geom.Pt{X: safeEdge, Y: start})
	r.sc.Place(r.pl, geom.Pt{X: safeEdge + 1500, Y: start})
	r.sc.Place(r.dummy, geom.Pt{X: safeEdge + 2500, Y: start})
	r.tick(r.cast("qmj_q1", 0, 0)) // 剑气回环: circle 3 m around the caster
	for range 6 {
		r.tick()
	}
	_, res := castEvents(r.fr.take())
	if res == nil || slices.Contains(hitIDs(res), uint64(sheltered.ID)) || !slices.Contains(hitIDs(res), uint64(r.dummy.ID)) {
		t.Fatalf("hits %v: the dummy yes, the monster in the safe zone no", hitIDs(res))
	}
	r.sc.Place(r.pl, geom.Pt{X: safeEdge, Y: start + 1000})
	r.tick(r.cast("qmj_a0", r.dummy.ID, 0))
	var code pb.ErrorCode
	for _, env := range r.fr.take() {
		if e := env.GetError(); e != nil {
			code = e.Code
		}
	}
	if code != pb.ErrorCode_ERROR_CODE_SKILL_IN_SAFE_ZONE {
		t.Fatalf("cast from the safe zone: %v", code)
	}
}

// Player against player is not attackable in P1: a targeted attack is
// refused and an area attack passes over the other player.
func TestScenePlayersNotAttackable(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_q1"}})
	r.sc.Place(r.peer, geom.Pt{X: start, Y: start + 1000})
	r.tick(r.cast("qmj_a0", r.peer.ID, 0))
	var code pb.ErrorCode
	for _, env := range r.fr.take() {
		if e := env.GetError(); e != nil {
			code = e.Code
		}
	}
	if code != pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET {
		t.Fatalf("basic attack on a player: %v", code)
	}
	r.tick(r.cast("qmj_q1", 0, 0))
	for range 6 {
		r.tick()
	}
	_, res := castEvents(r.fr.take())
	if res == nil || slices.Contains(hitIDs(res), uint64(r.peer.ID)) || !slices.Contains(hitIDs(res), uint64(r.dummy.ID)) {
		t.Fatalf("area hits %v", hitIDs(res))
	}
}
