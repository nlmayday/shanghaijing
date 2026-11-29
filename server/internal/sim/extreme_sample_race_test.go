//go:build race

package sim

// Under -race the extreme-build tests scan one manual (smoke size); the
// eight run without -race (extreme_sample_norace_test.go).
const extremeTestManuals = 1
