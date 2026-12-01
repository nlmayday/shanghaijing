package timeline

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// ISS-177 (DEC-2026-154①): displacements committed in the same step are
// computed — landings and hits — on the state before any of them moved and
// then take effect together; conflicting landings are settled by the
// longer displacement, then a seed-derived order, never by entity ID or
// side. Swapping the sides or the IDs of the two combatants mirrors the
// result.

// rush is a 穷奇神通-like dash (DIRECTION, DASH, a circle on the aimed
// enemy's position at the start), 0.3 s windup.
func rush(disp num.Millimetres) skill.Contract {
	return skill.Contract{SkillID: "rush", Route: skill.RouteCore, CastType: "DIRECTIONAL", TargetRule: "DIRECTION", Shape: "CIRCLE",
		Radius: 2000, MaxTargets: 5, Range: 4500, Windup: 300, CommitAt: 300, Cooldown: 60_000, Coefficient: 7000, ChargeCount: 1,
		Displacement: disp, Movement: skill.MovementDash}
}

func rusher(f kernelFile, id string, side int, x int64, disp num.Millimetres) Combatant {
	c := at(fixedFighter(f, id, side, 1000, 1<<40), x, 0)
	c.SkillBar = []skill.Contract{rush(disp)}
	c.Policy.Move = func(View) MoveIntent { return MoveIntent{Kind: MoveStop} }
	return c
}

// role is what one combatant did, without its ID or side.
type role struct {
	final  geom.Pt
	travel num.Millimetres
	hits   int // rush hits it landed
}

func roleOf(r Result, id string) role {
	b := breakdown(r, id)
	n := 0
	for _, e := range hitsOf(r, "rush") {
		if e.Source == id {
			n++
		}
	}
	return role{final: b.FinalPos, travel: b.Travel, hits: n}
}

// duelRoles runs the long dasher (4 m, at −2 m) against the short one
// (3 m, at +2 m) with the given IDs and sides and returns their roles.
func duelRoles(t *testing.T, seed uint64, longID, shortID string, longSide int, longDisp, shortDisp num.Millimetres) (role, role) {
	t.Helper()
	p, f := loadKernel(t)
	r := run(t, p, spaceRun(pvp(seed, 400), far(0)),
		rusher(f, longID, longSide, -2000, longDisp), rusher(f, shortID, 1-longSide, 2000, shortDisp))
	return roleOf(r, longID), roleOf(r, shortID)
}

// Head-on dashes of different length in the same step: the longer keeps
// its landing (in front of where the other stood), the shorter is stopped
// where it stands; both hit, judged on the positions before the step's
// displacements. Every swap of IDs and sides gives the same roles.
func TestSimultaneousDashMirrorsUnderSwap(t *testing.T) {
	wantLong := role{final: geom.Pt{X: 1500}, travel: 3500, hits: 1}
	wantShort := role{final: geom.Pt{X: 2000}, travel: 0, hits: 1}
	for _, tc := range []struct {
		name            string
		longID, shortID string
		longSide        int
	}{
		{"long a side 0", "a", "b", 0},
		{"long b side 0", "b", "a", 0},
		{"long a side 1", "a", "b", 1},
		{"long b side 1", "b", "a", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, s := duelRoles(t, 7, tc.longID, tc.shortID, tc.longSide, 4000, 3000)
			if l != wantLong || s != wantShort {
				t.Fatalf("long %+v short %+v, want %+v and %+v", l, s, wantLong, wantShort)
			}
		})
	}
}

// Equal head-on dashes: which one keeps its landing is the seed's call
// (not the ID's, not the side's). Per seed, swapping the sides keeps the
// same combatant winning; over seeds the lower ID wins some and loses
// some. Both hit every time (positions before the displacements).
func TestSimultaneousDashTieBySeed(t *testing.T) {
	const seeds = 64
	lowerWins := 0
	for seed := uint64(1); seed <= seeds; seed++ {
		a, b := duelRoles(t, seed, "a", "b", 0, 4000, 4000)
		a2, b2 := duelRoles(t, seed, "a", "b", 1, 4000, 4000)
		if (a.travel > 0) == (b.travel > 0) {
			t.Fatalf("seed %d: travels %d and %d, want exactly one dash to land", seed, a.travel, b.travel)
		}
		if a.hits != 1 || b.hits != 1 {
			t.Fatalf("seed %d: hits %d and %d, want both judged on the positions before the step", seed, a.hits, b.hits)
		}
		if (a.travel > 0) != (a2.travel > 0) || a.travel != a2.travel || b.travel != b2.travel {
			t.Fatalf("seed %d: swapping sides changed the outcome: %+v %+v vs %+v %+v", seed, a, b, a2, b2)
		}
		if a.travel > 0 {
			lowerWins++
		}
	}
	if lowerWins == 0 || lowerWins == seeds {
		t.Fatalf("the lower ID won %d of %d ties: the order must come from the seed, not the ID", lowerWins, seeds)
	}
	t.Logf("lower ID kept its landing in %d of %d ties", lowerWins, seeds)
}

// A dash alone in its step is unchanged by the settlement (the
// TestDisplacementSkills landings), and a dash and a non-moving commit in
// the same step judge each other on the positions before the dash.
func TestSingleDashUnchangedBySettlement(t *testing.T) {
	p, f := loadKernel(t)
	r := run(t, p, spaceRun(pvp(1, 400), far(0)), rusher(f, "a", 0, -2000, 4000), at(post(f, "b", 1), 2000, 0))
	if a := roleOf(r, "a"); a.final != (geom.Pt{X: 1500}) || a.travel != 3500 || a.hits != 1 {
		t.Fatalf("lone dash: %+v, want landed at 1.5 m after 3.5 m with a hit", a)
	}
	for _, ids := range [][2]string{{"a", "b"}, {"b", "a"}} {
		slammer := at(fixedFighter(f, ids[1], 1, 1000, 1<<40), 2000, 0)
		slammer.SkillBar = []skill.Contract{slam()}
		slammer.Policy.Move = func(View) MoveIntent { return MoveIntent{Kind: MoveStop} }
		r := run(t, p, spaceRun(pvp(1, 400), far(0)), rusher(f, ids[0], 0, -2000, 4000), slammer)
		if n := len(hitsOf(r, "slam")); n != 1 {
			t.Errorf("dasher %s, slammer %s: %d slam hits, want 1 (judged where the dasher stood before the step)", ids[0], ids[1], n)
		}
		if a := roleOf(r, ids[0]); a.final != (geom.Pt{X: 1500}) {
			t.Errorf("dasher %s landed at %v, want 1.5 m", ids[0], a.final)
		}
	}
}

// slam is a 0.3 s windup 1 m circle on the target's position at the start.
func slam() skill.Contract {
	return skill.Contract{SkillID: "slam", Route: skill.RouteCore, CastType: "TARGETED", TargetRule: "ENEMY", Shape: "CIRCLE",
		Radius: 1000, MaxTargets: 5, Range: 6000, Windup: 300, CommitAt: 300, Cooldown: 60_000, Coefficient: 7000, ChargeCount: 1}
}
