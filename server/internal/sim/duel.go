package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DuelSummary is one ordered duel over its runs (shj-sim duel and the
// workbench's CalcMatchDuration share it).
type DuelSummary struct {
	Duel             matrix.Duel
	Runs             int
	AWins, FirstWins int
	P10, P99         num.Millis
	Judgement        matrix.Judgement // P50, P90 and the DEC-2026-012 verdict
	SpentP50         int64            // A's mana spent
	Replay           string           // first timeout, else the last run
	TimeoutReplays   []string         // at most maxListedReplays
}

// Duel is shj-sim duel (P0-D11): the ordered manual pairs × bands × band
// ends of 04 §3.1 from a near opening, with A's win rate, the first-mover
// win rate (runs alternate who acts first), the duration P10/P50/P90
// (timeouts count at the limit), A's mana spent and the DEC-2026-012
// short/long verdict; and the same-band fixed-strategy win rates (CBT-B05
// simulation part).
func Duel(e *CombatEnv, o CombatOptions) (Report, error) {
	pairs := matrix.DuelPairs(e.Matrix)
	res, err := parallel(o, len(pairs), func(i int) (DuelSummary, error) { return DuelOne(e, pairs[i], o) })
	if err != nil {
		return Report{}, err
	}
	s := Section{Title: "有序对局（04§3.1、DEC-2026-012）", Columns: []string{"band", "end", "a", "b", "class", "a_win_rate", "first_mover_win_rate",
		"p10_s", "p50_s", "p90_s", "a_mp_spent_p50", "verdict", "replay"}}
	r := Report{Command: "duel", Notes: append([]string{coverage(fmt.Sprintf("%v × %v × %d×%d 有序对局（含镜像）", e.Matrix.Duels.Bands, e.Matrix.Duels.Ends,
		len(e.Matrix.Manuals), len(e.Matrix.Manuals)), fmt.Sprintf("节点 %d、近身开局、上限 %s 秒", e.Ruler.Node, secs(e.Matrix.Duels.Limit)),
		fmt.Sprintf("每格 %d 场，单双号轮换先手", o.Seeds), "资源列为 A 的灵力消耗（内核不输出剩余灵力）", e.loadoutNote())}, e.gapNotes()...)}
	counts := map[matrix.Verdict]int{}
	for _, x := range res {
		s.Rows = append(s.Rows, x.row())
		counts[x.Judgement.Verdict]++
		if x.Judgement.Verdict != matrix.VerdictPass {
			d, j := x.Duel, x.Judgement
			r.Review = append(r.Review, fmt.Sprintf("对局 %s %s %s→%s（%s）：P50 %s 秒、P90 %s 秒，%s（重放 %s）", d.Band, d.End, d.A, d.B, d.Class,
				secs(j.P50), secs(j.P90), j.Verdict, x.Replay))
		}
	}
	r.Notes = append(r.Notes, fmt.Sprintf("判定：通过 %d、观察线外 %d、触及阻塞线 %d", counts[matrix.VerdictPass], counts[matrix.VerdictObserve], counts[matrix.VerdictBlock]))
	r.Sections = []Section{s, winRates(res)}
	return r, nil
}

func duelKey(d matrix.Duel, order string) string {
	return fmt.Sprintf("%s/%s/%s/%s/%s", d.Band, d.End, d.A, d.B, order)
}

// DuelOne runs one ordered duel o.Seeds times; odd runs let B act first.
func DuelOne(e *CombatEnv, d matrix.Duel, o CombatOptions) (DuelSummary, error) {
	seeds := max(o.Seeds, 1)
	x := DuelSummary{Duel: d, Runs: seeds}
	var dur []num.Millis
	var spent []int64
	for i := range seeds {
		order := "ab"
		if i%2 == 1 {
			order = "ba"
		}
		spec := runSpec{Kind: kindDuel, Key: duelKey(d, order), Seed: runSeed(o.Seed, duelKey(d, ""), i)}
		res, _, err := e.run(spec)
		if err != nil {
			return x, err
		}
		if res.WinnerSide == 0 {
			x.AWins++
		}
		if (res.WinnerSide == 0 && order == "ab") || (res.WinnerSide == 1 && order == "ba") {
			x.FirstWins++
		}
		dur = append(dur, res.Duration)
		spent = append(spent, breakdownOf(res, "a").ResourceSpent)
		timeout := res.EndReason == timeline.EndTimeout
		if timeout && len(x.TimeoutReplays) < maxListedReplays {
			x.TimeoutReplays = append(x.TimeoutReplays, spec.ID())
		}
		if x.Replay == "" && (timeout || i == seeds-1) {
			x.Replay = spec.ID()
		}
	}
	j, err := matrix.Judge(e.Matrix, d.Class, dur)
	if err != nil {
		return x, err
	}
	sorted := sortedCopy(dur)
	x.Judgement, x.P10, x.P99, x.SpentP50 = j, nearestRank(sorted, 0.1), nearestRank(sorted, 0.99), nearestRank(sortedCopy(spent), 0.5)
	return x, nil
}

func (x DuelSummary) row() []string {
	d, j, n := x.Duel, x.Judgement, float64(x.Runs)
	return []string{string(d.Band), string(d.End), string(d.A), string(d.B), string(d.Class), pctStr(float64(x.AWins) / n), pctStr(float64(x.FirstWins) / n),
		secs(x.P10), secs(j.P50), secs(j.P90), i64(x.SpentP50), string(j.Verdict), x.Replay}
}

// winRates is each manual's win rate as A against the other manuals of the
// same band and end (mirrors excluded; every pair is also run reversed, so
// this is its overall same-band rate; CBT-B05 simulation part, fixed
// full-rhythm strategy).
func winRates(res []DuelSummary) Section {
	type key struct {
		band build.Band
		end  matrix.BandEnd
		m    build.ManualID
	}
	wins, games := map[key]int{}, map[key]int{}
	var keys []key
	for _, x := range res {
		if x.Duel.A == x.Duel.B {
			continue
		}
		k := key{x.Duel.Band, x.Duel.End, x.Duel.A}
		if games[k] == 0 {
			keys = append(keys, k)
		}
		wins[k] += x.AWins
		games[k] += x.Runs
	}
	s := Section{Title: "同档胜率（固定满节奏策略，镜像除外；每对也反向对局，故为总胜率）", Columns: []string{"band", "end", "manual", "win_rate"}}
	for _, k := range keys {
		s.Rows = append(s.Rows, []string{string(k.band), string(k.end), string(k.m), pctStr(float64(wins[k]) / float64(games[k]))})
	}
	return s
}
