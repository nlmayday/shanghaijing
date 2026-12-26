package scene_test

import (
	"math"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata/nav"
)

// Monster line of sight on w01 (总指挥 2026-12-27, ISS-358): a monster's
// ranged skill (the N02 projectile basic attack here) is refused behind
// the cliff blk_qh_1 exactly like a player's, and the AI treats a blocked
// line like "out of range": it walks the nav path towards the target until
// the line is clear and the target in range, then strikes. Melee monsters
// are unchanged. The fixture is the corner of sight_cast_test.go: the
// player stands at sightFrom, the monster at sightHidden (5.8 m, inside
// the 6 m N02 range, behind the corner).

var w01Mesh struct {
	once sync.Once
	mesh *nav.Mesh
}

func w01Pather(t *testing.T) *nav.Finder {
	t.Helper()
	m, _, _, _ := w01Spawn(t)
	w01Mesh.once.Do(func() { w01Mesh.mesh = nav.NewMesh(m) })
	return nav.NewFinder(w01Mesh.mesh)
}

// cliffRig is an AI rig on w01 with the real nav: the monster (template,
// skill) at home sightHidden, the player at sightFrom.
func cliffRig(t *testing.T, template string, skill build.SkillID, o aiOpts) *aiRig {
	t.Helper()
	m, _, _, _ := w01Spawn(t)
	if !m.SightBlocked(sightHidden, sightFrom) {
		t.Fatal("fixture: the corner must hide sightHidden from sightFrom")
	}
	o.terr, o.template, o.skill, o.pather = m, template, skill, w01Pather(t)
	r := newAIRig(t, o)
	r.home = sightHidden
	r.mob.Home.Pos = sightHidden
	r.sc.Place(r.mob, sightHidden)
	r.sc.Place(r.p2, geom.Pt{X: sightFrom.X + 60_000, Y: sightFrom.Y})
	r.sc.Place(r.pl, sightFrom)
	return r
}

// castTrack records, tick by tick, the monster's position and where each
// of its casts started.
type castTrack struct {
	path    []geom.Pt
	starts  []geom.Pt
	startAt []num.Millis
	active  bool
}

func (c *castTrack) run(r *aiRig, ticks int) {
	for range ticks {
		r.tick()
		p := r.mob.Move.Pos()
		c.path = append(c.path, p)
		if r.mob.Cast.Active && !c.active {
			c.starts, c.startAt = append(c.starts, p), append(c.startAt, r.at())
		}
		c.active = r.mob.Cast.Active
	}
}

// reversals counts the ticks whose step goes against the previous step
// (negative dot product): pacing back and forth shows as reversals.
func reversals(path []geom.Pt) int {
	n := 0
	var prev geom.Pt
	for i := 1; i < len(path); i++ {
		d := geom.Sub(path[i], path[i-1])
		if d == (geom.Pt{}) {
			continue
		}
		if geom.Dot(prev, d) < 0 {
			n++
		}
		prev = d
	}
	return n
}

// A ranged monster behind the cliff does not shoot through it: it walks
// round the corner, never back and forth, and shoots once it sees the
// player, within 2 s; then it stands and keeps shooting.
func TestMobRangedBehindCliffMovesThenHits(t *testing.T) {
	r := cliffRig(t, "m103", "n02_venom", aiOpts{})
	m, _, _, _ := w01Spawn(t)
	var c castTrack
	c.run(r, 40)
	if len(c.starts) == 0 {
		t.Fatalf("no cast within 2 s; monster at %v (state %d)", r.mob.Move.Pos(), r.mob.Mob.State)
	}
	first := c.starts[0]
	if first == sightHidden {
		t.Fatal("cast from behind the cliff")
	}
	for i, p := range c.starts {
		if m.SightBlocked(p, sightFrom) {
			t.Fatalf("cast %d started at %v with the cliff in between", i, p)
		}
	}
	upTo := len(c.path)
	for i, p := range c.path {
		if p == first {
			upTo = i + 1
			break
		}
	}
	if n := reversals(c.path[:upTo]); n != 0 {
		t.Fatalf("%d reversals on the way to sight: %v", n, c.path[:upTo])
	}
	t.Logf("first cast after %d ticks at %v (%.2f m walked)", upTo, first,
		math.Sqrt(float64(geom.Dist2(first, sightHidden)))/1000)
	c.run(r, 60) // 3 s more: stands where it sees the player and shoots again
	for _, p := range c.path[upTo:] {
		if p != first {
			t.Fatalf("monster moved from %v to %v after it found sight", first, p)
		}
	}
	if len(c.starts) < 2 {
		t.Fatalf("only %d casts in 5 s", len(c.starts))
	}
	if r.pl.Combat.HP == 1_000_000 {
		t.Error("the player took no damage")
	}
}

// Before it moves the monster does not hit the player through the cliff:
// with move speed 0 it never casts (and gives up after the stuck time,
// like any monster that cannot close in).
func TestMobRangedBehindCliffNoHit(t *testing.T) {
	r := cliffRig(t, "m103", "n02_venom", aiOpts{})
	setStat(r.mob, attr.StatMoveSpeed, 0)
	var c castTrack
	c.run(r, 60)
	if len(c.starts) != 0 || r.pl.Combat.HP != 1_000_000 {
		t.Fatalf("monster cast %d times through the cliff, player HP %d", len(c.starts), r.pl.Combat.HP)
	}
	for _, p := range c.path {
		if p != sightHidden {
			t.Fatalf("immobile monster moved to %v", p)
		}
	}
}

// A melee monster behind the cliff is unchanged: it walks round the corner
// to contact and bites.
func TestMobMeleeBehindCliffUnchanged(t *testing.T) {
	r := cliffRig(t, "m101", "n01_bite", aiOpts{})
	var c castTrack
	c.run(r, 80)
	if len(c.starts) == 0 {
		t.Fatalf("melee monster never bit; at %v (state %d)", r.mob.Move.Pos(), r.mob.Mob.State)
	}
	if d := geom.Dist2(c.starts[0], sightFrom); d > 2000*2000 {
		t.Fatalf("bite started %d mm² away", d)
	}
}

// When no position with sight lies within the monster's leash (a 0.1 m
// return circle and a crawl of 50 mm/s, so 3 s outside the circle cannot
// reach the corner) it resets like any monster that leaves its zone: it
// never shoots through the cliff, does not pace, and walks home.
func TestMobRangedNoSightWithinLeashResets(t *testing.T) {
	r := cliffRig(t, "m103", "n02_venom", aiOpts{speed: 50, radius: 100})
	var c castTrack
	returned := -1
	for i := range 120 {
		c.run(r, 1)
		if r.mob.Mob.State == entity.MobReturn {
			returned = i
			break
		}
	}
	if len(c.starts) != 0 || r.pl.Combat.HP != 1_000_000 {
		t.Fatalf("monster cast %d times through the cliff", len(c.starts))
	}
	if returned < 0 {
		t.Fatalf("no leash reset in 6 s; monster at %v (state %d)", r.mob.Move.Pos(), r.mob.Mob.State)
	}
	if n := reversals(c.path); n != 0 {
		t.Fatalf("%d reversals before the reset: %v", n, c.path)
	}
	t.Logf("leash reset after %d ticks at %v", returned+1, r.mob.Move.Pos())
	if hp, _ := r.mob.Stats.Get(attr.StatHPMax); r.mob.Combat.HP != hp || len(r.mob.Mob.Threat) != 0 {
		t.Fatalf("reset left HP %d / %d, threat %v", r.mob.Combat.HP, hp, r.mob.Mob.Threat)
	}
}
