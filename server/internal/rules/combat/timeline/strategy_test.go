package timeline

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P2-F01 (ISS-182, DEC-2026-154②; P1/A.md 他方请求②): the strategy
// interface can hold back one skill (not only all casts) and reads its own
// cooldowns; the kernel's cast distance and aimed area are exported so a
// strategy predicts with the kernel's own rules.

// held is a ranged fighter with two instant skills: "big" (5 s cooldown)
// before "small" (1 s) in its order; the policy holds what hold returns.
func held(f kernelFile, hold func(View) []build.SkillID, seen *[]View) Combatant {
	c := ranger(f, "a", 0, 0)
	c.BasicAttack = skill.Contract{}
	c.SkillBar = []skill.Contract{instant("big", 10000, 5000), instant("small", 10000, 1000)}
	c.Policy = Policy{Kind: PolicyPriority, Priority: []build.SkillID{"big", "small"}, Move: func(v View) MoveIntent {
		if seen != nil {
			*seen = append(*seen, v)
		}
		return MoveIntent{Kind: MoveStop, HoldSkills: hold(v)}
	}}
	return c
}

func castsOf(r Result, id build.SkillID) int {
	n := 0
	for _, e := range r.Events {
		if e.Kind == EventCast && e.Skill == id {
			n++
		}
	}
	return n
}

// Holding one skill keeps only that skill from starting; the others cast as
// usual. Without the hold, the same run casts it.
func TestPolicyHoldsOneSkill(t *testing.T) {
	p, f := loadKernel(t)
	sc := spaceRun(pve(3000), far(1000))
	r := run(t, p, sc, held(f, func(View) []build.SkillID { return []build.SkillID{"big"} }, nil), post(f, "z", 1))
	if n := castsOf(r, "big"); n != 0 {
		t.Errorf("held skill cast %d times, want 0", n)
	}
	if n := castsOf(r, "small"); n < 2 {
		t.Errorf("unheld skill cast %d times in 3 s, want at least 2", n)
	}
	free := run(t, p, sc, held(f, func(View) []build.SkillID { return nil }, nil), post(f, "z", 1))
	if n := castsOf(free, "big"); n != 1 {
		t.Errorf("without the hold the 5 s skill cast %d times in 3 s, want 1", n)
	}
}

// The view shows the combatant's own cooldowns: the absolute time each
// cast skill is ready again (valid during the policy call only: the kernel
// reuses the map); CooldownLeft is the rest from the view's time (0 when
// ready or never cast).
func TestViewShowsOwnCooldowns(t *testing.T) {
	p, f := loadKernel(t)
	type obs struct{ at, ready, left, never num.Millis }
	var seen []obs
	a := held(f, func(v View) []build.SkillID {
		seen = append(seen, obs{v.At, v.Ready["big"], v.CooldownLeft("big"), v.CooldownLeft("never_cast")})
		return nil
	}, nil)
	run(t, p, spaceRun(pve(2000), far(1000)), a, post(f, "z", 1))
	onCD := 0
	for _, o := range seen {
		if o.never != 0 {
			t.Fatalf("at %d: an uncast skill shows a cooldown", o.at)
		}
		if want := max(o.ready-o.at, 0); o.left != want || o.left > 5000 {
			t.Fatalf("at %d: CooldownLeft(big) %d, want %d (≤ 5000)", o.at, o.left, want)
		}
		if o.left > 0 {
			onCD++
		}
	}
	if onCD == 0 {
		t.Fatal("no view showed the 5 s skill on cooldown")
	}
}

// A policy editing the map it was shown does not change when skills are
// ready: the hold-free run is the same with or without the edit.
func TestViewCooldownsAreACopy(t *testing.T) {
	p, f := loadKernel(t)
	sc := spaceRun(pve(3000), far(1000))
	base := run(t, p, sc, held(f, func(View) []build.SkillID { return nil }, nil), post(f, "z", 1))
	tamper := held(f, func(v View) []build.SkillID {
		for k := range v.Ready {
			v.Ready[k] = 0
		}
		return nil
	}, nil)
	got := run(t, p, sc, tamper, post(f, "z", 1))
	if castsOf(got, "big") != castsOf(base, "big") || castsOf(got, "small") != castsOf(base, "small") {
		t.Errorf("editing the shown cooldowns changed the casts: big %d/%d small %d/%d",
			castsOf(got, "big"), castsOf(base, "big"), castsOf(got, "small"), castsOf(base, "small"))
	}
}

