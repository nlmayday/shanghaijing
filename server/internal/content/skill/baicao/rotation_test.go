package baicao_test

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// simCoefPerSecond is the 60 s dummy coefficient per second of the P0
// timeline kernel at the top 筑基 node, on the same configuration:
//
//	go -C server run ./cmd/shj-sim rotation -config ../data/config \
//	  -override param:COMBAT-MATRIX-V1/cells.node=8
//
// (column coef_per_s). It is a reference output, not a gameplay number:
// rerun the command and update it whenever the alchemist's configuration
// changes (AGENTS.md §4). The live kernel must agree within
// rotationTolerance (P2-F03 完成标准).
var simCoefPerSecond = map[string]float64{
	manualDu:  1.6023, // 1.6139 before 蚀骨引 from one layer (总指挥 2026-12-30)
	manualHui: 0.9500,
}

// rotationTolerance is P2-F03's completion bound (偏差不超过 3%).
const rotationTolerance = 0.03

// 60 s on the standard dummy at the top 筑基 node: the live kernel with the
// alchemist modules and the timeline kernel give the same coefficient per
// second for both manuals (P2-F03 完成标准).
func TestRotationMatchesTimeline(t *testing.T) {
	for _, manual := range []string{manualDu, manualHui} {
		t.Run(manual, func(t *testing.T) {
			got := rotation(t, manual)
			want := simCoefPerSecond[manual]
			dev := got/want - 1
			t.Logf("%s: live %.4f, timeline %.4f, deviation %+.2f%%", manual, got, want, dev*100)
			if math.Abs(dev) > rotationTolerance {
				t.Fatalf("%s: live %.4f vs timeline %.4f: deviation %+.2f%% over %.0f%%", manual, got, want, dev*100, rotationTolerance*100)
			}
		})
	}
}

// rotation runs the timeline kernel's dummy policy on the live kernel: one
// cast at a time, the first castable skill of the manual's standard bar,
// else the basic attack; the next choice comes one tick after a commit.
// 蚀骨引 waits for one own layer, as the timeline binding's MinStacks does;
// heals aim at the caster (target 0) and 生息阵 at the dummy's point (it
// heals no enemy). Like the timeline's AssumeTarget (04 §9.1 "目标始终…处于
// 毒雾内"), the dummy is held in the fog's mark for the whole run (its
// row reapplied whenever it lapses): the timeline counts 毒经炼气 on every
// 丹火, while the live fog covers 4 s of each 10.45 s cycle. The result
// is Σ(hit coefficient × the pipeline's non-crit multipliers) ÷ 60 s
// (04 §9.1).
func rotation(t *testing.T, manual string) float64 {
	t.Helper()
	limit := num.Millis(param(t, "combat/params/COMBAT-MATRIX-V1.yaml", "cells.pve_limit_ms"))
	bar := standardBar(t, manual)
	f := fixture(t, nil)
	me := caster(f, manual, topNode(t, "zhuji"), bar...)
	d := dummy(f, east(2000))
	step := tick(t)
	var busy num.Millis
	for f.Now() <= limit {
		if f.Stacks(d, statusField) == 0 {
			f.ApplyEffect(me, d, rowField)
		}
		if now := f.Now(); now >= busy {
			busy = choose(t, f, me, d, bar, step)
		}
		f.Advance(step)
	}
	var sum float64
	for _, h := range hitsBy(f, me, "") {
		if h.At <= limit {
			sum += noCritCoefficient(t, h)
		}
	}
	t.Logf("%s hits by skill: %v", manual, countBySkill(hitsBy(f, me, "")))
	return sum / (float64(limit) / num.MillisPerSecond)
}

func countBySkill(hs []combattest.Hit) map[string]int {
	m := map[string]int{}
	for _, h := range hs {
		k := string(h.Ref.Skill)
		if k == "" {
			k = string(h.Ref.Effect) + "(dot)"
		}
		m[k]++
	}
	return m
}

// choose starts the first castable cast and returns when the next choice
// is.
func choose(t *testing.T, f combattest.Fixture, me, d api.EntityID, bar []api.SkillID, step num.Millis) num.Millis {
	t.Helper()
	now := f.Now()
	full := 1 // 蚀骨引 from one own layer (总指挥 2026-12-30), as the timeline binding
	for _, s := range bar {
		r := configRow(t, string(s))
		if f.CooldownEnd(me, s) > now || f.MP(me) < r.i64(t, "cost") || s == "bcd_d1" && f.Stacks(d, statusPoison) < full {
			continue
		}
		f.Cast(me, s, rotationAim(t, s, d, f.Position(d)))
		return now + r.ms(t, "commit_at_ms") + step
	}
	if f.CooldownEnd(me, "bcd_a0") <= now {
		f.Cast(me, "bcd_a0", combattest.Aim{Target: d})
		return now + configRow(t, "bcd_a0").ms(t, "commit_at_ms") + step
	}
	return now
}

func rotationAim(t *testing.T, s api.SkillID, d api.EntityID, at api.Vec2) combattest.Aim {
	t.Helper()
	r := configRow(t, string(s))
	switch {
	case r["target_rule"] == "ALLY_OR_SELF":
		return combattest.Aim{}
	case r["cast_type"] == "TARGETED":
		return combattest.Aim{Target: d}
	case r["cast_type"] == "GROUND":
		return combattest.Aim{Point: at}
	}
	return combattest.Aim{}
}

// noCritCoefficient is a hit's damage over its attack sample with the crit
// multiplier taken out (05 §4.4), before block.
func noCritCoefficient(t *testing.T, h combattest.Hit) float64 {
	t.Helper()
	v := map[combat.Step]float64{}
	for _, s := range h.Report.Hit.Steps {
		v[s.Step] = s.Value
	}
	a, c, x, sc := v[combat.StepAttackSample], v[combat.StepSkillCoefficient], v[combat.StepCrit], v[combat.StepScene]
	if a <= 0 || x <= 0 {
		t.Fatalf("hit without attack or crit steps: %+v", h.Report.Hit.Steps)
	}
	return sc * c / x / a
}

// standardBar is the manual's standard three-slot bar
// (combat/builds/build_recommendation.yaml skill_ids).
func standardBar(t *testing.T, manual string) []api.SkillID {
	t.Helper()
	rows := map[string]row{}
	if err := readRows(filepath.Join(configDir(), "combat", "builds", "build_recommendation.yaml"), rows); err != nil {
		t.Fatal(err)
	}
	var out []api.SkillID
	for _, s := range strings.Split(strings.Trim(rows[manual]["skill_ids"], "[]"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, api.SkillID(s))
		}
	}
	if len(out) == 0 {
		t.Fatalf("no standard bar for %s", manual)
	}
	return out
}
