package rng

import (
	"math"
	"testing"
)

// Statistics helpers for the adjacent-seed and adjacent-event checks
// (adjacent_stats_test.go). Integer counts in, float statistics out; nothing
// here feeds gameplay.

// statFamilyAlpha is the family-wise false-alarm rate of the whole RNG
// statistics suite. Each test function gets an equal share
// (statFamilyAlpha / statFunctions) and splits it Bonferroni-style over the
// statistics it computes, so a correct generator fails the suite with
// probability at most 0.001. The inputs are fixed, so a pass is reproducible.
const (
	statFamilyAlpha = 0.001
	statFunctions   = 6 // statistical test functions in adjacent_stats_test.go
)

// normQuantile is Φ⁻¹(p).
func normQuantile(p float64) float64 { return math.Sqrt2 * math.Erfinv(2*p-1) }

// zCritical is the two-sided Bonferroni critical |z| for m statistics in one
// test function.
func zCritical(m int) float64 {
	a := statFamilyAlpha / statFunctions / float64(m)
	return normQuantile(1 - a/2)
}

// pCritical is the per-statistic p threshold for m one-sided statistics
// (chi-square upper tail) in one test function.
func pCritical(m int) float64 { return statFamilyAlpha / statFunctions / float64(m) }

// unit maps a raw 64-bit output to [0, 1) exactly as Float64 does.
func unit(u uint64) float64 { return float64(u>>11) * 0x1p-53 }

// pearson is the sample correlation of xs and ys (same length).
func pearson(xs, ys []float64) float64 {
	n := float64(len(xs))
	var sx, sy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
	}
	mx, my := sx/n, sy/n
	var sxy, sxx, syy float64
	for i := range xs {
		dx, dy := xs[i]-mx, ys[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	return sxy / math.Sqrt(sxx*syy)
}

// binomZ is the z-score of c successes in n trials of probability p.
func binomZ(c, n int, p float64) float64 {
	fn := float64(n)
	return (float64(c) - fn*p) / math.Sqrt(fn*p*(1-p))
}

// chiSquareUniform is Σ (o−e)²/e over cells with equal expectation total/len.
func chiSquareUniform(counts []int) float64 {
	var total int
	for _, c := range counts {
		total += c
	}
	e := float64(total) / float64(len(counts))
	var x float64
	for _, c := range counts {
		d := float64(c) - e
		x += d * d / e
	}
	return x
}

// chiSquareSF is P(χ²_df ≥ x).
func chiSquareSF(x float64, df int) float64 { return gammaQ(float64(df)/2, x/2) }

// pToZ reports an upper-tail p as the equivalent one-sided z.
func pToZ(p float64) float64 { return normQuantile(1 - p) }

// gammaQ is the regularised upper incomplete gamma Q(a, x): series for
// x < a+1, Lentz continued fraction otherwise.
func gammaQ(a, x float64) float64 {
	if x <= 0 {
		return 1
	}
	lg, _ := math.Lgamma(a)
	front := math.Exp(-x + a*math.Log(x) - lg)
	if x < a+1 {
		sum, term := 1/a, 1/a
		for n := 1; n < 100000 && math.Abs(term) > math.Abs(sum)*1e-15; n++ {
			term *= x / (a + float64(n))
			sum += term
		}
		return 1 - front*sum
	}
	const tiny = 1e-300
	b := x + 1 - a
	c, d := 1/tiny, 1/b
	h := d
	for i := 1; i < 100000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < 1e-15 {
			break
		}
	}
	return front * h
}

func TestStatHelpersKnownValues(t *testing.T) {
	cases := []struct {
		name      string
		got, want float64
	}{
		{"Φ⁻¹(0.975)", normQuantile(0.975), 1.959963984540054},
		{"χ²₁ SF(3.841459)", chiSquareSF(3.841459, 1), 0.05},
		{"χ²₉ SF(16.918978)", chiSquareSF(16.918978, 9), 0.05},
		{"χ²₁₀₀ SF(135.806723)", chiSquareSF(135.806723, 100), 0.01},
		{"χ²₂₅₅₉ SF(2559)", chiSquareSF(2559, 2559), 0.4963},
	}
	for _, c := range cases {
		if math.Abs(c.got-c.want) > 1e-3*math.Max(1, c.want) && math.Abs(c.got-c.want) > 2e-3 {
			t.Errorf("%s = %.6g, want %.6g", c.name, c.got, c.want)
		}
	}
	if r := pearson([]float64{1, 2, 3}, []float64{2, 4, 6}); math.Abs(r-1) > 1e-12 {
		t.Errorf("pearson of a line = %v", r)
	}
}
