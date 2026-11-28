//go:build !race

package sim

// rulerSwapSeeds is the seeds per mirror cell of the side-neutrality test;
// -race runs a smoke sample (side_sample_race_test.go).
const rulerSwapSeeds = 100
