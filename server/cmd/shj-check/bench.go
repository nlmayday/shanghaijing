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
	"time"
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
	capFile := fs.String("caps", "", "file of absolute per-benchmark caps: \"<pkg-tail>.<Benchmark> <duration>\" per line (e.g. 2ms)")
	ovFile := fs.String("overrides", "", "file of per-benchmark limits: \"<pkg-tail>.<Benchmark> <percent>\" per line")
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
	overrides, err := readOverrides(*ovFile)
	if err != nil {
		fmt.Fprintf(out, "bench: %v\n", err)
		return exitUsage
	}
	caps, err := readCaps(*capFile)
	if err != nil {
		fmt.Fprintf(out, "bench: %v\n", err)
		return exitUsage
	}
	regressions := 0
	for _, name := range sortedKeys(cur) {
		if capNs, ok := caps.limit(name); ok && cur[name] > capNs {
			fmt.Fprintf(out, "OVER CAP   %s %.1f ns/op > cap %.0f ns/op\n", name, cur[name], capNs)
			regressions++
		}
	}
	for _, name := range sortedKeys(cur) {
		was, ok := base[name]
		if !ok || was <= 0 {
			if _, capped := caps.limit(name); capped {
				continue // checked against its cap above
			}
			fmt.Fprintf(out, "new        %s %.1f ns/op (no baseline)\n", name, cur[name])
			continue
		}
		delta := 100 * (cur[name] - was) / was
		limit, special := overrides.limit(name)
		if !special {
			limit = *maxSlow
		}
		tag := "ok        "
		if delta > limit {
			tag = "REGRESSION"
			regressions++
		}
		note := ""
		if special {
			note = fmt.Sprintf(" [limit %.0f%%]", limit)
		}
		fmt.Fprintf(out, "%s %s %.1f -> %.1f ns/op (%+.1f%%)%s\n", tag, name, was, cur[name], delta, note)
	}
	if regressions > 0 {
		fmt.Fprintf(out, "bench: %d benchmark(s) slower than their limit (default %.0f%%)\n", regressions, *maxSlow)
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

// benchOverrides maps a benchmark name to its own slowdown limit (percent).
type benchOverrides map[string]float64

// limit returns the override for a benchmark key
// "<import path>.<Benchmark>[/sub]". A listed name matches when it equals the
// key or is its tail after a path separator, so "scene.BenchmarkX" matches
// ".../world/scene.BenchmarkX".
func (o benchOverrides) limit(key string) (float64, bool) {
	for name, pct := range o {
		if key == name || strings.HasSuffix(key, "/"+name) {
			return pct, true
		}
	}
	return 0, false
}

// readOverrides parses lines of "<name> <percent>"; "#" starts a comment.
// An empty file name means no overrides.
func readOverrides(file string) (benchOverrides, error) {
	return readNameValues(file, "percent", func(v string) (float64, error) {
		pct, err := strconv.ParseFloat(v, 64)
		if err != nil || pct <= 0 {
			return 0, fmt.Errorf("must be a positive number")
		}
		return pct, nil
	})
}

// readCaps parses lines of "<name> <duration>" (Go duration syntax) into
// ns/op caps.
func readCaps(file string) (benchOverrides, error) {
	return readNameValues(file, "duration", func(v string) (float64, error) {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return 0, fmt.Errorf("must be a positive duration like 2ms")
		}
		return float64(d.Nanoseconds()), nil
	})
}

func readNameValues(file, what string, parse func(string) (float64, error)) (benchOverrides, error) {
	res := benchOverrides{}
	if file == "" {
		return res, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("open %s file: %w", what, err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		text, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s:%d: want \"<benchmark> <%s>\", got %q", file, line, what, strings.TrimSpace(text))
		}
		v, err := parse(fields[1])
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %s %q: %w", file, line, what, fields[1], err)
		}
		res[fields[0]] = v
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read %s file: %w", what, err)
	}
	return res, nil
}
