package sim

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The same-band grid of CBT-B05 and its DEC-2026-105 judgement.

func sameBandPart(e *CombatEnv, o CombatOptions, b B05Options) ([]Section, []string, error) {
	var jobs []b05Job
	for _, band := range b.Bands {
		for _, end := range b.Ends {
			for _, p := range b.pairs(e, false) {
				for _, op := range b.Openings {
					for _, t := range b.Terrains {
						for _, s := range b.Strategies {
							jobs = append(jobs, b05Job{D: e.duel(band, end, p[0], p[1]), V: DuelVariant{Opening: op, Terrain: t, Strategy: s}})
						}
					}
				}
			}
		}
	}
	res, err := runJobs(e, o, jobs)
	if err != nil {
		return nil, nil, err
	}
	cells := e.b05Cells(res)
	secs := []Section{pairSection(res), manualSection(res, b), e.judgementSection(cells), e.softSection(cells, o.Seeds), e.limitSection(cells)}
	return secs, e.sameReview(cells), nil
}

// rates are A's and B's win rates of a duel's games.
func rates(x DuelSummary) (a, b, draw float64) {
	n := float64(max(x.Runs, 1))
	return float64(x.AWins) / n, float64(x.Runs-x.AWins-x.Draws) / n, float64(x.Draws) / n
}

// b05Cells groups the grid by pair, band, end, opening and terrain.
func (e *CombatEnv) b05Cells(res []DuelSummary) []b05Cell {
	idx := map[string]int{}
	var out []b05Cell
	for _, x := range res {
		d, v := x.Duel, x.Variant
		k := fmt.Sprintf("%s/%s/%s/%s/%s/%s", d.Band, d.End, d.A, d.B, v.Opening, v.Terrain)
		i, ok := idx[k]
		if !ok {
			i, idx[k] = len(out), len(out)
			out = append(out, b05Cell{Band: d.Band, End: d.End, A: d.A, B: d.B, Opening: v.Opening, Start: e.start(v), Terrain: v.Terrain,
				Rate: [2]float64{-1, -1}, BRate: [2]float64{-1, -1}, Games: x.Runs})
		}
		s := 0
		if v.Strategy == StrategyHigh {
			s, out[i].High = 1, x
		}
		out[i].Rate[s], out[i].BRate[s], _ = rates(x)
	}
	for i := range out {
		out[i].Strong, out[i].Weak = out[i].sides()
		out[i].Judgment = out[i].judge(e.Ruler.B05)
	}
	return out
}

func perGame(n, games int) string { return f2(float64(n) / float64(max(games, 1))) }

func pairSection(res []DuelSummary) Section {
	s := Section{Title: "同档对局（每对；04§10.3）", Columns: []string{"band", "end", "opening", "terrain", "strategy", "a", "b", "a_win_rate", "b_win_rate",
		"draw_rate", "games", "a_dodge_pg", "a_interrupt_pg", "a_displace_pg", "b_dodge_pg", "b_interrupt_pg", "b_displace_pg", "a_objective_s", "b_objective_s", "replay"}}
	for _, x := range res {
		d, v, t := x.Duel, x.Variant, x.Tactics
		a, b, dr := rates(x)
		s.Rows = append(s.Rows, []string{string(d.Band), string(d.End), string(v.Opening), string(v.Terrain), string(v.Strategy), string(d.A), string(d.B),
			pctStr(a), pctStr(b), pctStr(dr), fmt.Sprint(x.Runs), perGame(t[0].Dodges, x.Runs), perGame(t[0].Interrupts, x.Runs), perGame(t[0].Displaces, x.Runs),
			perGame(t[1].Dodges, x.Runs), perGame(t[1].Interrupts, x.Runs), perGame(t[1].Displaces, x.Runs),
			secs(t[0].Objective / num.Millis(max(1, x.Runs))), secs(t[1].Objective / num.Millis(max(1, x.Runs))), x.Replay})
	}
	return s
}

// variantLabel is opening/terrain/strategy.
func variantLabel(v DuelVariant) string {
	return fmt.Sprintf("%s/%s/%s", v.Opening, v.Terrain, v.Strategy)
}

