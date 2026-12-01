package qingming_test

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// simCoefPerSecond is the 60 s dummy coefficient per second of the P0
// timeline kernel at the highest lianqi node, on the same configuration:
//
//	go -C server run ./cmd/shj-sim rotation -config ../data/config \
//	  -override param:COMBAT-MATRIX-V1/cells.node=4
//
// (200 seeds, column coef_per_s). It is a reference output, not a
// gameplay number: rerun the command and update it whenever the swordsman's
// configuration changes (AGENTS.md §4: combat changes rerun the
// simulation). The live kernel must agree within rotationTolerance
// (P1-F02 完成标准, DEC-2026-140).
var simCoefPerSecond = map[string]float64{
	manualSha:  1.7488, // 1.7655 before the basic attack windup (P1-S07, DEC-2026-148⑥)
	manualQing: 1.7438,
}

// rotationTolerance is P1-F02's completion bound (偏差不超过 3%).
const rotationTolerance = 0.03

// 60 s on the standard dummy: the live kernel with the swordsman modules
// and the timeline kernel give the same coefficient per second for both
// manuals at the same node (P1-F02 完成标准).
func TestRotationMatchesTimeline(t *testing.T) {
	for _, manual := range []string{manualSha, manualQing} {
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
// cast at a time, the first ready skill of the manual's standard bar, else
// the basic attack; the next choice comes one tick after a commit, as the
// timeline steps it. The result is Σ(hit coefficient × the pipeline's
// non-crit multipliers) ÷ 60 s, i.e. damage ÷ attack without crit, the
// rotation's 口径 (04 §9.1).
func rotation(t *testing.T, manual string) float64 {
	t.Helper()
	limit := num.Millis(param(t, "combat/params/COMBAT-MATRIX-V1.yaml", "cells.pve_limit_ms"))
	bar := standardBar(t, manual)
	f := fixture(t, nil)
	me := f.Caster(combattest.CasterSpec{Class: "qmj", Manual: manual, Node: topLianqi(t), Skills: bar, At: origin})
	d := dummy(f, east(2000))
	step := tick(t)
	var busy num.Millis
	for f.Now() <= limit {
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
	f.AssertEverySkillHits() // the dummy stands in every skill's reach: no legal miss
	return sum / (float64(limit) / num.MillisPerSecond)
}

func countBySkill(hs []combattest.Hit) map[api.SkillID]int {
	m := map[api.SkillID]int{}
	for _, h := range hs {
		m[h.Ref.Skill]++
	}
	return m
}

// choose starts the first ready cast and returns when the next choice is.
func choose(t *testing.T, f combattest.Fixture, me, d api.EntityID, bar []api.SkillID, step num.Millis) num.Millis {
	t.Helper()
	now := f.Now()
	for _, s := range bar {
		r := configRow(t, string(s))
		if f.CooldownEnd(me, s) > now || f.MP(me) < r.i64(t, "cost") {
			continue
		}
		f.Cast(me, s, aimAt(t, s, d))
		return now + r.ms(t, "commit_at_ms") + step
	}
	if f.CooldownEnd(me, "qmj_a0") <= now {
		f.Cast(me, "qmj_a0", combattest.Aim{Target: d})
		// A skill may start once the basic attack committed: it cuts the
		// recovery short (DEC-2026-148⑥, DEC-2026-150), as in the timeline.
		return now + configRow(t, "qmj_a0").ms(t, "commit_at_ms") + step
	}
	return now
}

func aimAt(t *testing.T, s api.SkillID, d api.EntityID) combattest.Aim {
	t.Helper()
	switch configRow(t, string(s))["cast_type"] {
	case "TARGETED":
		return combattest.Aim{Target: d}
	case "GROUND":
		t.Fatalf("%s: ground skills are not on a standard lianqi bar", s)
	}
	return combattest.Aim{Facing: 0}
}

// noCritCoefficient is a hit's damage over its attack sample with the crit
// multiplier taken out: the coefficient through the output, vulnerability,
// defense, reduction and scene steps (05 §4.4), before block.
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
	list := strings.Trim(rows[manual]["skill_ids"], "[]")
	var out []api.SkillID
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, api.SkillID(s))
		}
	}
	if len(out) == 0 {
		t.Fatalf("no standard bar for %s", manual)
	}
	return out
}

// topLianqi is the highest realm node of 炼气 (P1's realm).
func topLianqi(t *testing.T) build.Node {
	t.Helper()
	rows := map[string]row{}
	if err := readRows(filepath.Join(configDir(), "realm", "realm_nodes.yaml"), rows); err != nil {
		t.Fatal(err)
	}
	var top int64
	for _, r := range rows {
		if r["realm_id"] != "lianqi" {
			continue
		}
		n, err := strconv.ParseInt(r["node_id"], 10, 64)
		if err != nil {
			t.Fatalf("node_id %q: %v", r["node_id"], err)
		}
		top = max(top, n)
	}
	if top == 0 {
		t.Fatal("no lianqi node")
	}
	return build.Node(top)
}
