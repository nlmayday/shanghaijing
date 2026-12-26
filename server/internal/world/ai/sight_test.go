package ai_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Line of sight for monsters (总指挥 2026-12-27, ISS-358): a skill whose
// SkillInfo.Sight is set (a ranged skill the cast machine checks for
// sight) does not count as within reach while a map blocker cuts the line
// to the target. The monster then walks towards the target as if it were
// out of range, and casts once the line is clear and the target in range.

// sightHost is the rotation host with walls that hide (and, here, do not
// stop movement: the unit tests walk straight lines on flat ground).
type sightHost struct {
	rotHost
	walls []geom.Seg
}

func (h sightHost) SightBlocked(a, b geom.Pt) bool { return geom.SightBlocked(a, b, h.walls) }

// wallAhead is a 2 m wall at x = 52 m, between the monster (50, 50) and a
// player 5 m east of it.
var wallAhead = []geom.Seg{{A: geom.Pt{X: 52_000, Y: 49_000}, B: geom.Pt{X: 52_000, Y: 51_000}}}

func sightRig(t *testing.T, info ai.SkillInfo) (*rotRig, sightHost) {
	t.Helper()
	g := newRotRig(t, testRules, map[build.SkillID]rotSkill{"bolt": {info: info}}, []build.SkillID{"bolt"}, 5000)
	setStat(g.mob, attr.StatMoveSpeed, 3000)
	return g, sightHost{rotHost: g.h, walls: wallAhead}
}

func (g *rotRig) runOn(h ai.Host, ticks int, each func()) {
	for range ticks {
		g.now += 50
		g.mob.Move.Step(g.now, g.mob.Speed(), flat{}, g.mob.Lock())
		g.br.Step(h, g.now)
		if each != nil {
			each()
		}
	}
}

// A ranged skill in range but behind the wall is not cast: the monster
// walks on (it does not stand still striking nothing) and casts once its
// line to the target is clear.
func TestRangedBehindWallWalksThenCasts(t *testing.T) {
	g, h := sightRig(t, ai.SkillInfo{Range: 6000, Weight: 1, Sight: true})
	start := g.mob.Move.Pos()
	var castAt geom.Pt
	g.runOn(h, 40, func() {
		if len(g.casts) == 1 && castAt == (geom.Pt{}) {
			castAt = g.mob.Move.Pos()
		}
	})
	if len(g.casts) == 0 {
		t.Fatalf("no cast after 2 s; monster at %v", g.mob.Move.Pos())
	}
	if castAt == start {
		t.Fatal("cast through the wall from the start position")
	}
	if h.SightBlocked(castAt, g.pl.Move.Pos()) {
		t.Fatalf("cast from %v with the wall in between", castAt)
	}
}

// BenchmarkSightChase60 is the AI phase with 60 ranged monsters (one Sight
// skill of 6 m) each 5 m from its player with a wall in between: every
// decision tests the sight line and walks on (ISS-358). It must not
// allocate.
func BenchmarkSightChase60(b *testing.B) {
	br, err := ai.New(testRules, flat{}, nil)
	if err != nil {
		b.Fatal(err)
	}
	now := num.Millis(0)
	skills := map[build.SkillID]rotSkill{"bolt": {info: ai.SkillInfo{Range: 6000, Weight: 1, Sight: true}}}
	h := sightHost{rotHost: rotHost{host: host{ents: entity.NewTable()}, skills: skills, interval: 1800, now: &now}}
	type pair struct{ pl, mob *entity.Entity }
	var pairs []pair
	for i := range int64(60) {
		at := geom.Pt{X: i * 100_000, Y: 0}
		pl, _ := h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1 + i), Alive: true, Move: move.NewMover(geom.Pt{X: at.X + 5000}, 0, 0)})
		m, _ := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at, ReturnRadius: 1 << 30},
			Mob: entity.Mob{Aggro: 8000, Leash: 1 << 30, Skills: []build.SkillID{"bolt"}}, Move: move.NewMover(at, 0, 0)})
		setStat(m, attr.StatMoveSpeed, 3000)
		setStat(m, attr.StatHPMax, 100_000)
		m.Combat.HP = 100_000
		pairs = append(pairs, pair{pl, m})
		h.walls = append(h.walls, geom.Seg{A: geom.Pt{X: at.X + 2000, Y: -1000}, B: geom.Pt{X: at.X + 2000, Y: 1000}})
	}
	var hh ai.Host = h // box once: the scene is a pointer
	for range 4 {      // warm up: threat tables and scratch grown
		now += 50
		br.Step(hh, now)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		now += 50
		b.StopTimer()
		for _, p := range pairs { // keep the wall between: the monster back home
			p.mob.Move.Place(p.mob.Home.Pos)
		}
		b.StartTimer()
		br.Step(hh, now)
	}
}

// A skill without the sight rule (melee) casts at once, wall or not.
func TestNoSightSkillIgnoresWall(t *testing.T) {
	g, h := sightRig(t, ai.SkillInfo{Range: 6000, Weight: 1})
	g.runOn(h, 2, nil)
	if len(g.casts) != 1 || g.mob.Move.Pos() != (geom.Pt{X: 50_000, Y: 50_000}) {
		t.Fatalf("casts %v, monster at %v; want one cast where it stands", g.casts, g.mob.Move.Pos())
	}
}
