package timeline

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P1-A21 terrain: rectangular obstacles from the scenario (not a baked
// map) block walking, line of sight, projectiles and displacement; the
// field bounds hold displacement in.

// wall is a 1 m × 3 m obstacle across the line between the sides.
var wall = Box{Min: geom.Pt{X: -500, Y: -1500}, Max: geom.Pt{X: 500, Y: 1500}}

func walled(start num.Millimetres) *Space {
	s := far(start)
	s.Obstacles = []Box{wall}
	return s
}

// A line-of-sight skill is not cast while an obstacle blocks the line: the
// 7 m ranged attacker 6 m from its target behind the wall walks around it
// first; without line of sight it casts at once.
func TestObstacleBlocksLineOfSight(t *testing.T) {
	p, f := loadKernel(t)
	r := run(t, p, spaceRun(pve(5000), walled(6000)), ranger(f, "a", 0, 7000), post(f, "z", 1))
	c, ok := firstEvent(r, EventCast, "a")
	if !ok || c.At == 0 {
		t.Fatalf("first cast %v (found %v): want a cast only after walking out of the wall's shadow", c.At, ok)
	}
	if breakdown(r, "a").Travel == 0 {
		t.Error("cast without moving out of the shadow")
	}
	blind := ranger(f, "a", 0, 7000)
	blind.BasicAttack.LineOfSight = false
	r = run(t, p, spaceRun(pve(5000), walled(6000)), blind, post(f, "z", 1))
	if c, ok := firstEvent(r, EventCast, "a"); !ok || c.At != 0 {
		t.Errorf("a skill without line of sight: first cast at %d, want 0", c.At)
	}
}

// bolt is a 1 s windup line-of-sight projectile with a 9 m cast distance.
func bolt() skill.Contract {
	return skill.Contract{SkillID: "bolt", Route: skill.RouteCore, CastType: "TARGETED", TargetRule: "ENEMY", Shape: "SINGLE",
		Range: 9000, Windup: 1000, CommitAt: 1000, Cooldown: 20_000, Coefficient: 20000, ChargeCount: 1, LineOfSight: true}
}

// A projectile does not hit a target the obstacle hides at the commit
// point: the target steps behind the wall during the windup (still in
// range); one that stays in sight is hit.
func TestProjectileBlockedAtCommit(t *testing.T) {
	p, f := loadKernel(t)
	s := far(0)
	s.Obstacles = []Box{{Min: geom.Pt{X: -1000, Y: 500}, Max: geom.Pt{X: 1000, Y: 3000}}}
	a := at(fixedFighter(f, "a", 0, 1000, 1<<40), -4000, 0)
	a.SkillBar = []skill.Contract{bolt()}
	hide := at(moving(f, "z", 1, MoveIntent{Kind: MoveTo, Point: geom.Pt{X: 3000, Y: 2000}}), 3000, 0)
	r := run(t, p, spaceRun(pve(1100), s), a, hide)
	if n := len(hitsOf(r, "bolt")); n != 0 {
		t.Errorf("%d hits on a target hidden behind the wall at the commit point, want 0", n)
	}
	stay := at(post(f, "z", 1), 3000, 0)
	r = run(t, p, spaceRun(pve(1100), s), a, stay)
	if n := len(hitsOf(r, "bolt")); n != 1 {
		t.Errorf("%d hits on a target in sight, want 1", n)
	}
}

// Walking goes around an obstacle (绕行): a melee attacker 8 m from its
// target with the wall between reaches it and hits, and its body never
// enters the wall (inflated by the body radius) on the way.
func TestApproachAroundObstacle(t *testing.T) {
	p, f := loadKernel(t)
	sc := spaceRun(pve(10_000), walled(8000))
	cs := []Combatant{ranger(f, "a", 0, 2000), post(f, "z", 1)}
	cs[0].BasicAttack.LineOfSight = false
	r, err := newRun(p, sc, cs)
	if err != nil {
		t.Fatal(err)
	}
	inflated := Box{Min: geom.Pt{X: wall.Min.X - bodyRadius, Y: wall.Min.Y - bodyRadius}, Max: geom.Pt{X: wall.Max.X + bodyRadius, Y: wall.Max.Y + bodyRadius}}
	for tm := num.Millis(0); tm <= sc.TimeLimit; tm += p.Step {
		if err := r.tick(tm); err != nil {
			t.Fatal(err)
		}
		r.flush()
		pos := unitOf(t, r, "a").pos
		if inflated.Min.X < pos.X && pos.X < inflated.Max.X && inflated.Min.Y < pos.Y && pos.Y < inflated.Max.Y {
			t.Fatalf("at %d ms a stands at %v inside the wall", tm, pos)
		}
	}
	if len(hitsOf(Result{Events: r.events}, "jab")) == 0 {
		t.Fatalf("never reached the target around the wall: ended at %v", unitOf(t, r, "a").pos)
	}
}

// dash is a directional single-target dash (御剑突进-like: DASH, 6 m).
func dash(rangeMM num.Millimetres) skill.Contract {
	return skill.Contract{SkillID: "dash", Route: skill.RouteCore, CastType: "DIRECTIONAL", TargetRule: "DIRECTION", Shape: "SINGLE",
		Range: rangeMM, Windup: 200, CommitAt: 200, Cooldown: 60_000, Coefficient: 7000, ChargeCount: 1,
		Displacement: 6000, Movement: skill.MovementDash}
}

func dasher(f kernelFile, rangeMM num.Millimetres) Combatant {
	c := at(fixedFighter(f, "a", 0, 1000, 1<<40), 0, 0)
	c.SkillBar = []skill.Contract{dash(rangeMM)}
	c.Policy.Move = func(View) MoveIntent { return MoveIntent{Kind: MoveStop} }
	return c
}

func displaced(t *testing.T, r Result) Event {
	t.Helper()
	e, ok := firstEvent(r, EventDisplace, "a")
	if !ok {
		t.Fatal("no displacement event")
	}
	return e
}

// Displacement skills change the distance by displacement_m (DEC-2026-140②,
// 141, 143): the dash stops one body radius in front of the first enemy on
// its path and hits it; a wall stops it at the last standable point before
// the wall and the field edge at the last point inside, and a dash stopped
// short by terrain, or with no enemy on its path, misses.
func TestDisplacementSkills(t *testing.T) {
	p, f := loadKernel(t)
	open := far(0)
	r := run(t, p, spaceRun(pve(500), open), dasher(f, 6000), at(post(f, "z", 1), 5000, 0))
	if e := displaced(t, r); e.Pos != (geom.Pt{}) || e.To != (geom.Pt{X: 4500}) || e.Skill != "dash" || e.At != 200 {
		t.Errorf("dash into an enemy: %+v, want (0,0)→(4500,0) at 200 ms", e)
	}
	if n := len(hitsOf(r, "dash")); n != 1 {
		t.Errorf("%d hits on the enemy that stopped the dash, want 1", n)
	}
	if b := breakdown(r, "a"); b.Travel != 4500 || b.FinalPos != (geom.Pt{X: 4500}) {
		t.Errorf("after the dash: at %v, travelled %d", b.FinalPos, b.Travel)
	}

	r = run(t, p, spaceRun(pve(500), open), dasher(f, 8000), at(post(f, "z", 1), 7000, 0))
	if e := displaced(t, r); e.To != (geom.Pt{X: 6000}) || len(hitsOf(r, "dash")) != 0 {
		t.Errorf("no enemy on the path: landed %v with %d hits, want (6000,0) and a miss", e.To, len(hitsOf(r, "dash")))
	}

	walledIn := far(0)
	walledIn.Obstacles = []Box{{Min: geom.Pt{X: 2000, Y: -1000}, Max: geom.Pt{X: 2500, Y: 1000}}}
	d := dasher(f, 6000)
	r = run(t, p, spaceRun(pve(500), walledIn), d, at(post(f, "z", 1), 5000, 0))
	if e := displaced(t, r); e.To != (geom.Pt{X: 1500}) || len(hitsOf(r, "dash")) != 0 {
		t.Errorf("wall in the way: landed %v with %d hits, want (1500,0) before the inflated wall and a miss", e.To, len(hitsOf(r, "dash")))
	}

	// The target steps off the line during the windup; the dash runs on
	// along its aim to the field's edge less a body radius.
	edged := far(0)
	edged.Bounds = Box{Min: geom.Pt{X: -10_000, Y: -10_000}, Max: geom.Pt{X: 4000, Y: 10_000}}
	aside := at(moving(f, "z", 1, MoveIntent{Kind: MoveTo, Point: geom.Pt{X: 3000, Y: -2400}}), 3000, 0)
	r = run(t, p, spaceRun(pve(500), edged), dasher(f, 6000), aside)
	if e := displaced(t, r); e.To != (geom.Pt{X: 3500}) || len(hitsOf(r, "dash")) != 0 {
		t.Errorf("field edge: landed %v with %d hits, want (3500,0) and a miss", e.To, len(hitsOf(r, "dash")))
	}
}
