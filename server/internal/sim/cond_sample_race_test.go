//go:build race

package sim

// Under -race the condition analysis and graduation tests are smoke runs:
// most G3 characters play to the 6000-hour cap, too slow for the race
// detector. The full sizes run without -race (cond_sample_norace_test.go;
// make check-go-norace).
const (
	condDecompChars = 200
	condReportChars = 20
	condCompareRuns = false // the TargetSet comparison needs the full sample
	condDetermChars = 100
	unifyChars      = 100

	gradDetermChars   = 300
	gradReportChars   = 30
	gradDiffChars     = 300
	equivChars        = 200 // P1-D21 report equivalence
	equivCondChars    = 100
	gradDiffDirection = false
)
