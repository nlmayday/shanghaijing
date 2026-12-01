package cast_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// orderWorld is the test world on open ground with a chosen entity order.
type orderWorld struct {
	*world
	order []entity.ID
}

func (o orderWorld) All() []*entity.Entity {
	out := make([]*entity.Entity, 0, len(o.order))
	for _, id := range o.order {
		out = append(out, o.ents[id])
	}
	return out
}
func (orderWorld) Standable(geom.Pt) bool               { return true }
func (orderWorld) SegmentBlocked(geom.Pt, geom.Pt) bool { return false }
func (orderWorld) Place(e *entity.Entity, p geom.Pt)    { e.Move.Place(p) }

// ISS-177 (DEC-2026-154①) in the runtime: displacements committing in the
// same tick have their landings computed on the positions before any of
// them moved and settled by combat.SettleDashes (the longer first, then the
// seed-derived order), not by the entity order the tick steps them in. A
// player dashes 6 m east into a monster that dashes 3 m west at the same
// tick: the player's longer dash keeps its landing in front of the
// monster, the monster's is stopped where it stands — in either order.
func TestSimultaneousDashesIndependentOfEntityOrder(t *testing.T) {
	for _, order := range [][]entity.ID{{casterID, dummyID}, {dummyID, casterID}} {
		m := cast.New(book(t), debugOn)
		w, c, mob := rig(t, 5, "qmj_a2")
		mob.Kind = entity.Monster
		mob.Move.Place(geom.Pt{X: 14_000, Y: 10_000})
		g := orderWorld{world: w, order: order}
		if code := m.Submit(g, c, facing(1, "qmj_a2", 0), t0); code != 0 {
			t.Fatalf("submit: %v", code)
		}
		mob.Cast = c.Cast
		mob.Cast.Root, mob.Cast.Facing, mob.Cast.Warning, mob.Cast.Watched = 99, 180_000, nil, nil
		mob.Cast.Contract.Displacement = 3000
		en, _ := book(t).Entry("qmj_a2")
		now := t0 + en.Contract.CommitAt
		m.PlanDashes(g, now)
		for _, e := range g.All() {
			if o := m.Step(g, e, now); !o.Commit {
				t.Fatalf("order %v: entity %d did not commit", order, e.ID)
			}
		}
		if p, q := c.Move.Pos(), mob.Move.Pos(); p != (geom.Pt{X: 13_500, Y: 10_000}) || q != (geom.Pt{X: 14_000, Y: 10_000}) {
			t.Errorf("order %v: player at %v, monster at %v; want (13500,10000) in front of the monster, and the monster where it stood", order, p, q)
		}
	}
}
