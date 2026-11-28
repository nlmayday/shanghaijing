//go:build !race

package soul

// defaultSampleSize is the 1M generation sample run without -race; under
// -race a 100k smoke run replaces it (sample_race_test.go).
const defaultSampleSize = 1_000_000
