package sim

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// CBT-B05's continuous metrics (P2-F01; ISS-182, DEC-2026-154②), on the
// controller's interim definitions of 2026-12-30 until the design gives its
// own. Evaluation tooling, not a gameplay formula, so it lives here with
// the other simulation reports rather than in rules.
//
//   - Winner's remaining HP: for every non-mirror manual pairing of the P0
//     duel (near opening, open field, fixed full-rhythm strategy, the P0
//     duel's seeds and sides: game i on seed i/2 with A on side i%2), the
//     winner's HP at the end ÷ its maximum HP, median over the games with a
//     winner, both orders of the pair together.
//   - Kill-time ratio (per manual, ISS-393①): every manual of every open
//     class (a starter kit and manuals) kills the ruler monster in the
//     deterministic kernel (ManualEliteFights, G1 ruler at the monster's
//     spawn node, standing, seeded per manual); its median kill time ÷ the
//     median of the manual medians.
//
// Medians of an even count are the mean of the middle two, floored; ratios
// are basis points, floored. Thresholds are COMBAT-MATRIX-V1
// b05.continuous.* (inclusive); out of range is reported, never failed.

// rangeClass places a value against an inclusive range.
type rangeClass string

const (
	rangeLow  rangeClass = "low"
	rangeIn   rangeClass = "in"
	rangeHigh rangeClass = "high"
)

func classify(v, lo, hi num.BPS) rangeClass {
	switch {
	case v < lo:
		return rangeLow
	case v > hi:
		return rangeHigh
	}
	return rangeIn
}

// medianBPS is the median of xs (mean of the middle two, floored); false
// for none. xs is not reordered.
func medianBPS(xs []num.BPS) (num.BPS, bool) {
	if len(xs) == 0 {
		return 0, false
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2], true
	}
	return (s[n/2-1] + s[n/2]) / 2, true
}

// ratioBPS is n ÷ d in basis points, floored; false when d is 0.
func ratioBPS(n, d int64) (num.BPS, bool) {
	if d == 0 {
		return 0, false
	}
	return num.BPS(n * num.BPSScale / d), true
}

// duelIDs are the duel's combatant IDs by side (duelSetup: "a" stands on
// side 0, "b" on side 1).
var duelIDs = [2]string{"a", "b"}

// winnerHPShare is the winner's final HP ÷ maximum HP; false without a
// winner.
func winnerHPShare(res timeline.Result) (num.BPS, bool) {
	if res.WinnerSide < 0 || res.WinnerSide >= len(duelIDs) {
		return 0, false
	}
	b := breakdownOf(res, duelIDs[res.WinnerSide])
	return ratioBPS(max(b.FinalHP, 0), b.HPMax)
}

// pairKey is an unordered manual pairing at a band and end (A < B).
type pairKey struct {
	Band build.Band
	End  matrix.BandEnd
	A, B build.ManualID
}

func pairOf(band build.Band, end matrix.BandEnd, x, y build.ManualID) pairKey {
	if y < x {
		x, y = y, x
	}
	return pairKey{Band: band, End: end, A: x, B: y}
}

// PairHP is one pairing's winner's remaining HP.
type PairHP struct {
	pairKey
	Games, Decided int        // games, and those with a winner
	Median         num.BPS    // median winner's share (Decided > 0)
	Range          rangeClass // "" when no game had a winner
}

// UnitKill is one manual's kill time on the ruler monster.
type UnitKill struct {
	Class        build.ClassID
	Manual       build.ManualID
	Runs, Killed int
	Median       num.Millis // first hit to kill (timeouts at the limit)
	Ratio        num.BPS    // Median ÷ the median of the manual medians
	Range        rangeClass
}

// killRatios fills each unit's ratio to the median of the unit medians.
func killRatios(ks []UnitKill, l bind.B05Continuous) ([]UnitKill, num.Millis) {
	ms := make([]num.Millis, len(ks))
	for i, k := range ks {
		ms[i] = k.Median
	}
	overall := medianMillis(ms)
	out := slices.Clone(ks)
	for i := range out {
		out[i].Ratio, _ = ratioBPS(int64(out[i].Median), int64(overall))
		out[i].Range = classify(out[i].Ratio, l.KillRatioMin, l.KillRatioMax)
	}
	return out, overall
}

// ContinuousOptions narrow the duel grid (default: duels.bands × duels.ends
// × every manual) and name the ruler monster (default ttk.a10 m104 at
// node 2) and the duel strategy (default fixed: the P0 duel).
type ContinuousOptions struct {
	Bands    []build.Band
	Ends     []matrix.BandEnd
	Manuals  []build.ManualID
	Strategy Strategy
	Monster  string
	Node     build.Node
}

// Ruler monster of the kill-time ratio (ISS-182: G1 ruler, node 2, m104).
const (
	continuousMonster = "m104"
	continuousNode    = build.Node(2)
)

// B05ContinuousResult is a continuous CBT-B05 run.
type B05ContinuousResult struct {
	Lines    bind.B05Continuous
	Strategy Strategy
	Pairs    []PairHP
	Kills    []UnitKill
	Overall  num.Millis // median of the manual medians
	Monster  string
	Node     build.Node
}

