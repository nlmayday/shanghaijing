//go:build race

package main

// Under -race the graduation command tests run a smoke sample; the full
// sample runs without -race (sample_norace_test.go; make check-go-norace).
const gradSamples = "40"
