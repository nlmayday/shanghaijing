package cast_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Controller ruling 2026-12-25: a monster skill with no hit shape (NONE) and
// a windup shows a ring around the caster, radius telegraph.self_radius_m,
// cue fx_telegraph_circle. It is only drawn: the commit never judges with it.
// Player and beast-soul NONE skills draw nothing (a ground ring would read as
// an area hit).
func TestMonsterNoneSkillSendsCasterCircle(t *testing.T) {
	en, ok := book(t).Entry("w01_phantom_m108")
	if !ok || en.Contract.Shape != "NONE" || en.Contract.Windup <= 0 {
		t.Fatalf("w01_phantom_m108 entry %+v", en)
	}
	if en.SelfRadius != 1500 {
		t.Fatalf("self radius %d mm, want 1500 (telegraph.self_radius_m)", en.SelfRadius)
	}
	at := geom.Pt{X: 10_000, Y: 10_000}
	mob := &entity.Entity{ID: 5, Kind: entity.Monster, Template: "m108", Alive: true, Move: move.NewMover(at, 0, 0)}
	w, _, _ := rig(t, 5)
	w.ents[mob.ID] = mob
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, mob, facing(1, "w01_phantom_m108", 90_000), t0); code != 0 {
		t.Fatalf("submit: %v", code)
	}
	want := &pb.WarningShape{Kind: pb.ShapeKind_SHAPE_KIND_CIRCLE, Origin: &pb.Vec2{XMm: 10_000, YMm: 10_000},
		Facing: &pb.Direction{AngleMdeg: 90_000}, RadiusMm: 1500, CueId: "fx_telegraph_circle"}
	if !proto.Equal(mob.Cast.Marker, want) {
		t.Fatalf("marker %v, want %v", mob.Cast.Marker, want)
	}
	if mob.Cast.Warning != nil {
		t.Fatalf("a NONE skill judges nothing, warning %v", mob.Cast.Warning)
	}
}

func TestPlayerAndSoulNoneSkillsSendNothing(t *testing.T) {
	for _, id := range []string{"zyw_a2", "zyw_x1", "wly_a3", "wly_f2", "soul_taotie", "soul_jiuwei", "soul_xuanwu", "soul_yinglong"} {
		en, ok := book(t).Entry(build.SkillID(id))
		if !ok {
			t.Fatalf("%s: no entry", id)
		}
		if en.Contract.Shape != "NONE" || en.Contract.Windup <= 0 || en.SelfRadius != 0 || en.Telegraph != "" {
			t.Errorf("%s: shape %s windup %d self radius %d telegraph %q", id, en.Contract.Shape, en.Contract.Windup, en.SelfRadius, en.Telegraph)
		}
	}
}
