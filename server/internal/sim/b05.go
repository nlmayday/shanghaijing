package sim

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// CBT-B05 (P1-D18; 04 §10.3, 23 §9.2, DEC-2026-105, 106): the same-band
// duel grid over openings × terrains × strategies with the DEC-2026-105
// judgement, cross-tier duels, the far-start sensitivity, the 御风 cells
// of G05 re-run from a far start, the 5v5 records and the displacement
// column. Seeds are per input: each pair plays 2 × seeds games, A on each
// side once per seed (DEC-2026-105③).

// B05Options select the parts and the grid of shj-sim duel -b05.
type B05Options struct {
	Bands                               []build.Band        // default: COMBAT-MATRIX-V1 duels.bands
	Ends                                []matrix.BandEnd    // default: duels.ends
	Pairs                               [][2]build.ManualID // default: every unordered pair (cross-tier: every ordered pair)
	Openings                            []Opening           // default: near and far
	Terrains                            []Terrain           // default: all three
	Strategies                          []Strategy          // default: fixed and high
	SameBand                            bool                // the same-band grid and its judgement
	CrossTier                           bool                // G2→G1 and G3→G1
	Sensitivity, Yufeng, Team, Mobility bool
}

// FullB05 is every part over the whole grid.
func FullB05() B05Options {
	return B05Options{SameBand: true, CrossTier: true, Sensitivity: true, Yufeng: true, Team: true, Mobility: true}
}

func (b B05Options) withDefaults(e *CombatEnv) B05Options {
	if len(b.Bands) == 0 {
		b.Bands = e.Matrix.Duels.Bands
	}
	if len(b.Ends) == 0 {
		b.Ends = e.Matrix.Duels.Ends
	}
	if len(b.Openings) == 0 {
		b.Openings = Openings
	}
	if len(b.Terrains) == 0 {
		b.Terrains = Terrains
	}
	if len(b.Strategies) == 0 {
		b.Strategies = Strategies
	}
	return b
}

// pairs are the option's pairs, else every unordered pair of distinct
// manuals (ordered: every ordered pair, mirrors included).
func (b B05Options) pairs(e *CombatEnv, ordered bool) [][2]build.ManualID {
	if len(b.Pairs) > 0 {
		return b.Pairs
	}
	var out [][2]build.ManualID
	for i, x := range e.Matrix.Manuals {
		for j, y := range e.Matrix.Manuals {
			if ordered || i < j {
				out = append(out, [2]build.ManualID{x.Manual, y.Manual})
			}
		}
	}
	return out
}

// b05Job is one duel of the grid.
type b05Job struct {
	D      matrix.Duel
	V      DuelVariant
	OneWay bool
}

// b05Cell is one pair in one band, end, opening and terrain with A's win
// rate under the fixed and the high-level strategy (−1: not run).
type b05Cell struct {
	Band     build.Band
	End      matrix.BandEnd
	A, B     build.ManualID
	Opening  Opening
	Start    num.Millimetres
	Terrain  Terrain
	Rate     [2]float64 // A's
	BRate    [2]float64 // B's (draws are neither)
	Games    int
	High     DuelSummary // the high-level run (strategy evidence)
	Strong   build.ManualID
	Weak     build.ManualID
	Judgment string
}

// DEC-2026-105 judgements of a cell.
const (
	judgePass      = "通过"
	judgeSoft      = "软克制候选"
	judgeImbalance = "失衡"
	judgeHard      = "越硬上限"
)

func outside(r float64, lo, hi num.BPS) bool { return r < lo.Float64() || r > hi.Float64() }

// judge applies DEC-2026-105: any strategy outside the hard limit is over
// it; a fixed rate outside the target that the high-level strategy brings
// back is a soft-counter candidate, one it does not an imbalance; a
// high-level rate outside the target is an imbalance too.
func (c b05Cell) judge(l bind.B05Lines) string {
	hasHigh := c.Rate[1] >= 0
	switch {
	case outside(c.Rate[0], l.HardMin, l.HardMax) || hasHigh && outside(c.Rate[1], l.HardMin, l.HardMax):
		return judgeHard
	case outside(c.Rate[0], l.TargetMin, l.TargetMax):
		if hasHigh && !outside(c.Rate[1], l.TargetMin, l.TargetMax) {
			return judgeSoft
		}
		return judgeImbalance
	case hasHigh && outside(c.Rate[1], l.TargetMin, l.TargetMax):
		return judgeImbalance
	}
	return judgePass
}

// sides are the strong and the weak manual by the fixed rate.
func (c b05Cell) sides() (strong, weak build.ManualID) {
	if c.Rate[0] >= 0.5 {
		return c.A, c.B
	}
	return c.B, c.A
}

