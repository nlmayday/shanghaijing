//go:build race

package sim

// Under -race the ruler mirror side test is a smoke run; the full sample
// runs without -race (side_sample_norace_test.go).
const rulerSwapSeeds = 8
