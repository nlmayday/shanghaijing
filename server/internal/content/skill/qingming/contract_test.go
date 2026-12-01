package qingming_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// contractCase is how a contract test casts one skill.
type contractCase struct {
	skill  api.SkillID
	manual string
	// aim builds the cast's aim at the dummy; targeted skills stand the
	// dummy at range_m, the rest at 2 m.
	aim      func(d api.EntityID, at api.Vec2) combattest.Aim
	targeted bool // range_m is checked on the target (TARGETED, GROUND)
	ground   bool
	// flaw: the skill needs 破绽 on its target first.
	flaw bool
}

func contractCases() []contractCase {
	onTarget := func(d api.EntityID, _ api.Vec2) combattest.Aim { return combattest.Aim{Target: d} }
	ahead := func(api.EntityID, api.Vec2) combattest.Aim { return combattest.Aim{Facing: 0} }
	self := func(api.EntityID, api.Vec2) combattest.Aim { return combattest.Aim{} }
	point := func(_ api.EntityID, at api.Vec2) combattest.Aim { return combattest.Aim{Point: at} }
	return []contractCase{
		{skill: "qmj_a0", manual: manualSha, aim: onTarget, targeted: true},
		{skill: "qmj_a1", manual: manualSha, aim: ahead},
		{skill: "qmj_a2", manual: manualSha, aim: ahead},
		{skill: "qmj_a3", manual: manualSha, aim: ahead},
		{skill: "qmj_s1", manual: manualSha, aim: onTarget, targeted: true},
		{skill: "qmj_s2", manual: manualSha, aim: onTarget, targeted: true, flaw: true},
		{skill: "qmj_q1", manual: manualQing, aim: self},
		{skill: "qmj_q2", manual: manualQing, aim: point, targeted: true, ground: true},
	}
}

// Each of the eight skills runs on its configuration row: the commit (and
// first hit) at commit_at_ms, the mana cost, the cooldown from the commit,
// the coefficient of the settled hit (the field's tick row for 青冥剑阵),
// and range_m for targeted and ground skills (P1-F02 测试先行 1).
func TestSkillContracts(t *testing.T) {
	if len(contractCases()) != len(allSkills) {
		t.Fatalf("%d cases for %d skills", len(contractCases()), len(allSkills))
	}
	for _, tc := range contractCases() {
		t.Run(string(tc.skill), func(t *testing.T) {
			r := configRow(t, string(tc.skill))
			f := fixture(t, nil)
			me := caster(f, tc.manual, tc.skill)
			at := east(2000)
			if tc.targeted {
				at = east(r.mm(t, "range_m"))
			}
			d := dummy(f, at)
			if tc.flaw {
				f.Move(d, east(2000))
				formFlaw(t, f, me, d)
				f.Move(d, at)
			}
			mpFull, t0 := f.MP(me), f.Now()
			commit := t0 + r.ms(t, "commit_at_ms")
			f.Cast(me, tc.skill, tc.aim(d, at))
			f.Advance(max(commit-t0, tick(t)))
			if got, want := mpFull-f.MP(me), r.i64(t, "cost"); got != want {
				t.Fatalf("mana spent %d, cost %d", got, want)
			}
			if cd := r.ms(t, "cooldown_ms"); cd > 0 && f.CooldownEnd(me, tc.skill) != commit+cd {
				t.Fatalf("cooldown ends %d, want commit %d + %d", f.CooldownEnd(me, tc.skill), commit, cd)
			}
			wantAt := max(commit, t0+tick(t))
			if tc.ground {
				every := configRow(t, "qmj_q2_field").ms(t, "tick_interval_ms")
				wantAt = commit + every
				f.Advance(every)
			}
			hs := hitsBy(f, me, tc.skill)
			if len(hs) == 0 {
				t.Fatal("no hit")
			}
			if hs[0].At != wantAt {
				t.Fatalf("first hit at %d, want %d", hs[0].At, wantAt)
			}
			if coef := r.i64(t, "coefficient_fp"); !tc.ground && int64(hs[0].Report.BaseCoefficient) != coef {
				t.Fatalf("coefficient %d, row %d", hs[0].Report.BaseCoefficient, coef)
			}
			if tc.ground && hs[0].Report.Applied.HPDamage <= 0 {
				t.Fatalf("field tick dealt %d", hs[0].Report.Applied.HPDamage)
			}
			if tc.targeted {
				outOfRange(t, tc, r.mm(t, "range_m"))
			}
		})
	}
}

// outOfRange: a target (or ground point) just beyond range_m is refused.
func outOfRange(t *testing.T, tc contractCase, rng num.Millimetres) {
	t.Helper()
	rec := &refusals{TB: t}
	f := combattest.New(rec, combattest.Options{Registry: registry(t)})
	me := caster(f, tc.manual, tc.skill)
	at := east(rng + 100)
	d := dummy(f, at)
	if tc.flaw {
		f.Move(d, east(2000))
		formFlaw(t, f, me, d)
		f.Move(d, at)
	}
	f.Cast(me, tc.skill, tc.aim(d, at))
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "OUT_OF_RANGE") {
		t.Fatalf("cast 0.1 m beyond range_m: %v", rec.msgs)
	}
}
