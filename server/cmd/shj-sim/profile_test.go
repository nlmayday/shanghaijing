package main

import (
	"os"
	"path/filepath"
	"testing"
)

// P1-D21: -cpuprofile writes a CPU profile of the run (the graduation
// hot-spot analysis) and leaves the report unchanged.
func TestCPUProfileFlag(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cpu.pprof")
	out, code := run(t, "cost", "-seed", "1", "-cpuprofile", file)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	st, err := os.Stat(file)
	if err != nil || st.Size() == 0 {
		t.Fatalf("profile %s: %v", file, err)
	}
}
