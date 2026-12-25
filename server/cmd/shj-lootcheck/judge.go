package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Report verdicts.
const (
	VerdictConsistent   = "与基线一致"
	VerdictInconsistent = "与基线不一致"
	VerdictDataError    = "数据错误"
	VerdictInsufficient = "样本不足，无法判定"
)

// Cell verdicts: a cell short of samples is never passed.
const (
	CellConsistent   = "一致"
	CellInconsistent = "不一致"
	CellInsufficient = "样本不足"
)

// Cell kinds.
const (
	kindRate  = "比例"
	kindPB    = "比例（逐次概率不同）"
	kindMean  = "均值"
	kindExact = "精确"
)

// FamilyAlpha is the family error rate of the simultaneous intervals
// (07_qa/02 §6 的 99%；DEC-2026-088 Bonferroni, as shj-sim loot).
const FamilyAlpha = sim.FamilyAlpha

// MinHits is the least expected count of hits (and of misses) for a rate
// cell to be judged (07_qa/02 §6 第 2 条：尾部命中期望≥1000), and the least
// sample count of a mean.
const MinHits = sim.MinTailHits

// Cell is one compared cell. It is comparable (no slices), so two runs can
// be compared cell by cell.
type Cell struct {
	Monster string
	Node    int
	MapID   string
	Tier    string
	Metric  string
	Kind    string
	N, Hits int64
	// Theory and Observed are rates (or means; for exact cells the
	// expected value and the violation count); Low and High the interval.
	Theory, Observed, Low, High float64
	Verdict                     string
	// mu, sigma: expected hit count and its standard deviation (rate
	// cells), or the sample standard error (means).
	mu, sigma float64
}

// Passed reports whether the cell was judged and found consistent.
func (c Cell) Passed() bool { return c.Verdict == CellConsistent }

// Result is the judged tally.
type Result struct {
	Cells []Cell
	// Z is the simultaneous interval's normal quantile for M judged
	// statistical cells: Φ⁻¹(1 − α/(2M)).
	Z            float64
	M            int
	Deaths       int64
	EmptyDeaths  int64
	Consistent   int
	Inconsistent int
	Insufficient int
	Exact        int
	Errors       []string
	Excluded     map[string]int64
	Verdict      string
}

// Judge compares every stratum of t with its baseline.
func Judge(env Env, t *Tally) Result {
	r := Result{Errors: t.Duplicates(), Excluded: t.Excluded}
	for _, k := range t.keys() {
		s := t.strata[k]
		r.Deaths += s.Deaths
		r.EmptyDeaths += s.Empty
		b, err := baselineFor(env, k)
		if err != nil {
			r.Errors = append(r.Errors, err.Error())
			continue
		}
		r.Cells = append(r.Cells, stratumCells(k, b, s)...)
	}
	for _, c := range r.Cells {
		if c.Verdict == "" {
			r.M++
		}
	}
	r.Z = sim.BonferroniZ(FamilyAlpha, int64(r.M))
	for i := range r.Cells {
		c := &r.Cells[i]
		if c.Verdict == "" {
			c.judge(r.Z)
		}
		if c.Kind == kindExact {
			r.Exact++
		}
		switch c.Verdict {
		case CellConsistent:
			r.Consistent++
		case CellInconsistent:
			r.Inconsistent++
		case CellInsufficient:
			r.Insufficient++
		}
	}
	switch {
	case len(r.Errors) > 0:
		r.Verdict = VerdictDataError
	case r.Inconsistent > 0:
		r.Verdict = VerdictInconsistent
	case r.M == 0:
		r.Verdict = VerdictInsufficient
	default:
		r.Verdict = VerdictConsistent
	}
	return r
}

func (c *Cell) judge(z float64) {
	half := z * c.sigma
	switch c.Kind {
	case kindMean:
		c.Low, c.High = c.Theory-half, c.Theory+half
		c.Verdict = verdictOf(math.Abs(c.Observed-c.Theory) <= half+1e-12)
	default: // rate: hits within n·p ± (z·σ + ½), as shj-sim loot
		half += 0.5
		n := float64(c.N)
		c.Low, c.High = math.Max(c.mu-half, 0)/n, math.Min(c.mu+half, n)/n
		c.Verdict = verdictOf(math.Abs(float64(c.Hits)-c.mu) <= half)
	}
}

func verdictOf(ok bool) string {
	if ok {
		return CellConsistent
	}
	return CellInconsistent
}

// cellBuilder collects one stratum's cells.
type cellBuilder struct {
	base  Cell
	cells []Cell
}

func (cb *cellBuilder) exact(metric string, n, violations int64, expected float64) {
	c := cb.base
	c.Metric, c.Kind, c.N, c.Hits, c.Theory, c.Observed = metric, kindExact, n, violations, expected, float64(violations)
	c.Verdict = verdictOf(violations == 0)
	cb.cells = append(cb.cells, c)
}

// rate adds a binomial cell: hits of n against p. p = 0 or 1 is exact;
// fewer than MinHits expected hits or misses is 样本不足.
func (cb *cellBuilder) rate(metric string, n, hits int64, p float64) {
	if n == 0 {
		return
	}
	if p == 0 || p == 1 {
		bad := hits
		if p == 1 {
			bad = n - hits
		}
		cb.exact(metric, n, bad, p)
		return
	}
	cb.pb(metric, kindRate, n, hits, float64(n)*p, float64(n)*p*(1-p))
}

