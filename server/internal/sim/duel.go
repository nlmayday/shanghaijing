package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DuelSummary is one ordered duel over its runs (shj-sim duel and the
// workbench's CalcMatchDuration share it).
//
// Games alternate A's side: even games put A on side 0 (ID "a"), odd games
// on side 1 (ID "b"), both on the same scenario seed, so A's win rate is
// the average of A as either side (DEC-2026-098). Every game also runs the
// two one-way kill times of 04 §3.1 on the same seed and sides: A→B with A
// undying (time until B falls) and B→A with B undying. P10, P99 and the
// Judgement are of the one-way A→B time, the DEC-2026-012 measure.
type DuelSummary struct {
	Duel           matrix.Duel
	Variant        DuelVariant // P1-D18; zero for the P0 duel
	Runs           int
	AWins          int
	Draws          int        // games without a winner (timeout or both fell)
	Tactics        [2]Tactics // A, B (P1-D18 strategy evidence)
	Side0Wins      int        // wins of whoever stood on side 0 (side neutrality check)
	AsSide0        int        // games with A on side 0
	Fight, TTKBA   [3]num.Millis
	P10, P99       num.Millis       // one-way A→B
	Judgement      matrix.Judgement // one-way A→B P50, P90 and the DEC-2026-012 verdict
	SpentP50       int64            // A's mana spent in the fight
	Replay         string           // first one-way A→B timeout, else the last fight
	TimeoutReplays []string         // one-way A→B timeouts, at most maxListedReplays
}

// Duel is shj-sim duel (P0-D11): the ordered manual pairs × bands × band
// ends of 04 §3.1 from a near opening, with A's win rate (A on each side
// half the games), the side-0 win rate, the fight duration P50/P90 (first
// death), the one-way kill times A→B (P10/P50/P90) and B→A (P50/P90; 04
// §3.1 "A→B"), A's mana spent and the DEC-2026-012 short/long verdict on the
// one-way A→B time (DEC-2026-098); timeouts count at the limit. Also the
// same-band fixed-strategy win rates (CBT-B05 simulation part).
func Duel(e *CombatEnv, o CombatOptions) (Report, error) {
	return DuelV(e, o, DuelVariant{})
}

// DuelV is shj-sim duel in a variant (P1-D18: -opening, -terrain, -policy,
// -cross-tier): the same report; a cross-tier variant keeps the pairs whose
// band is above B's.
func DuelV(e *CombatEnv, o CombatOptions, v DuelVariant) (Report, error) {
	if err := v.Validate(); err != nil {
		return Report{}, err
	}
	var pairs []matrix.Duel
	for _, d := range matrix.DuelPairs(e.Matrix) {
		if v.BandB == "" || d.Band != v.BandB {
			pairs = append(pairs, d)
		}
	}
	res, err := parallel(o, len(pairs), func(i int) (DuelSummary, error) { return DuelOneV(e, pairs[i], v, o, true) })
	if err != nil {
		return Report{}, err
	}
	r, err := duelReport(e, o, res)
	if err == nil && !v.Legacy() {
		n := v.norm()
		r.Notes = append([]string{fmt.Sprintf("变体（P1-D18）：开局 %s（%s 米）、地形 %s、策略 %s、B 方档位 %s；见 shj-sim duel -b05 的说明", n.Opening, metres(e.start(v)),
			n.Terrain, n.Strategy, n.BandB)}, r.Notes...)
	}
	return r, err
}

func duelReport(e *CombatEnv, o CombatOptions, res []DuelSummary) (Report, error) {
	s := Section{Title: "有序对局（04§3.1、DEC-2026-012）", Columns: []string{"band", "end", "a", "b", "class", "a_win_rate", "side0_win_rate",
		"fight_p50_s", "fight_p90_s", "ttk_ab_p10_s", "ttk_ab_p50_s", "ttk_ab_p90_s", "ttk_ba_p50_s", "ttk_ba_p90_s", "a_mp_spent_p50", "verdict", "replay"}}
	r := Report{Command: "duel", Notes: append([]string{coverage(fmt.Sprintf("%v × %v × %d×%d 有序对局（含镜像）", e.Matrix.Duels.Bands, e.Matrix.Duels.Ends,
		len(e.Matrix.Manuals), len(e.Matrix.Manuals)), fmt.Sprintf("节点 %d、近身开局、上限 %s 秒", e.Ruler.Node, secs(e.Matrix.Duels.Limit)),
		fmt.Sprintf("每格 %d 场，A 单双号轮换当 0 号与 1 号阵营（同一种子各一次），胜率为两边平均（DEC-2026-098）", o.Seeds),
		"单向击杀时长 ttk_ab（04§3.1“A→B”）：同一种子与阵营再跑一次，A 不退场（生命归零即回满），B 照常出手，B 阵亡时刻即 A→B；ttk_ba 反之",
		"判定（DEC-2026-012）按单向 A→B 的 P50 与 P90（DEC-2026-098）；fight 列为先死一方的对局时长，只记录",
		"资源列为 A 的灵力消耗（内核不输出剩余灵力）", e.loadoutNote())}, e.gapNotes()...)}
	counts := map[matrix.Verdict]int{}
	for _, x := range res {
		s.Rows = append(s.Rows, x.row())
		counts[x.Judgement.Verdict]++
		if x.Judgement.Verdict != matrix.VerdictPass {
			d, j := x.Duel, x.Judgement
			r.Review = append(r.Review, fmt.Sprintf("对局 %s %s %s→%s（%s）：单向 P50 %s 秒、P90 %s 秒，%s（重放 %s）", d.Band, d.End, d.A, d.B, d.Class,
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

// One-way suffixes of a duel key: the killer is undying (04 §3.1 "A→B").
const (
	oneWayAB = "ttk_ab"
	oneWayBA = "ttk_ba"
)

// DuelOne runs one ordered duel o.Seeds times: game i uses seed i/2 with A
// on side i%2, plus the two one-way kill times on the same seed and sides.
func DuelOne(e *CombatEnv, d matrix.Duel, o CombatOptions) (DuelSummary, error) {
	return DuelOneV(e, d, DuelVariant{}, o, true)
}

// DuelOneV is DuelOne in a variant (P1-D18: opening, terrain, strategy,
// cross-tier B band). Without oneWay it skips the two one-way runs (win
// rates only; the one-way columns stay 0). The zero variant is DuelOne.
func DuelOneV(e *CombatEnv, d matrix.Duel, v DuelVariant, o CombatOptions, oneWay bool) (DuelSummary, error) {
	seeds := max(o.Seeds, 1)
	x := DuelSummary{Duel: d, Variant: v.norm(), Runs: seeds}
	var fight, ab, ba []num.Millis
	var spent []int64
	for i := range seeds {
		order, aID, aSide := "ab", "a", 0
		if i%2 == 1 {
			order, aID, aSide = "ba", "b", 1
		} else {
			x.AsSide0++
		}
		seed := runSeed(o.Seed, duelKey(d, ""), i/2)
		spec := runSpec{Kind: kindDuel, Key: v.key(d, order), Seed: seed}
		res, _, err := e.run(spec)
		if err != nil {
			return x, err
		}
		x.count(res, aID, aSide)
		fight = append(fight, res.Duration)
		spent = append(spent, breakdownOf(res, aID).ResourceSpent)
		if !oneWay {
			x.Replay = spec.ID()
			continue
		}
		abSpec := runSpec{Kind: kindDuel, Key: v.key(d, order) + "/" + oneWayAB, Seed: seed}
		tab, _, err := e.run(abSpec)
		if err != nil {
			return x, err
		}
		tba, _, err := e.run(runSpec{Kind: kindDuel, Key: v.key(d, order) + "/" + oneWayBA, Seed: seed})
		if err != nil {
			return x, err
		}
		ab, ba = append(ab, tab.Duration), append(ba, tba.Duration)
		timeout := tab.EndReason == timeline.EndTimeout
		if timeout && len(x.TimeoutReplays) < maxListedReplays {
			x.TimeoutReplays = append(x.TimeoutReplays, abSpec.ID())
		}
		switch {
		case x.Replay != "":
		case timeout:
			x.Replay = abSpec.ID()
		case i == seeds-1:
			x.Replay = spec.ID()
		}
	}
	if !oneWay {
		ab, ba = fight, fight // judged on the fight only to fill the struct; not reported
	}
	return x.judge(e, ab, ba, fight, spent)
}

// count adds one game's winner and the strategy events of A and B.
func (x *DuelSummary) count(res timeline.Result, aID string, aSide int) {
	if res.WinnerSide == aSide {
		x.AWins++
	}
	if res.WinnerSide == 0 {
		x.Side0Wins++
	}
	if res.WinnerSide < 0 {
		x.Draws++
	}
	bID := map[string]string{"a": "b", "b": "a"}[aID]
	for _, ev := range res.Events {
		switch ev.Kind {
		case timeline.EventDodge:
			x.Tactics[sideIndex(ev.Source, aID)].Dodges++
		case timeline.EventInterrupt: // Source was interrupted by Target
			x.Tactics[sideIndex(ev.Target, aID)].Interrupts++
		case timeline.EventDisplace:
			x.Tactics[sideIndex(ev.Source, aID)].Displaces++
		}
	}
	x.Tactics[0].Objective += breakdownOf(res, aID).ObjectiveTime
	x.Tactics[1].Objective += breakdownOf(res, bID).ObjectiveTime
}

// sideIndex is 0 for A, 1 for B.
func sideIndex(id, aID string) int {
	if id == aID {
		return 0
	}
	return 1
}

// Tactics are the strategy events of one duellist over a duel's games.
type Tactics struct {
	Dodges, Interrupts, Displaces int
	Objective                     num.Millis // time alive in the objective circle
}

// judge fills the percentiles and the DEC-2026-012 verdict on the one-way
// A→B times.
func (x DuelSummary) judge(e *CombatEnv, ab, ba, fight []num.Millis, spent []int64) (DuelSummary, error) {
	j, err := matrix.Judge(e.Matrix, x.Duel.Class, ab)
	if err != nil {
		return x, err
	}
	sab := sortedCopy(ab)
	x.Judgement, x.P10, x.P99 = j, nearestRank(sab, 0.1), nearestRank(sab, 0.99)
	x.Fight, x.TTKBA = tri(fight), tri(ba)
	x.SpentP50 = nearestRank(sortedCopy(spent), 0.5)
	return x, nil
}

// tri is P10, P50 and P90 (nearest rank).
func tri(xs []num.Millis) [3]num.Millis {
	s := sortedCopy(xs)
	return [3]num.Millis{nearestRank(s, 0.1), nearestRank(s, 0.5), nearestRank(s, 0.9)}
}

func (x DuelSummary) row() []string {
	d, j, n := x.Duel, x.Judgement, float64(x.Runs)
	return []string{string(d.Band), string(d.End), string(d.A), string(d.B), string(d.Class), pctStr(float64(x.AWins) / n), pctStr(float64(x.Side0Wins) / n),
		secs(x.Fight[1]), secs(x.Fight[2]), secs(x.P10), secs(j.P50), secs(j.P90), secs(x.TTKBA[1]), secs(x.TTKBA[2]), i64(x.SpentP50), string(j.Verdict), x.Replay}
}

// subjectOf is the measured combatant of run i of a matrix cell: PVP
// mirrors measure side 0 and side 1 in alternate runs (DEC-2026-098), PVE
// cells the player.
func subjectOf(c matrix.Cell, i int) string {
	if c.Scene != combat.ScenePVE && i%2 == 1 {
		return "b"
	}
	return "a"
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
