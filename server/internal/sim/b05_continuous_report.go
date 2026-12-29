package sim

import (
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// B05Continuous is shj-sim b05-continuous (P2-F01; ISS-182): the two
// continuous CBT-B05 metrics against b05.continuous.*. The gate metric is
// the P0 duel (fixed strategy); the high-level strategy (P1-D18, saving
// interrupts with the P2-F01 interface) at the same near opening is run as
// a reference only. Out of range never fails the command (report only,
// as coverage; the P2 gate decides whether it blocks).
func B05Continuous(e *CombatEnv, o CombatOptions, opt ContinuousOptions) (Report, error) {
	opt.Strategy = StrategyFixed
	gate, err := RunB05Continuous(e, o, opt)
	if err != nil {
		return Report{}, err
	}
	opt.Strategy = StrategyHigh
	ref, err := continuousPairs(e, o, opt.norm())
	if err != nil {
		return Report{}, err
	}
	return continuousReport(e, o, gate, ref), nil
}

func continuousReport(e *CombatEnv, o CombatOptions, gate B05ContinuousResult, ref []PairHP) Report {
	l := gate.Lines
	r := Report{Command: "b05-continuous", Notes: []string{
		coverage("CBT-B05 连续指标（ISS-182，DEC-2026-154②；总指挥暂定口径 2026-12-30）"),
		fmt.Sprintf("门槛读 COMBAT-MATRIX-V1 b05.continuous.*：胜方剩余生命 %s–%s，击杀用时比 %s–%s，两端都含；越界只报告、不挡合入，P2 门禁再定是否硬卡",
			bpsPct(l.WinnerHPMin), bpsPct(l.WinnerHPMax), ratioStr(l.KillRatioMin), ratioStr(l.KillRatioMax)),
		fmt.Sprintf("① 胜方剩余生命：P0 决斗同种子集（种子 %d，每个有序对局 %d 场，A 单双号轮换阵营），近身开局、开阔、固定满节奏策略；每组功法对位两个顺序合并，取有胜方的场次中胜方结束生命÷最大生命的中位数；镜像不计", o.Seed, max(o.Seeds, 1)),
		fmt.Sprintf("② 击杀用时比（按功法，ISS-393①）：确定性仿真内核（站桩），%s（出生节点 %d）对 G1 标尺、玩家节点 %d，已开放门派的每条功法 %d 个种子，首次命中到击杀；功法中位数÷各功法中位数的中位数（%s 秒）",
			gate.Monster, gate.Node, gate.Node, max(o.Seeds, 1), secs(gate.Overall)),
		"中位数偶数个取中间两个的平均、向下取整；比例按万分比向下取整",
		"参考列：高水平策略（P1-D18，P2-F01 起扣住打断技能、读冷却）同一近身开局与种子，只记录不判定",
	}}
	r.Sections = []Section{hpPairSection(gate.Pairs, ref), hpKillSection(gate)}
	r.Review = continuousReview(gate)
	return r
}

func hpPairSection(gate, ref []PairHP) Section {
	s := Section{Title: "① 胜方剩余生命比例（每组对位的中位数）", Columns: []string{"band", "end", "a", "b", "games", "decided",
		"winner_hp_p50", "range", "high_decided", "high_winner_hp_p50", "high_range"}}
	refBy := map[pairKey]PairHP{}
	for _, p := range ref {
		refBy[p.pairKey] = p
	}
	for _, p := range gate {
		h := refBy[p.pairKey]
		s.Rows = append(s.Rows, []string{string(p.Band), string(p.End), string(p.A), string(p.B), strconv.Itoa(p.Games), strconv.Itoa(p.Decided),
			pairMedian(p), rangeStr(p.Range), strconv.Itoa(h.Decided), pairMedian(h), rangeStr(h.Range)})
	}
	return s
}

func hpKillSection(g B05ContinuousResult) Section {
	s := Section{Title: "② 击杀用时比（同一标尺怪，按功法）", Columns: []string{"class", "manual", "runs", "killed", "ttk_p50_s", "ratio", "range"}}
	for _, k := range g.Kills {
		s.Rows = append(s.Rows, []string{string(k.Class), string(k.Manual), strconv.Itoa(k.Runs), strconv.Itoa(k.Killed), secs(k.Median),
			ratioStr(k.Ratio), rangeStr(k.Range)})
	}
	return s
}

// continuousReview counts the out-of-range values (reported, not failed).
func continuousReview(g B05ContinuousResult) []string {
	n := map[rangeClass]int{}
	for _, p := range g.Pairs {
		n[p.Range]++
	}
	out := []string{fmt.Sprintf("① 胜方剩余生命：%d 组中区间内 %d、低于下限 %d、高于上限 %d、无胜方 %d（只报告）",
		len(g.Pairs), n[rangeIn], n[rangeLow], n[rangeHigh], n[""])}
	for _, k := range g.Kills {
		if k.Range != rangeIn {
			out = append(out, fmt.Sprintf("② 击杀用时比：%s（%s）%s，%s（只报告）", k.Manual, k.Class, ratioStr(k.Ratio), rangeStr(k.Range)))
		}
	}
	return out
}

func pairMedian(p PairHP) string {
	if p.Range == "" {
		return "-"
	}
	return bpsPct(p.Median)
}

func rangeStr(c rangeClass) string {
	switch c {
	case rangeIn:
		return "区间内"
	case rangeLow:
		return "低于下限"
	case rangeHigh:
		return "高于上限"
	}
	return "无胜方"
}

func bpsPct(v num.BPS) string { return strconv.FormatFloat(float64(v)/100, 'f', 2, 64) + "%" }

func ratioStr(v num.BPS) string { return strconv.FormatFloat(float64(v)/num.BPSScale, 'f', 4, 64) }
