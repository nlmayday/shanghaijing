package sim

import "math"

// Statistical conventions of the Monte Carlo reports (07_qa/02 §6): a 99%
// two-sided normal interval with continuity correction around the
// theoretical value, judged on hit counts; tail pools are sampled until the
// expected hits reach MinTailHits. These are reporting conventions of the
// QA plan, not game values.
const (
	Z99          = 2.5758293035489
	MinTailHits  = 1000
	ConfidenceCI = "99%"
)

// Estimate is an observed binomial count against its theoretical rate.
type Estimate struct {
	Trials, Hits int64
	Theory       float64 // theoretical probability
	Observed     float64 // hits / trials
	Low, High    float64 // interval of the rate around Theory
	Within       bool
}

// BinomialCI judges hits out of trials against probability p: the hit
// count must lie within n·p ± (z·√(n·p·(1−p)) + ½).
func BinomialCI(trials, hits int64, p float64) Estimate {
	return BinomialCIZ(trials, hits, p, Z99)
}

// BonferroniZ is the two-sided normal quantile of m simultaneous tests at
// family level alpha: Φ⁻¹(1 − alpha/(2m)) (DEC-2026-088; P0-G06). With
// m = 1 it is the plain interval's z.
func BonferroniZ(alpha float64, m int64) float64 {
	m = max(m, 1)
	return math.Sqrt2 * math.Erfinv(1-alpha/float64(m))
}

// BinomialCIZ is BinomialCI with the interval's z given.
func BinomialCIZ(trials, hits int64, p, z float64) Estimate {
	e := Estimate{Trials: trials, Hits: hits, Theory: p}
	if trials <= 0 {
		e.Within = hits == 0
		return e
	}
	n := float64(trials)
	mean := n * p
	half := z*math.Sqrt(n*p*(1-p)) + 0.5
	e.Observed = float64(hits) / n
	e.Low, e.High = math.Max(mean-half, 0)/n, math.Min(mean+half, n)/n
	e.Within = math.Abs(float64(hits)-mean) <= half
	return e
}

// MeanEstimate is a sample mean against its theoretical expectation, with
// the 99% interval from the sample variance.
type MeanEstimate struct {
	N          int64
	Theory     float64
	Observed   float64
	Low, High  float64
	Within     bool
	sum, sumSq float64
}

// Add records one sample.
func (m *MeanEstimate) Add(x float64) {
	m.N++
	m.sum += x
	m.sumSq += x * x
}

// Judge fills the observed mean and the interval around theory.
func (m MeanEstimate) Judge(theory float64) MeanEstimate {
	return m.JudgeZ(theory, Z99)
}

// JudgeZ is Judge with the interval's z given.
func (m MeanEstimate) JudgeZ(theory, z float64) MeanEstimate {
	m.Theory = theory
	if m.N == 0 {
		m.Within = true
		return m
	}
	n := float64(m.N)
	m.Observed = m.sum / n
	variance := math.Max(m.sumSq/n-m.Observed*m.Observed, 0)
	half := z * math.Sqrt(variance/n)
	m.Low, m.High = theory-half, theory+half
	m.Within = math.Abs(m.Observed-theory) <= half+1e-12
	return m
}

// TailSamples returns how many draws a pool needs so that an outcome of
// probability p is expected at least MinTailHits times; never fewer than
// base. An outcome with p = 0 keeps base.
func TailSamples(base int64, p float64) int64 {
	if p <= 0 {
		return base
	}
	need := int64(math.Ceil(MinTailHits/p - 1e-9))
	return max(base, need)
}
