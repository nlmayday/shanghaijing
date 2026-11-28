package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
)

// pkgCover is the statement coverage of one package.
type pkgCover struct {
	total, covered int
}

func (c pkgCover) percent() float64 {
	if c.total == 0 {
		return 100
	}
	return 100 * float64(c.covered) / float64(c.total)
}

// runCover fails when any package under one of the gated directories has a
// statement coverage below -min percent (docs/tasks/README.md §5).
func runCover(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("cover", flag.ContinueOnError)
	fs.SetOutput(out)
	profile := fs.String("profile", "", "coverprofile written by go test -coverprofile")
	minPct := fs.Float64("min", 80, "minimum statement coverage per package, percent")
	dirs := fs.String("dirs", "internal/rules,internal/asset,internal/domain", "comma-separated directories (relative to the module) whose packages are gated")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	pkgs, err := readProfile(*profile)
	if err != nil {
		fmt.Fprintf(out, "cover: %v\n", err)
		return exitUsage
	}
	gated := strings.Split(*dirs, ",")
	failed := 0
	for _, name := range sortedKeys(pkgs) {
		if !inGatedDir(name, gated) || pkgs[name].total == 0 {
			continue
		}
		pct := pkgs[name].percent()
		status := "ok  "
		if pct < *minPct {
			status = "FAIL"
			failed++
		}
		fmt.Fprintf(out, "%s %6.1f%% %s\n", status, pct, name)
	}
	if failed > 0 {
		fmt.Fprintf(out, "cover: %d package(s) below %.0f%%\n", failed, *minPct)
		return exitFail
	}
	return exitOK
}

// inGatedDir reports whether the import path pkg lies in one of dirs, which
// are module-relative ("internal/rules" matches ".../internal/rules/loot").
func inGatedDir(pkg string, dirs []string) bool {
	for _, d := range dirs {
		d = strings.Trim(strings.TrimSpace(d), "/")
		if d == "" {
			continue
		}
		if strings.HasSuffix(pkg, "/"+d) || strings.Contains(pkg, "/"+d+"/") {
			return true
		}
	}
	return false
}

// readProfile parses a Go coverprofile into per-package statement counts. A
// block listed more than once (several test binaries) counts once, as covered
// if any listing covered it.
func readProfile(file string) (map[string]pkgCover, error) {
	if file == "" {
		return nil, fmt.Errorf("-profile is required")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("open profile: %w", err)
	}
	defer f.Close()
	type block struct{ stmts, count int }
	blocks := map[string]block{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "mode:") {
			continue
		}
		key, stmts, count, err := parseProfileLine(text)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", file, line, err)
		}
		b := blocks[key]
		b.stmts = stmts
		b.count = max(b.count, count)
		blocks[key] = b
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	pkgs := map[string]pkgCover{}
	for key, b := range blocks {
		file, _, _ := strings.Cut(key, ":")
		name := path.Dir(file)
		c := pkgs[name]
		c.total += b.stmts
		if b.count > 0 {
			c.covered += b.stmts
		}
		pkgs[name] = c
	}
	return pkgs, nil
}

// parseProfileLine splits "file:a.b,c.d stmts count".
func parseProfileLine(text string) (key string, stmts, count int, err error) {
	fields := strings.Fields(text)
	if len(fields) != 3 || !strings.Contains(fields[0], ":") {
		return "", 0, 0, fmt.Errorf("malformed coverprofile line %q", text)
	}
	if stmts, err = strconv.Atoi(fields[1]); err != nil {
		return "", 0, 0, fmt.Errorf("statement count: %w", err)
	}
	if count, err = strconv.Atoi(fields[2]); err != nil {
		return "", 0, 0, fmt.Errorf("hit count: %w", err)
	}
	return fields[0], stmts, count, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
