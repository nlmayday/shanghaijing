package sim

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// rotationBand is the band of the 60 s dummy body: 04 §9 compares manuals
// at the same budget and node, 04 §9.1 on standard gear — the G1 ruler.
const rotationBand build.Band = "G1"

// rotationSetup: the manual's G1 ruler body as a striker (attack fixed at
// its average, no crit, so damage ÷ attack is the coefficient; 04 §9.1
// 口径; HP unlimited so the dummy never ends the run) on a zero-defense
// dummy that never dies and swings with the PVE single tier's attack at its
// interval. The swings must deal damage: take-hit mechanics count only
// effective damage (04 §6.2–§6.3 血战印、破阵冲霸体受击形成反击), and a 1-point
// swing is floored to 0 by the striker's defense (G05 alignment: 血煞
// 1.3427 → 1.556, the timeline dummy is 1.557). The dummy carries the
// manual's assumed statuses and the scenario distance sits in the manual's
// distance band (04 §9.1: 目标始终带破绽/兽印或处于毒雾内，御风保持 5–8 米).
func (e *CombatEnv) rotationSetup(s runSpec) (timeline.Scenario, []timeline.Combatant, error) {
	m := build.ManualID(s.Key)
	mk, ok := e.Kit.Manuals[m]
	if !ok {
		return timeline.Scenario{}, nil, fmt.Errorf("sim: unknown manual %q", s.Key)
	}
	sc := e.scenario(kindRotation, combat.ScenePVE, e.Matrix.Cells.PVELimit, 1, s.Seed)
	sc.AssumeTarget = mk.AssumeTarget
	a, err := e.rotationFighter(m, "a")
	if err != nil {
		return sc, nil, err
	}
	if len(a.Mechanics.Distance) > 0 {
		sc.Distance = a.Mechanics.Distance[0].Min
	}
	avg := (a.Panel.Stats[attr.StatAtkMin].Effective + a.Panel.Stats[attr.StatAtkMax].Effective) / 2
	a = withStats(a, map[attr.StatID]int64{attr.StatAtkMin: avg, attr.StatAtkMax: avg, attr.StatCritChance: 0, attr.StatHPMax: unkillable})
	ms, err := e.monsters(e.Ruler.PVESingleTier, 1)
	if err != nil {
		return sc, nil, err
	}
	d := withStats(ms[0], map[attr.StatID]int64{attr.StatHPMax: unkillable, attr.StatDef: 0})
	d.StartAt = e.dummyPhase(d, s.Seed, m)
	return sc, []timeline.Combatant{a, d}, nil
}

// dummyPhase is the dummy's first swing: uniform over the step multiples of
// one swing interval, drawn by seed from the platform combat stream, so the
// seed average covers the take-hit phases (DEC-2026-103 ②; 04 §9.1 破阵冲
// 60% 隐含霸体期间约每秒受击一次, a fixed phase decides it per run).
func (e *CombatEnv) dummyPhase(d timeline.Combatant, seed uint64, m build.ManualID) num.Millis {
	step := e.Kit.Params.Step
	interval := skill.BasicInterval(e.Kit.Params.Skill, d.BasicAttack.Cooldown, num.BPS(d.Panel.Stats[attr.StatAttackSpeed].Effective), 0)
	slots := uint64(interval / step)
	if slots <= 1 {
		return 0
	}
	return num.Millis(rng.NewCombat(seed, 0, "shj-sim/rotation-phase/"+string(m)).Uint64N(slots)) * step
}

// ManualOutput is one manual's 60 s dummy result.
type ManualOutput struct {
	Manual            build.ManualID
	Coef, DPS         float64 // coefficient per second and DPS, mean over seeds
	Attack            int64   // the striker's fixed attack (G1 ruler average)
	AttackRatio       float64 // Attack over the node's attack anchor
	Control, Mobility int64   // P50
	// Mana sustain at full rhythm: spend and regeneration per second and
	// the maximum (04 §9.2).
	MPSpentPerSecond, MPRegenPerSecond float64
	MPMax                              int64
}

