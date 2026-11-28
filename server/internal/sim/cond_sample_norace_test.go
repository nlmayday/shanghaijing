//go:build !race

package sim

// Full sizes of the condition analysis tests; -race runs smoke sizes
// (cond_sample_race_test.go).
const (
	condDecompChars = 3000
	condReportChars = 200
	condCompareRuns = true
	condDetermChars = 500
	unifyChars      = 400
)
