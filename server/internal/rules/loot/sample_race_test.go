//go:build race

package loot

// Smoke sample sizes under -race: a tenth of the replacement-rate kills and
// a quarter of the level and slot draws, with the same seeds and the same
// 99% checks. The loops are single-goroutine resolver calls, so -race finds
// nothing a smaller sample would miss, and at the full size they took about
// 300 s of the race step under load. The full sizes run without -race
// (sample_norace_test.go, check-go-norace).
const (
	replacementKillsRaid   = 25_000
	replacementKillsRegion = 50_000
	replacementKillsElite  = 100_000
	levelSlotDraws         = 50_000
)