// CastRange is the kernel's cast distance (range_m, else the size of a
// caster-centred area, else unlimited); Geometric says which skills it
// judges by geometry.
func TestExportedCastRange(t *testing.T) {
	cases := []struct {
		c    skill.Contract
		want int64
	}{
		{skill.Contract{Range: 7000, Shape: combat.ShapeSingle}, 7000},
		{skill.Contract{Shape: combat.ShapeCircle, Radius: 3000}, 3000},
		{skill.Contract{Shape: combat.ShapeSector, Radius: 4000}, 4000},
		{skill.Contract{Shape: combat.ShapeRect, Length: 6000, Width: 1000}, 6000},
		{skill.Contract{}, 0},
	}
	for _, x := range cases {
		if got := CastRange(x.c); got != x.want {
			t.Errorf("CastRange(%+v) = %d, want %d", x.c, got, x.want)
		}
	}
	if !Geometric(skill.Contract{TargetRule: "ENEMY", Shape: combat.ShapeSingle}) || Geometric(skill.Contract{TargetRule: "SELF", Shape: combat.ShapeCircle}) ||
		Geometric(skill.Contract{TargetRule: "ENEMY", Shape: "NONE"}) {
		t.Error("Geometric: ENEMY single is geometric; SELF and shape NONE are not")
	}
}

// AimArea is the area the kernel fixes when a cast starts: a single target
// within the cast distance of the caster, a circle on the target (or on the
// caster for SELF_AREA), a sector or rectangle from the caster toward the
// target.
func TestExportedAimArea(t *testing.T) {
	caster, target := geom.Pt{}, geom.Pt{X: 4000}
	face := combat.FacingTo(caster, target)
	cases := []struct {
		name string
		c    skill.Contract
		want combat.Shape
	}{
		{"single", skill.Contract{Shape: combat.ShapeSingle, Range: 7000}, combat.Shape{Kind: combat.ShapeSingle, Origin: caster, Facing: face, Radius: 7000}},
		{"circle on target", skill.Contract{Shape: combat.ShapeCircle, Radius: 2000, TargetRule: "GROUND_POINT"},
			combat.Shape{Kind: combat.ShapeCircle, Origin: target, Facing: face, Radius: 2000}},
		{"circle on self", skill.Contract{Shape: combat.ShapeCircle, Radius: 2000, TargetRule: "SELF_AREA"},
			combat.Shape{Kind: combat.ShapeCircle, Origin: caster, Facing: face, Radius: 2000}},
		{"sector", skill.Contract{Shape: combat.ShapeSector, Radius: 3000, AngleDeg: 90},
			combat.Shape{Kind: combat.ShapeSector, Origin: caster, Facing: face, Radius: 3000, AngleMdeg: 90000}},
		{"rect", skill.Contract{Shape: combat.ShapeRect, Length: 6000, Width: 1000},
			combat.Shape{Kind: combat.ShapeRect, Origin: caster, Facing: face, Length: 6000, Width: 1000}},
	}
	for _, x := range cases {
		if got := AimArea(x.c, caster, target); got != x.want {
			t.Errorf("%s: AimArea = %+v, want %+v", x.name, got, x.want)
		}
	}
}

// The breakdown carries each combatant's HP and maximum HP at the end (the
// winner's remaining HP of the continuous CBT-B05 metric).
func TestBreakdownFinalHP(t *testing.T) {
	p, f := loadKernel(t)
	a := fixedFighter(f, "a", 0, 100, 1000)
	a.SkillBar = []skill.Contract{instant("hit", 10000, 1000)}
	z := fixedFighter(f, "z", 1, 1, 50_000)
	z.SkillBar = []skill.Contract{instant("tap", 10000, 1000)}
	r := run(t, p, pve(3000), a, z)
	ba, bz := breakdown(r, "a"), breakdown(r, "z")
	if ba.HPMax != 1000 || bz.HPMax != 50_000 {
		t.Errorf("HPMax a %d z %d, want 1000 and 50000", ba.HPMax, bz.HPMax)
	}
	if bz.FinalHP <= 0 || bz.FinalHP >= bz.HPMax || ba.FinalHP <= 0 || ba.FinalHP > ba.HPMax {
		t.Errorf("FinalHP a %d/%d z %d/%d: want both alive and z damaged", ba.FinalHP, ba.HPMax, bz.FinalHP, bz.HPMax)
	}
}