// pb adds a rate cell whose trials have different probabilities (a
// Poisson binomial): expected hits mu, variance v.
func (cb *cellBuilder) pb(metric, kind string, n, hits int64, mu, v float64) {
	c := cb.base
	c.Metric, c.Kind, c.N, c.Hits = metric, kind, n, hits
	c.Theory, c.Observed, c.mu, c.sigma = mu/float64(n), float64(hits)/float64(n), mu, math.Sqrt(v)
	if math.Min(mu, float64(n)-mu) < MinHits {
		c.Verdict = CellInsufficient
	}
	cb.cells = append(cb.cells, c)
}

func (cb *cellBuilder) mean(metric string, m intMoments, theory float64) {
	if m.N == 0 {
		return
	}
	c := cb.base
	n := float64(m.N)
	mean := float64(m.Sum) / n
	variance := math.Max(float64(m.SumSq)/n-mean*mean, 0)
	c.Metric, c.Kind, c.N, c.Theory, c.Observed, c.sigma = metric, kindMean, m.N, theory, mean, math.Sqrt(variance/n)
	if m.N < MinHits {
		c.Verdict = CellInsufficient
	}
	cb.cells = append(cb.cells, c)
}

func stratumCells(k stratumKey, b baseline, s *stratumTally) []Cell {
	cb := &cellBuilder{base: Cell{Monster: k.Monster, Node: k.Node, MapID: k.MapID, Tier: string(b.Tier)}}
	if s.Empty > 0 {
		cb.exact("empty.no_draws", s.Empty, s.EmptyBad, 0)
	}
	if s.Deaths == 0 {
		return cb.cells
	}
	for _, kind := range drawKinds {
		want := b.RollCounts[kind]
		cb.exact("draws."+strings.ToLower(kind), s.Deaths, s.Deaths-s.RollCounts[kind][want], float64(want))
	}
	for _, kind := range drawKinds[:3] {
		cb.rate(metricName(kind)+".success", s.Rolls[kind], s.Hits[kind], b.Chance[kind])
	}
	shares(cb, "equip.grade.", b.Grade, s.Grade, s.Equip)
	shares(cb, "equip.slot.", b.Slot, s.Slot, s.Equip)
	shares(cb, "equip.aptitude.", b.Apt, s.Apt, s.Equip)
	cb.mean("spirit_stone.mean", s.Stone, b.StoneMean)
	cb.exact("cultivation.total", s.Deaths, s.Deaths-s.Cult[b.Cultivation], float64(b.Cultivation))
	if s.RecipChecked > 0 {
		cb.exact("recipient.ineligible", s.RecipChecked, s.Ineligible, 0)
	}
	if n, hits, mu, v := recipMoments(s.Recip); n > 0 {
		cb.pb("recipient.top_share", kindPB, n, hits, mu, v)
	}
	if s.PoolChecked > 0 {
		cb.exact("pool.not_multiplied", s.PoolChecked, s.PoolMismatch, 0)
	}
	return cb.cells
}

// metricName is a draw kind's short name in cell metrics.
func metricName(kind string) string {
	if kind == KindEquipment {
		return "equip"
	}
	return strings.ToLower(kind)
}

// shares adds one rate cell per outcome of the baseline plus one per
// observed outcome the baseline does not know (probability 0).
func shares(cb *cellBuilder, prefix string, theory []share, got map[string]int64, n int64) {
	known := map[string]bool{}
	for _, sh := range theory {
		known[sh.ID] = true
		if sh.P > 0 || got[sh.ID] > 0 {
			cb.rate(prefix+sh.ID, n, got[sh.ID], sh.P)
		}
	}
	var extra []string
	for id := range got {
		if !known[id] {
			extra = append(extra, id)
		}
	}
	sort.Strings(extra)
	for _, id := range extra {
		cb.rate(prefix+id, n, got[id], 0)
	}
}

// recipMoments sums the recipient trials of every odds class: each
// instance goes to the top contributor with p = top / sum.
func recipMoments(m map[recipKey]*[2]int64) (n, hits int64, mu, v float64) {
	keys := make([]recipKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].Top*keys[j].Sum < keys[j].Top*keys[i].Sum || (keys[i].Top*keys[j].Sum == keys[j].Top*keys[i].Sum && keys[i].Sum < keys[j].Sum)
	})
	for _, k := range keys {
		c := m[k]
		p := float64(k.Top) / float64(k.Sum)
		n += c[0]
		hits += c[1]
		mu += float64(c[0]) * p
		v += float64(c[0]) * p * (1 - p)
	}
	return n, hits, mu, v
}

// describe is a short form of a cell for lists.
func (c Cell) describe() string {
	return fmt.Sprintf("%s %s（%s）：N=%d，命中 %d，实测 %s，基线 %s", stratumKey{c.Monster, c.Node, c.MapID}, c.Metric, c.Tier,
		c.N, c.Hits, num(c.Observed), num(c.Theory))
}

func num(v float64) string { return fmt.Sprintf("%.6g", v) }
