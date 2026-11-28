//go:build race

package matrix

// Under -race the side-neutrality test is a smoke run; the full sample
// runs without -race (side_sample_norace_test.go, make check-go-norace).
const sideSwapSeeds = 60
