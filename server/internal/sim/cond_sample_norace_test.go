//go:build !race

package sim

// Full sizes of the condition analysis and graduation tests; -race runs
// smoke sizes (cond_sample_race_test.go). make check runs this package
// without -race too (check-go-norace), so every full-size assertion holds.
const (
	condDecompChars = 3000
	condReportChars = 200
	condCompareRuns = true
	condDetermChars = 500
	unifyChars      = 400

	gradDetermChars   = 10_000
	gradReportChars   = 300
	gradDiffChars     = 2_000
	equivChars        = 20_000 // P1-D21 report equivalence
	equivCondChars    = 2_000
	gradDiffDirection = true // G1 zhuji shorter with more drops needs the full sample
)
