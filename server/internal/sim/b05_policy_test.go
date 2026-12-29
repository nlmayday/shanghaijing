package sim

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P1-D18 high-level strategies (DEC-2026-105⑥), each a deterministic
// function of the plan and the kernel's View (P1-A21 movement interface).
// Steps are 50 ms; the policy walks 4.5 m/s (225 mm a step).

func testPlan() highPlan {
	return highPlan{Step: 50, Speed: 4500, Radius: 500, Warned: map[build.SkillID]skill.Contract{}, Interruptible: map[build.SkillID]bool{}}
}

func view(at num.Millis, self, tgt geom.Pt, casting build.SkillID) timeline.View {
	s := timeline.UnitView{ID: "a", Pos: self, HP: 1, HPMax: 1}
	o := timeline.UnitView{ID: "b", Side: 1, Pos: tgt, HP: 1, HPMax: 1, Casting: casting}
	return timeline.View{At: at, Self: s, Target: o, Units: []timeline.UnitView{s, o}}
}

// Kiting: the ranged side keeps between the opponent's shortest cast
// distance (plus a body radius) and its own longest: too close it backs
// off (casting between steps, never holding casts), too far it approaches
// to its longest distance, in the band it stands; backed against the
// field it strafes instead.
func TestHighPolicyKite(t *testing.T) {
	p := testPlan()
	p.Kite, p.KiteLo, p.KiteHi = true, 2200, 7000
	s := p.state()
	if in := s.move(view(0, geom.Pt{}, geom.Pt{X: 2500}, "")); in.Kind != timeline.MoveRetreat || in.HoldCasts {
		t.Errorf("2.5 m from a 2.2 m opponent: %+v, want a retreat that keeps casting", in)
	}
	if in := s.move(view(50, geom.Pt{}, geom.Pt{X: 2500}, "")); in.Kind != timeline.MoveCircle {
		t.Errorf("retreat blocked (no progress): %+v, want strafing", in)
	}
	s = p.state()
	if in := s.move(view(0, geom.Pt{}, geom.Pt{X: 9000}, "")); in.Kind != timeline.MoveApproach || in.Range != 7000 {
		t.Errorf("9 m away: %+v, want approach to 7 m", in)
	}
	if in := s.move(view(50, geom.Pt{}, geom.Pt{X: 5000}, "")); in.Kind != timeline.MoveStop || in.HoldCasts {
		t.Errorf("5 m (in the band): %+v, want stand and cast", in)
	}
}

// Sticking: the melee side approaches (the kernel's default distance) and
// its displacement skills go first in its casting order.
func TestHighPolicyStick(t *testing.T) {
	p := testPlan()
	if in := p.state().move(view(0, geom.Pt{}, geom.Pt{X: 9000}, "")); in.Kind != timeline.MoveApproach || in.Range != 0 || in.HoldCasts {
		t.Errorf("melee: %+v, want approach at the next skill's distance", in)
	}
	self := timeline.Combatant{SkillBar: []skill.Contract{{SkillID: "hit"}, {SkillID: "dash", Movement: skill.MovementDash}},
		SoulAbilities: []skill.Contract{{SkillID: "soul"}}}
	if got := highPriority(self, timeline.Combatant{}, false); !slices.Equal(got, []build.SkillID{"dash", "hit", "soul"}) {
		t.Errorf("melee priority %v, want the dash first", got)
	}
	if got := highPriority(self, timeline.Combatant{}, true); !slices.Equal(got, []build.SkillID{"hit", "dash", "soul"}) {
		t.Errorf("kiting priority %v, want the bar order", got)
	}
}

// Interrupting: against an opponent with interruptible skills the
// interrupt skills go first; while the opponent winds one up (not past
// its commit point) the policy walks into the interrupt's cast distance
// without holding casts, so the interrupt lands before the windup ends.
func TestHighPolicyInterrupt(t *testing.T) {
	self := timeline.Combatant{SkillBar: []skill.Contract{{SkillID: "hit"}, {SkillID: "stun", InterruptPower: 2}}}
	opp := timeline.Combatant{SkillBar: []skill.Contract{{SkillID: "big", Interruptible: true, Windup: 650, CommitAt: 650}}}
	if got := highPriority(self, opp, false); got[0] != "stun" {
		t.Errorf("priority %v, want the interrupt first", got)
	}
	p := testPlan()
	p.Interruptible["big"], p.InterruptRange = true, 3000
	in := p.state().move(view(0, geom.Pt{}, geom.Pt{X: 5000}, "big"))
	if in.Kind != timeline.MoveApproach || in.Range != 3000 || in.HoldCasts {
		t.Errorf("opponent winding up: %+v, want approach to 3 m", in)
	}
}

