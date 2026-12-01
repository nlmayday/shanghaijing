package sim

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The other parts of CBT-B05: cross-tier duels, the far-start
// sensitivity, the G05 御风 cells from a far start, the 5v5 records and
// the matrix displacement column.

// crossTierPart: every ordered pair with A one or two bands above G1 (23
// §9.2 G2→G1, G3→G1) at the ruler (mid) end, A on each side half the
// games; win rates and both one-way kill times, recorded only
// (DEC-2026-105⑤; the 23 §9.2 references are shown, not judged).
func crossTierPart(e *CombatEnv, o CombatOptions, b B05Options) ([]Section, []string, error) {
	var jobs []b05Job
	for _, hi := range e.Matrix.Duels.Bands {
		if hi == bandG1 {
			continue
		}
		for _, p := range b.pairs(e, true) {
			for _, op := range b.Openings {
				for _, s := range b.Strategies {
					v := DuelVariant{Opening: op, Terrain: TerrainOpen, Strategy: s, BandB: bandG1}
					jobs = append(jobs, b05Job{D: e.duel(hi, endMid, p[0], p[1]), V: v, OneWay: true})
				}
			}
		}
	}
	res, err := runJobs(e, o, jobs)
	if err != nil {
		return nil, nil, err
	}
	s := Section{Title: "跨档对局（23§9.2；只记录，不套 35%–65%，DEC-2026-105⑤）", Columns: []string{"tiers", "opening", "strategy", "a", "b",
		"high_win_rate", "low_win_rate", "draw_rate", "ttk_high_low_p50_s", "ttk_high_low_p90_s", "ttk_low_high_p50_s", "ttk_low_high_p90_s", "ref_max_23_9_2", "games", "replay"}}
	for _, x := range res {
		a, lo, dr := rates(x)
		ref := "-"
		if m, ok := e.Ruler.B05.CrossMax[x.Duel.Band]; ok {
			ref = pctStr(m.Float64())
		}
		s.Rows = append(s.Rows, []string{fmt.Sprintf("%s>%s", x.Duel.Band, x.Variant.BandB), string(x.Variant.Opening), string(x.Variant.Strategy),
			string(x.Duel.A), string(x.Duel.B), pctStr(a), pctStr(lo), pctStr(dr), secs(x.Judgement.P50), secs(x.Judgement.P90), secs(x.TTKBA[1]), secs(x.TTKBA[2]),
			ref, fmt.Sprint(x.Runs), x.Replay})
	}
	return []Section{s, crossSummary(e, res)}, nil, nil
}

// crossSummary is the higher tier's mean win rate per tier pair, opening
// and strategy, with the count above the 23 §9.2 reference.
func crossSummary(e *CombatEnv, res []DuelSummary) Section {
	type key struct {
		tiers, label string
		band         build.Band
	}
	sum, n, above := map[key]float64{}, map[key]int{}, map[key]int{}
	var keys []key
	for _, x := range res {
		k := key{fmt.Sprintf("%s>%s", x.Duel.Band, x.Variant.BandB), string(x.Variant.Opening) + "/" + string(x.Variant.Strategy), x.Duel.Band}
		if n[k] == 0 {
			keys = append(keys, k)
		}
		a, _, _ := rates(x)
		sum[k] += a
		n[k]++
		if m, ok := e.Ruler.B05.CrossMax[x.Duel.Band]; ok && a > m.Float64() {
			above[k]++
		}
	}
	s := Section{Title: "跨档汇总（高档方平均胜率；超过 23§9.2 参考上限的对数，只记录）", Columns: []string{"tiers", "opening_strategy", "pairs", "mean_high_win_rate", "above_ref"}}
	for _, k := range keys {
		s.Rows = append(s.Rows, []string{k.tiers, k.label, fmt.Sprint(n[k]), pctStr(sum[k] / float64(n[k])), fmt.Sprint(above[k])})
	}
	return s
}