// RunB05Continuous runs both continuous metrics.
func RunB05Continuous(e *CombatEnv, o CombatOptions, opt ContinuousOptions) (B05ContinuousResult, error) {
	opt = opt.norm()
	r := B05ContinuousResult{Lines: e.Ruler.B05.Continuous, Strategy: opt.Strategy, Monster: opt.Monster, Node: opt.Node}
	pairs, err := continuousPairs(e, o, opt)
	if err != nil {
		return r, err
	}
	r.Pairs = pairs
	ks, err := continuousKills(e, o, opt)
	if err != nil {
		return r, err
	}
	r.Kills, r.Overall = killRatios(ks, r.Lines)
	return r, nil
}

func (o ContinuousOptions) norm() ContinuousOptions {
	if o.Strategy == "" {
		o.Strategy = StrategyFixed
	}
	if o.Monster == "" {
		o.Monster, o.Node = continuousMonster, continuousNode
	}
	return o
}

// duels lists the ordered non-mirror duels of the grid.
func (o ContinuousOptions) duels(e *CombatEnv) []matrix.Duel {
	var out []matrix.Duel
	for _, d := range matrix.DuelPairs(e.Matrix) {
		if d.A == d.B || (o.Bands != nil && !slices.Contains(o.Bands, d.Band)) || (o.Ends != nil && !slices.Contains(o.Ends, d.End)) ||
			(o.Manuals != nil && (!slices.Contains(o.Manuals, d.A) || !slices.Contains(o.Manuals, d.B))) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// continuousPairs plays every ordered duel on the P0 duel's seeds and
// merges both orders of each pairing.
func continuousPairs(e *CombatEnv, o CombatOptions, opt ContinuousOptions) ([]PairHP, error) {
	ds := opt.duels(e)
	v := DuelVariant{}
	if opt.Strategy != StrategyFixed {
		v = DuelVariant{Opening: OpeningNear, Terrain: TerrainOpen, Strategy: opt.Strategy}
	}
	shares, err := parallel(o, len(ds), func(i int) ([]num.BPS, error) { return winnerShares(e, ds[i], v, o) })
	if err != nil {
		return nil, err
	}
	by := map[pairKey]*PairHP{}
	var keys []pairKey
	for i, d := range ds {
		k := pairOf(d.Band, d.End, d.A, d.B)
		if by[k] == nil {
			by[k], keys = &PairHP{pairKey: k}, append(keys, k)
		}
		by[k].Games += max(o.Seeds, 1)
		by[k].Decided += len(shares[i])
	}
	all := map[pairKey][]num.BPS{}
	for i, d := range ds {
		k := pairOf(d.Band, d.End, d.A, d.B)
		all[k] = append(all[k], shares[i]...)
	}
	out := make([]PairHP, 0, len(keys))
	for _, k := range keys {
		p := *by[k]
		if m, ok := medianBPS(all[k]); ok {
			p.Median, p.Range = m, classify(m, e.Ruler.B05.Continuous.WinnerHPMin, e.Ruler.B05.Continuous.WinnerHPMax)
		}
		out = append(out, p)
	}
	return out, nil
}

// winnerShares plays one ordered duel o.Seeds times as DuelOneV does (game
// i on seed i/2, A on side i%2) and returns the winners' HP shares.
func winnerShares(e *CombatEnv, d matrix.Duel, v DuelVariant, o CombatOptions) ([]num.BPS, error) {
	var out []num.BPS
	for i := range max(o.Seeds, 1) {
		order := "ab"
		if i%2 == 1 {
			order = "ba"
		}
		res, _, err := e.run(runSpec{Kind: kindDuel, Key: v.key(d, order), Seed: runSeed(o.Seed, duelKey(d, ""), i/2)})
		if err != nil {
			return nil, err
		}
		if s, ok := winnerHPShare(res); ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// killUnits are the kill-time units: every manual of the open classes
// (only those in manuals when given).
func (e *CombatEnv) killUnits(manuals []build.ManualID) []ttkClass {
	var out []ttkClass
	for _, u := range e.ttk.Manuals {
		if manuals == nil || slices.Contains(manuals, u.Manual) {
			out = append(out, u)
		}
	}
	return out
}

// continuousKills runs the ruler monster for every kill-time unit.
func continuousKills(e *CombatEnv, o CombatOptions, opt ContinuousOptions) ([]UnitKill, error) {
	fs, err := ManualEliteFights(e, opt.Monster, opt.Node, opt.Node, FightStanding, o, e.killUnits(opt.Manuals))
	if err != nil {
		return nil, fmt.Errorf("sim: continuous kill times: %w", err)
	}
	var out []UnitKill
	idx := map[build.ManualID]int{}
	durs := map[build.ManualID][]num.Millis{}
	for _, f := range fs {
		i, ok := idx[f.Manual]
		if !ok {
			i, idx[f.Manual] = len(out), len(out)
			out = append(out, UnitKill{Class: f.Class, Manual: f.Manual})
		}
		durs[f.Manual] = append(durs[f.Manual], f.Duration)
		if f.Killed {
			out[i].Killed++
		}
	}
	for i := range out {
		out[i].Runs, out[i].Median = len(durs[out[i].Manual]), medianMillis(durs[out[i].Manual])
	}
	return out, nil
}
