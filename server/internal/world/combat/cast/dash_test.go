package cast_test

import (
	"maps"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// radiusSource is the formal configuration with WORLD-RUNTIME-V1 body
// radii overridden (metres).
type radiusSource struct {
	bind.Source
	over map[string]any
}

func (r radiusSource) ParamSet(id string) (gamedata.ParamSet, bool) {
	ps, ok := r.Source.ParamSet(id)
	if !ok || id != bind.WorldRuntimeSet {
		return ps, ok
	}
	ps.Params = maps.Clone(ps.Params)
	for k, v := range r.over {
		ps.Params[k] = gamedata.Param{Type: "_m", Value: v}
	}
	return ps, true
}

// The body radius comes from WORLD-RUNTIME-V1 (DEC-2026-141③; ISS-169):
// world_runtime.body_radius_m for players, overridden for monsters and
// dummies by world_runtime.body_radius_monster_m.
func TestBodyRadiusFromConfig(t *testing.T) {
	book(t)
	pl := &entity.Entity{Kind: entity.Player}
	mob := &entity.Entity{Kind: entity.Monster}
	dummy := &entity.Entity{Kind: entity.Dummy}
	if book(t).BodyRadius(pl) != 500 || book(t).BodyRadius(mob) != 500 {
		t.Fatalf("formal radii %d / %d, want the 0.5 m placeholders", book(t).BodyRadius(pl), book(t).BodyRadius(mob))
	}
	src := radiusSource{Source: formal.snap, over: map[string]any{"world_runtime.body_radius_m": int64(1), "world_runtime.body_radius_monster_m": yamlx.Decimal("1.5")}}
	bk, err := cast.NewBook(src, formal.b, formal.kit)
	if err != nil {
		t.Fatal(err)
	}
	if bk.BodyRadius(pl) != 1000 || bk.BodyRadius(mob) != 1500 || bk.BodyRadius(dummy) != 1500 {
		t.Fatalf("overridden radii %d / %d / %d", bk.BodyRadius(pl), bk.BodyRadius(mob), bk.BodyRadius(dummy))
	}
}

func facing(seq uint32, id string, mdeg uint32) cast.Request {
	return cast.Request{Seq: seq, Skill: build.SkillID(id), Facing: mdeg, HasFacing: true}
}

// groundWorld is the test world on a terrain: a wall at x = wall blocks
// segments crossing it.
type groundWorld struct {
	*world
	wall int64
}

func (g groundWorld) Standable(geom.Pt) bool { return true }
func (g groundWorld) SegmentBlocked(a, b geom.Pt) bool {
	return g.wall != 0 && (a.X-g.wall)*(b.X-g.wall) <= 0
}
func (g groundWorld) Place(e *entity.Entity, p geom.Pt) { e.Move.Place(p) }

// A10 exception for displacement skills (DEC-2026-140②): the warning is
// drawn at the predicted landing and the commit judges at the actual one;
// with nothing in the way the two are the same shape. Every other skill
// keeps the A10 rule (the commit judges exactly the warning).
func TestDashJudgesAtActualLanding(t *testing.T) {
	for _, tc := range []struct {
		name string
		wall int64
		same bool
	}{{"unobstructed", 0, true}, {"wall", 13_000, false}} {
		t.Run(tc.name, func(t *testing.T) {
			m := cast.New(book(t), debugOn)
			w, c, d := rig(t, 5, "qmj_a2")
			d.Move.Place(geom.Pt{X: 12_000, Y: 20_000}) // off the path
			g := groundWorld{world: w, wall: tc.wall}
			if code := m.Submit(g, c, facing(1, "qmj_a2", 0), t0); code != 0 {
				t.Fatalf("submit: %v", code)
			}
			warn := proto.Clone(c.Cast.Warning)
			en, _ := book(t).Entry("qmj_a2")
			o := m.Step(g, c, t0+en.Contract.CommitAt)
			if !o.Commit {
				t.Fatalf("no commit: %+v", o)
			}
			judged := o.Cast.Judged
			if judged == nil {
				judged = o.Cast.Warning
			}
			if tc.same != proto.Equal(judged, warn) {
				t.Fatalf("judged %v, warning %v, same %v", judged, warn, tc.same)
			}
			land := c.Move.Pos()
			if got := (geom.Pt{X: int64(judged.GetOrigin().GetXMm()), Y: int64(judged.GetOrigin().GetYMm())}); got != land {
				t.Fatalf("judged at %v, caster landed at %v", got, land)
			}
			if !tc.same && land.X >= tc.wall {
				t.Fatalf("caster at %v went through the wall", land)
			}
		})
	}
}

// A directional single-target displacement skill (御剑冲: DIRECTION, SINGLE,
// DASH) hits the first enemy that stopped its dash (DEC-2026-143, as
// DEC-2026-141①); with no enemy on the path, or a wall stopping the dash
// before it reaches one, the cast hits nothing (a legal miss, 04 §5.2).
func TestDirectionalSingleDashHitsStopper(t *testing.T) {
	for _, tc := range []struct {
		name  string
		dummy geom.Pt
		wall  int64
		hit   bool
	}{
		{"enemy on the path", geom.Pt{X: 12_000, Y: 10_000}, 0, true},
		{"no enemy on the path", geom.Pt{X: 12_000, Y: 20_000}, 0, false},
		{"wall before the enemy", geom.Pt{X: 14_000, Y: 10_000}, 12_000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := cast.New(book(t), debugOn)
			w, c, d := rig(t, 5, "qmj_a2")
			d.Move.Place(tc.dummy)
			g := groundWorld{world: w, wall: tc.wall}
			if code := m.Submit(g, c, facing(1, "qmj_a2", 0), t0); code != 0 {
				t.Fatalf("submit: %v", code)
			}
			en, _ := book(t).Entry("qmj_a2")
			o := m.Step(g, c, t0+en.Contract.CommitAt)
			if !o.Commit {
				t.Fatalf("no commit: %+v", o)
			}
			want := []entity.ID(nil)
			if tc.hit {
				want = []entity.ID{dummyID}
			}
			if !slices.Equal(o.Cast.Hits, want) {
				t.Fatalf("hits %v, want %v (caster landed at %v)", o.Cast.Hits, want, c.Move.Pos())
			}
		})
	}
}
