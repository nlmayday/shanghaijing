// Package caserun executes saved test-range case files headlessly
// (P1-D17; docs/architecture/test-range.md §4, TR-25). It finds every
// *.testcase.yaml in the repository and runs each through the combattest
// fixture (P1-A18) on the real configuration and content registry, outside
// `go test`: make check-cases (shj-cases) runs them all and names every
// failing case.
package caserun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// Suffix is a case file's name suffix (data/schema/testcase).
const Suffix = ".testcase.yaml"

// skipDirs are never scanned (the same set shj-cfg check skips; dot
// directories such as .git and .claude worktrees are skipped too).
var skipDirs = map[string]bool{"node_modules": true, "dist": true, "design": true, "art": true, "reports": true}

// Options configure a run.
type Options struct {
	// Registry holds the content modules (contentreg.New in the tools).
	Registry *api.Registry
	// ConfigDir is the configuration root; empty means data/config.
	ConfigDir string
}

// Result is one case's outcome. Err is empty when every expectation held;
// Warnings carry the fixture's notes (a configuration hash or formula
// version other than the case's, test-range.md §4).
type Result struct {
	Path     string
	ID       string
	Err      string
	Warnings []string
	Elapsed  time.Duration
}

// Discover returns every case file under root, sorted.
func Discover(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), Suffix) {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", root, err)
	}
	sort.Strings(out)
	return out, nil
}

// Run executes the case at path. A fixture failure, a failed expectation
// or a panic in the kernel ends the case with Err set; it never stops the
// caller.
func Run(path string, opts Options) (res Result) {
	start := time.Now() // tool timing, not gameplay
	res = Result{Path: path, ID: caseID(path)}
	tb := &caseTB{}
	defer func() {
		res.Elapsed = time.Since(start)
		res.Warnings = tb.logs
		if v := recover(); v != nil {
			var f caseFailure
			if e, ok := v.(caseFailure); ok {
				f = e
			} else {
				f = caseFailure(fmt.Sprintf("panic: %v", v))
			}
			res.Err = string(f)
		}
	}()
	f := combattest.New(tb, combattest.Options{Registry: opts.Registry, ConfigDir: opts.ConfigDir})
	f.RunCase(path)
	return res
}

// caseID reads a case's id ("" when the file cannot be read; Run then
// reports the read error).
func caseID(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var head struct {
		ID string `yaml:"id"`
	}
	if yaml.Unmarshal(b, &head) != nil {
		return ""
	}
	return head.ID
}

// caseFailure is the panic value a failed case unwinds with.
type caseFailure string

// caseTB lets the combattest fixture run outside `go test`: it uses only
// Helper, Fatalf and Logf (the embedded nil TB is never called; any other
// method would panic and be reported as the case's failure).
type caseTB struct {
	testing.TB
	logs []string
}

func (*caseTB) Helper() {}

func (*caseTB) Fatalf(format string, args ...any) { panic(caseFailure(fmt.Sprintf(format, args...))) }

func (t *caseTB) Logf(format string, args ...any) {
	t.logs = append(t.logs, fmt.Sprintf(format, args...))
}

// ErrFailed is returned by All when at least one case failed.
var ErrFailed = errors.New("test-range cases failed")

// All runs every case under root and returns the results in path order,
// with ErrFailed when any failed.
func All(root string, opts Options) ([]Result, error) {
	paths, err := Discover(root)
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(paths))
	var failed bool
	for _, p := range paths {
		r := Run(p, opts)
		failed = failed || r.Err != ""
		out = append(out, r)
	}
	if failed {
		return out, ErrFailed
	}
	return out, nil
}
