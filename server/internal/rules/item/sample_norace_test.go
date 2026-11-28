//go:build !race

package item

// genSampleSize is the generation sample of TestGenerateMillionSample: the
// full one-million-instance check of 02_requirements/07 §16.1. Under -race a
// 100k smoke run replaces it (sample_race_test.go).
const genSampleSize = 1_000_000
