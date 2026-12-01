package qingming_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// 万剑横扫 and 剑气回环 hitting a single target settle with the
// single-target row as a coefficient factor (single_target_factor, 04
// §5.2); two targets settle without it.
func TestSingleTargetFactor(t *testing.T) {
	cases := []struct {
		skill  api.SkillID
		manual string
		row    api.EffectID
		aim    combattest.Aim
	}{
		{"qmj_a3", manualSha, "qmj_a3_single_target", combattest.Aim{Facing: 0}},
		{"qmj_q1", manualQing, "qmj_q1_single_target", combattest.Aim{}},
	}
	for _, tc := range cases {
		t.Run(string(tc.skill), func(t *testing.T) {
			f := fixture(t, nil)
			me := caster(f, tc.manual, tc.skill)
			dummy(f, east(2000))
			castAt(t, f, me, tc.skill, tc.aim)
			one := hitsBy(f, me, tc.skill)
			if len(one) != 1 || !slices.Contains(modsOf(one[0], api.ModFactor), tc.row) {
				t.Fatalf("one target: %+v", one)
			}
			if want := configRow(t, string(tc.row)).i64(t, "coefficient_fp"); int64(one[0].Report.Mods[len(one[0].Report.Mods)-1].Coefficient) != want {
				t.Fatalf("single-target step %+v, row %d", one[0].Report.Mods, want)
			}
			f.AssertFormula(one[0])

			dummy(f, east(2500))
			f.Advance(f.CooldownEnd(me, tc.skill) - f.Now())
			castAt(t, f, me, tc.skill, tc.aim)
			two := hitsBy(f, me, tc.skill)[1:]
			if len(two) != 2 {
				t.Fatalf("two targets: %d hits", len(two))
			}
			for _, h := range two {
				if slices.Contains(modsOf(h, api.ModFactor), tc.row) {
					t.Fatalf("two targets settled with the single-target row: %+v", h.Report.Mods)
				}
			}
		})
	}
}

// Area skills take their targets by the hit geometry at the targets' real
// positions (DEC-2026-091): a dummy behind 破军斩's or 万剑横扫's sector or
// outside its radius is not hit, and no more than max_targets are.
func TestAreaSkillsUseRealPositions(t *testing.T) {
	for _, skill := range []api.SkillID{"qmj_a1", "qmj_a3", "qmj_q1"} {
		t.Run(string(skill), func(t *testing.T) {
			r := configRow(t, string(skill))
			radius, maxTargets := r.mm(t, "radius"), int(r.i64(t, "max_targets"))
			sector := r["shape"] == "SECTOR"
			f := fixture(t, nil)
			me := caster(f, manualQing, skill)
			for i := range maxTargets + 1 { // one more than the cap, all inside the sector
				dummy(f, api.Vec2{X: origin.X + radius - 100, Y: origin.Y + num.Millimetres(i*10)})
			}
			behind, far := dummy(f, west(1000)), dummy(f, east(radius+100))
			castAt(t, f, me, skill, combattest.Aim{Facing: 0})
			hit := map[api.EntityID]bool{}
			for _, h := range hitsBy(f, me, skill) {
				hit[h.Report.Target] = true
			}
			if len(hit) != maxTargets {
				t.Fatalf("hit %d targets, max_targets %d", len(hit), maxTargets)
			}
			if (sector && hit[behind]) || hit[far] {
				t.Fatalf("hit a target outside the geometry: behind %v, beyond the radius %v", hit[behind], hit[far])
			}
		})
	}
}