// DepletionMillis is when full-rhythm casting empties the mana pool; 0
// when regeneration keeps up.
func (x ManualOutput) DepletionMillis() int64 {
	net := x.MPSpentPerSecond - x.MPRegenPerSecond
	if net <= 0 {
		return 0
	}
	return int64(float64(x.MPMax) / net * num.MillisPerSecond)
}

// ManualOutputs runs the 60 s dummy for every manual (shj-sim rotation and
// the workbench's CalcSkillCost include_manual_output share it).
func ManualOutputs(e *CombatEnv, o CombatOptions) ([]ManualOutput, error) {
	manuals := e.manualOrder()
	return parallel(o, len(manuals), func(i int) (ManualOutput, error) { return e.manualOutput(manuals[i], o) })
}

// Rotation is shj-sim rotation (P0-D11): every manual's standard bar on the
// 60 s dummy, the deviation from the 04 §9.1 static coefficient, the 04 §9
// sustained-DPS share of the reference manual and the 御兽 three-axis check.
func Rotation(e *CombatEnv, o CombatOptions) (Report, error) {
	rows, err := ManualOutputs(e, o)
	if err != nil {
		return Report{}, err
	}
	rp := e.Ruler.Rotation
	ref := rows[slices.IndexFunc(rows, func(r ManualOutput) bool { return r.Manual == rp.Reference })]
	r := Report{Command: "rotation", Notes: append([]string{coverage(fmt.Sprintf("八功法 G1 标尺、节点 %d、60 秒木桩、每功法 %d 个种子", e.Ruler.Node, o.Seeds),
		"参照功法 "+string(rp.Reference), "04§9.1 口径：严格 3 槽，不装标准魂与套装",
		fmt.Sprintf("木桩挥击相位：首次挥击按种子在一个挥击间隔内均匀错开（平台随机源），系数/秒与 DPS 为 %d 个种子的平均（DEC-2026-103）", max(o.Seeds, 1)))}, e.gapNotes()...)}
	s := Section{Title: "60 秒木桩持续输出（04§9、§9.1）", Columns: []string{"manual", "coef_per_s", "static", "deviation", "dps_p50", "share_of_reference", "control_60_ms", "mobility_60_mm", "verdict"}}
	tol := e.Matrix.TableTolerance.Float64()
	for _, x := range rows {
		static := rp.Static[x.Manual].Float64()
		dev := x.Coef/static - 1
		share := x.DPS / ref.DPS
		verdict := "-"
		if t, ok := rp.Targets[x.Manual]; ok {
			verdict = "PASS"
			if share < t[0].Float64() || share > t[1].Float64() {
				verdict = "OUTSIDE_TARGET"
				r.Review = append(r.Review, fmt.Sprintf("%s 持续 DPS 为参照的 %s，目标 %s–%s（04§9）", x.Manual, pctStr(share), pctStr(t[0].Float64()), pctStr(t[1].Float64())))
			}
		}
		if math.Abs(dev) > tol {
			r.Review = append(r.Review, fmt.Sprintf("%s 60 秒正常模式系数/秒 %s 与 04§9.1 静态 %s 偏差 %s，超过 %s（DEC-2026-080）", x.Manual, f4(x.Coef), f4(static), pctStr(dev), pctStr(tol)))
		}
		s.Rows = append(s.Rows, []string{string(x.Manual), f4(x.Coef), f4(static), pctStr(dev), f1(x.DPS), pctStr(share), i64(x.Control), i64(x.Mobility), verdict})
	}
	axes, review := e.threeAxis(rows, ref)
	r.Sections = []Section{s, axes}
	r.Review = append(r.Review, review...)
	return r, nil
}

