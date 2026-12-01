package timeline

import (
	"reflect"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// P1-A21: positions, movement and the far start. The step is 50 ms
// (kernel.json tick_hz 20); fixed fighters walk 5 m/s (MOVE_SPEED 5000).

// bodyRadius is the test body radius (WORLD-RUNTIME-V1 body_radius_m 0.5).
const bodyRadius = 500

func far(start num.Millimetres) *Space { return &Space{Start: start, BodyRadius: bodyRadius} }

// jab is a single-target basic attack with a cast distance.
func jab(rangeMM num.Millimetres) skill.Contract {
	return skill.Contract{SkillID: "jab", Route: skill.RouteBasic, CastType: "BASIC_ATTACK", TargetRule: "ENEMY", Shape: "SINGLE",
		Range: rangeMM, Cooldown: 1000, Coefficient: num.RatioOne, ChargeCount: 1, LineOfSight: true}
}

// striker is a fixed fighter with a ranged basic attack; post is a fixed
// fighter with nothing to cast (it never needs to move).
func ranger(f kernelFile, id string, side int, rangeMM num.Millimetres) Combatant {
	c := fixedFighter(f, id, side, 10000, 1<<40)
	c.BasicAttack = jab(rangeMM)
	return c
}

func post(f kernelFile, id string, side int) Combatant {
	return fixedFighter(f, id, side, 1, 1<<40)
}

func at(c Combatant, x, y int64) Combatant {
	c.Pos = &geom.Pt{X: x, Y: y}
	return c
}

func spaceRun(sc Scenario, s *Space) Scenario {
	sc.Space = s
	return sc
}

func firstEvent(r Result, kind EventKind, source string) (Event, bool) {
	for _, e := range r.Events {
		if e.Kind == kind && e.Source == source {
			return e, true
		}
	}
	return Event{}, false
}

// Far start: the sides open 10 m apart (DEC-2026-106⑦); a skill out of its
// cast distance is not cast, the combatant walks at its authoritative move
// speed until it is in range — 8 m at 0.25 m a step, first cast at 1.6 s,
// walked exactly 8 m. The near start (no Space) casts at once.
func TestFarStartApproachesBeforeCasting(t *testing.T) {
	p, f := loadKernel(t)
	r := run(t, p, spaceRun(pve(5000), far(10_000)), ranger(f, "a", 0, 2000), post(f, "z", 1))
	c, ok := firstEvent(r, EventCast, "a")
	if !ok || c.At != 1600 {
		t.Fatalf("first cast %+v (found %v), want at 1600 ms after walking 8 m", c, ok)
	}
	if a, z := breakdown(r, "a"), breakdown(r, "z"); a.Travel != 8000 || z.Travel != 0 {
		t.Errorf("travel a %d z %d, want 8000 and 0", a.Travel, z.Travel)
	}
	if a := breakdown(r, "a"); a.FinalPos != (geom.Pt{X: 3000}) {
		t.Errorf("a ends at %v, want (3000, 0): 2 m in front of z at (5000, 0)", a.FinalPos)
	}
	if m, ok := firstEvent(r, EventMove, "a"); !ok || m.Note != string(MoveApproach) || m.At != 0 {
		t.Errorf("first move event %+v (found %v), want an approach at 0", m, ok)
	}
	near := run(t, p, pve(5000), ranger(f, "a", 0, 2000), post(f, "z", 1))
	if c, ok := firstEvent(near, EventCast, "a"); !ok || c.At != 0 {
		t.Errorf("near start first cast %+v, want at 0", c)
	}
}

// The move speed is the panel's through rules/attr: MOVE_SPEED × (1 +
// MOVE_SPEED_BONUS) — 6 m/s walks 8 m in 26 steps and a 0.2 m remainder,
// cast at 1.35 s; and the snapshot's layer cap (cap.move_speed.*) caps it —
// 10 m/s capped at 8 m/s walks 8 m in 20 steps.
func TestMoveSpeedFromAttr(t *testing.T) {
	p, f := loadKernel(t)
	fast := ranger(f, "a", 0, 2000)
	fast.Panel.Stats[attr.StatMoveSpeedBonus] = attr.StatValue{Stat: attr.StatMoveSpeedBonus, Effective: 2000}
	r := run(t, p, spaceRun(pve(5000), far(10_000)), fast, post(f, "z", 1))
	if c, _ := firstEvent(r, EventCast, "a"); c.At != 1350 {
		t.Errorf("6 m/s first cast at %d, want 1350", c.At)
	}
	capped := ranger(f, "a", 0, 2000)
	capped.Panel.Stats[attr.StatMoveSpeed] = attr.StatValue{Stat: attr.StatMoveSpeed, Effective: 10_000}
	snap := snapshotOf(capped.Panel)
	snap.MoveSpeedCap = 8000
	capped.Snapshot = &snap
	r = run(t, p, spaceRun(pve(5000), far(10_000)), capped, post(f, "z", 1))
	if c, _ := firstEvent(r, EventCast, "a"); c.At != 1000 {
		t.Errorf("capped first cast at %d, want 1000 (8 m/s)", c.At)
	}
}

// retreating walks straight away from its target and never casts.
func retreating(c Combatant) Combatant {
	c.Policy.Move = func(View) MoveIntent { return MoveIntent{Kind: MoveRetreat, HoldCasts: true} }
	return c
}

// Distance bands act on the live distance (御风金丹 5–8 m, read from
// SKILL-MANUALS-V1 node.wly_feng_jindan.min_m/max_m by the binding): the
// target backs off at 1 m/s from 6 m to the field's edge 9 m away, so the
// striker's 10 m basic attack first lands inside the band (×1.2) and, once
// the gap passes 8 m, outside it — and never inside again.
func TestDistanceBandLive(t *testing.T) {
	p, f := loadKernel(t)
	a := ranger(f, "a", 0, 10_000)
	a.Mechanics.Distance = []DistanceBand{{Min: 5000, Max: 8000, Factor: 12000}}
	z := retreating(post(f, "z", 1))
	z.Panel.Stats[attr.StatMoveSpeed] = attr.StatValue{Stat: attr.StatMoveSpeed, Effective: 1000}
	s := far(6000)
	s.Bounds = Box{Min: geom.Pt{X: -20_000, Y: -20_000}, Max: geom.Pt{X: 6500, Y: 20_000}}
	sc := spaceRun(pve(8000), s)
	sc.Distance = 0 // the scenario distance no longer decides with Space
	r := run(t, p, sc, a, z)
	hits := hitsOf(r, "jab")
	if len(hits) < 6 {
		t.Fatalf("%d hits, want at least 6", len(hits))
	}
	in, out := hits[0].Damage.HPDamage, hits[len(hits)-1].Damage.HPDamage
	if in*10 != out*12 {
		t.Fatalf("first hit %d, last hit %d: want the first ×1.2 of the last", in, out)
	}
	left := false
	for _, h := range hits {
		switch h.Damage.HPDamage {
		case out:
			left = true
		case in:
			if left {
				t.Fatalf("hit at %d ms back in the band after leaving it", h.At)
			}
		default:
			t.Fatalf("hit at %d ms for %d, neither in (%d) nor out of (%d) the band", h.At, h.Damage.HPDamage, in, out)
		}
	}
}

// heavy is a 1 s windup single-target skill with a 3 m cast distance.
func heavy() skill.Contract {
	return skill.Contract{SkillID: "heavy", Route: skill.RouteCore, CastType: "TARGETED", TargetRule: "ENEMY", Shape: "SINGLE",
		Range: 3000, Windup: 1000, CommitAt: 1000, Cooldown: 10_000, Coefficient: 30000, ChargeCount: 1}
}

// Hits are judged at the commit point with rules/combat's shapes (the same
// Shape.Contains as P1-A10): a target that leaves the range during the
// windup is missed and the miss is one effective dodge; a target that
// stays is hit.
func TestHitJudgedAtCommitDodge(t *testing.T) {
	p, f := loadKernel(t)
	a := fixedFighter(f, "a", 0, 1000, 1<<40)
	a.SkillBar = []skill.Contract{heavy()}
	sc := spaceRun(pve(1100), far(2500))
	r := run(t, p, sc, a, retreating(post(f, "z", 1)))
	if n := len(hitsOf(r, "heavy")); n != 0 {
		t.Errorf("%d hits on a target that walked out during the windup, want 0", n)
	}
	d, ok := firstEvent(r, EventDodge, "z")
	if !ok || d.Target != "a" || d.Skill != "heavy" || d.At != 1000 {
		t.Errorf("dodge %+v (found %v), want z dodging a's heavy at 1000 ms", d, ok)
	}
	r = run(t, p, sc, a, post(f, "z", 1))
	if n := len(hitsOf(r, "heavy")); n != 1 {
		t.Errorf("%d hits on a target that stood still, want 1", n)
	}
	if _, ok := firstEvent(r, EventDodge, "z"); ok {
		t.Error("a dodge without leaving the area")
	}
}

// moving is a fixed fighter that only follows intent.
func moving(f kernelFile, id string, side int, in MoveIntent) Combatant {
	c := post(f, id, side)
	in.HoldCasts = true
	c.Policy.Move = func(View) MoveIntent { return in }
	return c
}

// The policy interface gives movement intents (接近、远离、绕行、停步, and
// walking to a point); the fixed policies (Move nil) keep approaching only
// as far as their next skill needs. 1 s at 5 m/s against a post 10 m off.
func TestPolicyMoveIntents(t *testing.T) {
	p, f := loadKernel(t)
	sc := spaceRun(pve(1000), far(10_000))
	end := func(in MoveIntent) Breakdown {
		t.Helper()
		return breakdown(run(t, p, sc, moving(f, "a", 0, in), post(f, "z", 1)), "a")
	}
	if b := end(MoveIntent{Kind: MoveApproach, Range: 7000}); b.FinalPos != (geom.Pt{X: -2000}) || b.Travel != 3000 {
		t.Errorf("approach to 7 m: at %v after %d mm, want (−2000, 0) after 3000", b.FinalPos, b.Travel)
	}
	if b := end(MoveIntent{Kind: MoveRetreat}); b.FinalPos != (geom.Pt{X: -10_250}) {
		t.Errorf("retreat: at %v, want (−10 250, 0) (21 steps of 0.25 m)", b.FinalPos)
	}
	if b := end(MoveIntent{Kind: MoveStop}); b.Travel != 0 || b.FinalPos != (geom.Pt{X: -5000}) {
		t.Errorf("stop: at %v after %d mm, want unmoved", b.FinalPos, b.Travel)
	}
	if b := end(MoveIntent{Kind: MoveTo, Point: geom.Pt{X: -5000, Y: 3000}}); b.FinalPos != (geom.Pt{X: -5000, Y: 3000}) {
		t.Errorf("walk to (−5000, 3000): at %v", b.FinalPos)
	}
	ccw, cw := end(MoveIntent{Kind: MoveCircle}), end(MoveIntent{Kind: MoveCircle, Clockwise: true})
	if ccw.Travel < 5000 || cw.Travel < 5000 || ccw.FinalPos.Y >= 0 || cw.FinalPos.Y <= 0 || ccw.FinalPos.Y != -cw.FinalPos.Y {
		t.Errorf("circling: counter-clockwise at %v, clockwise at %v; want mirror images off the axis", ccw.FinalPos, cw.FinalPos)
	}
	for _, b := range []Breakdown{ccw, cw} {
		d := geom.Dist2(b.FinalPos, geom.Pt{X: 5000})
		if d < 9_900*9_900 || d > 11_500*11_500 {
			t.Errorf("circling drifted to %v, %.0f mm from the post", b.FinalPos, sqrtF(d))
		}
	}
}

// Same input and seed, same events, with positions and terrain; the event
// grid holds for movement events too.
func TestDeterministicWithSpace(t *testing.T) {
	p, f := loadKernel(t)
	s := far(10_000)
	s.Obstacles = []Box{{Min: geom.Pt{X: -500, Y: -1500}, Max: geom.Pt{X: 500, Y: 1500}}}
	s.Objective = Circle{Centre: geom.Pt{}, Radius: 2000}
	sc := spaceRun(pvp(11, 30_000), s)
	x, y := ranger(f, "a", 0, 2000), ranger(f, "b", 1, 7000)
	a := run(t, p, sc, x, y)
	b := run(t, p, sc, x, y)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("replay with Space differs")
	}
	moves := 0
	for _, e := range a.Events {
		if e.At%p.Step != 0 {
			t.Fatalf("event at %d off the grid", e.At)
		}
		if e.Kind == EventMove {
			moves++
		}
	}
	if moves == 0 || len(hitsOf(a, "jab")) == 0 {
		t.Fatalf("%d move events, %d hits: want both", moves, len(hitsOf(a, "jab")))
	}
}