// manualSection is each manual's win rate against the other manuals of its
// band and end, one column per opening × terrain × strategy.
func manualSection(res []DuelSummary, b B05Options) Section {
	var labels []string
	for _, op := range b.Openings {
		for _, t := range b.Terrains {
			for _, st := range b.Strategies {
				labels = append(labels, variantLabel(DuelVariant{Opening: op, Terrain: t, Strategy: st}))
			}
		}
	}
	type key struct {
		band  build.Band
		end   matrix.BandEnd
		m     build.ManualID
		label string
	}
	wins, games := map[key]int{}, map[key]int{}
	var rows []key
	for _, x := range res {
		d, l := x.Duel, variantLabel(x.Variant)
		for _, side := range []struct {
			m build.ManualID
			w int
		}{{d.A, x.AWins}, {d.B, x.Runs - x.AWins - x.Draws}} {
			k := key{d.Band, d.End, side.m, ""}
			if games[k] == 0 {
				rows = append(rows, k)
			}
			games[k]++
			kl := key{d.Band, d.End, side.m, l}
			wins[kl] += side.w
			games[kl] += x.Runs
		}
	}
	s := Section{Title: "同档胜率（按功法：对其余功法的总胜率；开局/地形/策略）", Columns: append([]string{"band", "end", "manual"}, labels...)}
	for _, k := range rows {
		row := []string{string(k.band), string(k.end), string(k.m)}
		for _, l := range labels {
			kl := key{k.band, k.end, k.m, l}
			row = append(row, pctStr(float64(wins[kl])/float64(max(games[kl], 1))))
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}

func (e *CombatEnv) judgementSection(cells []b05Cell) Section {
	l := e.Ruler.B05
	s := Section{Title: fmt.Sprintf("例外判定（DEC-2026-105：目标 %s–%s、硬上限 %s–%s；只列未通过的格）", pctStr(l.TargetMin.Float64()), pctStr(l.TargetMax.Float64()),
		pctStr(l.HardMin.Float64()), pctStr(l.HardMax.Float64())),
		Columns: []string{"band", "end", "a", "b", "opening", "terrain", "a_fixed", "a_high", "judgement", "strong", "weak"}}
	for _, c := range cells {
		if c.Judgment == judgePass {
			continue
		}
		s.Rows = append(s.Rows, []string{string(c.Band), string(c.End), string(c.A), string(c.B), string(c.Opening), string(c.Terrain),
			rateStr(c.Rate[0]), rateStr(c.Rate[1]), c.Judgment, string(c.Strong), string(c.Weak)})
	}
	return s
}

func rateStr(r float64) string {
	if r < 0 {
		return "-"
	}
	return pctStr(r)
}

// strongRate is the strong side's win rate under strategy s.
func (c b05Cell) strongRate(s int) float64 {
	if c.Strong == c.A {
		return c.Rate[s]
	}
	return c.BRate[s]
}

// softSection is the soft-counter candidate table with the DEC-2026-105③
// fields, for the host to review before it is copied into the P1 gate
// report's appendix.
func (e *CombatEnv) softSection(cells []b05Cell, seeds int) Section {
	s := Section{Title: "软克制例外候选（DEC-2026-105③ 字段；待主持人审定后抄进 P1 门禁报告附表）",
		Columns: []string{"band", "end", "strong", "weak", "opening_m", "terrain", "mechanism", "counter", "strong_fixed", "strong_high", "seeds"}}
	for _, c := range cells {
		if c.Judgment != judgeSoft {
			continue
		}
		s.Rows = append(s.Rows, []string{string(c.Band), string(c.End), string(c.Strong), string(c.Weak), metres(c.Start), string(c.Terrain),
			e.mechanism(c), counterOf(c), pctStr(c.strongRate(0)), pctStr(c.strongRate(1)), fmt.Sprint(seeds)})
	}
	return s
}

// mechanism is a one-line hint of what makes the strong side win, from the
// two sides' high-level plans (the host writes the final sentence).
func (e *CombatEnv) mechanism(c b05Cell) string {
	strong, err1 := e.fighter(c.Strong, c.Band, c.End, "a", 0)
	weak, err2 := e.fighter(c.Weak, c.Band, c.End, "b", 1)
	if err1 != nil || err2 != nil {
		return "-"
	}
	ps := newHighPlan(strong, weak, e.Kit.Params.Step, e.BodyRadius, geom.Pt{})
	pw := newHighPlan(weak, strong, e.Kit.Params.Step, e.BodyRadius, geom.Pt{})
	switch {
	case ps.Kite:
		return fmt.Sprintf("强势方远程风筝（普攻 %s 米，对方最近 %s 米）", metres(num.Millimetres(ps.KiteHi)), metres(num.Millimetres(ps.KiteLo)))
	case pw.Kite:
		return fmt.Sprintf("强势方近身压制远程（对方普攻 %s 米）", metres(num.Millimetres(pw.KiteHi)))
	}
	return "近身对拼：技能与数值差"
}

// counterOf is what the weak side's high-level strategy did per game.
func counterOf(c b05Cell) string {
	w := 0
	if c.Weak == c.High.Duel.B {
		w = 1
	}
	t, n := c.High.Tactics[w], c.High.Runs
	var parts []string
	for _, p := range []struct {
		name string
		v    int
	}{{"躲预警", t.Dodges}, {"打断", t.Interrupts}, {"位移", t.Displaces}} {
		if p.v > 0 {
			parts = append(parts, p.name+" "+perGame(p.v, n)+"/局")
		}
	}
	if len(parts) == 0 {
		return "高水平策略的站位（风筝或贴身）"
	}
	return "高水平策略：" + strings.Join(parts, "、")
}

func (e *CombatEnv) limitSection(cells []b05Cell) Section {
	l := e.Ruler.B05
	s := Section{Title: fmt.Sprintf("每功法软克制候选数（DEC-2026-105④：超过 %d 条即定位需调整；按对手与开局计，同一对不同地形算 1 条，DEC-2026-154③）", l.MaxSoft),
		Columns: []string{"manual", "soft_candidates", "status"}}
	counts := softCounts(cells, l)
	for _, mi := range e.Matrix.Manuals {
		st := "-"
		if counts[mi.Manual] > l.MaxSoft {
			st = "定位需调整"
		}
		s.Rows = append(s.Rows, []string{string(mi.Manual), fmt.Sprint(counts[mi.Manual]), st})
	}
	return s
}

func (e *CombatEnv) sameReview(cells []b05Cell) []string {
	n := map[string]int{}
	for _, c := range cells {
		n[c.Judgment]++
	}
	out := []string{fmt.Sprintf("CBT-B05 同档：%d 格中通过 %d、软克制候选 %d、失衡 %d、越硬上限 %d", len(cells), n[judgePass], n[judgeSoft], n[judgeImbalance], n[judgeHard])}
	for _, m := range overLimit(cells, e.Ruler.B05) {
		out = append(out, fmt.Sprintf("功法 %s 软克制候选超过 %d 条：定位需调整（DEC-2026-105④）", m, e.Ruler.B05.MaxSoft))
	}
	return out
}