func (e *CombatEnv) manualOutput(m build.ManualID, o CombatOptions) (ManualOutput, error) {
	x := ManualOutput{Manual: m}
	var ctl, mob []int64
	seeds := max(o.Seeds, 1)
	for i := range seeds {
		res, cs, err := e.run(runSpec{Kind: kindRotation, Key: string(m), Seed: runSeed(o.Seed, string(m), i)})
		if err != nil {
			return x, err
		}
		b := breakdownOf(res, "a")
		limit := float64(e.Matrix.Cells.PVELimit) / num.MillisPerSecond
		x.Attack = cs[0].Panel.Stats[attr.StatAtkMin].Effective
		x.MPMax = cs[0].Panel.Stats[attr.StatMPMax].Effective
		x.MPRegenPerSecond = num.MulF(float64(x.MPMax), num.BPS(cs[0].Panel.Stats[attr.StatMPRegen].Effective).Float64())
		x.MPSpentPerSecond += float64(b.ResourceSpent) / limit
		x.DPS += float64(b.TotalDamage) / limit
		x.Coef += float64(b.TotalDamage) / float64(x.Attack) / limit
		ctl = append(ctl, int64(b.Metrics.Control60))
		mob = append(mob, int64(b.Metrics.Mobility60))
	}
	x.DPS, x.Coef, x.MPSpentPerSecond = x.DPS/float64(seeds), x.Coef/float64(seeds), x.MPSpentPerSecond/float64(seeds)
	if a, err := e.anchors(); err == nil && a.Attack > 0 {
		x.AttackRatio = float64(x.Attack) / float64(a.Attack)
	}
	x.Control, x.Mobility = nearestRank(sortedCopy(ctl), 0.5), nearestRank(sortedCopy(mob), 0.5)
	return x, nil
}

// threeAxis is the 04 §9 rule for the manuals with a target share: output
// above the three-axis share, the highest mobility of all manuals and a
// top-N control coverage at the same time block the release.
func (e *CombatEnv) threeAxis(rows []ManualOutput, ref ManualOutput) (Section, []string) {
	rp := e.Ruler.Rotation
	s := Section{Title: "御兽三轴（04§9）", Columns: []string{"manual", "output_share", "output_over", "mobility_top", "control_rank", "verdict"}}
	ctl := make([]int64, 0, len(rows))
	var maxMob int64
	for _, x := range rows {
		ctl = append(ctl, x.Control)
		maxMob = max(maxMob, x.Mobility)
	}
	sort.Slice(ctl, func(i, j int) bool { return ctl[i] > ctl[j] })
	var review []string
	for _, x := range rows {
		if _, ok := rp.Targets[x.Manual]; !ok {
			continue
		}
		share := x.DPS / ref.DPS
		over := share > rp.ThreeAxisOutput.Float64()
		rank := slices.Index(ctl, x.Control) + 1
		mobTop := "否"
		verdict := "PASS"
		switch {
		case maxMob == 0:
			mobTop, verdict = "无数据", "UNDETERMINED"
			review = append(review, fmt.Sprintf("%s 三轴无法判定：机动指标全为 0（技能表缺位移字段，ISS-105）；输出 %s、控制第 %d", x.Manual, pctStr(share), rank))
		case x.Mobility == maxMob:
			mobTop = "是"
			if over && rank <= rp.ThreeAxisControlRank {
				verdict = "BLOCKING"
				review = append(review, fmt.Sprintf("%s 三轴越界：输出 %s、机动最高、控制第 %d（04§9）", x.Manual, pctStr(share), rank))
			}
		}
		s.Rows = append(s.Rows, []string{string(x.Manual), pctStr(share), fmt.Sprint(over), mobTop, i64(int64(rank)), verdict})
	}
	return s, review
}

// manualOrder is the manual order of the matrix parameters.
func (e *CombatEnv) manualOrder() []build.ManualID {
	out := make([]build.ManualID, 0, len(e.Matrix.Manuals))
	for _, m := range e.Matrix.Manuals {
		out = append(out, m.Manual)
	}
	return out
}
