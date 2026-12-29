package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// benchLine matches "BenchmarkName-8   1000   123.4 ns/op ...".
var benchLine = regexp.MustCompile(`^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([0-9.]+) ns/op`)

// runBench compares two `go test -bench` outputs and fails when a benchmark
// present in both got slower by more than -max-slowdown percent
// (DEC-2026-142: threshold 30%, ISS-170). Repeated runs of one benchmark
// (-count 5) are reduced to their minimum, the least noisy value on a shared
// machine. A missing baseline file is not a failure: the comparison is
// skipped.
func runBench(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(out)
	oldFile := fs.String("old", "", "baseline go test -bench output")
	newFile := fs.String("new", "", "current go test -bench output")
	maxSlow := fs.Float64("max-slowdown", 30, "allowed slowdown, percent")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if _, err := os.Stat(*oldFile); *oldFile != "" && errors.Is(err, iofs.ErrNotExist) {
		fmt.Fprintf(out, "bench: no baseline, skipped (%s)\n", *oldFile)
		return exitOK
	}
	base, err := readBench(*oldFile)
	if err != nil {
		fmt.Fprintf(out, "bench: %v\n", err)
		return exitUsage
	}
	cur, err := readBench(*newFile)
	if err != nil {
		fmt.Fprintf(out, "bench: %v\n", err)
		return exitUsage
	}
	regressions := 0
	for _, name := range sortedKeys(cur) {
		was, ok := base[name]
		if !ok || was <= 0 {
			fmt.Fprintf(out, "new        %s %.1f ns/op (no baseline)\n", name, cur[name])
			continue
		}
		delta := 100 * (cur[name] - was) / was
		tag := "ok        "
		if delta > *maxSlow {
			tag = "REGRESSION"
			regressions++
		}
		fmt.Fprintf(out, "%s %s %.1f -> %.1f ns/op (%+.1f%%)\n", tag, name, was, cur[name], delta)
	}
	if regressions > 0 {
		fmt.Fprintf(out, "bench: %d benchmark(s) slower than %.0f%%\n", regressions, *maxSlow)
		return exitFail
	}
	return exitOK
}

// readBench returns the minimum ns/op of each benchmark in a go test output.
func readBench(file string) (map[string]float64, error) {
	if file == "" {
		return nil, fmt.Errorf("both -old and -new are required")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("open bench output: %w", err)
	}
	defer f.Close()
	samples := map[string][]float64{}
	pkg := ""
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if rest, ok := strings.CutPrefix(text, "pkg: "); ok {
			pkg = rest
			continue
		}
		m := benchLine.FindStringSubmatch(text)
		if m == nil {
			if strings.HasPrefix(text, "Benchmark") && strings.Contains(text, "ns/op") {
				return nil, fmt.Errorf("%s:%d: malformed benchmark line %q", file, line, text)
			}
			continue
		}
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: malformed ns/op: %w", file, line, err)
		}
		key := m[1]
		if pkg != "" {
			key = pkg + "." + m[1]
		}
		samples[key] = append(samples[key], v)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read bench output: %w", err)
	}
	best := make(map[string]float64, len(samples))
	for k, vs := range samples {
		best[k] = slices.Min(vs)
	}
	return best, nil
}
