package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// benchLine matches "BenchmarkName-8   1000   123.4 ns/op ...".
var benchLine = regexp.MustCompile(`^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([0-9.]+) ns/op`)

// runBench compares two `go test -bench` outputs and fails when a benchmark
// present in both got slower by more than -max-slowdown percent
// (docs/tasks/README.md §5: CI fails on a regression above 20%). Repeated
// runs of one benchmark (-count) are reduced to their median.
func runBench(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(out)
	oldFile := fs.String("old", "", "baseline go test -bench output")
	newFile := fs.String("new", "", "current go test -bench output")
	maxSlow := fs.Float64("max-slowdown", 20, "allowed slowdown, percent")
	if err := fs.Parse(args); err != nil {
		return exitUsage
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

// readBench returns the median ns/op of each benchmark in a go test output.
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
	for sc.Scan() {
		text := strings.TrimSpace(sc.Text())
		if rest, ok := strings.CutPrefix(text, "pkg: "); ok {
			pkg = rest
			continue
		}
		m := benchLine.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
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
	medians := make(map[string]float64, len(samples))
	for k, vs := range samples {
		sort.Float64s(vs)
		medians[k] = vs[len(vs)/2]
	}
	return medians, nil
}
