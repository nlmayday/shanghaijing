package cast_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Line of sight at cast start (总指挥 2026-12-26): a player's skill with
// line_of_sight true is refused with SKILL_NO_LINE_OF_SIGHT when a map
// blocker lies between the caster and its target (or ground point). Units
// never block. Monsters are not checked (the design gives them no rule).

// wallBetween is a 2 m wall at x = 11 m across the caster (10, 10) and the
// dummy (12, 10).
var wallBetween = []geom.Seg{{A: geom.Pt{X: 11_000, Y: 9_000}, B: geom.Pt{X: 11_000, Y: 11_000}}}

func TestSightBlockedTargetRefused(t *testing.T) {
	w, c, d := rig(t, 3)
	w.walls = wallBetween
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, c, cast.Request{Seq: 1, Skill: "qmj_a0", Target: d.ID}, t0); code != pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT {
		t.Fatalf("basic attack through a wall answered %v, want SKILL_NO_LINE_OF_SIGHT", code)
	}
	if c.Cast.Active || c.CastSeq != 0 {
		t.Error("a refused cast changed the caster")
	}
}

func TestSightClearTargetAllowed(t *testing.T) {
	w, c, d := rig(t, 3)
	w.walls = []geom.Seg{{A: geom.Pt{X: 11_000, Y: 10_500}, B: geom.Pt{X: 11_000, Y: 12_000}}} // beside the line
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, c, cast.Request{Seq: 1, Skill: "qmj_a0", Target: d.ID}, t0); code != 0 {
		t.Fatalf("clear basic attack answered %v", code)
	}
}

// TestSightUnitsNeverBlock: another entity on the line does not hide the
// target.
func TestSightUnitsNeverBlock(t *testing.T) {
	w, c, d := rig(t, 3)
	mid := &entity.Entity{ID: 3, Kind: entity.Dummy, Alive: true, Move: move.NewMover(geom.Pt{X: 11_000, Y: 10_000}, 0, 0)}
	w.ents[mid.ID] = mid
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, c, cast.Request{Seq: 1, Skill: "qmj_a0", Target: d.ID}, t0); code != 0 {
		t.Fatalf("a unit between answered %v", code)
	}
}

func TestSightGroundPoint(t *testing.T) {
	for _, tc := range []struct {
		name  string
		point geom.Pt
		want  pb.ErrorCode
	}{
		{"behind the wall", geom.Pt{X: 13_000, Y: 10_000}, pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT},
		{"clear", geom.Pt{X: 8_000, Y: 10_000}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, c, _ := rig(t, 5, "qmj_q2")
			c.Skills.Manual = "qmj_qing"
			w.walls = wallBetween
			m := cast.New(book(t), debugOn)
			r := cast.Request{Seq: 1, Skill: "qmj_q2", Point: tc.point, HasPoint: true}
			if code := m.Submit(w, c, r, t0); code != tc.want {
				t.Fatalf("ground point %v answered %v, want %v", tc.point, code, tc.want)
			}
		})
	}
}

// TestSightMonstersUnchecked: a monster's targeted skill is not refused
// for sight (the design gives monsters no line-of-sight rule; ISS-358).
func TestSightMonstersUnchecked(t *testing.T) {
	w, c, _ := rig(t, 3)
	w.walls = []geom.Seg{{A: geom.Pt{X: 9_000, Y: 11_000}, B: geom.Pt{X: 14_000, Y: 11_000}}}
	mob := &entity.Entity{ID: 5, Kind: entity.Monster, Template: "m103", Alive: true, Move: move.NewMover(geom.Pt{X: 10_000, Y: 12_000}, 0, 0)}
	w.ents[mob.ID] = mob
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, mob, cast.Request{Skill: "n02_venom", Target: c.ID}, t0); code != 0 {
		t.Fatalf("monster cast across a wall answered %v, want 0 (monsters unchecked)", code)
	}
}
