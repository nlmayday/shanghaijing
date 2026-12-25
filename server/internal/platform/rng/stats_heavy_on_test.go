//go:build rngstats

package rng

// statsHeavy enables the full-size runs of the RNG statistics suite
// (go test -tags rngstats). Without the tag the suite runs reduced sizes so
// make check stays fast.
const statsHeavy = true
