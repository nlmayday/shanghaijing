//go:build race

package item

// genSampleSize is the generation sample of TestGenerateMillionSample. Under
// -race it is a 100k smoke run; the full one-million-instance check runs
// without -race (sample_norace_test.go).
const genSampleSize = 100_000
