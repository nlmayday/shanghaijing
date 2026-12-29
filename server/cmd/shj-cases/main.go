// Command shj-cases executes every saved test-range case file in the
// repository headlessly (P1-D17; docs/architecture/test-range.md §4,
// TR-25), through the combattest fixture on data/config and the content
// registry:
//
//	shj-cases [-root .] [-config data/config]
//
// It prints one line per case: PASS, WARN (passed, but written for another
// configuration hash or formula version) or FAIL with the case id, its
// file and the failed expectation. make check-cases runs it; make
// data-check only validates the files against data/schema/testcase.
//
// Exit codes: 0 every case passed, 1 a case failed, 2 usage error or no
// case found.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/caserun"
	"github.com/nlmayday/shanghaijing/server/cmd/internal/contentreg"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

func main() { os.Exit(run(os.Args[1:], os.Stdout)) }

func run(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("shj-cases", flag.ContinueOnError)
	fs.SetOutput(out)
	root := fs.String("root", ".", "repository root scanned for *"+caserun.Suffix)
	cfg := fs.String("config", "", "configuration root (default <root>/data/config)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *cfg == "" {
		*cfg = filepath.Join(*root, "data", "config")
	}
	reg, err := contentreg.New()
	if err != nil {
		fmt.Fprintf(out, "shj-cases: %v\n", err)
		return exitUsage
	}
	start := time.Now() // tool timing
	results, err := caserun.All(*root, caserun.Options{Registry: reg, ConfigDir: *cfg})
	if err != nil && !errors.Is(err, caserun.ErrFailed) {
		fmt.Fprintf(out, "shj-cases: %v\n", err)
		return exitUsage
	}
	if len(results) == 0 {
		fmt.Fprintf(out, "shj-cases: no *%s under %s\n", caserun.Suffix, *root)
		return exitUsage
	}
	failed := report(out, *root, results)
	fmt.Fprintf(out, "shj-cases: %d cases, %d failed, %s\n", len(results), failed, time.Since(start).Round(time.Millisecond))
	if failed > 0 {
		return exitFail
	}
	return exitOK
}

// report prints a line per case (and its warnings) and returns the number
// of failures.
func report(out io.Writer, root string, results []caserun.Result) int {
	failed := 0
	for _, r := range results {
		rel, err := filepath.Rel(root, r.Path)
		if err != nil {
			rel = r.Path
		}
		switch {
		case r.Err != "":
			failed++
			fmt.Fprintf(out, "FAIL %s (%s): %s\n", r.ID, filepath.ToSlash(rel), r.Err)
		case len(r.Warnings) > 0:
			fmt.Fprintf(out, "WARN %s (%s)\n", r.ID, filepath.ToSlash(rel))
		default:
			fmt.Fprintf(out, "PASS %s (%s)\n", r.ID, filepath.ToSlash(rel))
		}
		for _, w := range r.Warnings {
			fmt.Fprintf(out, "     %s\n", w)
		}
	}
	return failed
}