// softCounts counts each manual's distinct soft-counter candidates (as
// either side) by opponent and opening: a candidate holding in several
// bands, ends or terrains is one exception, the terrains being its
// evidence (DEC-2026-154③).
func softCounts(cells []b05Cell, l bind.B05Lines) map[build.ManualID]int {
	type key struct {
		m, opp  build.ManualID
		opening Opening
	}
	seen := map[key]bool{}
	out := map[build.ManualID]int{}
	for _, c := range cells {
		if c.judge(l) != judgeSoft {
			continue
		}
		for _, k := range []key{{c.A, c.B, c.Opening}, {c.B, c.A, c.Opening}} {
			if !seen[k] {
				seen[k] = true
				out[k.m]++
			}
		}
	}
	return out
}

// overLimit lists the manuals with more soft-counter candidates than
// DEC-2026-105④ allows ("定位需调整").
func overLimit(cells []b05Cell, l bind.B05Lines) []build.ManualID {
	var out []build.ManualID
	for m, n := range softCounts(cells, l) {
		if n > l.MaxSoft {
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return out
}

// B05 is shj-sim duel -b05.
func B05(e *CombatEnv, o CombatOptions, b B05Options) (Report, error) {
	b = b.withDefaults(e)
	seeds := max(o.Seeds, 1)
	r := Report{Command: "duel -b05", Notes: e.b05Notes(seeds)}
	parts := []struct {
		on  bool
		run func(*CombatEnv, CombatOptions, B05Options) ([]Section, []string, error)
	}{{b.SameBand, sameBandPart}, {b.CrossTier, crossTierPart}, {b.Sensitivity, sensitivityPart}, {b.Yufeng, yufengPart},
		{b.Team, teamPart}, {b.Mobility, mobilityPart}}
	for _, p := range parts {
		if !p.on {
			continue
		}
		secs, review, err := p.run(e, o, b)
		if err != nil {
			return r, err
		}
		r.Sections, r.Review = append(r.Sections, secs...), append(r.Review, review...)
	}
	return r, nil
}

// runJobs plays the jobs in parallel (2 × seeds games each).
func runJobs(e *CombatEnv, o CombatOptions, jobs []b05Job) ([]DuelSummary, error) {
	g := o
	g.Seeds = 2 * max(o.Seeds, 1)
	return parallel(o, len(jobs), func(i int) (DuelSummary, error) {
		return DuelOneV(e, jobs[i].D, jobs[i].V, CombatOptions{Seed: g.Seed, Seeds: g.Seeds}, jobs[i].OneWay)
	})
}

func (e *CombatEnv) duel(band build.Band, end matrix.BandEnd, a, b build.ManualID) matrix.Duel {
	return matrix.Duel{Band: band, End: end, A: a, B: b, Class: matrix.Classify(e.Matrix, a, b)}
}

func (e *CombatEnv) b05Notes(seeds int) []string {
	t := e.Ruler.Terrain
	return append([]string{
		coverage("同档每对 × 开局 × 地形 × 策略（DEC-2026-105）", "跨档 G2→G1、G3→G1", "远距离开局 6/10/14 米敏感性", "G05 御风 4 格远距离重跑", "5v5 只记录", "矩阵位移列"),
		fmt.Sprintf("每个输入 %d 个种子、%d 场：A 在每个种子上各当一次 0 号与 1 号阵营，胜率为两边平均（DEC-2026-105③、DEC-2026-098）", seeds, 2*seeds),
		fmt.Sprintf("近身开局：两个碰撞半径（%s 米，身体相贴）；远距离开局：COMBAT-MATRIX-V1 duels.far_start_m %s 米（DEC-2026-106⑦）；碰撞半径 WORLD-RUNTIME-V1 body_radius_m（ISS-169）",
			metres(2*e.BodyRadius), metres(e.Matrix.Duels.FarStart)),
		fmt.Sprintf("地形为占位几何（ISS-175）：场地边长 %s 米；障碍为中点上 %s×%s 米矩形（近身开局时双方站在障碍一端外两个碰撞半径处）；目标圈圆心在中点、半径 %s 米",
			metres(2*t.FieldHalf), metres(2*t.ObstacleHalfX), metres(2*t.ObstacleHalfY), metres(t.ObjectiveRadius)),
		"目标争夺的计分口径设计未给（ISS-175）：只报告双方存活且在圈内的停留时长（每局平均），不改胜负",
		"P1 门禁里 CBT-B05 出报告、不判定、不阻塞（DEC-2026-154②）：下列判定列只供 P2 复核参考",
		"近身、开阔、固定策略即 P0 duel（P0 内核，不模拟位置），与 shj-sim duel 同种子逐字相同；其余组合走 P1-A21 位置内核",
		"高水平策略：风筝（远程方保持在对方最近施放距离＋一个碰撞半径与自己普攻距离之间，技能空档后撤，被逼到边界时绕行）、贴身（近战方接近，位移技能优先）、打断（对方有可打断技能时扣住打断技能，对方前摇中且打断技能已冷却好时走进打断距离再放；P2-F01 起策略接口可单独扣住技能、读自身冷却）、躲预警（按剩余前摇与移速判断能否走出预警区，能则走出并暂停出手）",
	}, e.gapNotes()...)
}

func metres(mm num.Millimetres) string { return f1(float64(mm) / num.MillimetresPerMetre) }

func f2(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
