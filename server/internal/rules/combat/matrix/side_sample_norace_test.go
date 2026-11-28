//go:build !race

package matrix

// sideSwapSeeds is the seeds per pair of the side-neutrality test; -race
// runs a smaller sample (side_sample_race_test.go).
const sideSwapSeeds = 400
