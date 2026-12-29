//go:build !race

package loot

// Full sample sizes of the fixed-seed distribution tests. make check runs
// internal/rules without -race too (check-go-norace), so every full-size
// assertion holds there; -race runs the smoke sizes of sample_race_test.go.
const (
	// replacementKills is the kills per tier of TestReplacementRatesByFixedSeed.
	replacementKillsRaid   = 250_000
	replacementKillsRegion = 500_000
	replacementKillsElite  = 1_000_000
	// levelSlotDraws is the equipment draws of TestLevelAndSlotDistribution.
	levelSlotDraws = 200_000
)