// Dodging: seeing a warned area it stands in, the policy checks whether
// the remaining windup at its move speed takes it out (straight away from
// the caster or sideways) and, if so, walks out holding casts; an area it
// cannot leave in time is not dodged.
func TestHighPolicyDodge(t *testing.T) {
	p := testPlan()
	p.Warned["slam"] = skill.Contract{SkillID: "slam", TargetRule: "SELF_AREA", Shape: combat.ShapeCircle, Radius: 3000, Windup: 1000, CommitAt: 1000}
	s := p.state()
	s.move(view(0, geom.Pt{X: -2000}, geom.Pt{}, ""))
	in := s.move(view(50, geom.Pt{X: -2000}, geom.Pt{}, "slam"))
	if in.Kind != timeline.MoveRetreat || !in.HoldCasts {
		t.Errorf("1 m inside a 3 m circle with 950 ms left: %+v, want a retreat holding casts", in)
	}
	p.Warned["slam"] = skill.Contract{SkillID: "slam", TargetRule: "SELF_AREA", Shape: combat.ShapeCircle, Radius: 9000, Windup: 400, CommitAt: 400}
	s = p.state()
	s.move(view(0, geom.Pt{X: -2000}, geom.Pt{}, ""))
	if in := s.move(view(50, geom.Pt{X: -2000}, geom.Pt{}, "slam")); in.HoldCasts {
		t.Errorf("7 m to leave in 350 ms: %+v, want no dodge", in)
	}
}

// Saving the interrupt (P2-F01, ISS-182, with the kernel's HoldSkills and
// View.Ready): against an opponent with interruptible skills the policy
// holds its interrupt skills until the opponent winds one up; while its
// own interrupt is on cooldown it does not walk in to interrupt.
func TestHighPolicySavesInterrupt(t *testing.T) {
	p := testPlan()
	p.Interruptible["big"], p.InterruptRange, p.Interrupts = true, 3000, []build.SkillID{"stun"}
	if in := p.state().move(view(0, geom.Pt{}, geom.Pt{X: 2000}, "")); !slices.Equal(in.HoldSkills, []build.SkillID{"stun"}) || in.HoldCasts {
		t.Errorf("opponent not winding up: %+v, want the interrupt held and other casts free", in)
	}
	in := p.state().move(view(0, geom.Pt{}, geom.Pt{X: 5000}, "big"))
	if in.Kind != timeline.MoveApproach || in.Range != 3000 || len(in.HoldSkills) != 0 {
		t.Errorf("opponent winding up: %+v, want approach to 3 m with nothing held", in)
	}
	v := view(1000, geom.Pt{}, geom.Pt{X: 5000}, "big")
	v.Ready = map[build.SkillID]num.Millis{"stun": 4000}
	if in := p.state().move(v); in.Kind == timeline.MoveApproach && in.Range == 3000 {
		t.Errorf("interrupt on cooldown for 3 s: %+v, want no walk-in to interrupt", in)
	}
	v.Ready["stun"] = 1000
	if in := p.state().move(v); in.Kind != timeline.MoveApproach || in.Range != 3000 {
		t.Errorf("interrupt ready again: %+v, want approach to 3 m", in)
	}
	self := timeline.Combatant{SkillBar: []skill.Contract{{SkillID: "hit"}, {SkillID: "stun", InterruptPower: 2, Range: 3000, TargetRule: "ENEMY", Shape: combat.ShapeSingle}}}
	opp := timeline.Combatant{SkillBar: []skill.Contract{{SkillID: "big", Interruptible: true, Windup: 650, CommitAt: 650}}}
	if got := newHighPlan(self, opp, 50, 500, geom.Pt{}); !slices.Equal(got.Interrupts, []build.SkillID{"stun"}) {
		t.Errorf("plan interrupts %v, want [stun]", got.Interrupts)
	}
	if got := newHighPlan(self, timeline.Combatant{}, 50, 500, geom.Pt{}); len(got.Interrupts) != 0 {
		t.Errorf("no interruptible opponent skill: interrupts %v, want none held", got.Interrupts)
	}
}
