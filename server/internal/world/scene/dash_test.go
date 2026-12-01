package scene_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// dashRig is a cast rig on terr with 御剑冲 (DASH 6 m) and 追魂剑
// (DASH_TO_TARGET, needs 破绽) on the bar and the dummy at start+at.
func dashRig(t *testing.T, terr move.Terrain, at geom.Pt) *castRig {
	t.Helper()
	r := newCastRigOn(t, terr, cast.Config{}, scene.Config{MapID: "w01"})
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 5, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a2", "qmj_s2"}})
	r.sc.Place(r.dummy, geom.Pt{X: start + at.X, Y: start + at.Y})
	if err := r.sc.ApplyStatus(r.cur(), r.pl, r.dummy, "flaw", 1, 0); err != nil {
		t.Fatal(err)
	}
	return r
}

// dash casts skill and returns its CastStarted and SkillResolved.
func (r *castRig) dash(t *testing.T, skill string, target entity.ID) (*pb.CastStarted, *pb.SkillResolved) {
	t.Helper()
	r.fr.take()
	r.tick(r.cast(skill, target, 0))
	cs, res := castEvents(r.fr.take())
	for range 12 {
		if res != nil {
			break
		}
		r.tick()
		_, res = castEvents(r.fr.take())
	}
	if cs == nil || res == nil {
		t.Fatalf("%s: started %v, resolved %v", skill, cs, res)
	}
	return cs, res
}

func origin(w *pb.WarningShape) geom.Pt {
	return geom.Pt{X: int64(w.GetOrigin().GetXMm()), Y: int64(w.GetOrigin().GetYMm())}
}

// allPit makes every point but the caster's start unstandable.
type allPit struct{ flat }

func (allPit) Standable(p geom.Pt) bool { return p == geom.Pt{X: start, Y: start} }

// DEC-2026-140②: a displacement skill moves the caster first and selects
// its targets from where it landed; the warning shows the predicted
// landing. 追魂剑 lands one body radius in front of its target on the
// caster's side; 御剑冲 stops one body radius in front of the first enemy
// on its path (DEC-2026-141①). A wall stops the dash at the last
// standable point before it, an unstandable end walks back along the line
// to the nearest standable point, and only without one does the caster
// stay; the skill settles either way (SEC-003 as DEC-2026-141② restates
// it).
func TestDashMovesBeforeSelecting(t *testing.T) {
	bk, _, _ := combatKit(t)
	t.Run("追魂剑 unobstructed", func(t *testing.T) {
		r := dashRig(t, flat{}, geom.Pt{X: 5000})
		cs, res := r.dash(t, "qmj_s2", r.dummy.ID)
		land := geom.Pt{X: start + 5000 - bk.BodyRadius(r.dummy), Y: start}
		if origin(cs.Warning) != land || r.pl.Move.Pos() != land {
			t.Fatalf("warning at %v, caster at %v, want both at %v", origin(cs.Warning), r.pl.Move.Pos(), land)
		}
		if !slices.Equal(hitIDs(res), []uint64{uint64(r.dummy.ID)}) {
			t.Fatalf("hits %v", hitIDs(res))
		}
	})
	t.Run("御剑冲 stops in front of the first enemy on its path", func(t *testing.T) {
		r := dashRig(t, flat{}, geom.Pt{X: 2000})
		cs, _ := r.dash(t, "qmj_a2", 0)
		land := geom.Pt{X: start + 2000 - bk.BodyRadius(r.dummy), Y: start}
		if origin(cs.Warning) != land || r.pl.Move.Pos() != land {
			t.Fatalf("warning at %v, caster at %v, want both at %v", origin(cs.Warning), r.pl.Move.Pos(), land)
		}
	})
	t.Run("御剑冲 stops at the last standable point before a wall", func(t *testing.T) {
		r := dashRig(t, wallAt{x: start + 3000}, geom.Pt{X: 2000, Y: 10_000}) // the dummy is off the path
		cs, _ := r.dash(t, "qmj_a2", 0)
		if origin(cs.Warning) != (geom.Pt{X: start + 6000, Y: start}) {
			t.Fatalf("warning at %v, want the predicted 6 m", origin(cs.Warning))
		}
		if got := r.pl.Move.Pos(); got.X >= start+3000 || got.X < start+2800 || got.Y != start {
			t.Fatalf("caster at %v, want just short of the wall", got)
		}
	})
	t.Run("御剑冲 into a pit walks back", func(t *testing.T) {
		pit := geom.Pt{X: start + 6000, Y: start}
		r := dashRig(t, wallAt{pit: pit}, geom.Pt{X: 2000, Y: 10_000})
		r.dash(t, "qmj_a2", 0)
		if got := r.pl.Move.Pos(); got.Y != start || got.X >= pit.X-200 || got.X < pit.X-400 {
			t.Fatalf("caster at %v, want the nearest standable point behind %v", got, pit)
		}
	})
	t.Run("追魂剑 landing in a pit walks back", func(t *testing.T) {
		r := dashRig(t, flat{}, geom.Pt{X: 5000})
		land := geom.Pt{X: start + 5000 - bk.BodyRadius(r.dummy), Y: start}
		r = dashRig(t, wallAt{pit: land}, geom.Pt{X: 5000})
		r.dash(t, "qmj_s2", r.dummy.ID)
		if got := r.pl.Move.Pos(); got.Y != start || got.X >= land.X-200 || got.X < land.X-400 {
			t.Fatalf("caster at %v, want the nearest standable point behind %v", got, land)
		}
	})
	t.Run("追魂剑 with nowhere to stand settles in place", func(t *testing.T) {
		r := dashRig(t, allPit{}, geom.Pt{X: 5000})
		_, res := r.dash(t, "qmj_s2", r.dummy.ID)
		if r.pl.Move.Pos() != (geom.Pt{X: start, Y: start}) {
			t.Fatalf("caster moved to %v", r.pl.Move.Pos())
		}
		if !slices.Equal(hitIDs(res), []uint64{uint64(r.dummy.ID)}) {
			t.Fatalf("hits %v", hitIDs(res))
		}
	})
}
