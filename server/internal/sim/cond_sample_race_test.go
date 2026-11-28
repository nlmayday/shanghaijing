//go:build race

package sim

// Under -race the condition analysis tests are smoke runs: most G3
// characters play to the 6000-hour cap, too slow for the race detector.
// The full sizes run without -race (cond_sample_norace_test.go).
const (
	condDecompChars = 200
	condReportChars = 20
	condCompareRuns = false // the TargetSet comparison needs the full sample
	condDetermChars = 100
	unifyChars      = 100
)