// sensitivityPart: the far start at each COMBAT-MATRIX-V1
// duels.far_start_sensitivity_m distance on open ground, first band at the
// ruler end, every unordered pair (DEC-2026-106⑦).
func sensitivityPart(e *CombatEnv, o CombatOptions, b B05Options) ([]Section, []string, error) {
	band := b.Bands[0]
	var jobs []b05Job
	for _, st := range e.Ruler.FarStartSensitivity {
		for _, s := range b.Strategies {
			for _, p := range b.pairs(e, false) {
				jobs = append(jobs, b05Job{D: e.duel(band, endMid, p[0], p[1]), V: DuelVariant{Opening: OpeningFar, Start: st, Terrain: TerrainOpen, Strategy: s}})
			}
		}
	}
	res, err := runJobs(e, o, jobs)
	if err != nil {
		return nil, nil, err
	}
	l := e.Ruler.B05
	s := Section{Title: fmt.Sprintf("远距离开局敏感性（DEC-2026-106⑦；%s 中、开阔地形、每对 A 方胜率）", band),
		Columns: []string{"start_m", "strategy", "pairs", "outside_target", "outside_hard", "mean_abs_dev_pp"}}
	type key struct {
		start num.Millimetres
		s     Strategy
	}
	agg := map[key][4]float64{}
	var keys []key
	for _, x := range res {
		k := key{x.Variant.Start, x.Variant.Strategy}
		if _, ok := agg[k]; !ok {
			keys = append(keys, k)
		}
		a, _, _ := rates(x)
		g := agg[k]
		g[0]++
		if outside(a, l.TargetMin, l.TargetMax) {
			g[1]++
		}
		if outside(a, l.HardMin, l.HardMax) {
			g[2]++
		}
		g[3] += abs(a-0.5) * 100
		agg[k] = g
	}
	for _, k := range keys {
		g := agg[k]
		s.Rows = append(s.Rows, []string{metres(k.start), string(k.s), f1(g[0]), f1(g[1]), f1(g[2]), f1(g[3] / g[0])})
	}
	return []Section{s}, nil, nil
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// yufengCells are the four G05 duels recorded as "opening distance not
// counted" (gate-G05 §7.1, DEC-2026-098): 御风 into 杀伐 G1/G2/G3 and into
// 毒经 G3, all at the defense end.
var yufengCells = []struct {
	band build.Band
	a, b build.ManualID
}{{"G1", "wly_feng", "qmj_sha"}, {"G2", "wly_feng", "qmj_sha"}, {"G3", "wly_feng", "qmj_sha"}, {"G3", "wly_feng", "bcd_du"}}

// endDefense is the defense end of the attribute band (04 §3.1).
const endDefense matrix.BandEnd = "DEFENSE"

// yufengPart re-runs them near (P0) and far, fixed and high-level, with
// the one-way A→B time; a P90 still above the short blocking line is
// listed for the host.
func yufengPart(e *CombatEnv, o CombatOptions, _ B05Options) ([]Section, []string, error) {
	variants := []DuelVariant{{}, {Opening: OpeningFar, Terrain: TerrainOpen, Strategy: StrategyFixed}, {Opening: OpeningFar, Terrain: TerrainOpen, Strategy: StrategyHigh}}
	var jobs []b05Job
	for _, c := range yufengCells {
		for _, v := range variants {
			jobs = append(jobs, b05Job{D: e.duel(c.band, endDefense, c.a, c.b), V: v, OneWay: true})
		}
	}
	res, err := runJobs(e, o, jobs)
	if err != nil {
		return nil, nil, err
	}
	block := e.Matrix.Short.BlockMax
	s := Section{Title: fmt.Sprintf("G05 御风 4 格重跑（gate-G05§7.1、DEC-2026-098；单向 A→B，短区间阻塞线 %s 秒）", secs(block)),
		Columns: []string{"band", "end", "a", "b", "variant", "ttk_ab_p50_s", "ttk_ab_p90_s", "verdict", "still_over", "replay"}}
	var review []string
	for _, x := range res {
		d, j := x.Duel, x.Judgement
		over := j.P90 > block
		mark := "-"
		if over && x.Variant.Opening == OpeningFar {
			mark = "仍超阻塞线"
			review = append(review, fmt.Sprintf("御风 4 格：%s→%s %s 防 远距离 %s 单向 P90 %s 秒，仍超过 %s 秒（交主持人）", d.A, d.B, d.Band, x.Variant.Strategy, secs(j.P90), secs(block)))
		}
		s.Rows = append(s.Rows, []string{string(d.Band), string(d.End), string(d.A), string(d.B), variantLabel(x.Variant), secs(j.P50), secs(j.P90), string(j.Verdict), mark, x.Replay})
	}
	return []Section{s}, review, nil
}

// teamPart: the 5v5 mirrors of the matrix (PVP group cells) with the first
// kill time, the wipe time and side 0's team win rate, recorded only
// (DEC-2026-106⑧, ISS-131); the proposed lines are shown, not applied.
func teamPart(e *CombatEnv, o CombatOptions, b B05Options) ([]Section, []string, error) {
	var cells []matrix.Cell
	for _, c := range matrix.Cells(e.Matrix) {
		if c.Scene == combat.ScenePVP && c.TargetCount > 1 && slices.Contains(b.Bands, c.Band) {
			cells = append(cells, c)
		}
	}
	res, err := parallel(o, len(cells), func(i int) ([]string, error) { return e.teamCell(cells[i], o) })
	if err != nil {
		return nil, nil, err
	}
	l := e.Ruler.B05
	s := Section{Title: fmt.Sprintf("5v5（只记录，ISS-131；拟定标准：首杀 P50 ≥ %s 秒、团灭 P90 ≤ %s 秒，团队机制进内核后由门禁报告确认再生效，DEC-2026-106⑧）",
		secs(l.TeamFirstKillMin), secs(l.TeamWipeMax)),
		Columns: []string{"cell", "first_kill_p50_s", "wipe_p50_s", "wipe_p90_s", "side0_team_win_rate", "timeouts", "first_kill_line", "wipe_line"}, Rows: res}
	return []Section{s}, nil, nil
}

func (e *CombatEnv) teamCell(c matrix.Cell, o CombatOptions) ([]string, error) {
	seeds := max(o.Seeds, 1)
	var first, wipe []num.Millis
	wins, timeouts := 0, 0
	for i := range seeds {
		res, _, err := e.run(runSpec{Kind: kindMatrix, Key: c.ID, Seed: runSeed(o.Seed, c.ID, i)})
		if err != nil {
			return nil, err
		}
		f := res.Duration
		for _, ev := range res.Events {
			if ev.Kind == timeline.EventDeath {
				f = ev.At
				break
			}
		}
		first, wipe = append(first, f), append(wipe, res.Duration)
		if res.WinnerSide == 0 {
			wins++
		}
		if res.EndReason == timeline.EndTimeout {
			timeouts++
		}
	}
	l := e.Ruler.B05
	fk, w := tri(first), tri(wipe)
	return []string{c.ID, secs(fk[1]), secs(w[1]), secs(w[2]), pctStr(float64(wins) / float64(seeds)), fmt.Sprint(timeouts),
		okMark(fk[1] >= l.TeamFirstKillMin), okMark(w[2] <= l.TeamWipeMax)}, nil
}

func okMark(ok bool) string {
	if ok {
		return "满足"
	}
	return "不满足"
}

// mobilityPart re-runs the matrix's displacement column (mobility_60_mm of
// the PVE single cells) now that skills.displacement_m binds (P1-F01; the
// other sects' values wait for P2-F01).
func mobilityPart(e *CombatEnv, o CombatOptions, b B05Options) ([]Section, []string, error) {
	var cells []matrix.Cell
	for _, c := range matrix.Cells(e.Matrix) {
		if c.Scene == combat.ScenePVE && c.TargetCount == 1 && slices.Contains(b.Bands, c.Band) {
			cells = append(cells, c)
		}
	}
	res, err := parallel(o, len(cells), func(i int) (CellSummary, error) { return e.matrixCell(cells[i], o) })
	if err != nil {
		return nil, nil, err
	}
	s := Section{Title: "矩阵位移列重跑（PVE 单体格 mobility_60_mm；剑修 displacement_m 由 P1-F01 录入，其余门派待 P2-F01）",
		Columns: []string{"cell", "mobility_60_mm", "dps", "replay"}}
	for _, x := range res {
		s.Rows = append(s.Rows, []string{x.Cell.ID, i64(x.Mobility60), f1(x.DPS), x.Replay})
	}
	return []Section{s}, nil, nil
}
