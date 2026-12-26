package cast_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Line of sight at cast start (总指挥 2026-12-26): a player's skill with
// line_of_sight true is refused with SKILL_NO_LINE_OF_SIGHT when a map
// blocker lies between the caster and its target (or ground point). Units
// never block. A monster's ranged skill keeps the same rule, its melee
// skill does not (总指挥 2026-12-27, ISS-358).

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

// Monsters (总指挥 2026-12-27, ISS-358): a monster's ranged skill — a
// projectile target skill (collision PROJECTILE, the N02 ranged basic
// attack) or a ground skill — keeps the same line-of-sight rule as a
// player's; a melee target skill (collision NONE, the N01 basic attack)
// is not checked.

// acrossWall is a wall at y = 11 m between the caster (10, 10) and a
// monster at (10, 12).
var acrossWall = []geom.Seg{{A: geom.Pt{X: 9_000, Y: 11_000}, B: geom.Pt{X: 14_000, Y: 11_000}}}

func monsterAt(template string, p geom.Pt) *entity.Entity {
	return &entity.Entity{ID: 5, Kind: entity.Monster, Template: template, Alive: true, Move: move.NewMover(p, 0, 0)}
}

// TestSightMonsterRangedBlocked: the N02 projectile across a wall is
// refused like a player's (changed expectation: before 2026-12-27 the
// former TestSightMonstersUnchecked pinned it to 0).
func TestSightMonsterRangedBlocked(t *testing.T) {
	w, c, _ := rig(t, 3)
	w.walls = acrossWall
	mob := monsterAt("m103", geom.Pt{X: 10_000, Y: 12_000})
	w.ents[mob.ID] = mob
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, mob, cast.Request{Skill: "n02_venom", Target: c.ID}, t0); code != pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT {
		t.Fatalf("monster projectile across a wall answered %v, want SKILL_NO_LINE_OF_SIGHT", code)
	}
	w.walls = nil
	if code := m.Submit(w, mob, cast.Request{Skill: "n02_venom", Target: c.ID}, t0); code != 0 {
		t.Fatalf("monster projectile in the open answered %v", code)
	}
}

// TestSightMonsterGroundBlocked: a monster ground skill at a point behind
// a wall is refused.
func TestSightMonsterGroundBlocked(t *testing.T) {
	w, _, _ := rig(t, 3)
	w.walls = acrossWall
	mob := monsterAt("m105", geom.Pt{X: 10_000, Y: 12_000})
	w.ents[mob.ID] = mob
	m := cast.New(book(t), debugOn)
	r := cast.Request{Skill: "e02_m105", Point: geom.Pt{X: 10_000, Y: 9_000}, HasPoint: true}
	if code := m.Submit(w, mob, r, t0); code != pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT {
		t.Fatalf("monster ground skill behind a wall answered %v, want SKILL_NO_LINE_OF_SIGHT", code)
	}
}

// TestSightMonsterMeleeUnchecked: the N01 melee bite is not refused for
// sight (melee monsters unchanged).
func TestSightMonsterMeleeUnchecked(t *testing.T) {
	w, c, _ := rig(t, 3)
	w.walls = acrossWall
	mob := monsterAt("m101", geom.Pt{X: 10_000, Y: 12_000})
	w.ents[mob.ID] = mob
	m := cast.New(book(t), debugOn)
	if code := m.Submit(w, mob, cast.Request{Skill: "n01_bite", Target: c.ID}, t0); code != 0 {
		t.Fatalf("monster melee bite across a wall answered %v, want 0 (melee unchecked)", code)
	}
}

// TestMonsterSight is the predicate the AI reads (cast.MonsterSight).
func TestMonsterSight(t *testing.T) {
	bk := book(t)
	for id, want := range map[string]bool{"n02_venom": true, "n02_bolt_m201": true, "e02_m105": true,
		"n01_bite": false, "e01_m104": false, "w01_field_m108": false, "w02_pounce_m208": false} {
		en, ok := bk.Entry(build.SkillID(id))
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if got := cast.MonsterSight(en.Contract); got != want {
			t.Errorf("MonsterSight(%s) = %v, want %v", id, got, want)
		}
	}
}
