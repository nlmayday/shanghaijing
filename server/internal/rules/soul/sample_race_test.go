//go:build race

package soul

// defaultSampleSize is the generation sample under -race: a 100k smoke run.
// The 1M check runs without -race; SHJ_SLOW_TESTS=1 runs 10M.
const defaultSampleSize = 100_000