// Objective terrain: presence in the target circle accrues by the step
// while alive — a walks from (−5000, 0) to the centre and is inside from
// its 12th step (550 ms) on: 190 steps × 50 ms to 10 s; z stays out.
func TestObjectiveTime(t *testing.T) {
	p, f := loadKernel(t)
	s := far(10_000)
	s.Objective = Circle{Centre: geom.Pt{}, Radius: 2000}
	r := run(t, p, spaceRun(pve(10_000), s), moving(f, "a", 0, MoveIntent{Kind: MoveTo}), post(f, "z", 1))
	if a, z := breakdown(r, "a"), breakdown(r, "z"); a.ObjectiveTime != 9500 || z.ObjectiveTime != 0 {
		t.Errorf("objective time a %d z %d, want 9500 and 0", a.ObjectiveTime, z.ObjectiveTime)
	}
}

// With positions the default target is the nearest living enemy; at equal
// distance the smallest entity ID wins, whatever the input order (总指挥
// 2026-12-01 on P1-A21). Enemies "c" and "b" stand 3 m above and below a.
func TestNearestTargetTieSmallestID(t *testing.T) {
	p, f := loadKernel(t)
	targetOf := func(cy, by int64) string {
		t.Helper()
		var seen string
		a := at(post(f, "a", 0), 0, 0)
		a.Policy.Move = func(v View) MoveIntent {
			if seen == "" {
				seen = v.Target.ID
			}
			return MoveIntent{Kind: MoveStop, HoldCasts: true}
		}
		run(t, p, spaceRun(pve(100), far(10_000)), a, at(post(f, "c", 1), 0, cy), at(post(f, "b", 1), 0, by))
		return seen
	}
	if got := targetOf(3000, -3000); got != "b" {
		t.Errorf("tie at 3 m: target %q, want the smaller ID \"b\"", got)
	}
	if got := targetOf(2000, -3000); got != "c" {
		t.Errorf("c nearer: target %q, want \"c\"", got)
	}
}

func sqrtF(v int64) float64 {
	x := float64(v)
	r := x
	for range 60 {
		if r == 0 {
			return 0
		}
		r = (r + x/r) / 2
	}
	return r
}

// BenchmarkDuelFar120s: the far-start duel of BenchmarkDuel120s (10 m,
// melee basic attacks); P1-A21 budget 5 ms a run.
func BenchmarkDuelFar120s(b *testing.B) {
	p, f := loadKernel(b)
	x, y := dummy(f, "a", 0), dummy(f, "b", 1)
	x.BasicAttack, y.BasicAttack = anchorFighter(f, "a", 0).BasicAttack, anchorFighter(f, "b", 1).BasicAttack
	x.BasicAttack.Range, y.BasicAttack.Range = 2000, 2000
	for _, c := range []*Combatant{&x, &y} {
		c.Panel.Stats[attr.StatMoveSpeed] = attr.StatValue{Stat: attr.StatMoveSpeed, Effective: 5000}
	}
	sc := spaceRun(pvp(5, 120_000), far(10_000))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Run(p, sc, []Combatant{x, y}); err != nil {
			b.Fatal(err)
		}
	}
}
